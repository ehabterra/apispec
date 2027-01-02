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
	"slices"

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
	return r.holdsOnlySinks(arg, edge, r.destinationRead(arg, edge), make(map[sinkRead]bool, 4))
}

// destinationRead is where a destination is read: where it is written in the
// source, which for `enc := json.NewEncoder(dst)` is not the encode. The zero
// point, which rules no write out, where the encoder variable was assigned more
// than once: which factory call reaches the encode is not known.
func (r *responseDestResolver) destinationRead(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) readPoint {
	if edge == nil {
		return readPoint{}
	}
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar || arg.GetKind() == metadata.KindParen) {
		arg = arg.X
	}
	if edge.ChainParent == nil && len(assignmentsAt(r.contextProvider, edge, edge.CalleeVarName)) > 1 {
		return readPoint{}
	}
	if arg != nil && arg.Meta != nil {
		if file, line, col := parsePosition(arg.GetPosition()); line > 0 {
			return readPoint{pos: codePos{file: file, line: line, col: col}}
		}
	}
	return callPoint(edge)
}

// sinkRead is one variable read at one point: the same name can hold different
// things at two places.
type sinkRead struct {
	name string
	at   readPoint
}

// reachingWrites returns the writes of name that can supply the value read at
// at: every write assignmentsAt lists, less the ones assignmentsReachingAt rules
// out, where source order and block nesting are enough to rule one out.
func (r *responseDestResolver) reachingWrites(edge *metadata.CallGraphEdge, name string, at readPoint) []metadata.Assignment {
	assigns := assignmentsAt(r.contextProvider, edge, name)
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil || !at.pos.valid() {
		return assigns
	}
	// What a statement writes, it writes after everything in it is read: such a
	// write neither supplies the value read nor replaces the one that does.
	own := func(a metadata.Assignment) bool {
		p := assignmentPos(impl.meta, &a)
		if !p.valid() || p.file != at.pos.file {
			return false
		}
		last := codePos{file: p.file, line: a.EndLine, col: a.EndCol}
		return at.strict && p == at.pos ||
			last.valid() && p.beforeOrAt(at.pos) && at.pos.beforeOrAt(last)
	}
	unwritten := slices.ContainsFunc(assigns, own)
	if len(assigns) <= 1 && !unwritten || !writesRunInOrder(impl, edge, name, assigns, at.pos) {
		return assigns
	}
	var again []metadata.Assignment
	if unwritten {
		// Unless a loop brings it round again, to be read on a later pass.
		for _, a := range assigns {
			if own(a) && impl.controlFlow().loops(assignmentPos(impl.meta, &a), codePos{}) {
				again = append(again, a)
			}
		}
		assigns = slices.DeleteFunc(slices.Clone(assigns), own)
		// The first pass reads what no write shows, such as a parameter.
		if len(assigns) == 0 {
			return nil
		}
	}
	reached := (&BasePatternMatcher{contextProvider: impl}).assignmentsReachingAt(assigns, at.pos)
	return append(slices.Clip(reached), again...)
}

// writesRunInOrder reports whether source order says which writes of name ran
// before the read at at. It does not past a `goto`, for a variable a `range`
// clause writes, across a function literal (which runs when it is called), for a
// write in the init statement of an `if` or a `switch`, between two arms of a
// conditional that a loop runs again, or from a loop's body to its condition or
// post statement, which are written above the body and run after it. Every write then counts: a body documented
// once too often is better than one that is sent and lost.
func writesRunInOrder(impl *ContextProviderImpl, edge *metadata.CallGraphEdge, name string, writes []metadata.Assignment, at codePos) bool {
	if edge == nil {
		return false
	}
	found := false
	for _, frame := range []*metadata.Call{&edge.Caller, edge.ParentFunction} {
		if frame == nil {
			continue
		}
		var vars *metadata.InterfaceVars
		switch fn, m := frameDecl(*frame); {
		case fn != nil:
			vars = fn.InterfaceVars
		case m != nil:
			vars = m.InterfaceVars
		default:
			continue
		}
		found = true
		if vars != nil && (vars.Jumps || slices.ContainsFunc(vars.Vars, func(v metadata.InterfaceVar) bool {
			return v.Name == name && v.Indirect
		})) {
			return false
		}
	}
	flow := impl.controlFlow()
	return found && !slices.ContainsFunc(writes, func(a metadata.Assignment) bool {
		p := assignmentPos(impl.meta, &a)
		return !p.valid() || p.file != at.file || !flow.sameLiteral(p, at) || !flow.inScope(p, at) ||
			flow.loopHolds(p, at, codePos{}) && flow.exclusive(p, at) ||
			headRunsAfter(flow, p, at)
	})
}

// headRunsAfter reports whether one loop runs both positions again while no one
// body of it holds them: one is in its condition or post statement.
func headRunsAfter(flow *blockIndex, write, at codePos) bool {
	region, again := flow.repeatedRegion(write, at)
	return again && region.Kind == metadata.BlockLoop && !flow.loopHolds(write, at, codePos{})
}

// holdsOnlySinks reports whether everything arg may hold is a sink. A local
// that is given the response writer on one path (`dst := w; if quiet { dst =
// sink }`) sends its body on that path.
//
// A variable is read at at (see destinationRead), and the value a write gave it
// at that write: `out := dst` holds what dst held there. memo holds the answer per read, false
// while it is being worked out, so a cycle (`a = b; b = a`) is not a sink.
func (r *responseDestResolver) holdsOnlySinks(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, at readPoint, memo map[sinkRead]bool) bool {
	for arg != nil {
		if arg.Var != nil {
			return r.holdsSink(arg.Var)
		}
		switch arg.GetKind() {
		case metadata.KindUnary, metadata.KindStar, metadata.KindParen:
			arg = arg.X
		case metadata.KindIdent:
			name := arg.GetName()
			read := sinkRead{name: name, at: at}
			if sink, ok := memo[read]; ok {
				return sink
			}
			memo[read] = false
			if addressedLocal(edge, name) {
				return false // `replace(&dst, w)` stores what no assignment shows
			}
			assigns := r.reachingWrites(edge, name, at)
			for i := range assigns {
				next := readPoint{pos: assignmentPos(r.metadata(), &assigns[i]), strict: true}
				if !r.holdsOnlySinks(&assigns[i].Value, edge, next, memo) {
					return false
				}
			}
			sink := len(assigns) > 0 && r.coveredBy(assigns, at)
			memo[read] = sink
			return sink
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

// coveredBy reports whether every path to the read passes one of these writes:
// one of them runs on every path ahead of it, or the arms of a conditional
// rewrite the variable between them. Otherwise it can still hold something no
// write records, such as a parameter's value, and is not proven to be a sink.
// Missing positions answer true, as the block facts do.
func (r *responseDestResolver) coveredBy(assigns []metadata.Assignment, at readPoint) bool {
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil || !at.pos.valid() {
		return true
	}
	flow := impl.controlFlow()
	writes := make([]codePos, 0, len(assigns))
	for i := range assigns {
		p := assignmentPos(impl.meta, &assigns[i])
		if flow.dominates(p, at.pos) && flow.inScope(p, at.pos) {
			return true
		}
		writes = append(writes, p)
	}
	return flow.rewrittenBefore(flow.declEntry(at.pos), writes, at.pos)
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
		// A literal has no provenance to resolve, and is no writer either:
		// slog.String("ip", ip) sends nothing (issue #1290).
		if arg == nil || arg.GetKind() == metadata.KindLiteral {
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

// isExchange reports whether arg is the request or the response writer itself.
func (r *responseDestResolver) isExchange(arg *metadata.CallArgument) bool {
	if arg == nil {
		return false
	}
	t := arg.GetType()
	return t != "" && (matchAny(r.requestTypeREs, t) || matchAny(r.writerTypeREs, t))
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
