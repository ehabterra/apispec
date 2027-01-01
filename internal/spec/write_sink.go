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
	"bytes"
	"net/http"
	"strconv"

	"github.com/ehabterra/apispec/internal/metadata"
)

// unwrapWriteSink resolves a write-sink byte argument back to the payload of the
// serialization transform that produced it. The write sink w.Write(b) sees only
// b's []byte type; when b came from `b, _ := json.Marshal(v)` the response body
// is v's type, one transform hop back. Returns the payload argument (v) when the
// sink's argument traces to a configured BodyTransform, or nil when it does not —
// a raw write (w.Write([]byte("ok"))) has no transform behind it and is kept
// as-is (honest over wrong). Appending JSON whitespace to those bytes leaves
// the document what it was, so it is looked through (issue #1018).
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
	// whose payload argument is the response value. The sink itself is not a
	// read point: the latest assignment to the written name answers.
	src := r.traceBytes(arg, srcPoint{}, func(name string) []metadata.Assignment {
		return r.sinkAssignments(edge, name)
	})
	if src.payload != nil {
		return src.payload
	}

	// Helper-return hop: w.Write(encode(v)) where encode returns a transform
	// result (`b, _ := json.Marshal(e); return b`). The payload is the helper's
	// parameter bound to THIS call's argument, so the type resolves in the
	// caller's scope from the actual call-site value.
	if src.expr != nil && src.expr.GetKind() == metadata.KindCall {
		return r.unwrapHelperReturn(src.expr, edge)
	}

	return nil
}

// srcPoint is where in a function a value is read: only assignments written
// ahead of it can have supplied the value. The zero point bounds nothing.
type srcPoint struct{ line, col int }

func (p srcPoint) admits(q srcPoint) bool {
	return p == srcPoint{} || q.line < p.line || (q.line == p.line && q.col < p.col)
}

func srcPointOf(position string) srcPoint {
	_, line, col := parsePosition(position)
	return srcPoint{line: line, col: col}
}

// bytesSource is what traceBytes found behind written bytes: the payload of the
// transform that produced a local, or else the expression the bytes are, for
// the caller to judge. Both are nil when neither is known. appended reports that
// a local on the way was appended something other than JSON whitespace.
type bytesSource struct {
	expr, payload *metadata.CallArgument
	appended      bool
}

// traceBytes follows expr back through whitespace appends and the locals they
// were stored in, reading each local as of the statement that read it: in
// `c := append(b, '\n'); b, _ = json.Marshal(other)`, c still holds the first b.
// Each step moves to an earlier statement, so `b = append(b, '\n')` ends too.
func (r *ResponsePatternMatcherImpl) traceBytes(expr *metadata.CallArgument, at srcPoint, lookup func(string) []metadata.Assignment) bytesSource {
	expr = trimWhitespaceAppends(expr)
	for expr != nil && expr.GetKind() == metadata.KindIdent {
		assigns := lookup(expr.GetName())
		i := len(assigns) - 1
		for i >= 0 && !at.admits(srcPointOf(r.contextProvider.GetString(assigns[i].Position))) {
			i--
		}
		if i < 0 {
			break
		}
		a := assigns[i]
		if idx, ok := r.matchBodyTransform(a.CalleeFunc, a.CalleePkg); ok {
			if a.Value.GetKind() == metadata.KindCall && len(a.Value.Args) > idx {
				return bytesSource{payload: a.Value.Args[idx]}
			}
			return bytesSource{}
		}
		base := trimWhitespaceAppends(&a.Value)
		if base == &a.Value {
			return bytesSource{appended: isBuiltinAppend(base)}
		}
		at = srcPointOf(r.contextProvider.GetString(a.Position))
		if at == (srcPoint{}) {
			return bytesSource{}
		}
		if isBuiltinAppend(base) {
			return bytesSource{appended: true}
		}
		expr = base
	}
	return bytesSource{expr: expr}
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
	i := r.pattern.TypeArgIndex
	if r.pattern.DestFromAnyArg {
		i = r.namedBodyArg(edge)
	}
	body = argAt(edge, i)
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
// (`return json.Marshal(p)`), or a returned local, traced from the assignment
// that reaches the return (`b, _ := json.Marshal(p); return b`). A returned
// local that was appended other bytes on any return leaves fn unresolved.
func (r *ResponsePatternMatcherImpl) helperSerializedParam(fn *metadata.Function) string {
	param, appended := "", false
	consider := func(rv *metadata.CallArgument) {
		if rv.GetKind() == metadata.KindIdent {
			assigns := fn.AssignmentMap[rv.GetName()]
			// An update that appends other bytes changes what is returned, on any path.
			for i := range assigns {
				if a := &assigns[i]; isBuiltinAppend(&a.Value) && trimWhitespaceAppends(&a.Value) == &a.Value {
					appended = true
					return
				}
			}
			// return b, where b, _ := json.Marshal(p): as before, any such assignment
			// answers, so a fallback (`if err != nil { b = []byte("{}") }`) keeps the type.
			for _, a := range assigns {
				if idx, ok := r.matchBodyTransform(a.CalleeFunc, a.CalleePkg); ok &&
					a.Value.GetKind() == metadata.KindCall && len(a.Value.Args) > idx {
					if p := a.Value.Args[idx]; param == "" && p.GetKind() == metadata.KindIdent {
						param = p.GetName()
					}
					return
				}
			}
		}
		// Otherwise follow whitespace appends back from the return.
		src := r.traceBytes(rv, srcPointOf(rv.GetPosition()), func(name string) []metadata.Assignment {
			return fn.AssignmentMap[name]
		})
		appended = appended || src.appended
		payload := src.payload
		// return json.Marshal(p)
		if call := src.expr; call != nil && call.GetKind() == metadata.KindCall && call.Fun != nil {
			if idx, ok := r.matchBodyTransform(calleeNameOf(call.Fun), call.Fun.GetPkg()); ok && len(call.Args) > idx {
				payload = call.Args[idx]
			}
		}
		if param == "" && payload != nil && payload.GetKind() == metadata.KindIdent {
			param = payload.GetName()
		}
	}
	for i := range fn.Returns {
		for j := range fn.Returns[i] {
			consider(&fn.Returns[i][j])
		}
	}
	for i := range fn.ReturnVars {
		consider(&fn.ReturnVars[i])
	}
	if appended {
		return ""
	}
	return param
}

// trimWhitespaceAppends returns the slice that expr appends only JSON
// whitespace to, at any depth, or expr itself. `append(b, '\n')` holds the same
// document as b; an append of anything else, or of a value not known here,
// does not.
func trimWhitespaceAppends(expr *metadata.CallArgument) *metadata.CallArgument {
	for isBuiltinAppend(expr) && len(expr.Args) > 0 && allJSONWhitespace(expr.Args[1:]) {
		expr = expr.Args[0]
	}
	return expr
}

// allJSONWhitespace reports whether every argument is a constant holding nothing
// but the whitespace JSON allows around a document (RFC 8259, section 2): a
// byte (`'\n'`), or the string or converted string a `...` spreads.
func allJSONWhitespace(args []*metadata.CallArgument) bool {
	for _, a := range args {
		b, ok := constantBytes(a)
		if !ok || len(bytes.Trim(b, " \t\r\n")) != 0 {
			return false
		}
	}
	return true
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
