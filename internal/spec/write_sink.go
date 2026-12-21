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
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"github.com/ehabterra/apispec/internal/metadata"
)

// unwrapWriteSink resolves a write-sink byte argument back to the payload of the
// serialization transform that produced it. The write sink w.Write(b) sees only
// b's []byte type; when b came from `b, _ := json.Marshal(v)` the response body
// is v's type, one transform hop back. Returns the payload argument (v) when the
// sink's argument traces to a configured BodyTransform, or nil when it does not —
// a raw write (w.Write([]byte("ok"))) has no transform behind it and is kept
// as-is (honest over wrong).
//
// This is the mechanism that lets response detection be anchored on the write
// sink rather than on the marshal call in isolation (issue #195): a json.Marshal
// whose result is never written to a response writer (a downstream client's
// outbound request) is simply never reached from a sink, so it never becomes a
// response.
func (r *ResponsePatternMatcherImpl) unwrapWriteSink(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) *metadata.CallArgument {
	if arg == nil || edge == nil || len(r.cfg.Framework.ResponseContext.BodyTransforms) == 0 {
		return nil
	}
	// Strip address-of/deref/paren so &b and *b trace the same as b.
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar || arg.GetKind() == metadata.KindParen) {
		arg = arg.X
	}
	if arg == nil {
		return nil
	}

	// Direct local assignment: b, _ := json.Marshal(v); w.Write(b). The
	// assignment records the transform's callee (func + pkg) and its RHS call,
	// whose payload argument is the response value.
	if arg.GetKind() == metadata.KindIdent {
		assigns := r.sinkAssignments(edge, arg.GetName())
		if len(assigns) > 0 {
			a := assigns[len(assigns)-1]
			if idx, ok := r.matchBodyTransform(a.CalleeFunc, a.CalleePkg); ok {
				if a.Value.GetKind() == metadata.KindCall && len(a.Value.Args) > idx {
					return a.Value.Args[idx]
				}
			}
		}
	}

	// Helper-return hop: w.Write(encode(v)) where encode returns a transform
	// result (`b, _ := json.Marshal(e); return b`). The payload is the helper's
	// parameter bound to THIS call's argument, so the type resolves in the
	// caller's scope from the actual call-site value.
	if arg.GetKind() == metadata.KindCall {
		return r.unwrapHelperReturn(arg, edge)
	}

	return nil
}

// writesElsewhere reports whether this call provably writes somewhere other
// than the response: a destination-gated pattern whose destination the
// enclosing function BUILT itself and which does not trace to the response
// writer — `yaml.NewEncoder(&buf).Encode(m)` into a buffer the method declared.
// It is the check ExtractResponse makes at each route, made where a wrapper
// method is derived: without it a method that serializes into its own buffer
// became a responder for every caller, and its argument a response body
// (issue #645).
//
// A destination the function was HANDED — a parameter, the receiver or one of
// its fields — is the caller's to decide, so it never rules the derivation out:
// `b.Resp` typed as a project's own ResponseWriter interface does not resolve
// to the writer here, and judging it would drop every responder written on such
// a field. isParam names the enclosing function's parameters.
func (r *ResponsePatternMatcherImpl) writesElsewhere(edge *metadata.CallGraphEdge, isParam func(string) bool) bool {
	if edge == nil || !r.pattern.RequireResponseDestination || r.pattern.DestFromAnyArg ||
		r.destResolver == nil || !r.destResolver.Enabled() {
		return false
	}
	dst, dstEdge := r.destination(newEdgeNode(edge))
	if !builtLocally(r.contextProvider, dst, dstEdge, isParam) {
		return false
	}
	return r.destResolver.ShouldDrop(dst, dstEdge)
}

// builtLocally reports whether a value is one the function at edge constructed:
// a composite literal, a call's result, a local assigned in its body, or the
// address of a variable that is none of its parameters (`var buf
// bytes.Buffer` records no assignment, but `&buf` is a value the function
// owns). A bare unassigned ident is not judged: it may be the receiver.
//
// A METHOD's result is built only where its receiver value is:
// `json.NewEncoder(b.Writer())` writes to whatever the receiver hands out,
// which is as much the caller's to decide as `b.Resp` itself.
//
// A local is what it was assigned: `dst := b.Resp` is the caller's writer under
// another name, and judged as built it dropped the responder whose `b.Resp` is
// a project's own writer interface (review of #645). Followed a bounded number
// of assignments deep; past that, the local is not judged.
func builtLocally(cp ContextProvider, arg *metadata.CallArgument, edge *metadata.CallGraphEdge, isParam func(string) bool) bool {
	return builtLocallyDepth(cp, arg, edge, isParam, 0)
}

// maxBuiltLocallyHops bounds the assignments builtLocally follows: `a := b`,
// `b = a` must not recurse forever, and a longer chain of renames is not a
// shape responders are written in.
const maxBuiltLocallyHops = 4

func builtLocallyDepth(cp ContextProvider, arg *metadata.CallArgument, edge *metadata.CallGraphEdge, isParam func(string) bool, hops int) bool {
	addressed := false
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar || arg.GetKind() == metadata.KindParen) {
		addressed = addressed || arg.GetKind() == metadata.KindUnary
		arg = arg.X
	}
	if arg == nil {
		return false
	}
	switch arg.GetKind() {
	case metadata.KindCall:
		if fun := arg.Fun; fun != nil && fun.GetKind() == metadata.KindSelector && fun.ReceiverType != nil {
			return builtLocallyDepth(cp, fun.X, edge, isParam, hops)
		}
		return true
	case metadata.KindCompositeLit:
		return true
	case metadata.KindIdent:
		if rhs := latestAssignment(cp, edge, arg.GetName()); rhs != nil {
			// The address of a local is the function's own whatever it holds.
			return addressed || (hops < maxBuiltLocallyHops && builtLocallyDepth(cp, rhs, edge, isParam, hops+1))
		}
		return addressed && isParam != nil && !isParam(arg.GetName())
	}
	return false
}

// wrapperBodyArg returns the value this call's body role writes, as wrapper
// derivation must map it onto the enclosing method's parameters, and whether
// the call writes that argument's bytes verbatim.
//
// A RawBody pattern whose argument a BodyTransforms serializer produced writes
// the serialized VALUE: `bs, _ := json.Marshal(v); w.Write(bs)` sends v, and v
// is what a caller of the enclosing method supplies. Mapping the bytes instead
// would ask whether `bs` is a parameter, which it never is. Bytes no serializer
// produced are raw: they have no media type of their own — the Content-Type the
// enclosing code declares, or the server's sniff, gives them one — so the
// argument says nothing about the body a caller of the enclosing function sends
// (see mergeResponseRoles).
func (r *ResponsePatternMatcherImpl) wrapperBodyArg(edge *metadata.CallGraphEdge) (body *metadata.CallArgument, rawBytes bool) {
	if edge == nil {
		return nil, false
	}
	body = argAt(edge, r.pattern.TypeArgIndex)
	if !r.pattern.RawBody || !r.pattern.TypeFromArg {
		return body, false
	}
	if payload := r.unwrapWriteSink(body, edge); payload != nil {
		return payload, false
	}
	return body, true
}

// unwrapHelperReturn resolves w.Write(helper(a0, a1, …)) to the call-site
// argument that the helper serializes and returns. It finds the helper's return
// value, follows it to a body transform (a returned marshal call, or a local
// `b := json.Marshal(param)`), and — when the transform's payload is one of the
// helper's parameters — binds that parameter back to the matching call-site
// argument (per-call-site correct, unlike a call-graph origin trace that fixes
// on one arbitrary caller). Single-hop by design: a helper that returns another
// helper's result is not followed (no fixture covers that shape yet). Returns
// nil when the helper doesn't serialize a parameter (honest over wrong: a
// raw-bytes helper produces no body).
func (r *ResponsePatternMatcherImpl) unwrapHelperReturn(call *metadata.CallArgument, edge *metadata.CallGraphEdge) *metadata.CallArgument {
	if call == nil || call.Fun == nil {
		return nil
	}
	name := calleeNameOf(call.Fun)
	if name == "" {
		return nil
	}
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return nil
	}
	pkg := call.Fun.GetPkg()
	if pkg == "" {
		pkg = r.contextProvider.GetString(edge.Caller.Pkg)
	}
	fn := findFunctionByName(impl.meta, pkg, name)
	if fn == nil {
		return nil
	}

	// Find the parameter name the helper serializes and returns.
	paramName := r.helperSerializedParam(fn)
	if paramName == "" {
		return nil
	}
	// Bind the parameter to this call's positional argument.
	if i := paramIndexOf(fn, paramName); i >= 0 && i < len(call.Args) {
		return call.Args[i]
	}
	return nil
}

// helperSerializedParam returns the name of the parameter that fn serializes via
// a body transform and returns, or "" when fn does not return a serialized
// parameter. It inspects each returned value: a returned transform call
// (`return json.Marshal(p)`), or a returned local whose assignment is a
// transform (`b, _ := json.Marshal(p); return b`).
func (r *ResponsePatternMatcherImpl) helperSerializedParam(fn *metadata.Function) string {
	consider := func(rv *metadata.CallArgument) string {
		if rv == nil {
			return ""
		}
		// return json.Marshal(p)
		if rv.GetKind() == metadata.KindCall && rv.Fun != nil {
			if idx, ok := r.matchBodyTransform(calleeNameOf(rv.Fun), rv.Fun.GetPkg()); ok && len(rv.Args) > idx {
				if p := rv.Args[idx]; p.GetKind() == metadata.KindIdent {
					return p.GetName()
				}
			}
			return ""
		}
		// return b, where b, _ := json.Marshal(p)
		if rv.GetKind() == metadata.KindIdent {
			for _, a := range fn.AssignmentMap[rv.GetName()] {
				if idx, ok := r.matchBodyTransform(a.CalleeFunc, a.CalleePkg); ok {
					if a.Value.GetKind() == metadata.KindCall && len(a.Value.Args) > idx {
						if p := a.Value.Args[idx]; p.GetKind() == metadata.KindIdent {
							return p.GetName()
						}
					}
				}
			}
		}
		return ""
	}
	for i := range fn.Returns {
		for j := range fn.Returns[i] {
			if p := consider(&fn.Returns[i][j]); p != "" {
				return p
			}
		}
	}
	for i := range fn.ReturnVars {
		if p := consider(&fn.ReturnVars[i]); p != "" {
			return p
		}
	}
	return ""
}

// paramIndexOf returns the positional index of the named parameter in fn's
// signature, or -1. The signature's Args are the parameters in declared order,
// each carrying its declared name (handleFuncType).
func paramIndexOf(fn *metadata.Function, paramName string) int {
	for i, p := range fn.Signature.Args {
		if p != nil && p.GetName() == paramName {
			return i
		}
	}
	return -1
}

// sinkAssignments returns the assignments to `name` visible at the write sink.
// It extends the canonical assignmentsAt with a method-handler case: a plain
// method (not a closure) is absent from file.Functions and has no
// ParentFunction — that field is populated only for function literals — so
// assignmentsAt cannot reach its body. The write sink resolves it via the
// method table keyed by the caller's own receiver type. Scoped to the sink path
// so other resolvers keep their exact behaviour.
func (r *ResponsePatternMatcherImpl) sinkAssignments(edge *metadata.CallGraphEdge, name string) []metadata.Assignment {
	if a := assignmentsAt(r.contextProvider, edge, name); len(a) > 0 {
		return a
	}
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return nil
	}
	recv := r.contextProvider.GetString(edge.Caller.RecvType)
	if recv == "" {
		return nil
	}
	am := methodAssignmentMap(impl.meta,
		r.contextProvider.GetString(edge.Caller.Pkg), recv,
		r.contextProvider.GetString(edge.Caller.Name), name)
	return am[name]
}

// matchBodyTransform reports whether a call to (calleeFunc, calleePkg) is a
// configured serialization transform, returning the index of its payload
// argument. An empty PkgRegex matches any package.
func (r *ResponsePatternMatcherImpl) matchBodyTransform(calleeFunc, calleePkg string) (int, bool) {
	if calleeFunc == "" {
		return 0, false
	}
	for _, t := range r.cfg.Framework.ResponseContext.BodyTransforms {
		// A negative ArgIndex declines the transform rather than being
		// returned: it comes from a user's config, and every caller here
		// bounds it from above only, so it would index out of range.
		if t.ArgIndex < 0 {
			continue
		}
		if t.CallRegex != "" {
			re, err := cachedRegex(t.CallRegex)
			if err != nil || !re.MatchString(calleeFunc) {
				continue
			}
		}
		if t.PkgRegex != "" {
			re, err := cachedRegex(t.PkgRegex)
			if err != nil || !re.MatchString(calleePkg) {
				continue
			}
		}
		return t.ArgIndex, true
	}
	return 0, false
}

// undeclaredRawMediaType is the media type the server sends a raw write's bytes
// under when the handler declares none, or "" when that depends on bytes the
// analysis cannot see (see ResponsePattern.SniffContentType).
func (r *ResponsePatternMatcherImpl) undeclaredRawMediaType(arg *metadata.CallArgument) string {
	if r.pattern.UndeclaredContentType != "" {
		return r.pattern.UndeclaredContentType
	}
	if !r.pattern.SniffContentType {
		return ""
	}
	b, ok := constantBytes(arg)
	if !ok {
		return ""
	}
	// Exactly the server's own rule. It sniffs the first buffered write, so a
	// later write in the same response could still turn text into
	// application/octet-stream — but the signatures that name a specific type
	// (HTML, PDF, an image) are all prefixes, which the first write decides.
	return http.DetectContentType(b)
}

// http.DetectContentType reads at most the first 512 bytes of one write.
const sniffBytes = 512

type bufferedPrint struct {
	flush  *metadata.CallGraphEdge
	at     codePos
	buffer string
	prefix []byte
}

// A shared flush sends one prefix. Separate paths or an intervening use
// of the buffer leave us without a constant sequence of bytes.
func (p *bufferedPrint) appendPrint(next *bufferedPrint, flow *blockIndex, meta *metadata.Metadata) string {
	// A full prefix needs no more bytes, but a drain can still remove it.
	flush := callPoint(p.flush).pos
	if len(p.prefix) < sniffBytes && (len(next.prefix) == 0 || !flow.alwaysFollows(p.at, next.at) || flow.loops(p.at, flush)) {
		p.prefix = nil
		return ""
	}
	for _, call := range meta.Callers[p.flush.Caller.BaseID()] {
		if call == nil {
			continue
		}
		pos := callPoint(call).pos
		if pos.beforeOrAt(p.at) || next.at.beforeOrAt(pos) {
			continue
		}
		usesBuffer := call.CalleeVarName == p.buffer || slices.ContainsFunc(call.Args, func(arg *metadata.CallArgument) bool {
			return bufferVarName(arg) == p.buffer
		})
		if usesBuffer && !flow.exclusive(pos, flush) {
			p.prefix = nil
			return ""
		}
	}
	p.prefix = append(p.prefix, next.prefix[:min(len(next.prefix), sniffBytes-len(p.prefix))]...)
	p.at = next.at
	return http.DetectContentType(p.prefix)
}

// A print goes through the destination's Write. A server with a fixed
// default (fasthttp) uses it even when the output looks like HTML.
func (r *ResponsePatternMatcherImpl) printMediaType(writer *metadata.CallArgument, body string, known bool, flush *bufferedPrint) (mediaType string, defersHeaders bool) {
	if r.pattern.UndeclaredContentType != "" {
		return r.pattern.UndeclaredContentType, r.pattern.DefersHeaders
	}
	pkg, name, pointer := handlerValueTypeOf(writer)
	if pointer {
		name = "*" + name
	}
	for i := range r.cfg.Framework.ResponsePatterns {
		p := &r.cfg.Framework.ResponsePatterns[i]
		if p.RawBody && p.UndeclaredContentType != "" && p.RecvTypeRegex != "" && r.matchPattern(p.CallRegex, "Write") &&
			r.matchPattern(p.RecvTypeRegex, qualifyOwner(pkg, name)) {
			return p.UndeclaredContentType, p.DefersHeaders
		}
	}
	if known && r.pattern.SniffContentType {
		prefix := []byte(body[:min(len(body), sniffBytes)])
		if flush != nil {
			flush.prefix = prefix
		}
		return http.DetectContentType(prefix), r.pattern.DefersHeaders
	}
	return "", r.pattern.DefersHeaders
}

// Keep formatting bounded by the input. Widths, precisions and argument
// indexes could expand a small format string into a large response.
var simplePrintFormat = regexp.MustCompile(`^([^%]|%[%sdv])*$`)

// printedBody recovers only constant output. Sniffing a format string itself
// would document fmt.Fprintf(w, "%s", page) as text even for an HTML page.
func (r *ResponsePatternMatcherImpl) printedBody(node TrackerNodeInterface) (string, bool) {
	args := node.GetEdge().Args
	if len(args) == 0 {
		return "", false
	}
	values := make([]any, 0, len(args)-1)
	for _, arg := range args[1:] {
		arg, _ = resolveValueThroughParams(arg, node)
		value, ok := printOperand(arg)
		if !ok {
			return "", false
		}
		values = append(values, value)
	}
	switch r.pattern.PrintBody {
	case "Fprint":
		return fmt.Sprint(values...), true
	case "Fprintln":
		return fmt.Sprintln(values...), true
	case "Fprintf":
		if len(values) == 0 {
			return "", false
		}
		if format, ok := values[0].(string); ok && simplePrintFormat.MatchString(format) {
			return fmt.Sprintf(format, values[1:]...), true
		}
	}
	return "", false
}

// Named types can implement fmt.Stringer. Only use ordinary strings and
// integer literals, keeping "123" distinct from 123.
func printOperand(arg *metadata.CallArgument) (any, bool) {
	for arg.GetKind() == metadata.KindParen {
		arg = arg.X
	}
	switch arg.GetKind() {
	case metadata.KindLiteral:
		if n, err := strconv.ParseInt(arg.GetValue(), 0, 64); err == nil {
			return n, true
		}
	case metadata.KindUnary:
		if arg.X.GetKind() != metadata.KindLiteral {
			return nil, false
		}
		n, err := strconv.ParseInt(arg.GetValue()+arg.X.GetValue(), 0, 64)
		return n, err == nil
	case metadata.KindIdent, metadata.KindSelector:
		if arg.GetType() != "untyped string" && arg.GetType() != "string" {
			return nil, false
		}
	default:
		return nil, false
	}
	raw := arg.GetValue()
	s, err := strconv.Unquote(raw)
	return s, err == nil && raw[0] != '\''
}

// constantBytes reads a string literal or named constant passed directly to
// WriteString or converted to []byte for Write.
func constantBytes(arg *metadata.CallArgument) ([]byte, bool) {
	if arg.GetKind() == metadata.KindTypeConversion && len(arg.Args) == 1 {
		arg = arg.Args[0]
	}
	for arg.GetKind() == metadata.KindParen && arg.X != nil {
		arg = arg.X
	}
	lit := ""
	switch arg.GetKind() {
	case metadata.KindLiteral, metadata.KindIdent, metadata.KindSelector:
		// A literal is its own source text; a named constant, here or in
		// another package, carries its declaration's literal; a variable
		// carries none.
		lit = arg.GetValue()
	}
	if lit == "" {
		return nil, false
	}
	// The recorded value is the Go source literal, escapes and quotes included.
	s, err := strconv.Unquote(lit)
	if err != nil {
		return nil, false
	}
	return []byte(s), true
}
