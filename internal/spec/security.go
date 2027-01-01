// Copyright 2026 Ehab Terra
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
	"log"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// MiddlewareRef is the resolved identity of a single middleware value applied
// to a router/route (the function, method, or constructor used as middleware).
// It is what SecurityMapping matches against, and what the diagnostics list
// reports for unresolved middleware.
type MiddlewareRef struct {
	FunctionName string `json:"functionName"` // e.g. "authMiddleware", "New", "Timeout"
	Pkg          string `json:"pkg"`          // e.g. "app/handler", "github.com/golang-jwt/..."
	RecvType     string `json:"recvType"`     // receiver type for method values (e.g. "Handler"); empty otherwise
	Position     string `json:"position"`     // source position, for diagnostics

	// ConfigCall is the constructor call the middleware came from, when it came
	// from one, kept so a mapping can read the middleware's own configuration —
	// where an apiKey credential travels, which is knowable only at the call
	// site and wrong at the library default for every project that configures
	// it (issue #370).
	//
	// A single pointer rather than the argument slice on purpose: MiddlewareRef
	// is exported and returned to library consumers, and a slice field would
	// make the struct non-comparable. It is not part of the identity — two
	// constructions differing only here are the same middleware — and is
	// excluded from the diagnostics rendering.
	ConfigCall *metadata.CallArgument `json:"-"`

	// Alts is set on a ref that stands for a VARIABLE holding more than one
	// middleware where it is read (`mw := jwtAuth(); if x { mw = rateLimit() }`),
	// instead of one identity. The extractor settles it: the candidates that
	// document the same security are all the variable can be, the rest leave the
	// operation with no security of its own (golden rule #7).
	//
	// A pointer for the reason ConfigCall is one, and not part of the identity.
	Alts *MiddlewareAlternatives `json:"-"`

	// Opaque marks an identity with no function behind it: a parameter nothing
	// in the function writes, or a func literal held in a variable. The name and
	// package stay for a mapping to match, but there is no body of that name to
	// look through or read auth signals from, whatever package function it is
	// spelled like.
	Opaque bool `json:"-"`

	// through names the variables the value was copied through before the one
	// that holds it here. A mapping on one of those names decides the variable
	// itself, so it decides a copy of it too.
	through *copiedThrough

	literal string
	inline  bool
}

// copiedThrough is a chain of variables a value was copied through, the one
// nearest to the value first.
type copiedThrough struct {
	names []MiddlewareRef
}

// then returns the chain with one more variable at its end. The receiver is
// shared by every ref the variable gives, so it is not changed.
func (c *copiedThrough) then(name MiddlewareRef) *copiedThrough {
	if c == nil {
		return &copiedThrough{names: []MiddlewareRef{name}}
	}
	return &copiedThrough{names: append(slices.Clone(c.names), name)}
}

// byName is the ref of a variable that only a mapping on its own name decides.
func (r MiddlewareRef) byName() MiddlewareRef {
	return MiddlewareRef{FunctionName: r.FunctionName, Pkg: r.Pkg, Position: r.Position, Alts: &MiddlewareAlternatives{ByName: true}}
}

// MiddlewareAlternatives are the middleware a variable may hold where it is
// read as middleware.
type MiddlewareAlternatives struct {
	// Refs are the candidates that could be read.
	Refs []MiddlewareRef
	// Undecided reports that the variable cannot be settled to those Refs: one
	// of its values cannot be read, or its incoming value, its address or a
	// goto means a write is missing from them.
	Undecided bool
	// ByName marks the ref of a variable a mapping settled by its own name:
	// only mappings that name a function apply to it (see matchesRef).
	ByName bool
	// Unreadable reports that a value the variable may hold could not be read at
	// all: an element of a list nothing shows, an index, a call that names no
	// function, a cycle, or a read past the step limit. Not the same as
	// Undecided, which also holds for readable candidates that disagree.
	Unreadable bool
	// Copy marks a variable that was written from another variable. Its Refs are
	// what the source held where it was copied; the variable's own name still
	// counts when none of them has a mapping.
	Copy bool
	// Unnamed marks alternatives that no variable of the program stands for, so
	// no mapping on a name decides them.
	Unnamed bool
	// Every marks a variable a `Use` in a loop takes every element of a list for:
	// all of Refs apply, not one of them.
	Every bool
	// through is set when the variable is one copy and nothing else: what its
	// source is mapped as by name it is too, also when the source could not be
	// read. Refs carry their own.
	through *copiedThrough
}

// String renders a human-readable identity for logs / the UI diagnostics list.
func (r MiddlewareRef) String() string {
	var b strings.Builder
	if r.Pkg != "" {
		b.WriteString(r.Pkg)
		b.WriteByte('.')
	}
	if r.RecvType != "" {
		b.WriteString("(" + r.RecvType + ").")
	}
	if r.FunctionName != "" {
		b.WriteString(r.FunctionName)
	} else {
		b.WriteString("<anonymous>")
	}
	return b.String()
}

// VariableMiddlewareAdvice is the sentence a report adds when a listed middleware
// is a variable holding different middleware where it is used: there is no one
// scheme to map, and a mapping on its name decides it.
const VariableMiddlewareAdvice = " A variable listed holds different middleware where it is used; a securityMappings entry for its name decides it."

// UnguardedWithAdvice is the remedy for a router from chi's With held in a
// variable, whose routes are documented without the middleware it carries.
const UnguardedWithAdvice = " Call With directly in front of each route (r.With(auth).Get(...)), or use r.Group(func(r chi.Router) { r.Use(auth); ... })."

// Label is String for a report to a person. A variable that holds several
// middleware is told by where it is read, since the name alone repeats for every
// function that calls its variable `mw`.
func (r MiddlewareRef) Label() string {
	if r.Alts != nil && r.Alts.Unnamed {
		return r.String() + " (one of them, at " + r.Position + ")"
	}
	if r.Alts != nil && r.Position != "" {
		return r.String() + " (variable at " + r.Position + ")"
	}
	return r.String()
}

// empty reports whether no identity could be resolved.
func (r MiddlewareRef) empty() bool {
	return r.FunctionName == "" && r.Pkg == "" && r.RecvType == ""
}

// middlewareRefFromArg resolves a call argument used as middleware into a
// MiddlewareRef. It handles the three forms seen in real code (verified on
// testdata/complex_chi_router):
//   - ident      customMiddleware          -> name + pkg
//   - selector   h.authMiddleware          -> sel name + pkg + receiver type
//   - call       middleware.Timeout(60*…)  -> constructor name + pkg (from Fun)
//
// It returns ok=false when the argument is nil or yields no usable identity.
func middlewareRefFromArg(arg *metadata.CallArgument) (MiddlewareRef, bool) {
	if arg == nil {
		return MiddlewareRef{}, false
	}
	if lit := peelValue(arg); lit.GetKind() == metadata.KindFuncLit {
		ref := MiddlewareRef{FunctionName: lit.GetName(), Pkg: lit.GetPkg(), Position: lit.GetPosition(), literal: lit.GetPosition(), inline: true}
		return ref, !ref.empty()
	}
	ref := MiddlewareRef{Position: arg.GetPosition()}

	switch arg.GetKind() {
	case metadata.KindIdent:
		ref.FunctionName = arg.GetName()
		ref.Pkg = arg.GetPkg()

	case metadata.KindSelector:
		if arg.Sel != nil {
			ref.FunctionName = arg.Sel.GetName()
			ref.Pkg = arg.Sel.GetPkg()
		}
		if ref.Pkg == "" {
			ref.Pkg = arg.GetPkg()
		}
		if arg.ReceiverType != nil {
			ref.RecvType = arg.ReceiverType.GetName()
		}

	case metadata.KindCall:
		// Constructor / wrapper call: the identity is the called function (Fun),
		// which is itself an ident (New) or a selector (pkg.New / x.Method).
		fn := arg.Fun
		if fn == nil {
			return ref, false
		}
		ref.ConfigCall = arg
		switch fn.GetKind() {
		case metadata.KindSelector:
			if fn.Sel != nil {
				ref.FunctionName = fn.Sel.GetName()
				ref.Pkg = fn.Sel.GetPkg()
			}
			if ref.Pkg == "" {
				ref.Pkg = fn.GetPkg()
			}
			if fn.ReceiverType != nil {
				ref.RecvType = fn.ReceiverType.GetName()
			}
		default:
			ref.FunctionName = fn.GetName()
			ref.Pkg = fn.GetPkg()
			if fn.GetKind() == metadata.KindFuncLit {
				ref.literal = fn.GetPosition()
			}
		}

	default:
		return ref, false
	}

	if ref.empty() {
		return ref, false
	}
	return ref, true
}

// resolveMiddlewareIdentRef follows a local variable assignment so middleware
// passed as a variable (e.g. `mw := pkg.New(...); r.Use(mw)` or
// `jwtMiddleware := middleware.JWT(secret); g := v1.Group("/x", jwtMiddleware)`)
// resolves to the underlying constructor/function identity rather than the
// opaque variable name. Without this the ref is the variable (which matches no
// mapping and has no analyzable body), so look-through has nothing to follow.
//
// The variable is read AT the registration call, by the rules a handler value
// is read by (handlerValueSet): a write that declares another variable is not
// this one's, one write that certainly ran settles it, and otherwise every
// write that can arrive counts. Taking the last write in the function read a
// reassigned variable's final value at every call above it.
//
// One value resolves as before. Several give a ref carrying them as Alts, for
// the extractor to compare; any the facts cannot settle give the same ref
// marked Undecided. flow may be nil, which drops nothing and settles nothing.
// A write or a read that cannot be placed leaves a lone write as the value, as
// it was before the read point mattered, and several undecided.
//
// A variable written from another (`cp := src`) is what that one held where the
// copy was made, read by the same rules at that point (middlewareReader).
//
// Returns ok=false when the arg is not an ident or the variable has no recorded
// write at all. A write it cannot read (an index, a call that names no function,
// a type switch binding) gives an undecided variable marked Unreadable.
func resolveMiddlewareIdentRef(edge *metadata.CallGraphEdge, arg *metadata.CallArgument, meta *metadata.Metadata, flow *blockIndex) (MiddlewareRef, bool) {
	return resolveMiddlewareRef(edge, arg, meta, flow, false)
}

// resolveMiddlewareRef is resolveMiddlewareIdentRef for a call that applies
// every middleware it is given (`Use`): a variable that takes each element of a
// list written out in the function, in a loop that runs them all, is every one
// of them, not one of them.
func resolveMiddlewareRef(edge *metadata.CallGraphEdge, arg *metadata.CallArgument, meta *metadata.Metadata, flow *blockIndex, applyAll bool) (MiddlewareRef, bool) {
	if edge == nil || arg == nil || arg.GetKind() != metadata.KindIdent {
		return MiddlewareRef{}, false
	}
	r := &middlewareReader{
		edge: edge, meta: meta, flow: flow,
		body:     enclosingBody(meta, edge),
		applyAll: applyAll,
		open:     map[readKey]bool{},
	}
	ref, ok := r.read(arg, callPoint(edge), true)
	if ok && ref.Alts != nil && len(edge.Args) > 0 && edge.Spread && arg == edge.Args[len(edge.Args)-1] {
		// A list spread into the call (`Use(l...)`) is not one middleware and was
		// never read: what it holds is neither applied nor reported as unread
		// (reading spread lists is #797). A list a call returns keeps the
		// result of the call, which is the plain ref above.
		ref.Alts.Unreadable = false
	}
	return ref, ok
}

// read is resolveMiddlewareIdentRef for one variable read at a point. top is
// false for a read made on the way to another variable's value.
func (r *middlewareReader) read(arg *metadata.CallArgument, at readPoint, top bool) (MiddlewareRef, bool) {
	edge, meta, body := r.edge, r.meta, r.body
	name := arg.GetName()
	// Not a value of its own to settle on: what is read is bounded by the values
	// read in total, and a variable that is reached again on its own way is a
	// cycle.
	key := readKey{name: name, pos: at.pos}
	if r.steps++; r.steps > maxMiddlewareReads || r.open[key] {
		return r.unreadable(arg, top), true
	}
	r.open[key] = true
	defer delete(r.open, key)
	// A parameter no write of this variable reaches is passed in: its own name
	// and package keep every mapping that applied to it, but it is not the
	// package function it may be spelled like, so that function's body says
	// nothing about it. This holds whether nothing writes the name or every
	// write belongs to another variable of the same name.
	unwrittenParam := func() (MiddlewareRef, bool) {
		if !arg.Param {
			return MiddlewareRef{}, false
		}
		return MiddlewareRef{FunctionName: name, Pkg: arg.GetPkg(), Position: arg.GetPosition(), Opaque: true}, true
	}
	// A parameter of the literal itself is not a variable of the declaration
	// around it, even when the two are spelled alike. With no parameter of that
	// name outside, there is nothing to read: it is its own, passed in, so it
	// keeps its name and package for a mapping and is not the package function it
	// may be spelled like.
	// The enclosing method's receiver is the declaration's variable, not a
	// literal's: its writes are read like a parameter's.
	if arg.Param && name != body.recv && !slices.ContainsFunc(body.params, func(p *metadata.CallArgument) bool {
		return p != nil && p.GetName() == name
	}) {
		return unwrittenParam()
	}
	writes := r.writesOf(name)
	// With a parameter of that name outside, the facts cannot say which one a
	// read in the literal names: a write settles the declaration's, and the
	// literal's own may hold anything its caller passed. The variable is
	// undecided; what can be read of its writes stays, so one that may guard
	// still reaches the report. ShadowedParams skips a method's receiver, and
	// nothing recorded says whether a literal shadows it, so a read of the
	// receiver in a literal is always in doubt. Where nothing writes the name there is nothing to
	// settle, and the parameter below keeps its mappings.
	if arg.Param && len(writes) > 0 && !bodyOfCall(meta, &edge.Caller).found && (slices.Contains(body.shadowed, name) || name == body.recv) {
		alts := &MiddlewareAlternatives{Undecided: true}
		for i := range writes {
			if ref, ok := middlewareWriteRef(&writes[i], arg); ok {
				alts.Refs = append(alts.Refs, ref)
			}
		}
		return MiddlewareRef{FunctionName: name, Pkg: arg.GetPkg(), Position: arg.GetPosition(), Alts: alts}, true
	}
	if len(writes) == 0 {
		return unwrittenParam()
	}
	chosen, decided, none, _ := r.chooseWrites(arg, writes, at)
	if none {
		return unwrittenParam()
	}
	if decided && len(chosen) == 1 {
		if ref, ok := middlewareWriteRef(chosen[0], arg); ok {
			return ref, true
		}
	}
	// Several values, or one whose value cannot be read: what the variable holds
	// is not known, and it must not fall back to a plain ref of its own name,
	// which a mapping naming only its package could then decide.
	alts := &MiddlewareAlternatives{Undecided: !decided}
	every := false
	for _, w := range chosen {
		switch {
		case w.Range:
			every = r.addRange(alts, w, arg, at, top && decided && len(chosen) == 1)
		default:
			r.addWrite(alts, w, arg, decided && len(chosen) == 1)
		}
	}
	if every {
		// Every element is applied: nothing is left to choose between.
		alts.Every = true
		alts.Undecided = !decided
	}
	return MiddlewareRef{
		FunctionName: name,
		Pkg:          arg.GetPkg(),
		Position:     arg.GetPosition(),
		Alts:         alts,
	}, true
}

// withMethodDecls adds the writes a method's `var` declarations make, which a
// method's AssignmentMap leaves out (a function's has them): `var mw = jwtAuth()`
// is the first value of the variable like `mw := jwtAuth()`.
func withMethodDecls(writes []metadata.Assignment, body calleeBody, name string, meta *metadata.Metadata) []metadata.Assignment {
	if len(body.varDecls[name]) == 0 {
		return writes
	}
	out := slices.Clone(writes)
	for _, d := range body.varDecls[name] {
		pos := assignmentPos(meta, &d)
		if !slices.ContainsFunc(out, func(w metadata.Assignment) bool { return assignmentPos(meta, &w) == pos }) {
			out = append(out, d)
		}
	}
	return out
}

// writesOfVariableAt keeps the writes that can belong to the variable the read
// names. A declaration out of scope at the read declares another variable, and
// so does every assignment to it: `mw := jwtAuth(); if x { mw := a(); mw = b() }`
// has the outer variable read after the branch, and `mw = b()` writes the inner.
// An assignment belongs to the latest declaration of the name above it that is
// in scope there; with none, it writes a parameter or an outer variable.
func writesOfVariableAt(writes []metadata.Assignment, at readPoint, flow *blockIndex, meta *metadata.Metadata) []metadata.Assignment {
	var decls []codePos
	for i := range writes {
		if pos := assignmentPos(meta, &writes[i]); writes[i].Decl && pos.valid() {
			decls = append(decls, pos)
		}
	}
	// The declaration the read names: the latest one above it that is in scope
	// there. Every other variable of the name, an outer one included, is
	// another, whose writes cannot reach this read.
	var readOwner codePos
	for _, d := range decls {
		if d.beforeOrAt(at.pos) && d != at.pos && !flow.declaredAway(d, at.pos) && (!readOwner.valid() || readOwner.beforeOrAt(d)) {
			readOwner = d
		}
	}
	// Only a declaration that gives the variable a value shuts the others out: a
	// `var mw T` or a range clause gives none, and the outer values stay as
	// candidates so one that may guard is still reported.
	valued := false
	for i := range writes {
		if readOwner.valid() && writes[i].Decl && !writes[i].Range && writes[i].Value.GetKind() != "" && assignmentPos(meta, &writes[i]) == readOwner {
			valued = true
		}
	}
	kept := make([]metadata.Assignment, 0, len(writes))
	for i := range writes {
		pos := assignmentPos(meta, &writes[i])
		if !pos.valid() {
			kept = append(kept, writes[i])
			continue
		}
		if writes[i].Decl {
			if flow.declaredAway(pos, at.pos) || (valued && pos != readOwner) {
				continue
			}
			kept = append(kept, writes[i])
			continue
		}
		var owner codePos
		for _, d := range decls {
			if d.beforeOrAt(pos) && d != pos && !flow.declaredAway(d, pos) && (!owner.valid() || owner.beforeOrAt(d)) {
				owner = d
			}
		}
		if owner.valid() && flow.declaredAway(owner, at.pos) {
			continue
		}
		if valued && owner != readOwner {
			continue
		}
		kept = append(kept, writes[i])
	}
	return kept
}

// middlewareWriteRef reads the middleware one assignment gives a variable.
func middlewareWriteRef(assign *metadata.Assignment, arg *metadata.CallArgument) (MiddlewareRef, bool) {
	// A range clause writes an element of what it ranges over: not a value here.
	if assign.Range {
		return MiddlewareRef{}, false
	}
	// Assignment from a function call records the callee identity directly. A
	// conversion is recorded as one too (`gin.HandlerFunc(f)` names HandlerFunc),
	// but it calls nothing: its value is what it converts, read below.
	if assign.CalleeFunc != "" && assign.Value.GetKind() != metadata.KindTypeConversion {
		return MiddlewareRef{
			FunctionName: assign.CalleeFunc,
			Pkg:          assign.CalleePkg,
			Position:     arg.GetPosition(),
		}, true
	}
	// The value converted or parenthesised is the value (`gin.HandlerFunc(f)`).
	value := peelValue(&assign.Value)
	// A func literal has no name, but its value is known: it is that literal,
	// written in this package. It stands as the variable, so a mapping on the
	// package, or on the variable's name, applies to it.
	if value.GetKind() == metadata.KindFuncLit {
		return MiddlewareRef{FunctionName: arg.GetName(), Pkg: arg.GetPkg(), Position: arg.GetPosition(), Opaque: true, literal: value.GetPosition()}, true
	}
	// Otherwise try to read the identity off the RHS expression (selector/call).
	// A plain function (`mw = plain`) is a value too, unless it is a local that
	// holds another one.
	switch value.GetKind() {
	case metadata.KindCall, metadata.KindSelector:
	case metadata.KindIdent:
		// A local or a parameter holds a value of its own, whatever package
		// function it is spelled like: the copy is read at its own point.
		if value.Local || value.Param {
			return MiddlewareRef{}, false
		}
	default:
		return MiddlewareRef{}, false
	}
	return middlewareRefFromArg(value)
}

// writesAt returns the writes of a variable that may be its value where it is
// read. decided is false when they are not all of it: the variable's address
// is taken, the body jumps with no order to read, or a value it held before any
// write may be the one read: a parameter's incoming value, or a package
// variable's, which this function did not declare and cannot see the start of.
// placed is false when the facts cannot place a write or the read at all.
func (s *handlerValueSet) writesAt(writes []metadata.Assignment, at readPoint, ident *metadata.CallArgument, body calleeBody) (out []*metadata.Assignment, decided, placed bool) {
	every := func() []*metadata.Assignment {
		all := make([]*metadata.Assignment, len(writes))
		for i := range writes {
			all[i] = &writes[i]
		}
		return all
	}
	if !at.pos.valid() {
		return every(), false, false
	}
	name := ident.GetName()
	// A write through an address is no assignment. A parameter's address is in
	// the body's addressed list, a local's in its declaration.
	addressed := body.locals[name].Addressed || slices.Contains(body.addressed, name)
	ordered := body.vars == nil || !body.vars.Jumps
	if ordered && !addressed {
		if w := s.pinned(writes, at); w != nil {
			return []*metadata.Assignment{w}, true, true
		}
	}
	reaching, settled, ok := s.reaching(writes, at, ordered)
	if !ok {
		return every(), false, false
	}
	isParam := slices.ContainsFunc(body.params, func(p *metadata.CallArgument) bool {
		return p != nil && p.GetName() == name
	})
	// A write that certainly runs replaces whatever the variable held before.
	// Without one, only a local the body declares starts out nil, which serves
	// nothing; a parameter or a package variable may hold a value written
	// elsewhere. Past a goto nothing settles.
	known := settled || (ident.Local && !isParam)
	decided = len(reaching) > 0 && known && ordered && !addressed
	return reaching, decided, true
}

// lookupAssignments finds the assignment records for a variable name in the
// scope of the matched call. It prefers the edge's own AssignmentMap (when
// present) and falls back to the caller function's AssignmentMap, which is where
// assignments survive after the tracker copies edges.
func lookupAssignments(edge *metadata.CallGraphEdge, name string, meta *metadata.Metadata) []metadata.Assignment {
	if assigns, ok := edge.AssignmentMap[name]; ok && len(assigns) > 0 {
		return assigns
	}
	if meta == nil {
		return nil
	}
	callerName := meta.StringPool.GetString(edge.Caller.Name)
	callerPkg := meta.StringPool.GetString(edge.Caller.Pkg)
	if callerName == "" || callerPkg == "" {
		return nil
	}
	pkg, ok := meta.Packages[callerPkg]
	if !ok || pkg == nil {
		return nil
	}
	callerRecv := strings.TrimPrefix(meta.StringPool.GetString(edge.Caller.RecvType), "*")

	// Iterate files in sorted order so resolution is deterministic regardless of
	// map ordering (consistent with the rest of the generator).
	fileNames := make([]string, 0, len(pkg.Files))
	for fn := range pkg.Files {
		fileNames = append(fileNames, fn)
	}
	sort.Strings(fileNames)

	for _, fname := range fileNames {
		file := pkg.Files[fname]
		if file == nil {
			continue
		}
		// Plain functions.
		if fn, ok := file.Functions[callerName]; ok && fn != nil {
			if assigns, ok := fn.AssignmentMap[name]; ok && len(assigns) > 0 {
				return assigns
			}
		}
		// Methods live under their receiver type (e.g. (h *Handler) Register).
		// Scan types in sorted order: when callerRecv is empty the receiver
		// filter below is skipped, so an unsorted map range would let two
		// same-named methods on different types resolve nondeterministically.
		typeNames := make([]string, 0, len(file.Types))
		for tn := range file.Types {
			typeNames = append(typeNames, tn)
		}
		sort.Strings(typeNames)
		for _, tn := range typeNames {
			t := file.Types[tn]
			if t == nil {
				continue
			}
			for i := range t.Methods {
				m := &t.Methods[i]
				if meta.StringPool.GetString(m.Name) != callerName {
					continue
				}
				// When the caller's receiver type is known, require it to match so
				// same-named methods on different types don't collide.
				if callerRecv != "" {
					mRecv := strings.TrimPrefix(meta.StringPool.GetString(m.Receiver), "*")
					if mRecv != "" && mRecv != callerRecv {
						continue
					}
				}
				if assigns, ok := m.AssignmentMap[name]; ok && len(assigns) > 0 {
					return assigns
				}
			}
		}
	}
	return nil
}

// anyMappingMatches reports whether any mapping resolves the ref to a scheme.
func anyMappingMatches(ref MiddlewareRef, mappings []SecurityMapping) bool {
	for _, m := range mappings {
		if m.matchesRef(ref) {
			return true
		}
	}
	return false
}

// middlewareBaseID renders the call-graph BaseID for a middleware identity, used
// to look up the function's body edges in Metadata.Callers ("pkg.name" or
// "pkg.RecvType.name"). Returns "" when the identity is incomplete.
func middlewareBaseID(ref MiddlewareRef) string {
	if ref.literal != "" {
		return literalKeyPrefix + ref.literal
	}
	if ref.Opaque || ref.Pkg == "" || ref.FunctionName == "" {
		return ""
	}
	if ref.RecvType != "" {
		return ref.Pkg + "." + strings.TrimPrefix(ref.RecvType, "*") + "." + ref.FunctionName
	}
	return ref.Pkg + "." + ref.FunctionName
}

// matchesRef is matches for a ref that may stand for a variable settled by
// name. A package-only or receiver-only rule says nothing about which
// middleware such a variable holds, so it must not decide it, and a `public`
// one least of all: that would document a route that may need a login as open.
func (m SecurityMapping) matchesRef(ref MiddlewareRef) bool {
	if ref.Alts != nil && ref.Alts.ByName && m.FunctionNameRegex == "" {
		return false
	}
	if ref.inline && !strings.HasPrefix(strings.TrimPrefix(m.FunctionNameRegex, "^"), metadata.FuncLitPrefix) {
		return false
	}
	return m.matches(ref)
}

// matches reports whether the mapping's identity matchers all match the ref.
// Empty matcher fields are ignored; a mapping with no matchers never reaches
// here (validateSecurityConfig rejects it).
func (m SecurityMapping) matches(ref MiddlewareRef) bool {
	if m.FunctionNameRegex != "" {
		if re, err := cachedRegex(m.FunctionNameRegex); err != nil || !re.MatchString(ref.FunctionName) {
			return false
		}
	}
	if m.PkgRegex != "" {
		if re, err := cachedRegex(m.PkgRegex); err != nil || !re.MatchString(ref.Pkg) {
			return false
		}
	}
	if m.RecvTypeRegex != "" {
		if re, err := cachedRegex(m.RecvTypeRegex); err != nil || !re.MatchString(ref.RecvType) {
			return false
		}
	}
	return true
}

// resolveSecurity maps a set of detected middleware to OpenAPI security
// requirements via the configured mappings.
//
// Semantics:
//   - schemes from all matched mappings are ANDed: their requirement objects'
//     keys merge into one requirement object (e.g. bearer middleware + apiKey
//     middleware on the same scope => {bearerAuth, apiKeyAuth}).
//   - each SchemesAnyOf group contributes one alternative requirement object
//     (OR), appended as a separate entry in the returned list.
//   - public is true if any matched mapping is marked Public; the caller decides
//     precedence (a public scope yields `security: []`).
//   - middleware with no matching mapping is returned in unresolved for
//     diagnostics; nothing is emitted for it.
//
// The returned reqs is nil when nothing resolved (so callers can distinguish
// "no security" from "explicitly public").
func resolveSecurity(refs []MiddlewareRef, mappings []SecurityMapping) (reqs []SecurityRequirement, public bool, unresolved []MiddlewareRef) {
	reqs, public, unresolved, _ = resolveSecurityWithShapes(refs, mappings)
	return reqs, public, unresolved
}

// resolveSecurityWithShapes is resolveSecurity plus the scheme SHAPES read from
// the middleware's own configuration: for a mapping that names a LookupField,
// where the credential actually travels (issue #370). Keyed by the scheme name
// the mapping declares, so a caller can specialise that scheme.
//
// A mapping with no LookupField, or one whose lookup is absent or unreadable,
// contributes no shape and keeps the scheme exactly as declared — the library
// default, which is right until a project configures otherwise.
func resolveSecurityWithShapes(refs []MiddlewareRef, mappings []SecurityMapping) (reqs []SecurityRequirement, public bool, unresolved []MiddlewareRef, shapes map[string][]apiKeyShape) {
	combined := SecurityRequirement{}
	var alternatives []SecurityRequirement

	for _, ref := range refs {
		matched := false
		for _, m := range mappings {
			if !m.matchesRef(ref) {
				continue
			}
			matched = true
			// Skip: known non-security middleware. Counts as matched (so it is not
			// reported unresolved) but contributes no scheme and is never public.
			if m.Skip {
				continue
			}
			if m.Public {
				public = true
			}
			shape, hasShape := apiKeyShapeOf(m, ref)
			for _, reqObj := range m.Schemes {
				for k, v := range reqObj {
					// Non-nil empty slice so it renders as `[]` (OpenAPI requires
					// an array of scopes), not null. Two middlewares can ask for
					// one scheme, each for a scope of its own.
					if combined[k] = appendUniqueStrings(combined[k], v...); combined[k] == nil {
						combined[k] = []string{}
					}
					if hasShape {
						if shapes == nil {
							shapes = map[string][]apiKeyShape{}
						}
						// Appended, not assigned: two api-key middlewares on one
						// scope read two different places, and both credentials
						// are required.
						shapes[k] = appendUniqueShapes(shapes[k], shape)
					}
				}
			}
			for _, grp := range m.SchemesAnyOf {
				alt := SecurityRequirement{}
				for _, reqObj := range grp {
					for k, v := range reqObj {
						alt[k] = append([]string{}, v...)
					}
				}
				if len(alt) > 0 {
					alternatives = append(alternatives, alt)
				}
			}
		}
		if !matched {
			unresolved = append(unresolved, ref)
		}
	}

	if len(combined) > 0 {
		reqs = append(reqs, combined)
	}
	reqs = append(reqs, alternatives...)
	reqs = dedupSecurityRequirements(reqs)
	return reqs, public, unresolved, shapes
}

// apiKeyShape is where an apiKey credential travels, as one middleware's
// configuration states it.
type apiKeyShape struct {
	In   string
	Name string
}

// appendUniqueShapes adds the shapes not already present, preserving order.
// Order is first-seen and never reaches the output on its own — the emitted
// names are derived from the shapes and assigned in sorted order — so this
// stays a set with a stable rendering.
func appendUniqueShapes(dst []apiKeyShape, src ...apiKeyShape) []apiKeyShape {
	for _, shape := range src {
		if !slices.Contains(dst, shape) {
			dst = append(dst, shape)
		}
	}
	return dst
}

// apiKeyShapeOf reads the shape a matched mapping's middleware was configured
// with. ok is false when the mapping declares no lookup field, when the
// middleware was constructed without one (the library default applies), or when
// the configured value is not statically readable — including a source OpenAPI
// cannot express, such as a form field.
func apiKeyShapeOf(m SecurityMapping, ref MiddlewareRef) (apiKeyShape, bool) {
	if m.LookupField == "" {
		return apiKeyShape{}, false
	}
	var args []*metadata.CallArgument
	if ref.ConfigCall != nil {
		args = ref.ConfigCall.Args
	}
	lookup, set := lookupValueFromArgs(args, m.LookupArgIndex, m.LookupField)
	if !set {
		return apiKeyShape{}, false // not configured: the library default is right
	}
	in, name, ok := parseAPIKeyLookup(lookup)
	if !ok {
		// Configured and not usable — a value built at runtime, or a source
		// OpenAPI has no apiKey location for (a form field). The scheme keeps
		// the library default, which is a guess this run cannot check, so it is
		// reported rather than presented as observed (issue #370).
		where := "is not statically readable"
		if lookup != "" {
			where = "is " + strconv.Quote(lookup) + ", which OpenAPI has no apiKey location for"
		}
		log.Printf("[security] %s: %s %s — the scheme keeps the library default, which may be wrong",
			ref.String(), m.LookupField, where)
		return apiKeyShape{}, false
	}
	return apiKeyShape{In: in, Name: name}, true
}

// dedupSecurityRequirements removes duplicate requirement objects, preserving
// first-seen order. Two objects are equal when they have the same scheme names
// each with the same (ordered) scope list.
func dedupSecurityRequirements(reqs []SecurityRequirement) []SecurityRequirement {
	if len(reqs) <= 1 {
		return reqs
	}
	seen := make(map[string]struct{}, len(reqs))
	out := reqs[:0]
	for _, r := range reqs {
		key := securityRequirementKey(r)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, r)
	}
	return out
}

// securityRequirementKey builds a stable, order-independent key for a
// requirement object so duplicates can be detected.
func securityRequirementKey(r SecurityRequirement) string {
	names := make([]string, 0, len(r))
	for k := range r {
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n)
		b.WriteByte('=')
		b.WriteString(strings.Join(r[n], ","))
		b.WriteByte(';')
	}
	return b.String()
}
