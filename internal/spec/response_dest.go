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
	"regexp"

	"github.com/ehabterra/apispec/internal/metadata"
)

// responseDestResolver is the write-side counterpart of bodySourceResolver
// (issue #170). It decides whether an encoder's write destination is the HTTP
// response by PROVENANCE, not by guessing types: the response writer is the
// handler's writer parameter, so an encode is a response only when its
// destination traces — through parameters, local assignments, and struct
// construction — back to a value of a response-writer type.
//
// The two resolvers are deliberately symmetric: request gating traces a
// decoder's *source* bytes to a request body accessor (r.Body); response gating
// traces an encoder's *destination* to the response writer (w).
type responseDestResolver struct {
	contextProvider ContextProvider
	writerTypeREs   []*regexp.Regexp // types that ARE a response writer
	compatibleREs   []*regexp.Regexp // interfaces a response writer satisfies (io.Writer, ...)
	sinkVarREs      []*regexp.Regexp // package variables that hold a sink (io.Discard)
	// bufferSinks are the calls that flush a buffer's bytes to a writer, which
	// is the one forward question this otherwise-backward resolver asks (#471).
	bufferSinks []bufferSinkMatcher
	// requestTypeREs are the types that carry an HTTP REQUEST, and
	// headerRecvREs the types a Content-Type write is made on — both read by
	// HeaderWriteDetached to place a header map (issue #543).
	requestTypeREs []*regexp.Regexp
	headerRecvREs  []*regexp.Regexp
}

// newResponseDestResolver compiles the configured regexes once. Enabled()
// reports false when no writer types are configured; callers then fall back to
// prior (fully permissive) behaviour.
func newResponseDestResolver(cfg *APISpecConfig, contextProvider ContextProvider) *responseDestResolver {
	r := &responseDestResolver{contextProvider: contextProvider}
	if cfg == nil {
		return r
	}
	r.bufferSinks = compileBufferSinks(cfg.Framework.ResponseContext.BufferSinks)
	for _, p := range cfg.Framework.ResponseContext.WriterTypeRegexes {
		if re, err := cachedRegex(p); err == nil {
			r.writerTypeREs = append(r.writerTypeREs, re)
		}
	}
	for _, p := range cfg.Framework.ResponseContext.WriterCompatibleTypeRegexes {
		if re, err := cachedRegex(p); err == nil {
			r.compatibleREs = append(r.compatibleREs, re)
		}
	}
	sinks := cfg.Framework.ResponseContext.SinkVarRegexes
	if sinks == nil {
		sinks = sinkVars()
	}
	for _, p := range sinks {
		if re, err := cachedRegex(p); err == nil {
			r.sinkVarREs = append(r.sinkVarREs, re)
		}
	}
	for _, p := range cfg.Framework.RequestContext.TypeRegexes {
		if re, err := cachedRegex(p); err == nil {
			r.requestTypeREs = append(r.requestTypeREs, re)
		}
	}
	for _, w := range cfg.Framework.ResponseContext.ContentTypeWrites {
		if w.RecvTypeRegex == "" {
			continue
		}
		if re, err := cachedRegex(w.RecvTypeRegex); err == nil {
			r.headerRecvREs = append(r.headerRecvREs, re)
		}
	}
	return r
}

// Enabled reports whether writer types are configured. When false, the resolver
// is skipped and matchers keep their prior behaviour.
func (r *responseDestResolver) Enabled() bool {
	return r != nil && len(r.writerTypeREs) > 0
}

// ShouldDrop reports whether an encode to this destination must NOT be treated
// as the operation response. It drops only when the destination resolves to a
// concrete value that does not trace to the response writer — a bytes.Buffer, a
// hash, a log. A destination that reaches the writer (directly, through a
// parameter, an assignment, or struct construction), stays a writer-compatible
// interface (io.Writer), or cannot be resolved to a type is kept ("honest over
// wrong"), unless it names a known sink such as io.Discard.
func (r *responseDestResolver) ShouldDrop(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) bool {
	if !r.Enabled() {
		return false
	}
	if r.reachesWriter(arg, edge, make(map[string]bool, 4)) {
		return false // provenance reaches the handler's response writer — it's the response
	}
	// Backwards says where the destination came from; a buffer's answer is
	// always "a buffer". Forwards is the question the two shapes differ on:
	// whether anything takes this buffer's bytes to the writer (issue #471).
	if r.bufferReachesWriter(arg, edge, make(map[string]bool, 4)) {
		return false
	}
	return !r.possibleWriter(arg, edge)
}

// possibleWriter is the fallback after a destination has not been traced to
// the response writer. A compatible interface can still be the real writer,
// including one read through a struct field. A variable that holds a configured
// sink such as io.Discard cannot, though its declared type is io.Writer too.
func (r *responseDestResolver) possibleWriter(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) bool {
	t := r.leafType(arg, edge, make(map[string]bool, 4))
	if t != "" && !matchAny(r.compatibleREs, t) {
		return false
	}
	return !r.isSinkVar(arg, edge)
}

// isSinkVar reports whether arg holds a configured sink (SinkVarRegexes):
// the variable itself, a local given nothing else, or a package-level variable
// whose only value it is. Which variable an expression names is the type
// checker's answer, so a parameter or a field called Discard is never taken for
// io.Discard.
func (r *responseDestResolver) isSinkVar(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) bool {
	return r.holdsOnlySinks(arg, edge, make(map[string]bool, 4), make(map[string]bool, 4))
}

// reachingAssignments drops assignments unconditionally overwritten before edge
// by a later assignment that dominates edge and is dominated by the earlier one.
func reachingAssignments(cp ContextProvider, edge *metadata.CallGraphEdge, name string) []metadata.Assignment {
	assigns := assignmentsAt(cp, edge, name)
	if len(assigns) <= 1 {
		return assigns
	}
	impl, ok := cp.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return assigns
	}
	at := callPoint(edge)
	if !at.pos.valid() {
		return assigns
	}
	flow := impl.controlFlow()
	positions := make([]codePos, len(assigns))
	lastIdx := -1
	var lastPos codePos
	for i := range assigns {
		pos := assignmentPos(impl.meta, &assigns[i])
		positions[i] = pos
		if !pos.valid() || pos.file != at.pos.file || !at.above(pos) || !flow.dominates(pos, at.pos) || !flow.inScope(pos, at.pos) {
			continue
		}
		if lastIdx < 0 || (lastPos != pos && lastPos.beforeOrAt(pos)) {
			lastIdx, lastPos = i, pos
		}
	}
	if lastIdx < 0 {
		return assigns
	}
	out := make([]metadata.Assignment, 0, len(assigns))
	for i := range assigns {
		pos := positions[i]
		if i != lastIdx && pos.valid() && pos.file == lastPos.file && pos != lastPos && pos.beforeOrAt(lastPos) && flow.dominates(pos, lastPos) {
			continue
		}
		out = append(out, assigns[i])
	}
	return out
}

// holdsOnlySinks reports whether everything arg may hold is a sink. A local
// that is given the response writer on one path (`dst := w; if quiet { dst =
// sink }`) sends its body on that path.
func (r *responseDestResolver) holdsOnlySinks(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, seen, knownSink map[string]bool) bool {
	for arg != nil {
		if arg.Var != nil {
			return r.holdsSink(arg.Var)
		}
		switch arg.GetKind() {
		case metadata.KindUnary, metadata.KindStar, metadata.KindParen:
			arg = arg.X
		case metadata.KindIdent:
			name := arg.GetName()
			if knownSink[name] {
				return true
			}
			if seen[name] {
				return false
			}
			// Marked for its own walk only: another path may lead here again.
			seen[name] = true
			defer delete(seen, name)
			if addressedLocal(edge, name) {
				return false // `replace(&dst, w)` stores what no assignment shows
			}
			assigns := reachingAssignments(r.contextProvider, edge, name)
			for i := range assigns {
				if !r.holdsOnlySinks(&assigns[i].Value, edge, seen, knownSink) {
					return false
				}
			}
			if len(assigns) > 0 {
				knownSink[name] = true
				return true
			}
			return false
		case metadata.KindSelector:
			// Metadata read back from YAML names no variable; a selector on a
			// package still says which one it is.
			return arg.X != nil && arg.X.GetKind() == metadata.KindIdent && arg.X.GetType() == "" &&
				arg.Sel != nil && arg.X.GetPkg() == arg.Sel.GetPkg() &&
				matchAny(r.sinkVarREs, arg.Sel.GetPkg()+"."+arg.Sel.GetName())
		default:
			return false
		}
	}
	return false
}

// addressedLocal reports whether the function a call is in takes the address of
// its variable name, so something else may write it.
func addressedLocal(edge *metadata.CallGraphEdge, name string) bool {
	if edge == nil {
		return false
	}
	frames := []*metadata.Call{&edge.Caller, edge.ParentFunction}
	for _, frame := range frames {
		if frame == nil {
			continue
		}
		fn, m := frameDecl(*frame)
		if fn != nil && fn.LocalDecls[name].Addressed || m != nil && m.LocalDecls[name].Addressed {
			return true
		}
	}
	return false
}

// holdsSink follows a package-level variable through the initializers it is
// given to a configured sink. One that anything may write later holds whatever
// that stores, which can be the response writer, so it is not a sink.
func (r *responseDestResolver) holdsSink(v *metadata.PackageVar) bool {
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return false
	}
	seen := map[metadata.PackageVar]bool{}
	for v != nil && !seen[*v] {
		seen[*v] = true
		pkg, name := impl.GetString(v.Pkg), impl.GetString(v.Name)
		if matchAny(r.sinkVarREs, pkg+"."+name) {
			return true
		}
		if impl.reassignedPackageVar(pkg, name) {
			return false
		}
		v = initVarOf(impl.meta, pkg, name)
	}
	return false
}

// initVarOf is the package-level variable that initializes another, or nil.
func initVarOf(meta *metadata.Metadata, pkg, name string) *metadata.PackageVar {
	p := meta.Packages[pkg]
	if p == nil {
		return nil
	}
	for _, fileName := range meta.SortedFileNames(pkg) {
		if v := p.Files[fileName].Variables[name]; v != nil {
			return v.InitVar
		}
	}
	return nil
}

// AnyArgReachesWriter reports whether any of the call's arguments traces to the
// handler's response writer — the gate for a catch-all pattern that matches
// helpers with no agreed signature (issue #302).
//
// An argument that cannot be resolved counts as possibly-the-writer: the whole
// resolver is built to drop only what it can prove is NOT the response, and a
// catch-all must not become the one place that guesses the other way.
func (r *responseDestResolver) AnyArgReachesWriter(edge *metadata.CallGraphEdge) bool {
	if !r.Enabled() || edge == nil {
		return true // no writer types configured: gate is off, keep everything
	}
	for _, arg := range edge.Args {
		if arg == nil {
			continue
		}
		if r.reachesWriter(arg, edge, make(map[string]bool, 4)) {
			return true
		}
		if r.possibleWriter(arg, edge) {
			return true // unresolved, or writer-compatible — cannot rule it out
		}
	}
	return false
}

// reachesWriter reports whether the destination's provenance includes a value
// of a response-writer type. It follows address-of/deref, local assignments
// (dst := w), parameter boundaries (a helper's io.Writer param → the caller's
// w), and struct construction (&loggingWriter{w} — the writer embedded in a
// wrapper). This is the write-side mirror of bodySourceResolver.check.
func (r *responseDestResolver) reachesWriter(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, visited map[string]bool) bool {
	if arg == nil || edge == nil {
		return false
	}
	// Strip address-of and deref so &w and *w trace the same as w.
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar || arg.GetKind() == metadata.KindParen) {
		arg = arg.X
	}
	if arg == nil {
		return false
	}

	key := arg.ID()
	if visited[key] {
		return false
	}
	visited[key] = true

	switch arg.GetKind() {
	case metadata.KindIdent:
		return r.reachesWriterIdent(arg, edge, visited)

	case metadata.KindKeyValue:
		// The value is what the field holds; the key only names the field, and
		// a key whose field is of a writer type (`ResponseWriter: x`) says
		// nothing of what x is.
		//
		// A writer read from a field or a call (`c.Writer`, `c.Response()`) is
		// taken by its type here only, where a wrapper is built around it: a
		// field written to directly may hold a recorder.
		return r.reachesWriter(arg.Fun, edge, visited) || r.typedAsWriter(arg.Fun)

	case metadata.KindCompositeLit:
		// A struct wrapping the writer: &loggingWriter{w} or
		// loggingWriter{ResponseWriter: w}. Any element that reaches the writer
		// makes the wrapper a writer.
		for _, el := range arg.Args {
			if r.reachesWriter(el, edge, visited) || r.typedAsWriter(el) {
				return true
			}
		}
		if arg.X != nil && r.reachesWriter(arg.X, edge, visited) {
			return true
		}
		if arg.Sel != nil && r.reachesWriter(arg.Sel, edge, visited) {
			return true
		}
		return false

	case metadata.KindCall:
		// A constructor-function wrapper: ww := newResponseWriter(w). If any
		// argument reaches the writer, the constructed value wraps it, so the
		// call reaches the writer too. A sink constructor with no writer argument
		// (bytes.NewBufferString("{}"), sha256.New()) does not, and still drops.
		// Provenance-consistent with the composite-literal wrapper above.
		for _, a := range arg.Args {
			if r.reachesWriter(a, edge, visited) {
				return true
			}
		}
		return false
	}
	return false
}

// typedAsWriter reports whether an expression is typed as a response writer
// itself, not as something one satisfies.
func (r *responseDestResolver) typedAsWriter(arg *metadata.CallArgument) bool {
	if arg == nil || (arg.GetKind() != metadata.KindSelector && arg.GetKind() != metadata.KindCall) {
		return false
	}
	if t := arg.GetResolvedType(); t != "" && matchAny(r.writerTypeREs, t) {
		return true
	}
	return matchAny(r.writerTypeREs, arg.GetType())
}

// reachesWriterIdent traces an ident to the handler's response-writer
// PARAMETER — not merely to any writer-typed value. A writer type alone is not
// provenance: a locally-constructed httptest.NewRecorder() is writer-typed but
// is not the handler's `w` (CodeRabbit review on PR #181). So a local (an ident
// with an assignment in scope) is judged by its assigned provenance, and only
// an unassigned ident — the handler/helper parameter itself — is accepted on
// its writer type.
func (r *responseDestResolver) reachesWriterIdent(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, visited map[string]bool) bool {
	name := arg.GetName()
	if name == "" {
		return false
	}

	// Local assignments come FIRST: dst := w, lw := &loggingWriter{w},
	// rec := httptest.NewRecorder(). The local's provenance is its RHS, not its
	// declared type. latestAssignment checks the call edge's map then the
	// enclosing handler function's scope (a destination assigned in the handler
	// body lives on the Function, not on the Encode call edge).
	if rhs := latestAssignment(r.contextProvider, edge, name); rhs != nil {
		if rhs.Meta == nil {
			rhs.Meta = arg.Meta
		}
		return r.reachesWriter(rhs, edge, visited)
	}

	// No local assignment: the ident is a parameter (or free var). The handler's
	// writer parameter is accepted on its writer type — this is where provenance
	// to `w` is seeded.
	if matchAny(r.writerTypeREs, r.identType(arg, edge)) {
		return true
	}

	// Parameter boundary: a helper's writer parameter traced up to the caller's
	// argument. TraceVariableOrigin yields a synthesized ident with the origin's
	// type; a writer type there means the destination is the response writer.
	callerName := r.contextProvider.GetString(edge.Caller.Name)
	if name == callerName {
		return false // guard against pathological self-recursion
	}
	if meta := r.metadata(); meta != nil {
		callerPkg := r.contextProvider.GetString(edge.Caller.Pkg)
		_, _, originArg, _ := metadata.TraceVariableOrigin(name, callerName, callerPkg, meta)
		if originArg != nil && originArg != arg {
			if t := originArg.GetResolvedType(); t != "" && matchAny(r.writerTypeREs, t) {
				return true
			}
			if matchAny(r.writerTypeREs, originArg.GetType()) {
				return true
			}
		}
	}
	return false
}

// leafType resolves the destination expression to the concrete type of its
// underlying value, used to distinguish a resolved concrete non-writer (drop)
// from an unresolved or interface destination (keep). Address-of/deref are
// stripped, and an ident is followed through its latest local assignment so an
// interface-typed variable reassigned to a concrete value (`var d io.Writer =
// w; d = &bytes.Buffer{}`) is classified by that concrete value rather than its
// declared interface type.
func (r *responseDestResolver) leafType(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, visited map[string]bool) string {
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar || arg.GetKind() == metadata.KindParen) {
		arg = arg.X
	}
	if arg == nil {
		return ""
	}
	switch arg.GetKind() {
	case metadata.KindIdent:
		if key := arg.ID(); !visited[key] {
			visited[key] = true
			if rhs := latestAssignment(r.contextProvider, edge, arg.GetName()); rhs != nil {
				if t := r.leafType(rhs, edge, visited); t != "" {
					return t
				}
			}
		}
		return r.identType(arg, edge)
	case metadata.KindSelector, metadata.KindCall, metadata.KindCompositeLit:
		if t := arg.GetResolvedType(); t != "" {
			return t
		}
		if t := arg.GetType(); t != "" {
			return t
		}
		// A composite literal (bytes.Buffer{}) carries its type on arg.X, not on
		// Type/ResolvedType — render it via the context provider.
		return r.contextProvider.GetArgumentInfo(arg)
	}
	return ""
}

// identType returns the ident's declared type, preferring the resolved type.
// Falls back to the concrete type recorded on a local assignment, then to a
// call-graph origin trace. Mirrors bodySourceResolver.identType.
func (r *responseDestResolver) identType(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) string {
	if arg == nil {
		return ""
	}
	if t := arg.GetResolvedType(); t != "" {
		return t
	}
	if t := arg.GetType(); t != "" {
		return t
	}
	if edge != nil && len(edge.AssignmentMap) > 0 {
		if assigns, ok := edge.AssignmentMap[arg.GetName()]; ok {
			for i := len(assigns) - 1; i >= 0; i-- {
				if t := r.contextProvider.GetString(assigns[i].ConcreteType); t != "" {
					return t
				}
			}
		}
	}
	if meta := r.metadata(); meta != nil && edge != nil {
		callerName := r.contextProvider.GetString(edge.Caller.Name)
		callerPkg := r.contextProvider.GetString(edge.Caller.Pkg)
		_, _, originArg, _ := metadata.TraceVariableOrigin(arg.GetName(), callerName, callerPkg, meta)
		if originArg != nil && originArg != arg {
			if t := originArg.GetResolvedType(); t != "" {
				return t
			}
			return originArg.GetType()
		}
	}
	return ""
}

func (r *responseDestResolver) metadata() *metadata.Metadata {
	if impl, ok := r.contextProvider.(*ContextProviderImpl); ok {
		return impl.meta
	}
	return nil
}
