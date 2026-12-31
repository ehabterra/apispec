// Copyright 2025 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package spec

import (
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// BasePatternMatcher provides common functionality for all pattern matchers
type BasePatternMatcher struct {
	contextProvider ContextProvider
	cfg             *APISpecConfig
	schemaMapper    SchemaMapper
}

// NewBasePatternMatcher creates a new base pattern matcher
func NewBasePatternMatcher(cfg *APISpecConfig, contextProvider ContextProvider) *BasePatternMatcher {
	return &BasePatternMatcher{
		contextProvider: contextProvider,
		cfg:             cfg,
		schemaMapper:    NewSchemaMapper(cfg),
	}
}

// resolvePathArg renders a CallArgument as an OpenAPI path string.
//
// Literals and const idents resolve to their value via the context
// provider. Function-call expressions (e.g. r.Mount(mountPoint(prefix,
// "/api"), sub)) cannot be statically evaluated without interpreting
// the Go body — see issue #34 — so they surface as a {placeholder}
// named after the called function. The second return value, dynamicName,
// are the placeholder names synthesized for this path (so the caller can
// register a shared component parameter for each) and nil when none were.
//
// A concatenation (`opts.BaseURL + "/things"`) folds to the joined value —
// see resolveConcatenatedPath, which is what generated servers need (#274).
//
// A local variable is traced through its assignments (`p := "/users"`, issue
// #431) — see variableValue, which resolves it only when every assignment
// visible at the call site agrees.
//
// All other kinds fall through to GetArgumentInfo.
func (b *BasePatternMatcher) resolvePathArg(arg *metadata.CallArgument, node TrackerNodeInterface) (path string, dynamicNames []string) {
	if arg == nil {
		return "", nil
	}
	switch arg.GetKind() {
	case metadata.KindBinary:
		return b.resolveConcatenatedPath(arg, node, codePos{}, 0)
	case metadata.KindCall:
		// A call is evaluated only when its body hands back the argument it was
		// given (callResultPath, issue #686); anything else stays the
		// placeholder.
		if v, ok := b.callResultPath(arg, node, codePos{}, 0); ok {
			return v, nil
		}
		p, name := placeholderFor(arg)
		return p, dynamicNameList(name)
	case metadata.KindIdent, metadata.KindTypeConversion:
		// A whole path in one identifier — or in a conversion of one — is the
		// same question as one operand of a concatenation, so it is answered by
		// the same ladder: a constant or package-level var, the argument a
		// caller passed for this parameter, a field read off a struct literal,
		// or a local variable's assignments (issues #431, #433).
		//
		// It used to fall through to rendering the argument, which yields the
		// identifier's TYPE — `mux.HandleFunc(p, h)` came out as `/string`, and
		// two different helper parameters collapsed onto that one key. A
		// placeholder says what is true when nothing resolves, and #428 reports
		// it rather than emitting it.
		value, name := b.resolvePathOperand(arg, node, codePos{}, 0)
		return value, dynamicNameList(name)
	case metadata.KindLiteral:
		// The literal IS the path, and this is the overwhelmingly common case:
		// 2389 of 2605 path arguments on a real project.
		return b.contextProvider.GetArgumentInfo(arg), nil
	}
	// Everything else — a selector (`c.pattern`, `settings.Path`), an index, a
	// star — is answered by the same ladder, and becomes a {placeholder} when
	// nothing resolves.
	//
	// It used to fall through to rendering the argument, and rendering a
	// selector yields a Go SYMBOL, never a path. On one real project 216 path
	// arguments took that branch, which put
	// `gitea.dev/modules/web.Combo.pattern` into 60 paths as though it were a
	// literal segment — endpoints that do not exist, with nothing to warn a
	// reader (issue #461). The internal separator leaked too:
	// `/recvfield-->Config.Path`.
	//
	// A placeholder is the honest answer instead, and #428 reports the
	// registration rather than emitting a path built at runtime.
	value, name := b.resolvePathOperand(arg, node, codePos{}, 0)
	return value, dynamicNameList(name)
}

// dynamicNameList wraps a single synthesized name, or nil when there is none.
func dynamicNameList(name string) []string {
	if name == "" {
		return nil
	}
	return []string{name}
}

// placeholderFor names an argument that cannot be evaluated statically, so the
// route stays addressable instead of losing the segment (issue #34).
func placeholderFor(arg *metadata.CallArgument) (path, dynamicName string) {
	name := arg.GetName()
	if name == "" {
		// A selector callee (`conf.BaseUri(...)`, `pkg.Fn(...)`) keeps its name
		// in Fun.Sel, so Fun.GetName() alone would miss it (issue #692).
		name = calleeNameOf(arg.Fun)
	}
	if name == "" && arg.Sel != nil {
		name = arg.Sel.GetName()
	}
	if name == "" {
		name = "path"
	}
	return "{" + name + "}", name
}

// conversionOperand returns the value a type conversion wraps, and whether the
// argument is one.
//
// Rendering a conversion yields its TARGET TYPE — the right answer for a
// response body, whose type is the question, and the wrong one for a path,
// whose value is. That is how `r.Mount(string(prefix), sub)` put a phantom
// `/string/…` in the document: a key that looks literal, carries no warning,
// and matches nothing (issue #433). Metadata records the conversion as its own
// kind, so this is a fact to read rather than a shape to guess at.
//
// An integer converted to a string is not looked through: its value is the
// character with that code point, so `string(rune(47))` is "/" and reading the
// operand would document "47" (metadata.CallArgument.CodePoint).
func conversionOperand(arg *metadata.CallArgument) (*metadata.CallArgument, bool) {
	if arg == nil || arg.GetKind() != metadata.KindTypeConversion || len(arg.Args) != 1 || arg.CodePoint {
		return nil, false
	}
	return arg.Args[0], arg.Args[0] != nil
}

// resolveConcatenatedPath folds a `+` chain into one path (issue #274).
//
// This is the shape every oapi-codegen-generated server registers with —
// `r.Post(options.BaseURL+"/things", h)` — and before this the whole argument
// resolved to nothing, so the route was documented at its mount prefix alone
// (or at "/"), losing the only part of the path that was written literally.
//
// Each operand is resolved independently and the results are joined in source
// order. An operand that cannot be evaluated becomes a {placeholder} rather
// than disappearing: an unresolved prefix must leave the route addressable and
// visibly incomplete, not silently shorten its path.
//
// at is where a variable among the operands is read (see variableValue).
func (b *BasePatternMatcher) resolveConcatenatedPath(arg *metadata.CallArgument, node TrackerNodeInterface, at codePos, depth int) (path string, dynamicNames []string) {
	operands := flattenConcat(arg, nil)
	if operands == nil {
		// Not a `+` chain (no other operator builds a path); treat the whole
		// expression as one unresolvable value.
		p, name := placeholderFor(arg)
		return p, dynamicNameList(name)
	}

	var sb strings.Builder
	for _, operand := range operands {
		value, name := b.resolvePathOperand(operand, node, at, depth)
		sb.WriteString(value)
		// EVERY placeholder needs its name reported: each one becomes a declared
		// path parameter, and a `{name}` left undeclared is an invalid path
		// template — which is what `a() + b() + "/x"` would produce if only the
		// first were returned.
		if name != "" {
			dynamicNames = appendUniqueStrings(dynamicNames, name)
		}
	}
	return sb.String(), dynamicNames
}

// flattenConcat returns the operands of a `+` chain left to right, or nil when
// the expression contains any other operator.
func flattenConcat(arg *metadata.CallArgument, acc []*metadata.CallArgument) []*metadata.CallArgument {
	if arg == nil {
		return acc
	}
	if arg.GetKind() != metadata.KindBinary {
		return append(acc, arg)
	}
	if arg.GetValue() != "+" || arg.X == nil || arg.Fun == nil {
		return nil
	}
	left := flattenConcat(arg.X, acc)
	if left == nil {
		return nil
	}
	return flattenConcat(arg.Fun, left)
}

// resolvePathOperand evaluates one operand of a concatenated path. It returns
// the value to append and, when the operand had to be approximated, the
// placeholder name the caller registers as a parameter.
func (b *BasePatternMatcher) resolvePathOperand(arg *metadata.CallArgument, node TrackerNodeInterface, at codePos, depth int) (value, dynamicName string) {
	if arg == nil {
		return "", ""
	}
	// A conversion changes the TYPE and never the string inside it, so
	// `string(prefix)` is resolved as `prefix` is (issue #433).
	if inner, ok := conversionOperand(arg); ok {
		return b.resolvePathOperand(inner, node, at, depth)
	}
	// Literals and constants, including a const declared in another package.
	if v, ok := b.contextProvider.ConstantValue(arg); ok {
		return v, ""
	}
	// A prefix the caller passed in: `registerCRUD(r, "/users")` reaching
	// `m.Delete(base+"/{id}", h)`, or a generated server handed its base URL.
	if caller, ok := b.callerArgFor(arg, node); ok {
		// Through a conversion at the call site too — `mountNamed(RoutePrefix("/named"), …)`
		// hands the parameter a converted literal.
		if inner, isConv := conversionOperand(caller); isConv {
			caller = inner
		}
		if v, ok := b.contextProvider.ConstantValue(caller); ok {
			return v, ""
		}
		// `mount(r, conf.BaseUri("/x"))`: the caller passed a call. Its own
		// argument lives in the caller's frame, which this rung does not hold,
		// so only a frame-free one is read.
		if v, ok := b.callResultPath(caller, nil, codePos{}, depth); ok {
			return v, ""
		}
	}
	if v, ok := b.joinedByCaller(arg, node, depth); ok {
		return v, ""
	}
	// A call written as this operand: `conf.BaseUri("/api") + "/items"`.
	if v, ok := b.callResultPath(arg, node, at, depth); ok {
		return v, ""
	}
	// A field read off a struct the caller passed in, which is how a generated
	// server takes its base URL: `HandlerWithOptions(si, ChiServerOptions{})`
	// leaves BaseURL at its zero value, and the correct contribution is the
	// empty string rather than a placeholder standing in for nothing.
	if v, ok := b.structFieldValue(arg, node); ok {
		return v, ""
	}
	// A local variable holding this part of the path (issue #431).
	if v, ok := b.variableValue(arg, node, at, depth); ok {
		return v, ""
	}
	// A parameter of the enclosing function, resolved from that function's CALL
	// SITES rather than from the tree (issue #433).
	if v, ok := b.paramValueFromCallSites(arg, node, depth); ok {
		return v, ""
	}
	// A field of the RECEIVER, resolved through the call that constructed it —
	// the builder shape `r.Combo("/items").Get(h)`, where the path was given to
	// the constructor and every verb reads it back (issue #461). Last, so it is
	// only asked once everything else has failed.
	if v, ok := b.receiverFieldValue(arg, node); ok {
		// `ok` already distinguishes "resolved" from "unresolved", so an empty
		// value is honoured rather than turned into a placeholder: a builder
		// constructed with "" contributes nothing to the path, exactly as a
		// zero-value struct field does one rung above. Testing v != "" here
		// would emit {pattern} for a path that IS resolved.
		return v, ""
	}
	return placeholderFor(arg)
}

// joinedByCaller resolves a parameter whose caller passed a concatenation, as a
// helper that calls another one does: `get := func(p string, h H) { handle("GET
// "+p, h) }`. Its operands are the caller's, so they are read at the caller's
// call and not at the registration. A parameter the helper gives another value
// first is not the caller's any more (resolveValueThroughParams). Every one must be known: a placeholder would
// be named after a parameter the registration does not have.
func (b *BasePatternMatcher) joinedByCaller(arg *metadata.CallArgument, node TrackerNodeInterface, depth int) (string, bool) {
	if arg == nil || arg.GetKind() != metadata.KindIdent || node == nil || depth >= maxPathVarDepth {
		return "", false
	}
	joined, at := resolveValueThroughParams(arg, node)
	if joined == nil || joined == arg || at == nil || joined.GetKind() != metadata.KindBinary {
		return "", false
	}
	v, dynamic := b.resolveConcatenatedPath(joined, at, codePos{}, depth+1)
	return v, len(dynamic) == 0
}

// paramValueFromCallSites resolves a parameter of the function the call is
// written in by reading what its callers pass for it, when they all pass the
// same thing.
//
// callerArgFor answers the same question from the TREE, which is better when it
// works: the frame it walks up to is the invocation this route was reached
// through. It does not always work. `mountNamed(RoutePrefix("/named"), r, sub)`
// registers through a helper whose Mount node the walk reaches under a
// DIFFERENT helper's frame (measured: the parent frame is mountLiteral's), so
// the parameter has no binding to read there and the prefix stayed a
// placeholder.
//
// Reading the call graph instead is frame-blind, which is exactly why it is the
// last rung: it can only answer for a function whose callers agree, and it is
// consulted after every frame-aware rung has declined. A helper called twice
// with different prefixes keeps its placeholder rather than adopting one of
// them (golden rule #7).
func (b *BasePatternMatcher) paramValueFromCallSites(arg *metadata.CallArgument, node TrackerNodeInterface, depth int) (string, bool) {
	if arg == nil || node == nil || depth >= maxPathVarDepth {
		return "", false
	}
	if arg.GetKind() != metadata.KindIdent || arg.GetName() == "" {
		return "", false
	}
	impl, ok := b.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return "", false
	}
	edge := node.GetEdge()
	if edge == nil {
		return "", false
	}
	// The function the registration is written IN — its parameters are what an
	// identifier here can be.
	enclosing := edge.Caller.BaseID()
	if enclosing == "" {
		return "", false
	}
	value, found := "", false
	for _, call := range impl.meta.Callees[enclosing] {
		bound, ok := call.ParamArgMap[arg.GetName()]
		if !ok {
			return "", false // a caller that does not bind it: nothing to agree on
		}
		v, resolved := b.callSiteArgValue(&bound, depth)
		if !resolved {
			return "", false
		}
		if found && v != value {
			return "", false // callers disagree
		}
		value, found = v, true
	}
	return value, found
}

// callSiteArgValue reads an argument written at a call site, without reference
// to any frame: a literal, a constant, or either of those inside a conversion.
// Anything whose meaning depends on where it is evaluated — another parameter, a
// local variable, a call — is deliberately not followed here, since this rung
// has no frame to evaluate it in.
func (b *BasePatternMatcher) callSiteArgValue(arg *metadata.CallArgument, depth int) (string, bool) {
	if arg == nil || depth >= maxPathVarDepth {
		return "", false
	}
	if inner, ok := conversionOperand(arg); ok {
		return b.callSiteArgValue(inner, depth+1)
	}
	if arg.GetKind() == metadata.KindBinary {
		if v, dyn := b.resolveConcatenatedPath(arg, nil, codePos{}, depth+1); len(dyn) == 0 {
			return v, true
		}
		return "", false
	}
	if arg.GetKind() == metadata.KindCall {
		// Frame-free as well: the call's own argument is read only when it is
		// a literal or a constant.
		return b.callResultPath(arg, nil, codePos{}, depth+1)
	}
	return b.contextProvider.ConstantValue(arg)
}

// maxPathVarDepth bounds the walk through assignments. An alias chain this long
// is pathological, and the bound is also what makes a cycle (`a = b; b = a`)
// terminate.
const maxPathVarDepth = 8

// variableValue resolves an identifier to the path it holds, by reading the
// assignments visible at the call site (issue #431).
//
// `p := "/users"` two lines above the registration is a path that is statically
// known, and before this it was treated as unreadable — reported and left out
// of the document by #428, or worse, rendered as the variable's TYPE.
//
// Three rules keep it honest (golden rule #7):
//
//   - every assignment visible at the site must agree. Two branches assigning
//     different paths is real ambiguity, and picking one would document an
//     endpoint the server may not serve;
//   - an alias chain is followed (`a := "/x"; b := a`), bounded by
//     maxPathVarDepth;
//   - a value that is not itself readable — assigned from a call, read off a
//     request — resolves to nothing, which is the case the placeholder exists
//     for.
//
// The writes that count are the ones reaching `at`; the zero position means
// node's own call. A variable read inside another assignment's right-hand side
// passes that assignment's position (assignedPathValue), since that is where
// its value was taken.
func (b *BasePatternMatcher) variableValue(arg *metadata.CallArgument, node TrackerNodeInterface, at codePos, depth int) (string, bool) {
	if arg == nil || node == nil || depth >= maxPathVarDepth {
		return "", false
	}
	if arg.GetKind() != metadata.KindIdent || arg.GetName() == "" {
		return "", false
	}
	edge := node.GetEdge()
	if edge == nil {
		return "", false
	}
	assigns := pathVarAssignments(b.contextProvider, edge, arg.GetName())
	if at.valid() {
		assigns = b.assignmentsReachingAt(assigns, at)
	} else {
		assigns = b.assignmentsReaching(assigns, node)
	}
	if len(assigns) == 0 {
		return "", false
	}
	value := ""
	for i := range assigns {
		v, ok := b.assignedPathValue(&assigns[i], node, depth)
		if !ok {
			return "", false
		}
		if i > 0 && v != value {
			return "", false
		}
		value = v
	}
	return value, true
}

// pathVarAssignments returns EVERY assignment to name visible at the call site,
// not only the one in effect there.
//
// assignmentsAt is the canonical lookup for "what does this variable hold here",
// and its edge fast path answers with the LATEST assignment — which is what a
// request-body or status resolver wants. Reading a path is the opposite
// question: two assignments with different values mean the path is ambiguous,
// and taking the latest would document one branch's route as the endpoint
// (golden rule #7). Measured on `amb := "/one"; if … { amb = "/two" }`, the
// fast path resolved to "/two" with no sign that "/one" existed.
//
// The enclosing function's scope records them all, so it answers when it knows
// the variable; the edge map remains the fallback.
//
// KNOWN LIMIT (issue #436): the scope is keyed by NAME, so this also collects
// assignments that belong to a different binding of it (an inner block's
// `prefix := …`) or that cannot reach this call (a write below it). Both read as
// disagreement, so a knowable path keeps its placeholder. That is the safe
// direction — approximate, never wrong — and it stays until metadata records
// which binding an assignment writes to; a write below the call cannot simply be
// filtered out either, since a loop can carry it back.
func pathVarAssignments(cp ContextProvider, edge *metadata.CallGraphEdge, name string) []metadata.Assignment {
	if impl, ok := cp.(*ContextProviderImpl); ok {
		if am := callerAssignmentMap(impl, edge, name); len(am[name]) > 0 {
			return am[name]
		}
	}
	if edge == nil {
		return nil
	}
	return edge.AssignmentMap[name]
}

// assignmentsReaching drops the assignments that cannot be the value at the
// registration, so a write the call never sees does not make a knowable path
// ambiguous (issue #436).
//
// `p := "/first"; register(p); p = "/second"` is the shape: both writes are
// recorded on the function, the agreement rule saw two values and gave up, and
// the route kept a placeholder. Only the second write is excluded here — the
// first is what `register` was handed.
//
// Source order alone is not the test, because a loop runs the body again:
//
//	for _, r := range routes {
//	    register(p)
//	    p = next(r)   // BELOW the call, and live on every iteration after the first
//	}
//
// So a write is kept unless it DOMINATES nothing at the call — that is, unless
// the call site comes first AND the write is not in a region the call also sits
// in. blockIndex.dominates answers exactly that (it is what response pairing
// uses), and it answers permissively on missing facts, so an unindexed file or
// an unrecoverable position keeps every assignment and the old behaviour.
//
// Of the writes above the call, two more kinds never reach it (issue #579):
//
//	code := http.StatusOK
//	code = http.StatusCreated       // overwrites the 200 on every path to the call
//	return c.JSON(code, v)
//
//	if bad { code = 400; return … } // an arm that returned before the call
//
// The first is a write a later one DOMINATING the call overwrites; the second
// is a write exclusive with the call (blockIndex.exclusive). Both used to read
// as alternatives, so a status reassigned on one path documented both values.
// A write in an arm the call is not in, that falls through to it, still
// reaches it, and stays.
func (b *BasePatternMatcher) assignmentsReaching(assigns []metadata.Assignment, node TrackerNodeInterface) []metadata.Assignment {
	if len(assigns) <= 1 || node == nil {
		return assigns
	}
	callFile, callLine, callCol := calleePosition(node)
	return b.assignmentsReachingAt(assigns, codePos{file: callFile, line: callLine, col: callCol})
}

// assignmentsReachingAt is assignmentsReaching for a call site already located.
func (b *BasePatternMatcher) assignmentsReachingAt(assigns []metadata.Assignment, call codePos) []metadata.Assignment {
	if len(assigns) <= 1 || !call.valid() {
		return assigns
	}
	impl, ok := b.contextProvider.(*ContextProviderImpl)
	if !ok {
		return assigns
	}
	flow := impl.controlFlow()

	kept := make([]metadata.Assignment, 0, len(assigns))
	for _, a := range assigns {
		at := assignmentPos(impl.meta, &a)
		// An unplaceable write stays: dropping it would be a guess, and the
		// agreement rule is the safe answer when the facts are missing.
		if !at.valid() || at.file != call.file {
			kept = append(kept, a)
			continue
		}
		// Written at or before the call: it is a candidate for the value.
		if at.beforeOrAt(call) {
			kept = append(kept, a)
			continue
		}
		// Written after the call, but in a region the call is also inside — a
		// loop body — so a later iteration carries it back.
		if flow.sharesRegion(at, call) {
			kept = append(kept, a)
		}
	}
	if len(kept) == 0 {
		return assigns // nothing reaches: keep the old, conservative answer
	}
	if live := liveAtCall(impl.meta, kept, call, flow); len(live) > 0 {
		return live
	}
	return kept
}

// liveAtCall drops, from writes that may reach a call, the ones that cannot:
// a write exclusive with the call, and a write that a later write dominating
// the call overwrites (see assignmentsReaching). Only writes placed above the
// call in its file are judged; a loop-carried write below it and an
// unplaceable one stay as they are.
//
// Without a block index nothing is dropped: dominates answers yes on missing
// facts, which here would throw away a branch's value — a guess (golden rule
// #7). The index covers if/switch/select arms, loops, blocks and closures; a
// goto that skips a write is not modelled.
func liveAtCall(meta *metadata.Metadata, writes []metadata.Assignment, call codePos, flow *blockIndex) []metadata.Assignment {
	if flow == nil {
		return writes
	}
	above := func(p codePos) bool { return p.valid() && p.file == call.file && p.beforeOrAt(call) }
	live := make([]metadata.Assignment, 0, len(writes))
	for i := range writes {
		at := assignmentPos(meta, &writes[i])
		if !above(at) {
			live = append(live, writes[i])
			continue
		}
		if flow.exclusive(at, call) {
			continue
		}
		overwritten := false
		for j := range writes {
			later := assignmentPos(meta, &writes[j])
			if j == i || !above(later) || later == at || !at.beforeOrAt(later) {
				continue
			}
			if flow.dominates(later, call) {
				overwritten = true
				break
			}
		}
		if !overwritten {
			live = append(live, writes[i])
		}
	}
	return live
}

// assignmentPos renders an assignment's recorded position.
func assignmentPos(meta *metadata.Metadata, a *metadata.Assignment) codePos {
	if meta == nil || a == nil {
		return codePos{}
	}
	file, line, col := parsePosition(getString(meta, a.Position))
	return codePos{file: file, line: line, col: col}
}

// assignedPathValue reads one assignment's right-hand side as a path value.
//
// A concatenation is accepted only when EVERY operand resolved: a placeholder
// inside the value would be reported as what the variable holds, which is a
// worse answer than reporting the variable as unreadable.
//
// The right-hand side is read where it is written, not at the registration:
// in `p := "/old"; base := conf.BaseUri(p); p = "/new"; r.Group(base)` the
// prefix is /old, and reading p at the Group took the later write and
// documented /new. The read point is just before the statement, so
// `p = p + "/x"` reads the write above it rather than itself.
func (b *BasePatternMatcher) assignedPathValue(a *metadata.Assignment, node TrackerNodeInterface, depth int) (string, bool) {
	if a == nil {
		return "", false
	}
	at := b.assignmentReadPoint(a)
	rhs := &a.Value
	if inner, ok := conversionOperand(rhs); ok {
		rhs = inner // `p := RoutePrefix("/x")` holds the string, not the type
	}
	if v, ok := b.contextProvider.ConstantValue(rhs); ok {
		return v, true
	}
	switch rhs.GetKind() {
	case metadata.KindIdent:
		return b.variableValue(rhs, node, at, depth+1)
	case metadata.KindBinary:
		if v, dyn := b.resolveConcatenatedPath(rhs, node, at, depth+1); len(dyn) == 0 {
			return v, true
		}
	case metadata.KindCall:
		// `base := conf.BaseUri(api.ApiUri)`: the same rule as the call written
		// straight into the registration (issue #686).
		return b.callResultPath(rhs, node, at, depth+1)
	}
	return "", false
}

// assignmentReadPoint is where an assignment's right-hand side is evaluated:
// one column before the statement, so the statement's own write is not among
// the values it reads. An unplaceable assignment yields the zero position,
// which reads at the registration as before.
func (b *BasePatternMatcher) assignmentReadPoint(a *metadata.Assignment) codePos {
	impl, ok := b.contextProvider.(*ContextProviderImpl)
	if !ok {
		return codePos{}
	}
	at := assignmentPos(impl.meta, a)
	if !at.valid() {
		return codePos{}
	}
	at.col--
	return at
}

// structFieldValue resolves `x.Field` when x traces back to a composite literal
// at the call site. A field the literal does not set has its zero value, which
// for the string fields a path is built from is "" — that is a resolution, not
// a failure, so it reports ok.
func (b *BasePatternMatcher) structFieldValue(arg *metadata.CallArgument, node TrackerNodeInterface) (string, bool) {
	if node == nil || arg.GetKind() != metadata.KindSelector || arg.X == nil || arg.Sel == nil {
		return "", false
	}
	field := arg.Sel.GetName()
	if field == "" {
		return "", false
	}

	base := arg.X
	if resolved, ok := b.callerArgFor(base, node); ok {
		base = resolved
	}
	base = unwrapComposite(base)
	if base == nil || base.GetKind() != metadata.KindCompositeLit {
		// Not a literal in scope here. A PACKAGE-LEVEL value keeps its literal
		// in its own declaration, which metadata records structurally
		// (issue #455).
		return b.packageValueField(arg.X, field)
	}

	for _, elt := range base.Args {
		if elt == nil {
			continue
		}
		if elt.GetKind() != metadata.KindKeyValue || elt.X == nil || elt.Fun == nil {
			// A positional literal (`ChiServerOptions{"/api", nil}`) sets fields
			// without naming them, so "absent from the keys" would NOT mean the
			// zero value — concluding "" here is exactly the silent shortening
			// this function exists to avoid. Resolving it would mean matching the
			// element index against the struct's field order; until then the
			// honest answer is that the operand is unresolved.
			return "", false
		}
		if elt.X.GetName() != field {
			continue
		}
		if v, ok := b.contextProvider.ConstantValue(elt.Fun); ok {
			return v, true
		}
		return "", false // set, but to something we cannot evaluate
	}
	// Not among the literal's fields: the zero value.
	return "", true
}

// callerArgFor follows a parameter ident to the argument its caller passed.
//
// It tries the ordinary wrapper resolution first, and falls back to the
// enclosing-function lookup for a call written inside a closure — which is
// where a generated server registers its routes.
func (b *BasePatternMatcher) callerArgFor(arg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, bool) {
	if arg == nil || arg.GetKind() != metadata.KindIdent || node == nil {
		return nil, false
	}
	if resolved, _ := resolveArgThroughParams(arg, node); resolved != nil && resolved != arg {
		if resolved.GetKind() != metadata.KindIdent {
			return resolved, true
		}
		arg = resolved
	}
	if captured, ok := paramArgOfEnclosingFunc(arg, node); ok {
		return captured, true
	}
	return b.uniqueCallerArg(arg, node)
}

// uniqueCallerArg resolves a parameter from the call sites of the function that
// declares it, used when the ancestor chain holds no frame for that function.
//
// It has to exist because a registration made on a router PARAMETER is re-homed
// under the producer of that router — `registerItems(r, "/v2")` reaching
// `r.Get(prefix+"/items", h)` hangs under `chi.NewRouter()` in main, so the call
// that binds `prefix` is nowhere on the path.
//
// Every call site must agree. One caller (the common case) resolves; two callers
// passing different prefixes leave the value genuinely ambiguous, and the honest
// answer there is the placeholder, not whichever literal happens to be first
// (golden rule #7).
func (b *BasePatternMatcher) uniqueCallerArg(arg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, bool) {
	meta := b.metadata()
	if meta == nil || node == nil {
		return nil, false
	}
	name := arg.GetName()
	enclosing := enclosingFuncID(node)
	if name == "" || enclosing == "" || shadowedParam(node.GetEdge(), name) {
		return nil, false
	}

	var chosen *metadata.CallArgument
	var chosenValue string
	for _, edge := range meta.Callees[enclosing] {
		callerArg, ok := edge.ParamArgMap[name]
		if !ok {
			return nil, false
		}
		value, ok := b.contextProvider.ConstantValue(&callerArg)
		if !ok {
			return nil, false
		}
		if chosen != nil && value != chosenValue {
			return nil, false // call sites disagree
		}
		bound := callerArg
		chosen, chosenValue = &bound, value
	}
	return chosen, chosen != nil
}

// enclosingFuncID names the function a call is written in, preferring the named
// function that defines a closure over the literal itself.
func enclosingFuncID(node TrackerNodeInterface) string {
	edge := node.GetEdge()
	if edge == nil {
		return ""
	}
	if edge.ParentFunction != nil {
		if id := edge.ParentFunction.BaseID(); id != "" {
			return id
		}
	}
	return edge.Caller.BaseID()
}

// metadata returns the metadata behind the context provider, or nil when the
// provider is not the standard implementation (mocks in tests).
func (b *BasePatternMatcher) metadata() *metadata.Metadata {
	if ctxImpl, ok := b.contextProvider.(*ContextProviderImpl); ok {
		return ctxImpl.meta
	}
	return nil
}

// paramArgOfEnclosingFunc resolves a parameter of the function that lexically
// encloses this call, following closures outward.
//
// argViaParent matches the frame whose callee is the call's immediate caller,
// which is exactly right for a wrapper helper and cannot work for a closure: a
// call inside `func(r chi.Router){...}` has the FUNC LITERAL as its caller, and
// no edge calls that literal by name. The parameter it reads (`options`) is
// captured from the function that defines the literal, so the frame to look for
// is the one whose callee is that PARENT function (issue #274).
func paramArgOfEnclosingFunc(arg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, bool) {
	if arg == nil || arg.GetKind() != metadata.KindIdent || node == nil {
		return nil, false
	}
	edge := node.GetEdge()
	if edge == nil || edge.ParentFunction == nil {
		return nil, false
	}
	enclosing := edge.ParentFunction.BaseID()
	if enclosing == "" || shadowedParam(edge, arg.GetName()) {
		return nil, false
	}
	p := enclosingFrame(node, enclosing, true)
	if p == nil {
		return nil, false
	}
	if callerArg, ok := p.GetEdge().ParamArgMap[arg.GetName()]; ok {
		return &callerArg, true
	}
	return nil, false
}

// unwrapComposite looks through &T{...} and *T{...} to the literal itself.
func unwrapComposite(arg *metadata.CallArgument) *metadata.CallArgument {
	for arg != nil {
		switch arg.GetKind() {
		case metadata.KindUnary, metadata.KindStar, metadata.KindParen:
			arg = arg.X
		default:
			return arg
		}
	}
	return nil
}

// serveMuxTrailingWildcard matches Go 1.22 ServeMux trailing wildcards
// ({path...}), which OpenAPI cannot express. The capture group keeps the
// parameter name so it can be rewritten to a plain {path} segment.
var serveMuxTrailingWildcard = mustCachedRegex(`\{([a-zA-Z_][a-zA-Z0-9_]*)\.\.\.\}`)

// splitMethodFromPath splits a Go 1.22 ServeMux registration pattern of the
// form "[METHOD ][HOST]/[PATH]" into its method and the remaining path. It
// returns an empty method (and the input unchanged) when no leading HTTP verb
// is present, so plain net/http patterns like "/health" pass through untouched.
func splitMethodFromPath(raw string) (method, path string) {
	raw = strings.Trim(raw, "\"'")
	i := strings.IndexByte(raw, ' ')
	if i <= 0 {
		return "", raw
	}
	candidate := strings.ToUpper(strings.TrimSpace(raw[:i]))
	if !isHTTPMethod(candidate) {
		return "", raw
	}
	return candidate, strings.TrimSpace(raw[i+1:])
}

// splitHostFromPath splits a NAMED host off a Go 1.22 ServeMux pattern.
//
// The grammar is "[METHOD ][HOST]/[PATH]", and the host is not part of the URL
// a client requests — it selects which mux entry serves it. Folded into the
// path it produced `/api.example.com/items`, an endpoint that does not exist
// and that no consumer can call (issue #356).
//
// Only a host the CONFIG names is split off. Go's own rule — everything before
// the first "/" is the host — cannot be applied here, because a path reaching
// this function has already been through resolution and may have lost its
// leading slash (a concatenated prefix, a mount join): under that rule
// "v1/users" is host "v1", and stripping it would delete a real segment.
// Deciding by the SHAPE of the text is the same guess wearing a regex, so the
// host set is declared rather than inferred (golden rules #5 and #7). A project
// that declares no hosts keeps today's behaviour exactly.
//
// The host is returned rather than discarded so a caller can document it; this
// one only needs the path.
func splitHostFromPath(raw string, hosts []string) (host, path string) {
	if raw == "" || raw[0] == '/' || len(hosts) == 0 {
		return "", raw
	}
	slash := strings.IndexByte(raw, '/')
	if slash <= 0 {
		return "", raw // no path component: not a pattern this rule applies to
	}
	candidate := raw[:slash]
	for _, h := range hosts {
		// Host names are case-insensitive (RFC 4343), and a config is written
		// by hand.
		if strings.EqualFold(candidate, h) {
			return candidate, raw[slash:]
		}
	}
	return "", raw
}

// normalizeServeMuxPath rewrites ServeMux-specific path syntax into OpenAPI
// path templating: trailing wildcards ({path...}) collapse to {path}, and the
// {$} end-of-path anchor is dropped.
func normalizeServeMuxPath(path string) string {
	path = serveMuxTrailingWildcard.ReplaceAllString(path, "{$1}")
	path = strings.ReplaceAll(path, "{$}", "")
	return path
}

// isHTTPMethod reports whether s is a recognised HTTP method (upper-case).
func isHTTPMethod(s string) bool {
	switch s {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete,
		http.MethodPatch, http.MethodOptions, http.MethodHead, http.MethodConnect, http.MethodTrace:
		return true
	default:
		return false
	}
}

// RoutePatternMatcherImpl implements RoutePatternMatcher
type RoutePatternMatcherImpl struct {
	*BasePatternMatcher
	pattern RoutePattern
}

// NewRoutePatternMatcher creates a new route pattern matcher
func NewRoutePatternMatcher(pattern RoutePattern, cfg *APISpecConfig, contextProvider ContextProvider) *RoutePatternMatcherImpl {
	return &RoutePatternMatcherImpl{
		BasePatternMatcher: NewBasePatternMatcher(cfg, contextProvider),
		pattern:            pattern,
	}
}

// MatchNode checks if a node matches the route pattern
func (r *RoutePatternMatcherImpl) MatchNode(node TrackerNodeInterface) bool {
	if node == nil || node.GetEdge() == nil {
		return false
	}
	return r.MatchEdge(node.GetEdge())
}

// RegistersRoute reports whether the pattern matches edge and reads both the
// path and the handler from its arguments, like fiber's `Get(path, h)`. A
// pathFromMount registration is complete the same way: the path is the
// enclosing mount, and the handler is still on the call. A file server (gin's
// `StaticFile(path, file)`) has no handler to read and is complete without one.
// mux's `Path(p)` or `HandlerFunc(h)` is a part of a registration.
func (r *RoutePatternMatcherImpl) RegistersRoute(edge *metadata.CallGraphEdge) bool {
	p := r.pattern
	if edge == nil {
		return false
	}
	// A pathFromMount registration is complete without a path argument: the
	// path is the enclosing mount, and the handler is still on the call.
	if p.PathFromMount {
		if _, ok := r.handlerArgIndex(edge); !ok && !p.FileServer {
			return false
		}
		return r.MatchEdge(edge)
	}
	if !p.PathFromArg || p.PathArgIndex >= len(edge.Args) {
		return false
	}
	if _, ok := r.handlerArgIndex(edge); !ok && !p.FileServer {
		return false
	}
	return r.MatchEdge(edge)
}

// IsVerbModifier reports whether the pattern matches edge and only qualifies
// a registration with its verb — no path, no handler of its own, like mux's
// `.Methods("GET")`. A call chained after one inherits that verb, so it cannot
// stand as a registration without it (issue #691).
//
// node is the call chained after edge, and the verb is read as bound there:
// the chain is one expression, so the head's helper parameters hold the same
// invocation's arguments at the continuation. `reg(r, "DELETE")` makes the head
// a modifier while `reg(r, os.Getenv("M"))` leaves its continuation to stand
// on its own (issue #694).
func (r *RoutePatternMatcherImpl) IsVerbModifier(edge *metadata.CallGraphEdge, node TrackerNodeInterface) bool {
	p := r.pattern
	if !p.carriesVerb() || p.PathFromArg || p.HandlerFromArg || !r.MatchEdge(edge) {
		return false
	}
	// A verb that does not resolve (`Methods(method)` with a helper parameter)
	// leaves the head without a route of its own to continue, so its chain must
	// keep extracting from the continuation rather than vanish.
	if !p.MethodFromCall && !p.MethodFromPath && len(r.verbsAt(edge, node)) == 0 {
		return false
	}
	return true
}

// MatchEdge is MatchNode on the call edge alone: a route match reads only edge
// facts, which is what lets a chain ancestor be tested without a tree node.
func (r *RoutePatternMatcherImpl) MatchEdge(edge *metadata.CallGraphEdge) bool {
	// A router passed where the handler goes is mounted, not served (issue
	// #730).
	return r.matchesCall(edge) && (r.pattern.RouterHandlerTypeRegex == "" || !r.handlerArgIsRouter(edge))
}

// matchesCall is MatchEdge without the look at what the call is passed.
func (r *RoutePatternMatcherImpl) matchesCall(edge *metadata.CallGraphEdge) bool {

	// Where the call is MADE can be as decisive as what is called: an identical
	// registration in another package may not belong in this spec (issue #238).
	if !r.matchCallScope(edge, r.pattern.scope()) {
		return false
	}

	callName := r.contextProvider.GetString(edge.Callee.Name)

	// Check call regex
	if r.pattern.CallRegex != "" && !r.matchPattern(r.pattern.CallRegex, callName) {
		return false
	}

	// Check function name regex
	if r.pattern.FunctionNameRegex != "" {
		funcName := r.contextProvider.GetString(edge.Caller.Name)
		if !r.pattern.MatchFunctionName(funcName) {
			return false
		}
	}

	// Check receiver type. Both the recorded receiver and the one the call
	// was written against are accepted — see recvForms (issue #260).
	if !matchesRecvType(r.contextProvider, &edge.Callee, r.pattern.RecvType, r.pattern.RecvTypeRegex) {
		return false
	}

	return true
}

// mountsRouter reports whether edge is a registration of this pattern that is
// passed a router where the handler goes (RouterHandlerTypeRegex).
func (r *RoutePatternMatcherImpl) mountsRouter(edge *metadata.CallGraphEdge) bool {
	return r.pattern.RouterHandlerTypeRegex != "" && r.matchesCall(edge) && r.handlerArgIsRouter(edge)
}

// handlerArgIsRouter reports whether the handler argument holds a router per
// RouterHandlerTypeRegex, judged as the mount side judges its router argument
// (argHoldsRouter): a middleware around a router serves that router, so
// `Handle("/api/", logMW(api))` is no route at `/api/` any more than the bare
// router is, and neither is `Handle("/api/", logMW(http.StripPrefix(…, api)))`.
func (r *RoutePatternMatcherImpl) handlerArgIsRouter(edge *metadata.CallGraphEdge) bool {
	hi, ok := r.handlerArgIndex(edge)
	if !ok || edge.Args[hi] == nil {
		return false
	}
	re, err := cachedRegex(r.pattern.RouterHandlerTypeRegex)
	if err != nil {
		return false
	}
	return argHoldsRouter(r.contextProvider, edge, edge.Args[hi], re)
}

// mayServeRouter reports whether arg may be a router though its type does not
// say so: a value whose own type holds one (`type api struct{ *mux.Router }`),
// or a local that holds a router on some path to the registration and is not
// certain to (`h := http.StripPrefix("/a", a); if alt { h =
// http.StripPrefix("/b", b) }`).
func (r *RoutePatternMatcherImpl) mayServeRouter(edge *metadata.CallGraphEdge, arg *metadata.CallArgument) bool {
	if r.pattern.RouterHandlerTypeRegex == "" || arg == nil {
		return false
	}
	re, err := cachedRegex(r.pattern.RouterHandlerTypeRegex)
	if err != nil {
		return false
	}
	holders, _ := handlerWalk{cp: r.contextProvider, edge: edge, router: re, holders: true}.routers(arg, callPoint(edge), nil)
	if len(holders) > 0 {
		return true
	}
	if arg.GetKind() != metadata.KindIdent {
		return false
	}
	if value, _ := localAt(r.contextProvider, edge, arg.GetName(), callPoint(edge)); value != nil {
		return false
	}
	writes := assignmentsAt(r.contextProvider, edge, arg.GetName())
	for i := range writes {
		if argHoldsRouter(r.contextProvider, edge, &writes[i].Value, re) {
			return true
		}
	}
	return false
}

// GetPattern returns the route pattern
func (r *RoutePatternMatcherImpl) GetPattern() interface{} {
	return r.pattern
}

// GetPriority returns the priority of this pattern
// configPatternPriority lifts a pattern a config file added above every pattern
// of the layers beneath it, whatever their specificity (issue #571): the
// built-ins are layer 0, and each file loaded on top is one layer higher. It
// exceeds the most a specificity score can add up to (10+5+3), so within one
// layer specificity still decides.
const configPatternPriority = 100

func (r *RoutePatternMatcherImpl) GetPriority() int {
	// More specific patterns have higher priority
	priority := 0
	if r.pattern.CallRegex != "" {
		priority += 10
	}
	if r.pattern.FunctionNameRegex != "" {
		priority += 5
	}
	if r.pattern.RecvTypeRegex != "" || r.pattern.RecvType != "" {
		priority += 3
	}
	priority += r.pattern.ConfigLayer * configPatternPriority
	return priority
}

// ExtractRoute extracts route information from a matched node
func (r *RoutePatternMatcherImpl) ExtractRoute(node TrackerNodeInterface, routeInfo *RouteInfo) bool {
	found := false

	edge := node.GetEdge()
	if r.namesOnlyUnservableVerbs(edge, node) {
		return false
	}
	// FILL what is missing; never replace the struct.
	//
	// This used to be `*routeInfo = RouteInfo{…}` whenever File or Package was
	// empty, which conflates "not initialised yet" with "initialised but short
	// one field" — and handleRouteNode re-extracts into the SAME RouteInfo from
	// the node's children, so the second call wiped everything the first had
	// resolved. A registration that had already read `/captcha/*` off its call
	// site lost it, and the nested read then supplied `{fullPattern}` into what
	// now looked like a blank route, walking straight past the guard below that
	// exists to stop exactly that substitution (issues #494, #498).
	//
	// Filling field-wise is safe because a RouteInfo is created per traversal
	// node and only ever shared DOWNWARD, with the re-extraction meant to add to
	// it — that is how a chain-style route gets its path at all.
	if routeInfo.Package == "" {
		routeInfo.Package = r.contextProvider.GetString(edge.Callee.Pkg)
	}
	if routeInfo.File == "" {
		routeInfo.File = r.contextProvider.GetString(edge.Position)
	}
	if routeInfo.Method == "" {
		routeInfo.Method = http.MethodPost // Default method
		routeInfo.MethodGuessed = true
	}
	if routeInfo.Response == nil {
		routeInfo.Response = make(map[string]*ResponseInfo)
	}
	if routeInfo.UsedTypes == nil {
		routeInfo.UsedTypes = make(map[string]*Schema)
	}

	if edge != nil {
		routeInfo.Metadata = edge.Callee.Meta
	} else if node.GetArgument() != nil {
		routeInfo.Metadata = node.GetArgument().Meta
	}

	if routeInfo.File == "" && node.GetArgument() != nil {
		routeInfo.File = node.GetArgument().GetPosition()
	}

	found = r.extractRouteDetails(node, routeInfo)

	// Extract handler information
	if hi, ok := r.handlerArgIndex(edge); ok {
		found = true
		raw, _ := r.spreadHandlerArg(edge, hi, node)
		handlerArg := handlerArgValue(edge.Args[hi])
		// A spread chain's element was resolved in its own frame by
		// extractRouteDetails; tracing it by name from this call's caller would
		// read a scope it is not written in.
		if raw != edge.Args[hi] {
			handlerArg = nil
		}
		if handlerArg.GetKind() == metadata.KindIdent || handlerArg.GetKind() == metadata.KindFuncLit {

			handlerName := handlerArg.GetName()
			// Use variable tracing to resolve handler
			// The traced origin *type* is deliberately unused: it renders as a
			// type string ("*pkg-->Handler"), which is meaningless as an
			// operation summary in a published spec and — since handlerDoc only
			// fills an empty summary — would suppress the handler's real doc
			// comment (#168).
			originVar, originPkg, _, _ := r.traceVariable(
				handlerName,
				r.contextProvider.GetString(edge.Caller.Name),
				r.contextProvider.GetString(edge.Caller.Pkg),
			)
			if originVar != "" {
				routeInfo.Handler = originVar
			}
			if originPkg != "" {
				routeInfo.Package = originPkg
			}
		}
	}

	return found
}

// extractRouteDetails extracts route details from a node
func (r *RoutePatternMatcherImpl) extractRouteDetails(node TrackerNodeInterface, routeInfo *RouteInfo) bool {
	found := false
	edge := node.GetEdge()

	if r.pattern.Method != "" {
		routeInfo.Method = strings.ToUpper(r.pattern.Method)
		routeInfo.MethodExplicit = true
		routeInfo.HandlerNone = !r.pattern.HandlerFromArg
		routeInfo.FileServer = r.pattern.FileServer && routeInfo.HandlerNone
		found = true
	} else if r.pattern.MethodFromCall {
		funcName := r.contextProvider.GetString(edge.Callee.Name)
		routeInfo.Method = r.extractMethodFromFunctionNameWithConfig(funcName, r.pattern.MethodExtraction)
		routeInfo.MethodExplicit = true
		found = true
	} else if hi, ok := r.handlerArgIndex(edge); ok && r.pattern.MethodFromHandler {
		// Extract method from handler function name. The verb is never
		// explicit, mapping hit or not: a registration that reads its verb from
		// the handler's name sends that handler every verb (chi Handle, gin/echo
		// Any, fiber All), so the name is a guess and a `switch r.Method` in
		// the handler outranks it — `Any("/x", getX)` serving GET and PUT
		// splits into both (golden rule #8: dispatch before name inference).
		handlerArg, _ := r.spreadHandlerArg(edge, hi, node)
		// In a registration helper the name is the caller's handler's, not
		// that of the parameter it arrives in (issue #873).
		handlerArg, _ = resolveArgThroughParams(handlerArg, node)
		handlerName := r.contextProvider.GetArgumentInfo(handlerArg)
		if handlerName != "" {
			routeInfo.Method, _ = r.methodFromFunctionName(handlerName, r.pattern.MethodExtraction)
			routeInfo.MethodGuessed = true
			found = true
		}
	} else if methods := r.verbsAt(edge, node); len(methods) > 0 {
		// The verb travels as an argument, and may name several:
		// `Methods("GET,POST", path, h)` registers both (issue #221). The rest are
		// carried on the route and expanded once the set is collected.
		routeInfo.Method = methods[0]
		routeInfo.ExtraMethods = methods[1:]
		routeInfo.MethodExplicit = true
		found = true
	}

	if r.pattern.PathFromMount {
		// The path lives on the mount this call hangs under. PathEmpty stays
		// false until that mount is known: without one the route must not be
		// documented at "/".
		routeInfo.Path = ""
		routeInfo.PathFromMount = true
		found = true
	} else if r.pattern.PathFromArg && len(edge.Args) > r.pattern.PathArgIndex {
		path, dynNames := r.resolvePathArg(edge.Args[r.pattern.PathArgIndex], node)
		// Go 1.22's net/http.ServeMux carries the HTTP method on the
		// registration pattern itself: mux.HandleFunc("GET /users/{id}", h).
		// When MethodFromPath is set, split the leading verb off the path and
		// normalise ServeMux-specific wildcard syntax ({id...}, {$}).
		if r.pattern.MethodFromPath {
			if method, rest := splitMethodFromPath(path); method != "" {
				routeInfo.Method = method
				routeInfo.MethodExplicit = true
				path = rest
			}
			// The host selects the mux entry; it is not part of the requested
			// URL (issue #356).
			if _, rest := splitHostFromPath(path, r.cfg.knownHosts()); rest != path {
				path = rest
			}
			path = normalizeServeMuxPath(path)
		}
		// Judged on the path AFTER the verb is split off: `"GET "+c.pattern`
		// resolves its literal half into the method, and what is left for the
		// path is the placeholder alone.
		unresolved := pathIsAllPlaceholders(path, dynNames)

		// A NESTED registration must not overwrite a path the enclosing one
		// already resolved, when all it has to offer is a placeholder.
		//
		// handleRouteNode re-extracts into the same RouteInfo from the node's
		// children, because that is how a chain-style route resolves — the
		// outer `Methods("GET")` arrives with no path and `.Path("/x")` supplies
		// it. But a router WRAPPER descends into the same walk, and there the
		// registration below is the same route, a hop further from the literal:
		//
		//	func (r *Router) Methods(pattern string, h ...any) {
		//		full := r.getPattern(pattern)
		//		r.With(r.mw...).register(full, handler)  // ← path is `full`
		//	}
		//
		// `full` is a local assigned from a call, so it resolves to `{full}`,
		// which then replaced the caller's own `/assets/site-manifest.json`. The
		// route was dropped and the endpoint vanished from the spec with no
		// warning — 10 of them on gitea, where whether the walk got this deep at
		// all came down to MaxInstancesPerKey (issue #494).
		//
		// This is the informative-wins rule mergeRouteExtraction already applies
		// to bodies and responses, and golden rule #7: a resolved literal is
		// strictly more honest than a placeholder standing in for the same value,
		// so it is kept. A nested path that RESOLVES still wins, which is what
		// leaves chain-style routes working.
		if unresolved && routeInfo.hasPath() && !routeInfo.PathUnresolved {
			found = true
		} else {
			if r.pattern.PathCatchAll != "" {
				path = appendCatchAll(path, r.pattern.PathCatchAll)
			}
			routeInfo.PathCatchAllAppended = r.pattern.PathCatchAll != ""
			routeInfo.PathUnresolved = unresolved
			// An empty path is kept as "" rather than normalised to "/": it
			// means the prefix itself, and "/" would add a trailing slash the
			// framework never serves (issue #609). joinPaths renders it.
			routeInfo.Path = path
			routeInfo.PathEmpty = path == ""
			routeInfo.DynamicParams = appendUniqueStrings(routeInfo.DynamicParams, dynNames...)
			found = true
		}
	}

	if hi, ok := r.handlerArgIndex(edge); ok {
		raw, handlerNode := r.spreadHandlerArg(edge, hi, node)
		handlerArg := handlerArgValue(raw)
		// A handler that reached the registration through a wrapper parameter is
		// a PARAMETER here, and rendering a parameter yields its TYPE
		// ("net/http.HandlerFunc"), which identifies no function. Everything
		// about the operation hangs off this one value — its responses, request
		// body, doc-comment summary and operationId — so a wrapper's routes were
		// documented at the right path with no body at all, while the same
		// handlers registered directly resolved fully (issue #466).
		//
		// The binding is recorded: the enclosing function's invocation carries
		// ParamArgMap["h"] = listItems. resolveArgThroughParams already walks
		// exactly that, hop by hop, and returns the argument unchanged when
		// there is nothing to follow — so a handler named directly is untouched.
		//
		// This is #463's rule ("never render an argument") applied to the other
		// argument of a registration: rendering a path yields a Go symbol,
		// rendering a handler yields a type.
		handlerArg = resolveHandlerArg(r.contextProvider, handlerArg, handlerNode)
		routeInfo.Handler = r.contextProvider.GetArgumentInfo(handlerArg)
		routeInfo.Function = r.contextProvider.GetArgumentInfo(handlerArg)
		routeInfo.HandlerVariable = namesVariable(handlerArg)
		routeInfo.mayServeRouter = r.mayServeRouter(edge, raw) ||
			handlerNode != nil && r.mayServeRouter(handlerNode.GetEdge(), resolveHandlerArg(r.contextProvider, raw, handlerNode))
		// A spread chain whose end is not known may have no name at all
		// (`ms[:1]...`, `*hs...`). What it is made from is no handler, so the
		// route says nothing of one, and is kept all the same (IsValid). So is one
		// whose handler the code in front of the call may have replaced.
		routeInfo.HandlerUnbound = raw.GetKind() == "" || (routeInfo.Handler == "" && spreadArgOf(edge) == edge.Args[hi]) ||
			handlerUnbound(handlerArg, r.cfg.Framework.HandlerInterfaceMethods)
		routeInfo.HandlerLiteral, _ = literalHandlerValue(handlerArg)

		pkg := handlerArg.GetPkg()
		if pkg == "" {
			if node != nil && edge != nil && handlerArg.Fun != nil {
				pkg = handlerArg.Fun.GetPkg()
			}
		}
		routeInfo.Package = pkg
		found = true
	}

	return found
}

// resolveHandlerArg follows a handler argument to the concrete function, through
// any number of parameter hops and wrapper layers, in either order.
//
// The two steps feed each other, which is why one pass of each is not enough:
// resolving a parameter can expose a wrapper CALL (`ParamArgMap["h"] =
// withLogging(h2)`), and unwrapping that call exposes another parameter (`h2`)
// that still has to be resolved — one pass stops at the wrapper and documents
// the middleware as the handler. resolveArgThroughParams only accepts idents,
// so it cannot make that second hop itself.
//
// The node travels with the argument: resolveArgThroughParams returns the frame
// where the value resolved, and resolving the next hop from the original node
// would read a binding belonging to a frame this value never passed through.
//
// Bounded by the same budget as the unwrap peel, and it stops as soon as a pass
// changes nothing, so a handler named directly costs one failed lookup.
func resolveHandlerArg(cp ContextProvider, arg *metadata.CallArgument, node TrackerNodeInterface) *metadata.CallArgument {
	cur, curNode := arg, node
	for i := 0; i < maxHandlerUnwraps && cur != nil; i++ {
		next := cur
		// A closure the name holds at THIS call outranks the parameter hop. The
		// hop binds by name, and an inner block's `p := func…` shadows the
		// parameter `p` for the calls inside that block: hopping there names the
		// caller's handler for a route the local closure serves (issue #615,
		// where a helper's registrations came to sit in the frame of the call
		// that bound its parameters). closureAssignedTo already proves the
		// binding is in effect — every assignment dominates the call and is in
		// scope there — so where it answers, the parameter is not what the call
		// names; where it does not (`h = withLogging(h)`, or a call outside the
		// shadowing block), the hop stands. The tracker applies the same rule
		// (LazyTree.closureBound), so the handler named and the body walked
		// agree.
		if lit := closureAt(cp, curNode, next); lit != nil {
			next = lit
		} else {
			// A local not made from the parameter it shares a name with stays
			// what it is, at this call and further up: `if h := pick(); h !=
			// nil { Register(p, h) }` does not serve the caller's h. The
			// tracker asks the same question (namesParam).
			for hop := 0; hop < paramHopLimit; hop++ {
				if next.Local && (curNode == nil || curNode.GetEdge() == nil || !namesParam(next, curNode.GetEdge().Caller)) {
					break
				}
				resolved, resolvedNode := argViaParent(next, curNode)
				if resolved == nil {
					break
				}
				next, curNode = resolved, resolvedNode
			}
			next = handlerArgValue(next)
			if p := wrappedParam(cp, next, curNode, 0); p != nil {
				next = p
			}
			// A local holding a closure (`h := func(…){…}; r.GET("/x", h)`): the
			// value is the literal, which is what an inline registration names.
			// The resolved node's edge is the call made in the scope the ident
			// lives in — the registration itself, or the call a parameter hop
			// resolved at.
			if lit := closureAt(cp, curNode, next); lit != nil {
				next = lit
			}
		}
		if next == nil || next == cur {
			break
		}
		cur = next
	}
	if cur == nil {
		return arg
	}
	return cur
}

// handlerUnbound reports whether a handler argument, after resolveHandlerArg
// has followed every binding it could, is still a name for a value rather than
// a handler: a parameter no call site binds, or a local the walk cannot pin
// (`for _, h := range hs { reg(api, h) }`). Rendering such a name yields its
// type, and an operationId of `…gin.HandlerFunc` names no operation; the
// method-and-path id is the honest one (golden rule #7).
//
// Three names do identify the handler and stay: a declared function, a
// package-level variable, and a value whose type serves requests through the
// framework's handler interface (`s := &statusHandler{}; mux.Handle("/s", s)`)
// — that type's ServeHTTP is the body the route walks (handlerValueKeys), so
// the type is the handler's name.
//
// A local of INTERFACE type is not that third case. It renders as the
// interface (`net/http.Handler`), which every such route shares and which
// names no operation, even where its assignment narrows the body to one
// implementer (issue #793); the type it was declared with is the fact that
// says so, not the rendered string.
func handlerUnbound(arg *metadata.CallArgument, handlerMethods []string) bool {
	if arg == nil || arg.Meta == nil || arg.GetKind() != metadata.KindIdent {
		return false
	}
	pkg, name := arg.GetPkg(), arg.GetName()
	if name == "" {
		return false
	}
	if !namesVariable(arg) {
		if arg.Meta.FunctionInPackage(pkg, name) != nil {
			return false
		}
		for _, file := range arg.Meta.SortedFiles(pkg) {
			if _, ok := file.Variables[name]; ok {
				return false
			}
		}
	}
	tpkg, tname, pointer := handlerValueTypeOf(arg)
	return len(handlerMethodKeys(arg.Meta, handlerMethods, tpkg, tname, pointer)) == 0 ||
		handlerInterfaceType(arg.Meta, tpkg, tname)
}

// closureAssignedTo returns the function literal a local variable holds at a
// call site, or nil when it holds anything else or cannot be pinned to one.
//
//	handler := func(c *gin.Context) { … }
//	router.GET("/geo", handler)
//
// The literal is what an inline registration passes, and its body is recorded
// under its own identity (`FuncLit:<pos>`), so a route that names the variable
// instead reached neither: the tracker found no calls under the ident and the
// route was documented with no parameters and no responses (issue #610).
//
// The question is the one a path held in a variable asks (issue #431), so it
// takes the same scope and the same agreement rule: every assignment to the name
// must be the same literal. A variable reassigned between two closures is
// ambiguous and stays unresolved rather than documenting one branch's handler
// (golden rule #7). The tracker and the route's identity both ask here, so the
// body that is walked and the handler that is named cannot disagree.
//
// The scope is keyed by NAME (issue #436), and a name is not a binding: an
// inner block's `h := func…` is the only recorded assignment to `h` even where
// the call outside that block names a package-level function `h`, or a
// parameter. Agreement cannot see that — one assignment always agrees with
// itself — so every assignment must also DOMINATE the call: be written above it
// in a region the call is inside. Go's scoping makes that the test a shadowing
// declaration fails, since an inner block's `:=` is invisible outside it. It is
// strict on missing facts — an assignment it cannot place is a reason not to
// resolve — because the answer it would otherwise give is a confident wrong
// handler (CodeRabbit review on PR #616).
//
// An `if`/`switch`/`for` initializer's binding ends with its statement, yet the
// init runs unconditionally and so dominates the code after it. Metadata records
// that extent as a scope region (`BlockScope`), which `inScope` consults
// separately so dominance — and the response pairing built on it — is unchanged.
//
// Two `h := func…` in separate blocks, each registered in its own, still read
// as one ambiguous name and stay unresolved: safe, if not complete, until
// metadata records which binding an assignment writes to.
func closureAssignedTo(cp ContextProvider, edge *metadata.CallGraphEdge, arg *metadata.CallArgument) *metadata.CallArgument {
	if cp == nil || edge == nil || arg == nil || arg.GetKind() != metadata.KindIdent || arg.GetName() == "" {
		return nil
	}
	impl, ok := cp.(*ContextProviderImpl)
	if !ok {
		return nil
	}
	callFile, callLine, callCol := positionOfInstanceID(edge.Callee.ID())
	call := codePos{file: callFile, line: callLine, col: callCol}
	if !call.valid() {
		return nil
	}
	flow := impl.controlFlow()
	var lit *metadata.CallArgument
	for _, a := range pathVarAssignments(cp, edge, arg.GetName()) {
		v := a.Value
		if v.GetKind() != metadata.KindFuncLit {
			return nil
		}
		at := assignmentPos(impl.meta, &a)
		if !at.valid() || at.file != call.file || !at.beforeOrAt(call) || !flow.dominates(at, call) || !flow.inScope(at, call) {
			return nil
		}
		if lit != nil && lit.ID() != v.ID() {
			return nil
		}
		lit = &v
	}
	return lit
}

// readPoint is where a local is read. At the registration call itself an
// assignment may sit at the point; inside a value already read from a local it
// is that value's own assignment, whose right-hand side sees only what was
// written strictly above it; `rw = logMW(rw)` meets its own write there, which
// leaves the inner rw unread (localAt) rather than read as itself.
type readPoint struct {
	pos    codePos
	strict bool
}

// callPoint is the read point of an edge's call.
func callPoint(edge *metadata.CallGraphEdge) readPoint {
	file, line, col := positionOfInstanceID(edge.Callee.ID())
	return readPoint{pos: codePos{file: file, line: line, col: col}}
}

// above reports whether an assignment at p is written ahead of the point.
func (r readPoint) above(p codePos) bool {
	return p.beforeOrAt(r.pos) && (!r.strict || p != r.pos)
}

// localAt returns the value a local holds at a read point, or nil when the
// facts do not pin one down, with the point that value was built at, where the
// locals inside it are read in turn.
//
// latestAssignment answers with the last assignment in source order, which is
// wrong for a local reassigned on a branch: `sh := A; if cond { sh = B }` then
// `use(sh)` would read B although A reaches the call whenever cond is false.
// Here every assignment must sit above the point and dominate it, as
// closureAssignedTo requires; then all of them run, in order, before the point,
// and the one written last is the value — `sh := A; sh = B; use(sh)` still
// resolves to B. Any assignment that fails the test (a branch, a write below
// the point that a loop can carry back, an inner block's shadowing `:=`) leaves
// the value unresolved rather than guessed (golden rule #7).
//
// That includes a write below the point that cannot reach it: `s :=
// StripPrefix("/a", a); h := logMW(s); s = StripPrefix("/b", b)` leaves h
// unread. Reading /a there would be right, but the tracker binds a local to
// its last write (producerByVar), so it hangs b's routes under the mount; until
// that binding is positional, this stays conservative rather than documenting
// b under /a.
func localAt(cp ContextProvider, edge *metadata.CallGraphEdge, name string, at readPoint) (*metadata.CallArgument, readPoint) {
	value, _, pt := localAssignAt(cp, edge, name, at)
	return value, pt
}

func localAssignAt(cp ContextProvider, edge *metadata.CallGraphEdge, name string, at readPoint) (*metadata.CallArgument, int, readPoint) {
	impl, ok := cp.(*ContextProviderImpl)
	if !ok || edge == nil || name == "" || !at.pos.valid() {
		return nil, 0, readPoint{}
	}
	flow := impl.controlFlow()
	var (
		value  *metadata.CallArgument
		slot   int
		latest codePos
	)
	for _, a := range pathVarAssignments(cp, edge, name) {
		pos := assignmentPos(impl.meta, &a)
		if !pos.valid() || pos.file != at.pos.file || !at.above(pos) || !flow.dominates(pos, at.pos) || !flow.inScope(pos, at.pos) {
			return nil, 0, readPoint{}
		}
		if value == nil || latest.beforeOrAt(pos) {
			v := a.Value
			value, slot, latest = &v, a.ReturnIndex, pos
		}
	}
	if value == nil {
		return nil, 0, readPoint{}
	}
	return value, slot, readPoint{pos: latest, strict: true}
}

// closureAt is closureAssignedTo at a tracker node's call, nil without a node.
func closureAt(cp ContextProvider, node TrackerNodeInterface, arg *metadata.CallArgument) *metadata.CallArgument {
	if node == nil {
		return nil
	}
	return closureAssignedTo(cp, node.GetEdge(), arg)
}

// isValidHTTPMethod checks if a string is a valid HTTP method
func (r *RoutePatternMatcherImpl) isValidHTTPMethod(method string) bool {
	validMethods := []string{
		"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD", "TRACE", "CONNECT",
	}

	upperMethod := strings.ToUpper(method)
	for _, valid := range validMethods {
		if upperMethod == valid {
			return true
		}
	}
	return false
}

// MountPatternMatcherImpl implements MountPatternMatcher
type MountPatternMatcherImpl struct {
	*BasePatternMatcher
	pattern MountPattern
}

// NewMountPatternMatcher creates a new mount pattern matcher
func NewMountPatternMatcher(pattern MountPattern, cfg *APISpecConfig, contextProvider ContextProvider) *MountPatternMatcherImpl {
	return &MountPatternMatcherImpl{
		BasePatternMatcher: NewBasePatternMatcher(cfg, contextProvider),
		pattern:            pattern,
	}
}

// MatchNode checks if a node matches the mount pattern
func (m *MountPatternMatcherImpl) MatchNode(node TrackerNodeInterface) bool {
	if node == nil || node.GetEdge() == nil {
		return false
	}

	edge := node.GetEdge()

	// Where the call is MADE can be as decisive as what is called: an identical
	// registration in another package may not belong in this spec (issue #238).
	if !m.matchCallScope(edge, m.pattern.scope()) {
		return false
	}

	callName := m.contextProvider.GetString(edge.Callee.Name)

	// Check call regex
	if m.pattern.CallRegex != "" && !m.matchPattern(m.pattern.CallRegex, callName) {
		return false
	}

	// Check function name regex
	if m.pattern.FunctionNameRegex != "" {
		funcName := m.contextProvider.GetString(edge.Caller.Name)
		if !m.matchPattern(m.pattern.FunctionNameRegex, funcName) {
			return false
		}
	}

	// Check receiver type. Both the recorded receiver and the one the call
	// was written against are accepted — see recvForms (issue #260).
	if !matchesRecvType(m.contextProvider, &edge.Callee, m.pattern.RecvType, m.pattern.RecvTypeRegex) {
		return false
	}

	// A stripped mount is one only through its wrapper, and judges the router
	// inside it (issue #696).
	if len(m.pattern.StripWrappers) > 0 {
		if w, _, _ := m.strippedRouter(node); w == nil {
			return false
		}
		if m.pattern.StripPathRegex != "" {
			if len(edge.Args) <= m.pattern.PathArgIndex {
				return false
			}
			path, _ := m.resolvePathArg(edge.Args[m.pattern.PathArgIndex], node)
			return m.pattern.IsMount && m.matchPattern(m.pattern.StripPathRegex, path)
		}
		return m.pattern.IsMount
	}

	// Router-type gate: where the same call registers both routes and mounts,
	// only the argument's type tells them apart (issue #138).
	if m.pattern.RouterArgTypeRegex != "" && !m.routerArgIsRouterAt(node) {
		return false
	}

	return m.pattern.IsMount
}

// strippedRouter resolves the pattern's router argument to one of its
// StripWrappers, returning that wrapper, its call and the router it wraps.
//
// The wrapper is written inline (`.Handler(http.StripPrefix("/api", sub))`) or
// assigned to a local first (`sh := http.StripPrefix("/api", sub)`), the
// variable form golden rule 11 asks for; the local resolves to the assignment
// in effect at the call (localAt), and a wrapper reassigned on a
// branch is no mount match. Middleware on either side of it is looked through
// (handlerWalk, issue #734): `logMW(http.StripPrefix("/api", api))` and
// `http.StripPrefix("/in", logMW(in))` mount api and in exactly as the bare
// wrapper does.
//
// The wrapped handler must hold exactly one router per RouterArgTypeRegex when
// one is set: a stripped FileServer is a route, not a mount. Anything that
// leaves the prefix ambiguous is no mount either (golden rule 7): two strip
// wrappers anywhere in the expression, two routers inside one, a router served
// beside the wrapper rather than through it, or a second strip wrapper inside
// the first, whose prefixes compose into a path one MountInfo.Path cannot
// carry.
//
// When the wrapped value is a parameter with an interface type such as
// `http.Handler`, routers follows it up through the enclosing helper
// invocations at node and still returns the parameter ident in the mount's own
// frame so handleMountNode links it to the caller's argument (issue #1249).
func (m *MountPatternMatcherImpl) strippedRouter(node TrackerNodeInterface) (wrapper *StripWrapper, call, router *metadata.CallArgument) {
	if node == nil || node.GetEdge() == nil {
		return nil, nil, nil
	}
	edge := node.GetEdge()
	idx := m.pattern.RouterArgIndex
	if idx < 0 || len(edge.Args) <= idx || edge.Args[idx] == nil {
		return nil, nil, nil
	}
	walk := handlerWalk{cp: m.contextProvider, edge: edge, node: node, strip: m.stripWrapperOf}
	if m.pattern.RouterArgTypeRegex != "" {
		re, err := cachedRegex(m.pattern.RouterArgTypeRegex)
		if err != nil {
			return nil, nil, nil
		}
		walk.router = re
	}
	start := callPoint(edge)
	hit, ambiguous := walk.findStrip(edge.Args[idx], start)
	if hit.wrapper == nil || ambiguous {
		return nil, nil, nil
	}
	inner := hit.call.Args[hit.wrapper.HandlerArgIndex]
	if walk.router == nil {
		// Without router types only the stacked-strip check applies; it does
		// not depend on them.
		if _, nested := walk.routers(inner, hit.at, nil); nested {
			return nil, nil, nil
		}
		return hit.wrapper, hit.call, inner
	}
	routers, nested := walk.routers(inner, hit.at, nil)
	if len(routers) != 1 || nested {
		return nil, nil, nil
	}
	// The router inside the wrapper must be the only one the whole argument
	// serves: `either(http.StripPrefix("/a", a), b)` also serves b, unstripped.
	if all, _ := walk.routers(edge.Args[idx], start, nil); len(all) != 1 {
		return nil, nil, nil
	}
	return hit.wrapper, hit.call, routers[0]
}

// stripWrapperOf returns the StripWrapper a call is, or nil. A wrapper call
// missing the arguments the wrapper reads is none.
func (m *MountPatternMatcherImpl) stripWrapperOf(call *metadata.CallArgument) *StripWrapper {
	name, pkg := calleeNameOf(call.Fun), calleePkgOf(call.Fun)
	for i := range m.pattern.StripWrappers {
		w := &m.pattern.StripWrappers[i]
		if !m.matchPattern(w.CallRegex, name) || !m.matchPattern(w.CalleePkgRegex, pkg) {
			continue
		}
		if w.PathArgIndex < 0 || w.HandlerArgIndex < 0 ||
			len(call.Args) <= w.PathArgIndex || len(call.Args) <= w.HandlerArgIndex ||
			call.Args[w.HandlerArgIndex] == nil {
			continue
		}
		return w
	}
	return nil
}

// routerArgIsRouter reports whether the pattern's router argument really holds a
// router, per RouterArgTypeRegex (argHoldsRouter).
func (m *MountPatternMatcherImpl) routerArgIsRouter(edge *metadata.CallGraphEdge) bool {
	return m.routerArgIsRouterAt(edgeOnlyNode{edge: edge})
}

func (m *MountPatternMatcherImpl) routerArgIsRouterAt(node TrackerNodeInterface) bool {
	if node == nil || node.GetEdge() == nil {
		return false
	}
	edge := node.GetEdge()
	if m.pattern.RouterArgIndex < 0 || len(edge.Args) <= m.pattern.RouterArgIndex {
		return false
	}
	re, err := cachedRegex(m.pattern.RouterArgTypeRegex)
	if err != nil {
		return false
	}
	return argHoldsRouterAt(m.contextProvider, node, edge, edge.Args[m.pattern.RouterArgIndex], re)
}

// argHoldsRouter reports whether a registration argument holds a router whose
// type re matches. It is the one judgement both sides of a call that registers
// routes and mounts alike share (issues #138, #730, #734): the mount pattern
// takes what it accepts, and the route pattern declines the same. It looks
// through wrapper calls as strippedRouter does (handlerWalk), so whatever a
// stripped mount finds inside a middleware, the route side finds too.
func argHoldsRouter(cp ContextProvider, edge *metadata.CallGraphEdge, arg *metadata.CallArgument, re *regexp.Regexp) bool {
	return argHoldsRouterAt(cp, nil, edge, arg, re)
}

func argHoldsRouterAt(cp ContextProvider, node TrackerNodeInterface, edge *metadata.CallGraphEdge, arg *metadata.CallArgument, re *regexp.Regexp) bool {
	var at readPoint
	if edge != nil {
		at = callPoint(edge)
	}
	routers, _ := handlerWalk{cp: cp, edge: edge, node: node, router: re}.routers(arg, at, nil)
	return len(routers) > 0
}

// handlerWalk looks through the calls wrapped around a handler argument of a
// registration, to the router and strip wrapper they serve.
//
// A wrapper call has the type of its own result — net/http.Handler for
// `logMW(api)` and `http.StripPrefix("/api", api)` alike, which any handler
// satisfies — so judging the outer expression tells nothing; the router is an
// argument inside. Every call is looked through, whatever its name: deciding
// which calls are middleware by name is exactly the list golden rule 9 rules
// out, and multi-argument middleware (`http.TimeoutHandler(h, d, msg)`) is as
// common as the one-argument kind.
//
// The boundary this draws: a call that takes a router and returns a handler NOT
// built from it — a docs page rendered from the router's routes — reads as a
// middleware around that router. Telling the two apart needs the flow from a
// callee's parameter to its result, which the metadata does not record (and a
// dependency's declarations are not loaded at all), so that shape is judged the
// way the one-level look-through since #730 already judged it. The same gap
// covers a router handed to a configuration argument, `http.TimeoutHandler(
// http.StripPrefix("/a", a), timeoutFor(b), msg)`: nothing records that
// timeoutFor's result cannot carry a handler, so b counts as served and the
// mount is declined as ambiguous rather than skipped by argument position.
//
// The walk is bounded by the expression's own nesting: it never follows a call
// into its callee except to check whether a callee whose declared result is an
// interface (such as `func users() http.Handler`) returns a router on every
// non-nil return path. A local is read through the assignment in effect where
// it is read (localAt) — the variable form golden rule 11 asks for. In the
// registration's own expression that is the call; inside a value already read
// from a local it is that value's assignment, strictly above it, since the
// value was built there: `stripped := http.StripPrefix(p, api); h :=
// logMW(stripped)` reads stripped where h was assigned, while `rw = logMW(rw)`
// finds its own write at that point and stays unread rather than looping. Each
// read moves the point strictly up the function, so the walk ends.
type handlerWalk struct {
	cp   ContextProvider
	edge *metadata.CallGraphEdge
	// node, when set, lets routers follow a parameter ident up through
	// enclosing helper invocations to the concrete argument the caller passed
	// (issue #1249). findStrip stays within the current function.
	node TrackerNodeInterface
	// router matches the types that are routers.
	router *regexp.Regexp
	// strip, when set, names the calls that are strip wrappers.
	strip func(*metadata.CallArgument) *StripWrapper
	// holders takes a value whose declared type embeds a router, or has one in a
	// field, for a router too.
	holders bool
	// hops counts parameter hops climbed from the starting node.
	hops int
}

// unwrapHandlerExpr peels parentheses and non-code-point type conversions
// (`(e)`, `http.Handler(e)`).
func unwrapHandlerExpr(e *metadata.CallArgument) *metadata.CallArgument {
	for i := 0; i < maxHandlerUnwraps && e != nil; i++ {
		switch e.GetKind() {
		case metadata.KindParen:
			e = e.X
		case metadata.KindTypeConversion:
			inner, ok := conversionOperand(e)
			if !ok {
				return e
			}
			e = inner
		default:
			return e
		}
	}
	return e
}

// resolve returns the value e stands for at the point: a local is the
// assignment in effect there, read in turn at that assignment. A local holding
// another local (`alias := s`) is followed on to what that one holds, until a
// router, a value that is not a local, or a name with no dominating local
// assignment (such as a parameter); each step reads at the previous
// assignment, strictly above it, so the chain ends. Anything else is itself.
func (w handlerWalk) resolve(e *metadata.CallArgument, at readPoint) (*metadata.CallArgument, int, readPoint) {
	slot := 0
	for e != nil && !w.isRouterAt(e, slot) {
		if unwrapped := unwrapHandlerExpr(e); unwrapped != e {
			e = unwrapped
			slot = 0
			continue
		}
		if e.GetKind() != metadata.KindIdent {
			break
		}
		next, nextSlot, nextAt := localAssignAt(w.cp, w.edge, e.GetName(), at)
		if next == nil {
			break
		}
		e, slot, at = next, nextSlot, nextAt
	}
	return e, slot, at
}

// isRouter reports whether e has a router type (or returns one behind an
// interface type such as http.Handler).
func (w handlerWalk) isRouter(e *metadata.CallArgument) bool {
	return w.isRouterAt(e, 0)
}

func (w handlerWalk) isRouterAt(e *metadata.CallArgument, slot int) bool {
	if w.router == nil || e == nil {
		return false
	}
	if w.router.MatchString(e.GetType()) {
		return true
	}
	if w.returnsRouter(e, slot, 0) {
		return true
	}
	return w.holders && w.holdsRouter(e)
}

// returnsRouter reports whether e is a call to a recorded function or method
// whose result at slot is a router on every non-nil return path (issue #1249).
// A function that returns a parameter (`func logged(h http.Handler) http.Handler
// { return h }`) returns false so the caller looks through it as middleware
// rather than taking the wrapper itself for the router.
func (w handlerWalk) returnsRouter(e *metadata.CallArgument, slot, depth int) bool {
	if w.edge == nil || e == nil || e.GetKind() != metadata.KindCall || e.Fun == nil || namesVariable(e.Fun) || depth >= paramHopLimit {
		return false
	}
	if w.strip != nil && w.strip(e) != nil {
		return false
	}
	meta := w.edge.Caller.Meta
	_, recv, _ := selectedMethod(e.Fun)
	body := bodyOfNamed(meta, calleePkgOf(e.Fun), recv, calleeNameOf(e.Fun))
	if !body.found || body.naked || len(body.returns) == 0 {
		return false
	}
	if body.vars != nil && (body.vars.Jumps || slices.Contains(body.vars.RewrittenResults, slot)) {
		return false
	}
	matched := false
	for _, ret := range body.returns {
		if len(ret) <= slot {
			return false
		}
		rv := unwrapHandlerExpr(&ret[slot])
		if isNilIdent(rv) {
			continue
		}
		if !w.bodyExprIsRouter(rv, body, depth+1) {
			return false
		}
		matched = true
	}
	return matched
}

func (w handlerWalk) bodyExprIsRouter(rv *metadata.CallArgument, body calleeBody, depth int) bool {
	if rv == nil || depth > paramHopLimit {
		return false
	}
	rv = unwrapHandlerExpr(rv)
	if rv == nil {
		return false
	}
	if w.router.MatchString(rv.GetType()) {
		return true
	}
	switch rv.GetKind() {
	case metadata.KindCall:
		return w.returnsRouter(rv, 0, depth)
	case metadata.KindIdent:
		name := rv.GetName()
		if name == "" || name == "nil" {
			return false
		}
		if name == body.recv || bodyHasParam(body, name) {
			return false
		}
		if decl := body.locals[name]; decl.Decls > 1 || decl.Addressed || decl.Unset {
			return false
		}
		assigns := bodyAssignments(body, name)
		if len(assigns) == 0 {
			return false
		}
		matched := false
		for i := range assigns {
			a := &assigns[i]
			if a.Shadow || a.Range {
				return false
			}
			val := unwrapHandlerExpr(&a.Value)
			if isNilIdent(val) {
				continue
			}
			if a.Tuple || a.ReturnIndex > 0 {
				if val.GetKind() != metadata.KindCall || !w.returnsRouter(val, a.ReturnIndex, depth+1) {
					return false
				}
			} else if !w.bodyExprIsRouter(val, body, depth+1) {
				return false
			}
			matched = true
		}
		return matched
	}
	return false
}

func bodyHasParam(body calleeBody, name string) bool {
	return slices.ContainsFunc(body.params, func(p *metadata.CallArgument) bool {
		return p != nil && p.GetName() == name
	})
}

func bodyAssignments(body calleeBody, name string) []metadata.Assignment {
	assigns := body.assigns[name]
	var decls []metadata.Assignment
	if body.vars != nil {
		decls = body.vars.Decls[name]
	}
	if len(decls) == 0 {
		return assigns
	}
	if len(assigns) == 0 {
		return decls
	}
	out := make([]metadata.Assignment, 0, len(assigns)+len(decls))
	out = append(out, assigns...)
	out = append(out, decls...)
	return out
}

// holdsRouter reports whether e's declared type embeds a router or has one in a
// field, or e is a call that returns one on some path (`func routes()
// http.Handler { m := http.NewServeMux(); …; return m }`).
func (w handlerWalk) holdsRouter(e *metadata.CallArgument) bool {
	if w.edge == nil {
		return false
	}
	meta := w.edge.Caller.Meta
	if e.GetKind() == metadata.KindCall && e.Fun != nil && !namesVariable(e.Fun) {
		_, recv, _ := selectedMethod(e.Fun)
		for _, ret := range bodyOfNamed(meta, calleePkgOf(e.Fun), recv, calleeNameOf(e.Fun)).returns {
			if len(ret) > 0 && w.router.MatchString(ret[0].GetType()) {
				return true
			}
		}
	}
	typ := embeddedType(meta, e.GetType(), e.GetPkg())
	if typ == nil {
		return false
	}
	for _, name := range typ.Embeds {
		if w.router.MatchString(getString(meta, name)) {
			return true
		}
	}
	for i := range typ.Fields {
		if w.router.MatchString(getString(meta, typ.Fields[i].Type)) {
			return true
		}
	}
	return false
}

// routers appends to out every router e serves: e itself when it is one,
// otherwise the routers inside the calls wrapped around it. When w.node is set
// and e resolves to a parameter ident, routers follows that parameter up
// through enclosing helper calls and appends e itself when the caller passed a
// single router, keeping MountInfo.RouterArg in the mount's own frame. nested
// reports a strip wrapper met on the way, which strippedRouter declines.
func (w handlerWalk) routers(e *metadata.CallArgument, at readPoint, out []*metadata.CallArgument) (_ []*metadata.CallArgument, nested bool) {
	if e == nil {
		return out, false
	}
	if w.isRouter(e) {
		return append(out, e), false
	}
	var slot int
	if e, slot, at = w.resolve(e, at); e == nil {
		return out, false
	}
	if w.isRouterAt(e, slot) {
		return append(out, e), false
	}
	if e.GetKind() == metadata.KindIdent && w.node != nil && w.hops < paramHopLimit {
		if callerArg, callerNode := paramViaParentFrom(e, w.node, true, true); callerArg != nil && callerNode != nil && callerNode.GetEdge() != nil {
			callerWalk := handlerWalk{
				cp:      w.cp,
				edge:    callerNode.GetEdge(),
				node:    callerNode,
				router:  w.router,
				strip:   w.strip,
				holders: w.holders,
				hops:    w.hops + 1,
			}
			found, subNested := callerWalk.routers(callerArg, callPoint(callerNode.GetEdge()), nil)
			if len(found) == 1 {
				return append(out, e), subNested
			}
			return append(out, found...), subNested
		}
	}
	if e.GetKind() != metadata.KindCall {
		return out, false
	}
	nested = w.strip != nil && w.strip(e) != nil
	for _, a := range e.Args {
		var n bool
		out, n = w.routers(a, at, out)
		nested = nested || n
	}
	return out, nested
}

// stripHit is a strip wrapper call findStrip found, with the point the locals
// inside it are read at.
type stripHit struct {
	wrapper *StripWrapper
	call    *metadata.CallArgument
	at      readPoint
}

// findStrip returns the strip wrapper call e is or wraps. It stops at a router
// (a router is not wrapped around anything) and at the first strip wrapper on
// each branch. More than one wrapper anywhere below e leaves the prefix
// ambiguous: that is reported rather than read as none, so a middleware
// holding two wrappers is not taken for one without any beside a third.
func (w handlerWalk) findStrip(e *metadata.CallArgument, at readPoint) (hit stripHit, ambiguous bool) {
	if e == nil || w.isRouter(e) {
		return stripHit{}, false
	}
	// A local can hold a router built by a call (`var h http.Handler =
	// newMux(…)`): it is a router like any other, not a wrapper to descend.
	var slot int
	if e, slot, at = w.resolve(e, at); e == nil || w.isRouterAt(e, slot) || e.GetKind() != metadata.KindCall {
		return stripHit{}, false
	}
	if sw := w.strip(e); sw != nil {
		return stripHit{wrapper: sw, call: e, at: at}, false
	}
	for _, a := range e.Args {
		sub, amb := w.findStrip(a, at)
		if amb {
			return stripHit{}, true
		}
		if sub.wrapper == nil {
			continue
		}
		if hit.wrapper != nil {
			return stripHit{}, true
		}
		hit = sub
	}
	return hit, false
}

// GetPattern returns the mount pattern
func (m *MountPatternMatcherImpl) GetPattern() interface{} {
	return m.pattern
}

// GetPriority returns the priority of this pattern
func (m *MountPatternMatcherImpl) GetPriority() int {
	priority := 0
	if m.pattern.CallRegex != "" {
		priority += 10
	}
	if m.pattern.FunctionNameRegex != "" {
		priority += 5
	}
	if m.pattern.RecvTypeRegex != "" || m.pattern.RecvType != "" {
		priority += 3
	}
	priority += m.pattern.ConfigLayer * configPatternPriority
	return priority
}

// ExtractMount extracts mount information from a matched node
func (m *MountPatternMatcherImpl) ExtractMount(node TrackerNodeInterface) MountInfo {
	mountInfo := MountInfo{
		Pattern: m.pattern,
	}

	edge := node.GetEdge()
	// A stripped mount takes its path from the wrapper, and its router is the
	// one the wrapper wraps: that is the value the caller's binding names when
	// the mount sits in a helper (`http.StripPrefix("/h", sub)`, sub a
	// parameter).
	if len(m.pattern.StripWrappers) > 0 {
		w, call, router := m.strippedRouter(node)
		if w == nil {
			return mountInfo
		}
		mountInfo.Path, mountInfo.DynamicParams = m.resolvePathArg(call.Args[w.PathArgIndex], m.wrapperSite(node, edge, call))
		mountInfo.RouterArg = router
		mountInfo.Assignment = m.findAssignmentFunction(router)
		return mountInfo
	}
	// Extract path if available
	if m.pattern.PathFromArg && len(edge.Args) > m.pattern.PathArgIndex {
		path, dynNames := m.resolvePathArg(edge.Args[m.pattern.PathArgIndex], node)
		mountInfo.Path = path
		mountInfo.DynamicParams = appendUniqueStrings(mountInfo.DynamicParams, dynNames...)
	}

	// Extract router argument if available
	if m.pattern.RouterArgIndex >= 0 && len(edge.Args) > m.pattern.RouterArgIndex {
		mountInfo.RouterArg = edge.Args[m.pattern.RouterArgIndex]

		// Find assignment function
		mountInfo.Assignment = m.findAssignmentFunction(mountInfo.RouterArg)
	}

	return mountInfo
}

// wrapperSite is the node a stripped mount's prefix is resolved at.
//
// The prefix is evaluated when the wrapper is CONSTRUCTED, not when it is
// mounted: in
//
//	prefix := "/api"
//	h := http.StripPrefix(prefix, sub)
//	prefix = "/other"
//	mux.Handle("/api/", h)
//
// h strips "/api", but resolving `prefix` at the Handle call reads "/other". So
// a wrapper held in a local is read at its own call edge. That edge sits in the
// same function as the mount (localAt requires it), so every
// frame-based rung of the path ladder still walks the mount's ancestors. An
// inline wrapper is constructed at the mount call; one nested inside a
// middleware written there (`logMW(http.StripPrefix(prefix, sub))`, issue #734)
// is read at its own edge too, which is the same statement. A wrapper call with
// no recorded edge keeps the mount node, the answer before this existed.
func (m *MountPatternMatcherImpl) wrapperSite(node TrackerNodeInterface, edge *metadata.CallGraphEdge, call *metadata.CallArgument) TrackerNodeInterface {
	if call == nil || edge.Args[m.pattern.RouterArgIndex] == call {
		return node
	}
	impl, ok := m.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return node
	}
	// An assignment's right-hand side carries no edge link (only call
	// arguments do), so the wrapper's edge is found by its position among the
	// calls this function makes.
	pos := impl.GetString(call.Position)
	if pos == "" {
		return node
	}
	callerID := edge.Caller.ID()
	for _, e := range impl.meta.Callers[edge.Caller.BaseID()] {
		if e != edge && impl.GetString(e.Position) == pos && e.Caller.ID() == callerID {
			return edgeAtNode{TrackerNodeInterface: node, edge: e}
		}
	}
	return node
}

// edgeAtNode is a tracker node read at another call edge of the same function:
// its ancestors, bindings and children are the node's own.
type edgeAtNode struct {
	TrackerNodeInterface
	edge *metadata.CallGraphEdge
}

// GetEdge returns the substituted edge.
func (n edgeAtNode) GetEdge() *metadata.CallGraphEdge { return n.edge }

// SecurityPatternMatcherImpl implements SecurityPatternMatcher
type SecurityPatternMatcherImpl struct {
	*BasePatternMatcher
	pattern SecurityPattern
}

// NewSecurityPatternMatcher creates a new security pattern matcher
func NewSecurityPatternMatcher(pattern SecurityPattern, cfg *APISpecConfig, contextProvider ContextProvider) *SecurityPatternMatcherImpl {
	return &SecurityPatternMatcherImpl{
		BasePatternMatcher: NewBasePatternMatcher(cfg, contextProvider),
		pattern:            pattern,
	}
}

// MatchNode checks if a node matches the security middleware pattern.
func (s *SecurityPatternMatcherImpl) MatchNode(node TrackerNodeInterface) bool {
	if node == nil {
		return false
	}
	return s.MatchEdge(node.GetEdge())
}

// MatchEdge checks if a call-graph edge matches the security middleware pattern.
func (s *SecurityPatternMatcherImpl) MatchEdge(edge *metadata.CallGraphEdge) bool {
	if edge == nil {
		return false
	}

	// Where the call is MADE can be as decisive as what is called: an identical
	// registration in another package may not belong in this spec (issue #238).
	if !s.matchCallScope(edge, s.pattern.scope()) {
		return false
	}

	callName := s.contextProvider.GetString(edge.Callee.Name)

	if s.pattern.CallRegex != "" && !s.matchPattern(s.pattern.CallRegex, callName) {
		return false
	}

	if s.pattern.FunctionNameRegex != "" {
		funcName := s.contextProvider.GetString(edge.Caller.Name)
		if !s.matchPattern(s.pattern.FunctionNameRegex, funcName) {
			return false
		}
	}

	// Check receiver type. Both the recorded receiver and the one the call
	// was written against are accepted — see recvForms (issue #260).
	if !matchesRecvType(s.contextProvider, &edge.Callee, s.pattern.RecvType, s.pattern.RecvTypeRegex) {
		return false
	}

	return !s.pattern.NotChained || edge.ChainParent == nil
}

// GetPattern returns the security pattern
func (s *SecurityPatternMatcherImpl) GetPattern() interface{} {
	return s.pattern
}

// GetPriority returns the priority of this pattern
func (s *SecurityPatternMatcherImpl) GetPriority() int {
	priority := 0
	if s.pattern.CallRegex != "" {
		priority += 10
	}
	if s.pattern.FunctionNameRegex != "" {
		priority += 5
	}
	if s.pattern.RecvTypeRegex != "" || s.pattern.RecvType != "" {
		priority += 3
	}
	priority += s.pattern.ConfigLayer * configPatternPriority
	return priority
}

// Scope returns the scope over which the matched middleware applies.
func (s *SecurityPatternMatcherImpl) Scope() string {
	return s.pattern.Scope
}

// GuardsChain is false when the last argument is the call's own handler.
func (s *SecurityPatternMatcherImpl) GuardsChain() bool {
	return !s.pattern.MiddlewareExcludeLast
}

// ExtractMiddleware resolves the identity of each middleware value applied by
// the matched call.
//
// For wrapper scope the "middleware" is the function wrapping the handler
// argument (e.g. mux.Handle("/x", Auth(h))): the handler arg is itself a call
// whose Fun is the auth wrapper. For the other scopes the middleware values are
// taken from the call's args starting at MiddlewareArgIndex (a single arg, or
// all remaining args when MiddlewareVariadic is set).
func (s *SecurityPatternMatcherImpl) ExtractMiddleware(node TrackerNodeInterface) []MiddlewareRef {
	if node == nil {
		return nil
	}
	return s.ExtractMiddlewareFromEdge(node.GetEdge())
}

// isPathArgument reports whether a registration's argument is a path or a list
// of paths: a string, or a []string.
func isPathArgument(arg *metadata.CallArgument) bool {
	t := arg.TypeRef()
	if t != nil && t.Kind == typemodel.KindSlice {
		t = t.Elem
	}
	return t.IsNamed() && t.Pkg == "" && t.Name == "string"
}

// ExtractMiddlewareFromEdge is the edge-level form of ExtractMiddleware.
func (s *SecurityPatternMatcherImpl) ExtractMiddlewareFromEdge(edge *metadata.CallGraphEdge) []MiddlewareRef {
	if edge == nil {
		return nil
	}
	var refs []MiddlewareRef

	if s.pattern.Scope == SecurityScopeWrapper {
		idx := s.pattern.HandlerArgIndex
		if idx >= 0 && idx < len(edge.Args) {
			// Only a wrapping call (e.g. Auth(h)) is middleware; a bare handler
			// ident/func-lit is the handler itself, not auth.
			if h := edge.Args[idx]; h.GetKind() == metadata.KindCall {
				// The wrapper may be a variable (`mw(h)` with `mw := auth`): its value
				// where it is called is the middleware. A call is a wrapper when the
				// function it calls takes a handler, which its signature says; one
				// that takes none (`factory(db)`) is a handler factory, and one whose
				// signature is not known is left alone, so the variable is not read
				// as a guard.
				if fun := h.Fun; h.HandlerParam == metadata.HandlerParamTaken && fun.GetKind() == metadata.KindIdent && (fun.Local || fun.Param) {
					var meta *metadata.Metadata
					var flow *blockIndex
					if ctxImpl, ok := s.contextProvider.(*ContextProviderImpl); ok {
						meta = ctxImpl.meta
						flow = ctxImpl.controlFlow()
					}
					if ref, ok := resolveMiddlewareRef(edge, fun, meta, flow, false); ok {
						if ref.Alts == nil {
							// Held as the variable, so a mapping on the variable's own
							// name and one that covers only its package are seen.
							ref = MiddlewareRef{FunctionName: fun.GetName(), Pkg: fun.GetPkg(), Position: fun.GetPosition(),
								Alts: &MiddlewareAlternatives{Refs: []MiddlewareRef{ref}, Copy: true}}
						}
						return append(refs, ref)
					}
				}
				if ref, ok := middlewareRefFromArg(h); ok {
					refs = append(refs, ref)
				}
			}
		}
		return refs
	}

	start := s.pattern.MiddlewareArgIndex
	if start < 0 {
		start = 0
	}
	end := start + 1
	if s.pattern.MiddlewareVariadic {
		end = len(edge.Args)
		// gin/fiber put the handler as the final variadic arg; exclude it so it
		// is not mistaken for middleware.
		if s.pattern.MiddlewareExcludeLast && end > start {
			end--
		}
	}
	var meta *metadata.Metadata
	var flow *blockIndex
	if ctxImpl, ok := s.contextProvider.(*ContextProviderImpl); ok {
		meta = ctxImpl.meta
		flow = ctxImpl.controlFlow()
	}
	for i := start; i < end && i < len(edge.Args); i++ {
		arg := edge.Args[i]
		// fiber's Use takes the path first (`app.Use(path, mw)`): a string is where
		// the middleware applies, never one, whatever the variable holds.
		if isPathArgument(arg) {
			continue
		}
		// A middleware passed as a local variable (mw := pkg.New(...)) resolves to
		// the underlying constructor so look-through / mappings can match it.
		// `Use` applies each middleware it is given, so a variable that takes every
		// element of a list is all of them.
		if ref, ok := resolveMiddlewareRef(edge, arg, meta, flow, s.pattern.Scope == SecurityScopeRouter); ok {
			refs = append(refs, ref)
			continue
		}
		if ref, ok := middlewareRefFromArg(arg); ok {
			refs = append(refs, ref)
		}
	}
	return refs
}

// RequestPatternMatcherImpl implements RequestPatternMatcher
type RequestPatternMatcherImpl struct {
	*BasePatternMatcher
	pattern      RequestBodyPattern
	bodyResolver *bodySourceResolver
}

// NewRequestPatternMatcher creates a new request pattern matcher
func NewRequestPatternMatcher(pattern RequestBodyPattern, cfg *APISpecConfig, contextProvider ContextProvider) *RequestPatternMatcherImpl {
	return &RequestPatternMatcherImpl{
		BasePatternMatcher: NewBasePatternMatcher(cfg, contextProvider),
		pattern:            pattern,
		bodyResolver:       newBodySourceResolver(cfg, contextProvider),
	}
}

// MatchNode checks if a node matches the request pattern
func (r *RequestPatternMatcherImpl) MatchNode(node TrackerNodeInterface) bool {
	if node == nil || node.GetEdge() == nil {
		return false
	}

	edge := node.GetEdge()

	// Where the call is MADE can be as decisive as what is called: an identical
	// registration in another package may not belong in this spec (issue #238).
	if !r.matchCallScope(edge, r.pattern.scope()) {
		return false
	}

	callName := r.contextProvider.GetString(edge.Callee.Name)

	// Check call regex
	if r.pattern.CallRegex != "" && !r.matchPattern(r.pattern.CallRegex, callName) {
		return false
	}

	// Check function name regex
	if r.pattern.FunctionNameRegex != "" {
		funcName := r.contextProvider.GetString(edge.Caller.Name)
		if !r.matchPattern(r.pattern.FunctionNameRegex, funcName) {
			return false
		}

	}

	// Check receiver type. Both the recorded receiver and the one the call
	// was written against are accepted — see recvForms (issue #260).
	if !matchesRecvType(r.contextProvider, &edge.Callee, r.pattern.RecvType, r.pattern.RecvTypeRegex) {
		return false
	}

	// NOTE: body-source verification (RequireRequestSource) is intentionally NOT
	// done here. MatchNode is memoized per edge, but an ambiguous decoder's
	// source is per-route — the same helper node decodes r.Body in one route and
	// a non-request reader in another. The gate lives in ExtractRequest
	// (per-route), where the source is resolved through the call graph to its
	// concrete value. Mirror of the response-destination gating (issue #170).

	return true
}

// bodySource returns the decoder's input source for the given node, resolved
// per-route through the call graph to its concrete value, plus the tracker edge
// in whose scope that value is checked. For json.NewDecoder(x).Decode(v) the
// raw source is the factory's first argument x; when x is a wrapper parameter
// (`func decodeFrom(src io.Reader, v)`) it is followed to the caller's actual
// argument at this route's call site, so the same helper resolves to r.Body for
// decodeFrom(r.Body, &v) and to a non-request reader otherwise.
func (r *RequestPatternMatcherImpl) bodySource(node TrackerNodeInterface) (*metadata.CallArgument, *metadata.CallGraphEdge) {
	if node == nil {
		return nil, nil
	}
	edge := node.GetEdge()
	if edge == nil {
		return nil, nil
	}
	var src *metadata.CallArgument
	if r.pattern.BodyFromReceiver {
		src = resolveReceiverSource(edge, r.bodyResolver.metadata())
	} else {
		idx := r.pattern.BodySourceArgIndex
		if idx < 0 || idx >= len(edge.Args) {
			return nil, edge
		}
		src = edge.Args[idx]
	}
	if src == nil {
		return nil, edge
	}
	resolved, resolvedNode := resolveArgThroughParams(src, node)
	srcEdge := edge
	if resolvedNode != nil && resolvedNode.GetEdge() != nil {
		srcEdge = resolvedNode.GetEdge()
	}
	return resolved, srcEdge
}

// GetPattern returns the request pattern
func (r *RequestPatternMatcherImpl) GetPattern() interface{} {
	return r.pattern
}

// GetPriority returns the priority of this pattern
func (r *RequestPatternMatcherImpl) GetPriority() int {
	priority := 0
	if r.pattern.CallRegex != "" {
		priority += 10
	}
	if r.pattern.FunctionNameRegex != "" {
		priority += 5
	}
	if r.pattern.RecvTypeRegex != "" || r.pattern.RecvType != "" {
		priority += 3
	}
	return priority
}

// ExtractRequest extracts request information from a matched node
func (r *RequestPatternMatcherImpl) ExtractRequest(node TrackerNodeInterface, route *RouteInfo) *RequestInfo {
	// Body-source verification, done here — NOT in MatchNode, which is memoized
	// per edge — because an ambiguous decoder's source is per-route. Resolve the
	// source through the call graph to its concrete value at THIS route's call
	// site and drop the body when it does not trace to an HTTP request. This
	// recognises a decoder wrapped in a `func decodeFrom(src io.Reader, v)`
	// helper called with r.Body (fixing the io.Reader-helper false negative)
	// without the shared-node false positive of a per-edge gate. Mirror of the
	// response-destination gating (issue #170).
	if r.pattern.RequireRequestSource && r.bodyResolver != nil && r.bodyResolver.Enabled() {
		src, srcEdge := r.bodySource(node)
		if src == nil || !r.bodyResolver.IsRequestSource(src, srcEdge) {
			return nil
		}
	}

	edge := node.GetEdge()
	// A registration naming GET alone is settled here. A GET that is one of
	// several verbs, or a guess, is decided per operation once the verbs are
	// split (see dropNoBodyForGet).
	getOnly := route.Method == http.MethodGet && route.MethodExplicit && len(route.ExtraMethods) == 0
	noBodyOnGet := r.pattern.NoBodyForGetMethods
	contentType := r.pattern.DefaultContentType
	if b := mediaTypeBinding(r.contextProvider, r.pattern, edge, node); b != nil {
		if b.NonBody {
			return nil
		}
		noBodyOnGet = noBodyOnGet || b.NoBodyForGetMethods
		if b.ContentType != "" {
			contentType = b.ContentType
		}
	}
	if noBodyOnGet && getOnly {
		return nil
	}
	def := r.cfg.Defaults.RequestContentType
	if contentType == "" || (contentType == contentTypeJSON && isJSONMediaType(def)) {
		contentType = def
	}

	reqInfo := &RequestInfo{
		ContentType: contentType,
		noBodyOnGet: noBodyOnGet,
	}
	plain := false

	if r.pattern.TypeFromArg && len(edge.Args) > r.pattern.TypeArgIndex {
		arg := edge.Args[r.pattern.TypeArgIndex]
		// Parameter tracing through a binding wrapper: when the bound value is a
		// parameter of the enclosing function (e.g. Bind(v) inside a custom
		// ReadRequest(c, v) wrapper), follow it up to the caller's actual
		// argument so the concrete request type is recovered instead of the
		// wrapper's `interface{}` parameter. Per-route tracker isolation makes
		// this sound: each route resolves its own call-site value.
		typeNode := node
		if resolved, rnode := resolveValueThroughParams(arg, node); resolved != arg && rnode != nil {
			arg = resolved
			typeNode = rnode
		}
		bodyType := r.contextProvider.GetArgumentInfo(arg)
		// Concrete types assigned to an interface-typed body, when there is more
		// than one — see oneOfSchemaFor (issue #201).
		var oneOfTypes []string

		// Check if this is a literal value - if so, determine appropriate type
		if arg.GetKind() == metadata.KindLiteral {
			bodyType = literalArgType(arg)
		} else {
			// Call-expression body args (e.g. helper(r) decoded into a
			// schema, or err.Error() rendered as a response) carry their
			// *return* type on the CallArgument — see handleCallExpr.
			// Prefer it over the stringified call, which would otherwise
			// produce an unresolvable name like "pkg.Method".
			if arg.GetKind() == metadata.KindCall {
				if t := arg.GetType(); t != "" {
					bodyType = t
				}
			}

			// Check for resolved type information in the CallArgument
			if resolvedType := arg.GetResolvedType(); resolvedType != "" {
				bodyType = resolvedType
			} else if arg.IsGenericType && arg.GenericTypeName != -1 {
				// If it's a generic type, try to resolve it from the edge's type parameters
				if concreteType, exists := node.GetTypeParamMap()[arg.GetGenericTypeName()]; exists {
					bodyType = concreteType
				}
			}

			// Trace type origin (in the scope the arg was resolved into, so a
			// wrapper-passed local's assignment is found at the call site).
			resolved := r.resolveTypeOrigin(arg, typeNode, bodyType)
			if resolved == bodyType {
				// Unchanged means the type did not narrow — when that is because
				// several concrete types are assigned, the body is polymorphic
				// and `oneOf` says so (issue #201).
				oneOfTypes = r.ambiguousConcreteSet(arg, typeNode, bodyType)
			}
			bodyType = resolved
			if ref := paramOccurrence(typemodel.Parse(bodyType)); ref != nil && len(ref.Args) > 0 {
				if filled, ok := resolveTypeParam(bodyType, typeNode, r.metadata()); ok {
					bodyType = filled
				}
			}

			// Apply dereferencing if needed
			if r.pattern.Deref && strings.HasPrefix(bodyType, "*") {
				bodyType = strings.TrimPrefix(bodyType, "*")
			}
		}

		if instance, ok := receiverInstance(arg, typeNode, route); ok {
			bodyType, oneOfTypes = instance, nil
			if r.pattern.Deref {
				bodyType = strings.TrimPrefix(bodyType, "*")
			}
		}

		// Fold a generic instantiation into the internal form so a generic
		// request body keys to the same clean component as the equivalent
		// response body (no duplicate schema). Mirrors the response matcher.
		bodyType = normalizeGenericInstanceName(bodyType)

		reqInfo.BodyType = preprocessingBodyType(bodyType)
		// Build the polymorphic schema FIRST and skip the single-type mapping
		// when it applies: mapping the bare interface would register it as a
		// component that nothing then references, leaving an orphan
		// `{type: object}` in the output.
		var schema *Schema
		if r.pattern.HideUnprovedNames && route.Metadata != nil && hidesNames(route.Metadata, bodyType, contentType, r.cfg) {
			// No type name: nothing may register a component nothing refers to.
			schema, reqInfo.BodyType, plain = plainSchema(route.Metadata, bodyType, contentType), "", true
		} else if schema = oneOfSchemaFor(route.UsedTypes, oneOfTypes, route.Metadata, r.cfg); schema != nil {
			reqInfo.OneOfTypes = oneOfTypes
		} else {
			if r.pattern.DefaultContentType != "" || len(r.pattern.MediaTypeBindings) > 0 {
				schema = boundRequestSchema(route, bodyType, contentType, r.cfg)
			}
			if schema == nil {
				schema = mapGoTypeForRoute(route.UsedTypes, bodyType, route.Metadata, r.cfg)
			}
			// Plain text is the bytes as they are; JSON carries them in base64.
			if contentType == contentTypePlain && schema != nil && schema.Type == "string" && schema.Format == "byte" &&
				lookupConfigSchema(r.cfg, bodyType) == nil {
				text := *schema
				text.Format = ""
				schema = &text
			}
		}
		reqInfo.Schema = schema
	}

	if reqInfo.BodyType == "" && !plain {
		return nil
	}

	return reqInfo
}

// hidesNames reports whether a body's field names are not to be listed: always
// for XML and YAML, whose names are not derived, and for a form or a TOML body
// that does not lay out as its schema. A schema the config gives the type stands.
func hidesNames(meta *metadata.Metadata, bodyType, contentType string, cfg *APISpecConfig) bool {
	key := stripPointer(bodyType)
	if lookupConfigSchema(cfg, key) != nil || lookupExternalType(cfg, strings.ReplaceAll(key, TypeSep, ".")) != nil {
		return false
	}
	switch contentType {
	case contentTypeXML, contentTypeYAML:
		return true
	case contentTypeFormURLEncoded, contentTypeMultipartForm:
		return !namesProved(meta, bodyType, "", "form", cfg, map[*metadata.Type]bool{})
	case contentTypeTOML:
		return !namesProved(meta, bodyType, "", "toml", cfg, map[*metadata.Type]bool{})
	}
	return false
}

// Look up each alias at its own use site. A later write to the source
// variable does not change the value saved by an earlier assignment.
func bindingAssignment(cp ContextProvider, edge *metadata.CallGraphEdge, arg *metadata.CallArgument) *metadata.CallArgument {
	assigns := assignmentsAt(cp, edge, arg.GetName())
	var use codePos
	if arg.Meta != nil {
		use = argumentPos(arg)
	}
	for i := len(assigns) - 1; i >= 0; i-- {
		pos := assignmentPos(arg.Meta, &assigns[i])
		if use.valid() && pos.valid() && pos.file == use.file {
			if !pos.beforeOrAt(use) {
				continue
			}
			if impl, ok := cp.(*ContextProviderImpl); ok {
				flow := impl.controlFlow()
				if assigns[i].Decl && flow.declaredAway(pos, use) || flow.exclusive(pos, use) {
					continue
				}
				// A conditional write can change the binder, so an earlier assignment
				// cannot establish the value at the call either.
				if !flow.dominates(pos, use) {
					return nil
				}
			}
		}
		return &assigns[i].Value
	}
	return nil
}

// resolveSymbolArg follows a binder/symbol argument (e.g. gin's `binding.JSON`,
// `binding.Query`) through local assignments and wrapper parameters and returns
// its declaring package path and symbol name.
func resolveSymbolArg(cp ContextProvider, arg *metadata.CallArgument, node TrackerNodeInterface) (pkg, name string) {
	at := node
	var edge *metadata.CallGraphEdge
	if at != nil {
		edge = at.GetEdge()
	}
	for hops := 0; arg != nil && hops < maxRequestOriginHops; hops++ {
		for arg != nil && (arg.GetKind() == metadata.KindParen || arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar) {
			arg = arg.X
		}
		if arg == nil || arg.GetKind() != metadata.KindIdent {
			break
		}
		if rhs := bindingAssignment(cp, edge, arg); rhs != nil {
			arg = rhs
			continue
		}
		if at != nil {
			resolved, rnode := resolveArgThroughParams(arg, at)
			if resolved != nil && resolved != arg && rnode != nil {
				arg, at, edge = resolved, rnode, rnode.GetEdge()
				continue
			}
		}
		break
	}
	if arg == nil {
		return "", ""
	}
	switch arg.GetKind() {
	case metadata.KindSelector:
		if arg.Sel == nil {
			return "", ""
		}
		name = arg.Sel.GetName()
		pkg = arg.Sel.GetPkg()
		if pkg == "" {
			pkg = arg.GetPkg()
		}
		if pkg == "" && arg.X != nil {
			pkg = arg.X.GetPkg()
		}
		return pkg, name
	case metadata.KindIdent:
		return arg.GetPkg(), arg.GetName()
	}
	return "", ""
}

// resolveMediaTypeBinding is mediaTypeBinding's answer, field by field.
func resolveMediaTypeBinding(cp ContextProvider, pattern RequestBodyPattern, edge *metadata.CallGraphEdge, node TrackerNodeInterface) (contentType string, nonBody, matched bool) {
	if b := mediaTypeBinding(cp, pattern, edge, node); b != nil {
		return b.ContentType, b.NonBody, true
	}
	return "", false, false
}

// mediaTypeBinding returns the entry of a RequestBodyPattern's MediaTypeBindings
// that the call's binder argument at MediaTypeArgIndex matches, or nil.
func mediaTypeBinding(cp ContextProvider, pattern RequestBodyPattern, edge *metadata.CallGraphEdge, node TrackerNodeInterface) *MediaTypeBinding {
	if len(pattern.MediaTypeBindings) == 0 || edge == nil || pattern.MediaTypeArgIndex < 0 || pattern.MediaTypeArgIndex >= len(edge.Args) {
		return nil
	}
	pkg, name := resolveSymbolArg(cp, edge.Args[pattern.MediaTypeArgIndex], node)
	if name == "" {
		return nil
	}
	for i := range pattern.MediaTypeBindings {
		b := &pattern.MediaTypeBindings[i]
		if (b.PkgRegex == "" || regexMatches(b.PkgRegex, pkg)) && regexMatches(b.NameRegex, name) {
			return b
		}
	}
	return nil
}

// Helper methods for BasePatternMatcher
func (b *BasePatternMatcher) matchPattern(pattern, value string) bool {
	if pattern == "" {
		return false
	}
	return cachedMatch(pattern, value)
}

func (b *BasePatternMatcher) traceVariable(varName, funcName, pkgName string) (originVar, originPkg string, originType *metadata.CallArgument, originFunc string) {
	ctxImpl, ok := b.contextProvider.(*ContextProviderImpl)
	if !ok || ctxImpl.meta == nil {
		return varName, pkgName, nil, originFunc
	}
	originVar, originPkg, originType, originFunc = metadata.TraceVariableOrigin(varName, funcName, pkgName, ctxImpl.meta)
	return originVar, originPkg, originType, originFunc
}

func (b *BasePatternMatcher) findAssignmentFunction(arg *metadata.CallArgument) *metadata.CallArgument {
	ctxImpl, ok := b.contextProvider.(*ContextProviderImpl)
	if !ok || ctxImpl.meta == nil {
		return nil
	}
	// Only an argument with a typed operand can match any assignment, so the
	// rest need no lookup at all.
	if arg == nil || arg.X == nil || arg.X.Type == -1 {
		return nil
	}
	return ctxImpl.assignmentFunction(assignFuncKey{
		name: arg.GetName(),
		pkg:  arg.GetPkg(),
		typ:  arg.X.GetType(),
	})
}

// assignFuncKey identifies an assigned variable by name, package and concrete
// type — what findAssignmentFunction matches a router argument on.
type assignFuncKey struct{ name, pkg, typ string }

// assignmentFunction returns the call that produced the variable key names:
// the first call argument of the first edge, in call-graph order, whose
// assignment map records that variable.
//
// It used to be answered by scanning every edge and every assignment on each
// mount extraction. On a real project (82K call edges) that scan was the
// largest single cost of the run — 29% of CPU — because mounts are extracted
// once per tracker node, not once per registration. The index is built once
// per metadata and keeps the first edge in call-graph order, so the answer is
// the one the scan gave. An edge whose arguments hold no call answers nothing,
// and the scan carried on to later edges; the index does the same by not
// recording it.
func (c *ContextProviderImpl) assignmentFunction(key assignFuncKey) *metadata.CallArgument {
	if c.assignFuncs == nil {
		c.assignFuncs = buildAssignFuncIndex(c.meta)
	}
	return c.assignFuncs[key]
}

func buildAssignFuncIndex(meta *metadata.Metadata) map[assignFuncKey]*metadata.CallArgument {
	index := map[assignFuncKey]*metadata.CallArgument{}
	if meta == nil || meta.StringPool == nil {
		return index
	}
	get := meta.StringPool.GetString
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		var fun *metadata.CallArgument
		for _, a := range edge.Args {
			if a.GetKind() == metadata.KindCall && a.Fun != nil {
				fun = a.Fun
				break
			}
		}
		if fun == nil {
			continue
		}
		for _, assigns := range edge.AssignmentMap {
			for _, assign := range assigns {
				key := assignFuncKey{
					name: get(assign.VariableName),
					pkg:  get(assign.Pkg),
					typ:  get(assign.ConcreteType),
				}
				if _, seen := index[key]; !seen {
					index[key] = fun
				}
			}
		}
	}
	return index
}

// resolveTypeOrigin traces the origin of a type through assignments and type parameters
func (r *RequestPatternMatcherImpl) resolveTypeOrigin(arg *metadata.CallArgument, node TrackerNodeInterface, originalType string) string {
	// NEW: If the argument has resolved type information, use it
	if resolvedType := arg.GetResolvedType(); resolvedType != "" {
		return resolvedType
	}

	// If it's a generic type with a concrete resolution, use it
	if core := typemodel.Parse(originalType).Core(); core != nil {
		if genericType := traceGenericOrigin(node, core.Name); genericType != "" {
			return genericType
		}
	}

	// Selector expression — resolve via metadata field lookup.
	if arg.GetKind() == metadata.KindSelector {
		if t := resolveSelectorFieldType(arg, r.contextProvider); t != "" {
			return t
		}
	}

	// A request body is decoded into a POINTER (`Decode(&v)`), so the variable
	// is the unary's operand — unlike the response path, which encodes the value
	// itself. Peel it, or the ident-keyed resolution below never fires (this is
	// why interface-typed request bodies stayed unresolved, issue #164).
	target := arg
	if target.GetKind() == metadata.KindUnary && target.X != nil {
		target = target.X
	}

	// Original logic for type resolution
	if target.GetKind() == metadata.KindIdent || target.GetKind() == metadata.KindFuncLit {
		// Check if this variable has assignments that might give us more type information
		edge := node.GetEdge()
		if assignments, exists := edge.AssignmentMap[target.GetName()]; exists {
			for _, assignment := range assignments {
				if assignment.ConcreteType != 0 {
					concreteType := r.contextProvider.GetString(assignment.ConcreteType)
					if concreteType != "" {
						return concreteType
					}
				}
			}
		}
		// Interface-typed body: the concrete value is assigned in the enclosing
		// handler (`var a Animal = Dog{}; Decode(&a)`), not on this call's edge.
		// Resolve it so the schema documents Dog rather than the empty Animal
		// interface — the same resolution the response path already applies
		// (issue #164). An ambiguous set of assignments keeps the interface.
		if concrete := r.concreteFromEnclosingFunc(target, edge, originalType); concrete != "" {
			return concrete
		}
		// Interface-typed function parameter: the concrete value is bound at the
		// call site that entered the enclosing function (`decodeAnimal(r, Dog{})`).
		if concrete := r.concreteFromParamBinding(target, node, originalType); concrete != "" {
			return concrete
		}
	}

	return originalType
}

// traceGenericOrigin resolves a type-parameter name (the core name of the
// traced type, e.g. "T") through the node's type-parameter map to its
// concrete instantiation, following chained mappings.
func traceGenericOrigin(node TrackerNodeInterface, typeName string) string {
	typeParams := node.GetTypeParamMap()
	if len(typeParams) == 0 || typeName == "" {
		return ""
	}
	origin := typeName
	// Each step reads another parameter, so a walk longer than the map is a
	// cycle (`T` given as `T` by a method that forwards its own parameter): the
	// type is not known there (issue #1165).
	for range len(typeParams) + 1 {
		next := typeParams[origin]
		if next == "" {
			if origin == typeName {
				return ""
			}
			return origin
		}
		origin = next
	}
	return ""
}

func (b *BasePatternMatcher) extractMethodFromFunctionNameWithConfig(funcName string, config *MethodExtractionConfig) string {
	method, _ := b.methodFromFunctionName(funcName, config)
	return method
}

// methodFromFunctionName additionally reports whether a mapping word actually
// matched. A false report means the returned method is config.DefaultMethod
// (or empty) — a fallback, not evidence from the name — so callers can leave
// the route non-explicit and let method-dispatch splitting refine it.
func (b *BasePatternMatcher) methodFromFunctionName(funcName string, config *MethodExtractionConfig) (string, bool) {
	if funcName == "" {
		return "", false
	}

	// Use default config if none provided
	if config == nil {
		config = DefaultMethodExtractionConfig()
	}

	// Split the identifier into words at camelCase boundaries and
	// non-letter separators so a pattern only ever matches a whole word:
	// "deleteWidget" is [delete widget], and the "get" inside "widget" must
	// not match. The old substring checks lowercased the name first, which
	// erased the camel boundary and let GET (checked first) claim any name
	// containing those three letters.
	words := splitNameWords(funcName)
	if !config.CaseSensitive {
		for i, w := range words {
			words[i] = strings.ToLower(w)
		}
	}

	// Sort mappings by priority (highest first)
	mappings := make([]MethodMapping, len(config.MethodMappings))
	copy(mappings, config.MethodMappings)

	// Simple bubble sort by priority (descending)
	for i := 0; i < len(mappings)-1; i++ {
		for j := 0; j < len(mappings)-i-1; j++ {
			if mappings[j].Priority < mappings[j+1].Priority {
				mappings[j], mappings[j+1] = mappings[j+1], mappings[j]
			}
		}
	}

	patternWord := func(pattern string) string {
		if !config.CaseSensitive {
			return strings.ToLower(pattern)
		}
		return pattern
	}

	// Check the leading word first if enabled ("deleteUser" → DELETE).
	if config.UsePrefix && len(words) > 0 {
		for _, mapping := range mappings {
			for _, pattern := range mapping.Patterns {
				if words[0] == patternWord(pattern) {
					return mapping.Method, true
				}
			}
		}
	}

	// Then any whole word if enabled ("handleUserDelete" → DELETE).
	if config.UseContains {
		for _, mapping := range mappings {
			for _, pattern := range mapping.Patterns {
				p := patternWord(pattern)
				for _, w := range words {
					if w == p {
						return mapping.Method, true
					}
				}
			}
		}
	}

	return config.DefaultMethod, false
}

// splitNameWords splits an identifier into words at non-letter separators
// and camelCase boundaries: "handleHTTPDelete" → [handle HTTP Delete],
// "delete_widget" → [delete widget]. An uppercase run followed by a
// lowercase letter starts a new word (the "HTTPServer" → HTTP+Server rule).
func splitNameWords(name string) []string {
	var words []string
	var cur []rune
	runes := []rune(name)
	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = nil
		}
	}
	for i, r := range runes {
		if !unicode.IsLetter(r) {
			flush()
			continue
		}
		if len(cur) > 0 && unicode.IsUpper(r) {
			prev := cur[len(cur)-1]
			if unicode.IsLower(prev) ||
				(unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return words
}

// verbsAt returns the verbs the pattern reads from edge's verb argument, as the
// invocation node belongs to bound it, or nil. MethodFromArg reads a list
// (verbsFromArg), falling back to the one-verb read when the list does not
// resolve: a stdlib constant like `http.MethodGet` carries its value on the
// argument but is no project constant. The implicit MethodArgIndex reads one
// verb. It is the single
// read behind both the route's method and IsVerbModifier, so a chain is never
// suppressed for a verb its head did not take.
func (r *RoutePatternMatcherImpl) verbsAt(edge *metadata.CallGraphEdge, node TrackerNodeInterface) []string {
	p := r.pattern
	if p.MethodArgIndex < 0 || p.MethodArgIndex >= len(edge.Args) {
		return nil
	}
	if p.MethodArgVariadic {
		var verbs []string
		for i := p.MethodArgIndex; i < len(edge.Args); i++ {
			for _, verb := range r.variadicVerbs(edge, node, i) {
				if !slices.Contains(verbs, verb) {
					verbs = append(verbs, verb)
				}
			}
		}
		if len(verbs) == 0 {
			return r.packageListVerbs(edge)
		}
		return verbs
	}
	arg, _ := r.verbArgAt(edge, node, p.MethodArgIndex)
	if p.MethodFromArg {
		if verbs := r.verbsFromArg(arg); verbs != nil {
			return verbs
		}
	}
	if v := r.singleVerbFromArg(arg); v != "" {
		return []string{v}
	}
	return nil
}

// variadicVerbs returns the verbs the argument at index of a variadic verb list
// names: its own, or, for a slice spread into the list (`Methods(verbs...)`),
// all it holds. A helper's variadic parameter is such a slice, and holds what
// its caller lists there, one argument each.
func (r *RoutePatternMatcherImpl) variadicVerbs(edge *metadata.CallGraphEdge, node TrackerNodeInterface, index int) []string {
	arg, at := r.verbArgAt(edge, node, index)
	if arg == nil {
		return nil
	}
	if arg.GetKind() == metadata.KindCompositeLit || isSliceArg(arg) {
		return r.verbsFromArg(arg)
	}
	var verbs []string
	if v := r.singleVerbFromArg(arg); v != "" {
		verbs = append(verbs, v)
	}
	if edge.Args[index] != spreadArgOf(edge) || at == nil || at.GetEdge() == nil || at.GetEdge() == edge {
		return verbs
	}
	listed := at.GetEdge().Args
	first := slices.IndexFunc(listed, func(a *metadata.CallArgument) bool {
		return a != nil && a.Position == arg.Position && a.ID() == arg.ID()
	})
	if first < 0 {
		return verbs
	}
	for _, a := range listed[first+1:] {
		resolved, _ := resolveArgThroughParams(a, at)
		if v := r.singleVerbFromArg(resolved); v != "" {
			verbs = append(verbs, v)
		}
	}
	return verbs
}

// verbArgAt returns the argument at index, which a registration carries its
// verb, or one of them, in, as the
// caller passed it at this invocation, and the node it was passed at.
//
// A registration inside a helper receives its verb as a parameter —
// `func reg(r *mux.Router, m string) { r.Methods(m)… }` — and the parameter
// itself names no verb, so the route fell to the POST default whatever the
// caller wrote (issue #694). The value is the caller's argument, bound on the
// invocation's ParamArgMap: resolveArgThroughParams follows it hop by hop,
// per call site, so `reg(r, "PUT")` and `reg(r, "PATCH")` each document their
// own verb. It is the path argument's resolution applied to the verb.
//
// The implicit MethodArgIndex defaults to 0, which on a verb-less pattern is
// the path or the handler; that argument is not a verb and is returned as it
// is, so its own resolution stays where it already happens.
func (r *RoutePatternMatcherImpl) verbArgAt(edge *metadata.CallGraphEdge, node TrackerNodeInterface, index int) (*metadata.CallArgument, TrackerNodeInterface) {
	p := r.pattern
	arg := edge.Args[index]
	if (p.PathFromArg && index == p.PathArgIndex) ||
		(p.HandlerFromArg && index == p.HandlerArgIndex) {
		return arg, node
	}
	resolved, at := resolveArgThroughParams(arg, node)
	// The argument is looked up in the frame it resolved in: a list a caller
	// passes into a registration helper is that caller's variable, not
	// whatever the helper's own scope holds under the same name.
	scope := edge
	if at != nil && at.GetEdge() != nil {
		scope = at.GetEdge()
	}
	for resolved != nil && resolved.GetKind() == metadata.KindParen && resolved.X != nil {
		resolved = resolved.X
	}
	return r.listBehindVariable(resolved, scope), at
}

// isSliceArg reports whether the argument's type is a slice, read from the
// structured type rather than the rendered string. A named slice type
// (`type Methods []string`) is a slice by its declaration: the declaring type's
// Target is the underlying type, which metadata records as a fact.
func isSliceArg(a *metadata.CallArgument) bool {
	t := a.TypeRef()
	if t == nil {
		return false
	}
	if t.Kind == typemodel.KindSlice {
		return true
	}
	if t.Kind != typemodel.KindNamed || a.Meta == nil {
		return false
	}
	decl := findType(a.Meta, t.Pkg, t.Name)
	if decl == nil {
		return false
	}
	under := a.Meta.TypeRefOf(decl.Target)
	return under != nil && under.Kind == typemodel.KindSlice
}

// listBehindVariable follows a variable naming a verb list to the composite
// literal it was assigned (`methods := []string{...}; e.Match(methods, …)`),
// when the variable has one assignment in scope. Anything else is returned as
// it was; with several assignments the value in effect is not knowable here.
func (r *RoutePatternMatcherImpl) listBehindVariable(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) *metadata.CallArgument {
	if arg == nil || arg.GetKind() != metadata.KindIdent {
		return arg
	}
	assigns := assignmentsAt(r.contextProvider, edge, arg.GetName())
	if len(assigns) != 1 || assigns[0].Value.GetKind() != metadata.KindCompositeLit {
		return arg
	}
	// `methods[0] = "PUT"` is its own assignment, so the one initializer is
	// not proof the elements are unchanged.
	if r.elementWritten(edge, arg.GetName()) {
		return arg
	}
	rhs := assigns[0].Value
	return &rhs
}

// elementWritten reports whether the variable has an indexed write
// (`name[i] = …`) in scope. The write is recorded under a key rendered from the
// slice's type (`[]string[0]`), not its name, so the variable is read from the
// assignment's left-hand side.
func (r *RoutePatternMatcherImpl) elementWritten(edge *metadata.CallGraphEdge, name string) bool {
	writes := func(m map[string][]metadata.Assignment) bool {
		for _, as := range m {
			for i := range as {
				lhs := as[i].Lhs
				if lhs.GetKind() == metadata.KindIndex && lhs.X != nil && lhs.X.GetName() == name {
					return true
				}
			}
		}
		return false
	}
	if edge == nil {
		return false
	}
	if writes(edge.AssignmentMap) {
		return true
	}
	if impl, ok := r.contextProvider.(*ContextProviderImpl); ok {
		return writes(callerAssignmentMap(impl, edge, name))
	}
	return false
}

// singleVerbFromArg reads the one HTTP verb an argument names, or "". It is
// the read behind the implicit MethodArgIndex: the argument's literal value,
// its rendering, then a constant this project declares (`const verbDel =
// "DELETE"`). A value that is not a verb — or not statically known, like
// `os.Getenv("M")` — names none, and the route keeps its default (golden
// rule #7).
func (r *RoutePatternMatcherImpl) singleVerbFromArg(arg *metadata.CallArgument) string {
	if arg == nil {
		return ""
	}
	candidates := [2]string{arg.GetValue()}
	if candidates[0] != "" {
		candidates[1] = r.contextProvider.GetArgumentInfo(arg)
	}
	for _, c := range candidates {
		if v := strings.Trim(c, "\"'"); v != "" && r.isValidHTTPMethod(v) {
			return strings.ToUpper(v)
		}
	}
	if v, ok := r.contextProvider.ConstantValue(arg); ok {
		if v = strings.Trim(v, "\"'"); v != "" && r.isValidHTTPMethod(v) {
			return strings.ToUpper(v)
		}
	}
	return ""
}

// namesOnlyUnservableVerbs reports whether a one-call registration names its
// verb as an argument whose known value holds no verb an OpenAPI path item can
// carry: gin's `Handle("PROPFIND", "/*path", h)` for a WebDAV route (issue
// #766). The router serves that verb and nothing else, so the POST default
// would document an operation that does not exist (golden rule #7); the honest
// result is no operation. Only a value the analysis knows qualifies — a literal
// or a project constant, through the caller's argument when a helper forwards
// it. `http.MethodGet` (a package not analysed) or `os.Getenv("M")` is unknown,
// not unservable, and keeps the default.
//
// It is limited to a pattern that declares its verb argument (MethodFromArg)
// and names verb, path and handler in one call. The implicit MethodArgIndex
// defaults to 0, so a custom `Register("routeName", "/x", h)` would otherwise
// have its route name judged as a verb and lose a route the POST default used
// to document. A chain that splits them (mux `Methods(m).Path(p)`) composes the route
// across calls, and withdrawing it there is the chain's decision, not this
// read's. A list in which any element is a real verb is left to verbsFromArg.
func (r *RoutePatternMatcherImpl) namesOnlyUnservableVerbs(edge *metadata.CallGraphEdge, node TrackerNodeInterface) bool {
	p := r.pattern
	if edge == nil || !p.MethodFromArg || !p.PathFromArg || !p.HandlerFromArg ||
		p.MethodFromCall || p.MethodFromHandler || p.MethodFromPath {
		return false
	}
	if p.MethodArgIndex < 0 || p.MethodArgIndex >= len(edge.Args) ||
		p.MethodArgIndex == p.PathArgIndex || p.MethodArgIndex == p.HandlerArgIndex {
		return false
	}
	verbArg, _ := r.verbArgAt(edge, node, p.MethodArgIndex)
	if verbArg != nil && verbArg.GetKind() == metadata.KindCompositeLit {
		verbs, known := r.verbsFromList(verbArg)
		if !known {
			// A list with an element nobody can read: the route is served,
			// for verbs unknown here. POST would be a guess presented as an
			// explicit verb (golden rule #7), so no operation is documented.
			return true
		}
		// An empty list serves no verb at all, so it is withdrawn too.
		return len(verbs) == 0
	}
	if verbArg != nil && isSliceArg(verbArg) {
		// A list held in a variable or returned by a call, unresolved: same.
		return true
	}
	raw, ok := r.contextProvider.ConstantValue(verbArg)
	if !ok {
		return false
	}
	named := false
	for _, part := range strings.Split(raw, ",") {
		verb := strings.TrimSpace(strings.Trim(part, "\"'"))
		if verb == "" {
			continue
		}
		if r.isValidHTTPMethod(verb) {
			return false
		}
		named = true
	}
	return named
}

// unservableHTTPMethods lists real HTTP extension methods (WebDAV, versioning,
// ACL, CalDAV, SEARCH, ordering, binding) that OpenAPI 3.1 has no path-item
// operation slot for. They are recognised as valid verb tokens so a mixed
// verb list like "GET,PROPFIND" can drop them without discarding "GET"
// (issue #775); arbitrary words are still rejected as not understood.
var unservableHTTPMethods = map[string]bool{
	"PROPFIND":         true,
	"PROPPATCH":        true,
	"MKCOL":            true,
	"COPY":             true,
	"MOVE":             true,
	"LOCK":             true,
	"UNLOCK":           true,
	"REPORT":           true,
	"CHECKOUT":         true,
	"CHECKIN":          true,
	"UNCHECKOUT":       true,
	"MKWORKSPACE":      true,
	"VERSION-CONTROL":  true,
	"UPDATE":           true,
	"LABEL":            true,
	"MERGE":            true,
	"BASELINE-CONTROL": true,
	"MKACTIVITY":       true,
	"ORDERPATCH":       true,
	"ACL":              true,
	"SEARCH":           true,
	"MKCALENDAR":       true,
	"BIND":             true,
	"UNBIND":           true,
	"REBIND":           true,
}

func isUnservableHTTPMethod(method string) bool {
	return unservableHTTPMethods[strings.ToUpper(method)]
}

// verbsFromArg reads the HTTP verbs an argument names, in order, or nil.
//
// A registrar can name several in one call — gitea's `Methods("GET,POST", …)`
// registers both — so the result is a list. Every element has to be a real verb:
// a value that is only partly verb-like ("GET,everything") says the argument was
// not understood, and inventing a route from half of it would be worse than
// leaving the route with its default (golden rule #7). Known HTTP methods that
// OpenAPI has no operation slot for (WebDAV/extension methods such as PROPFIND,
// issue #775) are skipped without discarding the servable verbs beside them; a
// list naming only unservable verbs returns nil.
//
// The value may be a literal or a constant this project declares
// (`http.MethodGet` is not resolvable — that package is not analysed — and a
// pattern relying on it keeps the older single-verb fallback path).
func (r *RoutePatternMatcherImpl) verbsFromArg(arg *metadata.CallArgument) []string {
	if arg == nil {
		return nil
	}
	if arg.GetKind() == metadata.KindCompositeLit {
		verbs, _ := r.verbsFromList(arg)
		return verbs
	}
	raw, ok := r.contextProvider.ConstantValue(arg)
	if !ok || raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	methods := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		verb := strings.ToUpper(strings.TrimSpace(strings.Trim(part, "\"'")))
		if verb == "" {
			return nil
		}
		if !r.isValidHTTPMethod(verb) {
			if isUnservableHTTPMethod(verb) {
				continue
			}
			return nil
		}
		if !seen[verb] {
			seen[verb] = true
			methods = append(methods, verb)
		}
	}
	if len(methods) == 0 {
		return nil
	}
	return methods
}

// verbsFromList reads the verbs of a `[]string{...}` literal, in order and
// deduplicated (echo's `Match([]string{http.MethodGet, "POST"}, path, h)`,
// issue #772). Each element is read like a single verb argument: a literal, a
// carried stdlib constant value or a project constant. An element whose value
// is known but names no verb an OpenAPI path item can hold ("PROPFIND") is
// skipped, so a mixed list documents the servable verbs only. An element that
// is not statically known (`os.Getenv("M")`, a parameter) makes the whole list
// unknown: known is false and no verbs are returned, since a partial list
// would pass a guess off as explicit (golden rule #7). known with no verbs
// means the list named only unservable verbs.
func (r *RoutePatternMatcherImpl) verbsFromList(arg *metadata.CallArgument) (verbs []string, known bool) {
	if arg == nil || arg.GetKind() != metadata.KindCompositeLit {
		return nil, false
	}
	elems, ok := orderedElements(arg.Args)
	if !ok {
		return nil, false
	}
	for _, el := range elems {
		if v := r.singleVerbFromArg(el); v != "" {
			if !slices.Contains(verbs, v) {
				verbs = append(verbs, v)
			}
			continue
		}
		if v, ok := r.contextProvider.ConstantValue(el); ok && strings.Trim(v, "\"'") != "" {
			continue
		}
		return nil, false
	}
	return verbs, true
}

// orderedElements returns a literal's element values in runtime index order.
// A keyed element (`[]string{1: "PUT", 0: "GET"}`) carries its value in Fun and
// its index in X, read with Go integer-literal syntax (0x1, 0b1, 1_0); keys that
// are not integer literals leave the order unknown.
// An unkeyed literal is returned as it is.
func orderedElements(elts []*metadata.CallArgument) ([]*metadata.CallArgument, bool) {
	keyed := false
	for _, el := range elts {
		if el != nil && el.GetKind() == metadata.KindKeyValue {
			keyed = true
			break
		}
	}
	if !keyed {
		return elts, true
	}
	type slot struct {
		idx int
		val *metadata.CallArgument
	}
	slots := make([]slot, 0, len(elts))
	next := 0
	for _, el := range elts {
		val := el
		if el != nil && el.GetKind() == metadata.KindKeyValue {
			if el.X == nil || el.Fun == nil {
				return nil, false
			}
			n64, err := strconv.ParseInt(strings.TrimSpace(el.X.GetValue()), 0, 32)
			if err != nil || n64 < 0 {
				return nil, false
			}
			next, val = int(n64), el.Fun
		}
		slots = append(slots, slot{next, val})
		next++
	}
	sort.SliceStable(slots, func(i, j int) bool { return slots[i].idx < slots[j].idx })
	out := make([]*metadata.CallArgument, len(slots))
	for i, sl := range slots {
		out[i] = sl.val
	}
	return out, true
}

// handlerArgValue returns the value a handler argument really names, looking
// through a type conversion.
//
// `r.Get("/x", http.HandlerFunc(listItems))` passes a conversion, and taking it at
// face value documented the operation as `net/http.HandlerFunc` with no body —
// the conversion names a type, and a type has no doc comment, no request and no
// responses. The handler is what was converted (issue #221).
//
// Only a conversion wrapping something that can BE a handler is peeled: an ident,
// a selector (`pkg.Handler`, `h.ServeHTTP`) or a literal function. Anything else
// stays as it is, since for a non-handler argument the conversion's own type is
// usually the answer (a `[]byte(body)` request body, for instance).
// handlerArgIndex locates the handler argument of a registration call, or
// reports false when this pattern does not read one or the call is too short.
// It is the single place the variadic-chain shape is resolved, so the route's
// identity, its verb-from-handler-name and its details all read the same
// argument (issue #386).
func (r *RoutePatternMatcherImpl) handlerArgIndex(edge *metadata.CallGraphEdge) (int, bool) {
	if !r.pattern.HandlerFromArg || edge == nil {
		return 0, false
	}
	return r.pattern.HandlerArgIndexFor(len(edge.Args))
}

// spreadHandlerArg returns the handler argument of a registration and the node
// it resolves from. On a variadic registrar whose chain is SPREAD into it —
// `c.r.Get(c.pattern, append(c.h, h...)...)` — the argument at the handler
// position is the whole chain, and the handler is its last element
// (lastSpreadElement), which may be written in the caller's frame: the node
// returned is then that frame, so the parameter and closure hops that follow
// read the scope the element is written in (issue #612).
//
// The same goes for one written in front of a chain, where a function of the
// module may have been handed another value in its place (handedInFront).
//
// Anything it cannot read stays as it was: the argument as written, at node. An
// argument known to be overwritten, and not with what, is an empty one. So is a
// parameter of the function when the end of it is not known: its binding is the
// first handler passed for it (ParamArgMap), at this hop or one further out, a
// middleware as a rule.
func (r *RoutePatternMatcherImpl) spreadHandlerArg(edge *metadata.CallGraphEdge, hi int, node TrackerNodeInterface) (*metadata.CallArgument, TrackerNodeInterface) {
	arg := edge.Args[hi]
	if node == nil {
		return arg, node
	}
	known := func(elem *metadata.CallArgument, at TrackerNodeInterface) (*metadata.CallArgument, TrackerNodeInterface) {
		if elem == nil {
			return metadata.NewCallArgument(edge.Callee.Meta), node
		}
		return elem, at
	}
	if !r.pattern.HandlerArgFromEnd || spreadArgOf(edge) != arg {
		return known(handedInFront(r.contextProvider, edge, arg), node)
	}
	// A chain the function was itself passed as a slice is written further out.
	// A wrapper's call can have its own handler in front of the slice, and
	// registers that one when the slice is empty.
	headed := hi > r.pattern.HandlerArgIndex
	frameOf := func(site TrackerNodeInterface) TrackerNodeInterface {
		frame, _ := invocationFrameOf(site)
		return frame
	}
	at, empty := chainSiteOf(r.contextProvider, node, frameOf, chainView{part: headed}, 0)
	if empty && headed {
		return known(handedInFront(r.contextProvider, edge, edge.Args[hi-1]), node)
	}
	elem, outer := lastSpreadElement(r.contextProvider, at.node.GetEdge(), at.inv, at.view)
	switch {
	case elem == nil:
		if frame := frameOf(node); frame != nil && bindsParam(passedName(arg), frame.GetEdge()) {
			return known(nil, node)
		}
		return arg, node
	case outer:
		return elem, at.frame
	}
	return known(handedElement(r.contextProvider, elem, at.node, frameOf))
}

// bindsParam reports whether arg names a parameter of the function inv invokes,
// one inv binds a value to.
func bindsParam(arg *metadata.CallArgument, inv *metadata.CallGraphEdge) bool {
	if !namesParam(arg, inv.Callee) {
		return false
	}
	_, ok := inv.ParamArgMap[arg.GetName()]
	return ok
}

// invocationFrameOf returns the node that invoked the function node's call is
// written in, with that invocation, or nils when no ancestor is one.
func invocationFrameOf(node TrackerNodeInterface) (TrackerNodeInterface, *metadata.CallGraphEdge) {
	edge := node.GetEdge()
	if edge == nil {
		return nil, nil
	}
	frame := enclosingFrame(node, edge.Caller.BaseID(), false)
	if frame == nil {
		return nil, nil
	}
	return frame, frame.GetEdge()
}

func handlerArgValue(arg *metadata.CallArgument) *metadata.CallArgument {
	// Bounded because the peel is driven by the code's own nesting: a chain
	// deeper than this is not a wiring style, and a bound keeps a cyclic or
	// pathological argument tree from spinning here.
	for i := 0; i < maxHandlerUnwraps && arg != nil; i++ {
		switch arg.GetKind() {
		case metadata.KindTypeConversion:
			inner := convertedHandler(arg)
			if inner == nil {
				return arg
			}
			arg = inner
		case metadata.KindCall:
			inner := wrappedHandler(arg)
			if inner == nil {
				return arg
			}
			arg = inner
		default:
			return arg
		}
	}
	return arg
}

// maxHandlerUnwraps bounds how many wrapper layers handlerArgValue peels.
const maxHandlerUnwraps = 8

// convertedHandler returns what a type conversion converts, when that is
// something that can BE a handler. Anything else stays as it is, since for a
// non-handler argument the conversion's own type is usually the answer (a
// `[]byte(body)` request body, for instance).
func convertedHandler(arg *metadata.CallArgument) *metadata.CallArgument {
	if arg == nil || len(arg.Args) != 1 {
		return nil
	}
	switch inner := arg.Args[0]; inner.GetKind() {
	case metadata.KindIdent, metadata.KindSelector, metadata.KindFuncLit:
		return inner
	default:
		return nil
	}
}

// wrappedHandler returns the handler a middleware call wraps, or nil when the
// call is not wrapping one (issue #364).
//
// `mux.Handle(p, withLogging(http.HandlerFunc(getItem)))` passes a CALL at the
// handler position, and taking it at face value documents the operation as the
// MIDDLEWARE: its name becomes the operationId, its doc comment the summary, its
// header reads the parameters, and the handler's own request body and responses
// are missing entirely.
//
// What identifies a wrapper is the shape at this position, not the framework: a
// call one of whose arguments is itself a handler — an ident or selector naming a
// function apispec knows, a function literal, or a conversion of one. That covers
// `func(http.Handler) http.Handler`, `func(http.HandlerFunc) http.HandlerFunc` and
// every framework's equivalent, plus adapters (`gin.WrapH(mw(h))`), because the
// caller peels repeatedly.
//
// Two shapes deliberately do not peel:
//
//   - a handler FACTORY (`h.Create()`) — no argument is a handler, so the call
//     itself remains the answer, which is what issue #221's factory support needs;
//   - a call with SEVERAL handler-shaped arguments — which of them serves the
//     route is genuinely ambiguous, and today's behaviour with a warning-free
//     wrong answer is better than a guess (golden rule #7).
func wrappedHandler(call *metadata.CallArgument) *metadata.CallArgument {
	return wrappedHandlerDepth(call, 0)
}

func wrappedHandlerDepth(call *metadata.CallArgument, depth int) *metadata.CallArgument {
	if call == nil || len(call.Args) == 0 || depth >= maxHandlerUnwraps {
		return nil
	}
	// The callee's own shape settles the plain-ident case: `withTiming(getItem)`
	// carries no conversion to say which argument is the handler, so the wrapper
	// has to identify itself — a function that takes and returns the same type is
	// a middleware in any framework.
	shaped := middlewareShaped(call)
	var found *metadata.CallArgument
	for _, arg := range call.Args {
		candidate := arg
		switch arg.GetKind() {
		case metadata.KindTypeConversion:
			// A conversion of a function AT the handler position is the handler,
			// whatever the enclosing call is — `http.HandlerFunc(h)` says so
			// outright. This is what carries the adapters whose own signature is
			// not middleware-shaped (`gin.WrapH`, `echo.WrapHandler`).
			inner := convertedHandler(arg)
			if inner == nil || !namesAFunction(inner) {
				continue
			}
			candidate = inner
		case metadata.KindCall:
			// A nested wrapper (`withAuth(withLogging(http.HandlerFunc(h)))`):
			// the argument is itself wrapping a handler, so it is the handler for
			// this level. The caller peels it on the next pass.
			if wrappedHandlerDepth(arg, depth+1) == nil {
				continue
			}
		default:
			if !shaped || !namesAFunction(candidate) {
				continue
			}
		}
		if found != nil {
			return nil // ambiguous: more than one handler-shaped argument
		}
		found = candidate
	}
	return found
}

// wrappedParam returns the parameter a middleware call wraps, or nil when the
// call wraps none that is known to hold a handler:
//
//	func plainWrap(r chi.Router, p string, h http.HandlerFunc) { r.Post(p, wrapped(h)) }
//
// wrappedHandler peels an argument that names a function, which a parameter does
// not (issue #874). What says that h is the handler is the argument its caller
// passed, so that is asked here, where the call's frame is known. The parameter
// itself is returned, and resolveHandlerArg follows it on its next pass.
//
// The arguments are judged as wrappedHandlerDepth judges them, and more than one
// that could be the handler is as ambiguous here as it is there.
func wrappedParam(cp ContextProvider, call *metadata.CallArgument, node TrackerNodeInterface, depth int) *metadata.CallArgument {
	if call == nil || call.GetKind() != metadata.KindCall || depth >= maxHandlerUnwraps {
		return nil
	}
	shaped := middlewareShaped(call)
	var found *metadata.CallArgument
	for _, arg := range call.Args {
		candidate := arg
		switch arg.GetKind() {
		case metadata.KindTypeConversion:
			candidate = convertedHandler(arg)
		case metadata.KindCall:
			if wrappedHandlerDepth(arg, depth+1) != nil {
				return nil // a function is wrapped beside whatever else there is
			}
			candidate = wrappedParam(cp, arg, node, depth+1)
		default:
			if !shaped {
				continue
			}
		}
		if namesAFunction(candidate) {
			return nil
		}
		if !paramHoldsHandler(cp, candidate, node, depth) {
			continue
		}
		if found != nil {
			return nil
		}
		found = candidate
	}
	return found
}

// paramHoldsHandler reports whether arg is a parameter whose caller passed a
// handler that is known: a function, a closure, inline or in a local of the
// caller's, or a middleware call around one of these.
func paramHoldsHandler(cp ContextProvider, arg *metadata.CallArgument, node TrackerNodeInterface, depth int) bool {
	if arg == nil || !arg.Param {
		return false
	}
	held, heldNode := arg, node
	for hop := 0; hop < paramHopLimit; hop++ {
		// The value role: a parameter the function overwrites no longer holds
		// what the caller passed.
		held, heldNode = paramViaParent(held, heldNode, true)
		if held == nil {
			return false
		}
		held = handlerArgValue(held)
		if namesAFunction(held) || closureAt(cp, heldNode, held) != nil ||
			wrappedParam(cp, held, heldNode, depth+1) != nil {
			return true
		}
	}
	return false
}

// middlewareShaped reports whether a call's callee takes and returns the same
// type — the middleware shape in every framework (`func(http.Handler)
// http.Handler`, `func(echo.HandlerFunc) echo.HandlerFunc`, and a
// `Chain.Then(http.Handler) http.Handler` helper alike).
//
// It exists to tell a middleware from an ADAPTER that also takes a function:
// `HandleRequest(handleCreateUser)` turns a `func(Req) (Resp, error)` into an
// http.HandlerFunc, so the function it is given is business logic reached
// through the adapter, not the HTTP handler the route registers — and the
// operation is the adapter instantiation, which is what apispec documents today
// (testdata/generic). Peeling it would rename those operations, which is a
// separate decision from this one (issue #367).
//
// Compared as structured type refs, not as rendered strings (golden rule #2):
// the parameter records its type as WRITTEN (`Handler`) while the result records
// it RESOLVED (`http.Handler`), so the names are what must match, and a package
// is compared only when both refs carry one.
func middlewareShaped(call *metadata.CallArgument) bool {
	fn := calleeFunctionOf(call)
	if fn == nil || len(fn.Signature.Args) != 1 || call.Meta == nil {
		return false
	}
	meta := call.Meta
	param := baseTypeRef(meta.TypeRefOf(fn.Signature.Args[0].Type))
	result := baseTypeRef(meta.TypeRefOf(fn.Signature.ResolvedType))
	if param == nil || result == nil || param.Name == "" {
		return false
	}
	if param.Pkg != "" && result.Pkg != "" && param.Pkg != result.Pkg {
		return false
	}
	return param.Name == result.Name
}

// baseTypeRef unwraps pointers, so a `*Handler` parameter and a `Handler` result
// are the same type for this comparison.
func baseTypeRef(ref *typemodel.TypeRef) *typemodel.TypeRef {
	for ref != nil && ref.Kind == typemodel.KindPointer && ref.Elem != nil {
		ref = ref.Elem
	}
	return ref
}

// calleeFunctionOf resolves the function a call invokes, by its own edge when the
// call graph recorded one, else by the name its Fun carries.
func calleeFunctionOf(call *metadata.CallArgument) *metadata.Function {
	if call == nil || call.Meta == nil {
		return nil
	}
	meta := call.Meta
	if call.Edge != nil {
		pkg := meta.StringPool.GetString(call.Edge.Callee.Pkg)
		name := meta.StringPool.GetString(call.Edge.Callee.Name)
		recv := strings.TrimPrefix(meta.StringPool.GetString(call.Edge.Callee.RecvType), "*")
		recv = strings.TrimPrefix(recv, pkg+".")
		if fn := findFunctionByName(meta, pkg, name); fn != nil {
			return fn
		}
		if m := findMethodByName(meta, pkg, recv, name); m != nil {
			return &metadata.Function{Name: m.Name, Signature: m.Signature}
		}
		return nil
	}
	fun := call.Fun
	if fun == nil {
		return nil
	}
	recv := ""
	if fun.GetKind() == metadata.KindSelector && fun.Sel != nil {
		if fun.X != nil {
			recv = strings.TrimPrefix(fun.X.GetType(), "*")
		}
		fun = fun.Sel
	}
	pkg, name := fun.GetPkg(), fun.GetName()
	if f := findFunctionByName(meta, pkg, name); f != nil {
		return f
	}
	// A wrapper reached as a METHOD with no recorded edge — `chain.Then(h)`,
	// the alice-style helper. Without this it resolves to nothing, so its
	// middleware shape is unknown and a plain-ident handler is not peeled.
	recv = strings.TrimPrefix(recv, pkg+".")
	if m := findMethodByName(meta, pkg, recv, name); m != nil {
		return &metadata.Function{Name: m.Name, Signature: m.Signature}
	}
	return nil
}

// namesAFunction reports whether an argument refers to a function body — a
// function literal, or an ident/selector that resolves to a declared function or
// method. It is what keeps wrappedHandler from peeling an ordinary argument: in
// `h.Create(db)` the `db` ident names a value, not a function, so the factory
// call stays the handler.
func namesAFunction(arg *metadata.CallArgument) bool {
	if namesVariable(arg) {
		return false // whatever function shares its name (issue #874)
	}
	if arg == nil {
		return false
	}
	if arg.GetKind() == metadata.KindFuncLit {
		return true
	}
	meta := arg.Meta
	if meta == nil {
		return false
	}
	switch arg.GetKind() {
	case metadata.KindIdent:
		return findFunctionByName(meta, arg.GetPkg(), arg.GetName()) != nil
	case metadata.KindSelector:
		if arg.Sel == nil {
			return false
		}
		pkg, name := arg.Sel.GetPkg(), arg.Sel.GetName()
		if findFunctionByName(meta, pkg, name) != nil {
			return true
		}
		recv := ""
		if arg.X != nil {
			recv = strings.TrimPrefix(arg.X.GetType(), "*")
			recv = strings.TrimPrefix(recv, pkg+".")
		}
		return findMethodByName(meta, pkg, recv, name) != nil
	}
	return false
}
