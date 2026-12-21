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
	"sync"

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
	// bufferSinks are the calls that flush a buffer's bytes to a writer, which
	// is the one forward question this otherwise-backward resolver asks (#471).
	bufferSinks []bufferSinkMatcher
	// requestTypeREs are the types that carry an HTTP REQUEST, and
	// headerRecvREs the types a Content-Type write is made on — both read by
	// HeaderWriteDetached to place a header map (issue #543).
	requestTypeREs []*regexp.Regexp
	headerRecvREs  []*regexp.Regexp

	printMu       sync.Mutex
	printTargets  map[printKey]printTarget
	printReplaced map[printKey]bool
}

type printKey struct {
	edge   *metadata.CallGraphEdge
	slot   string
	direct bool
}

type printTarget struct {
	writer *metadata.CallArgument
	flush  *metadata.CallGraphEdge
	buffer string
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
// wrong").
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
	t := r.leafType(arg, edge, make(map[string]bool, 4))
	if t == "" || matchAny(r.compatibleREs, t) {
		return false // unresolved, or a writer-compatible interface — keep
	}
	return true // resolved to something with no provenance to w — drop
}

// printWriter requires positive evidence. A print to an unresolved
// io.Writer could just as well be a log as a response.
func (r *responseDestResolver) printWriter(node TrackerNodeInterface) (*metadata.CallArgument, *bufferedPrint) {
	return r.printWriterAt(node.GetEdge(), node)
}

// Resolve only on a cache miss. Taking the address of a map element's
// copy on every visit would allocate even when the verdict is cached.
func (k printKey) argument() *metadata.CallArgument {
	if k.direct {
		return k.edge.Args[0]
	}
	arg := k.edge.ParamArgMap[k.slot]
	return &arg
}

// MatchNode checks direct operands without a chain. A parameter needs the
// invoking chain before its final caller and argument slot are known.
func (r *responseDestResolver) printWriterAt(edge *metadata.CallGraphEdge, node TrackerNodeInterface) (*metadata.CallArgument, *bufferedPrint) {
	if len(edge.Args) == 0 || !r.Enabled() {
		return nil, nil
	}
	r.printMu.Lock()
	defer r.printMu.Unlock()

	key := printKey{edge: edge, direct: true}
	if node != nil {
		if _, at, slot := followBinding(edge.Args[0], node, bindingRule{value: true, print: r}); at != nil {
			key = printKey{edge: at.GetEdge(), slot: slot}
		}
	}
	target, ok := r.printTargets[key]
	if !ok {
		target = r.resolvePrintTarget(key.argument(), key.edge, "")
		if r.printTargets == nil {
			r.printTargets = make(map[printKey]printTarget)
		}
		r.printTargets[key] = target
	}
	if target.flush == nil {
		return target.writer, nil
	}
	// A shared decision must not share a response's prefix or cursor.
	return target.writer, &bufferedPrint{flush: target.flush, at: callPoint(key.edge).pos, buffer: target.buffer}
}

// A helper can still write to its caller on one path. Whether the
// parameter can reach this use is independent of who called the helper.
func (r *responseDestResolver) writerReplaced(edge *metadata.CallGraphEdge, name string) bool {
	key := printKey{edge: edge, slot: name}
	if replaced, ok := r.printReplaced[key]; ok {
		return replaced
	}
	am, blocks := frameAssignments(edge.Caller)
	replaced := len(am[name]) != 0 && !incomingValueReaches(edge.Caller.Meta, am, blocks, name, callPoint(edge).pos)
	// A helper can redirect dst to a buffer, then flush it to a copy
	// saved before the redirect. Only the caller can identify that copy.
	if replaced {
		for _, arg := range edge.Args {
			if arg.GetKind() == metadata.KindIdent && arg.GetName() == name {
				t := r.resolvePrintTarget(arg, edge, name)
				replaced = t.flush == nil || !t.writer.Param || t.writer.GetName() != name
				break
			}
		}
	}
	if r.printReplaced == nil {
		r.printReplaced = make(map[printKey]bool)
	}
	r.printReplaced[key] = replaced
	return replaced
}

func (r *responseDestResolver) resolvePrintTarget(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, incoming string) printTarget {
	writer, buffer := r.printDestination(arg, edge, "")
	if writer != nil {
		return printTarget{writer: writer}
	}
	// A discard on one arm need not drain the buffer on the path to w.
	after := callPoint(edge).pos
	c, ok := r.contextProvider.(*ContextProviderImpl)
	if buffer == nil || !after.valid() || !ok {
		return printTarget{}
	}
	flow := c.controlFlow()
	var flush *metadata.CallGraphEdge
	var drains []codePos
	r.visitBufferSinks(buffer, edge, func(call *metadata.CallGraphEdge, w *metadata.CallArgument) bool {
		pos := callPoint(call).pos
		if !pos.valid() || !after.beforeOrAt(pos) || !flow.sameLiteral(after, pos) || flow.exclusive(after, pos) {
			return false
		}
		if dst, _ := r.printDestination(w, call, incoming); dst == nil {
			drains = append(drains, pos)
		} else if flush == nil || pos.beforeOrAt(callPoint(flush).pos) {
			flush, writer = call, dst
		}
		return false
	})
	if flush == nil {
		return printTarget{}
	}
	at := callPoint(flush).pos
	var previous codePos
	for _, drain := range drains {
		if !drain.beforeOrAt(at) {
			continue
		}
		// A guaranteed drain, or competing drains in alternative arms,
		// leaves no proven path from this print to the response.
		if flow.dominates(drain, at) || flow.postFollows(after, drain) {
			return printTarget{}
		}
		// A send in a third arm bypasses both drains. One returning
		// arm alone doesn't prove that a shared send still has bytes.
		if flow.exclusive(previous, drain) && flow.exclusive(drain, previous) &&
			(!flow.exclusive(previous, at) || !flow.exclusive(drain, at)) {
			return printTarget{}
		}
		previous = drain
	}
	return printTarget{writer: writer, flush: flush, buffer: bufferVarName(buffer)}
}

// printDestination returns a proven writer or the last named buffer on
// the alias chain, so a print to dst = &buf can meet buf.WriteTo(w).
func (r *responseDestResolver) printDestination(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, incoming string) (writer, buffer *metadata.CallArgument) {
	// A framework context can expose its writer as c.Writer or c.Response().
	// The same type on a local struct can be a recorder.
	point := callPoint(edge)
	for range maxHeaderOriginHops {
		if bufferVarName(arg) != "" {
			buffer = arg
		}
		if arg.GetKind() == metadata.KindIdent {
			if writes := pathVarAssignments(r.contextProvider, edge, arg.GetName()); len(writes) > 0 {
				next, at := r.printAlias(arg, writes, point, incoming)
				if next == nil || next == arg {
					return next, nil
				}
				arg, point = next, at
				continue
			}
		}
		if r.reachesWriter(arg, edge, make(map[string]bool, 4)) {
			return arg, nil
		}
		switch arg.GetKind() {
		case metadata.KindParen:
			arg = arg.X
		case metadata.KindCall, metadata.KindSelector:
			selector := arg
			if arg.GetKind() == metadata.KindCall {
				selector = arg.Fun
			}
			if selector.GetKind() != metadata.KindSelector || !r.writerTyped(arg) {
				return nil, buffer
			}
			owner := r.declaredType(selector.X, edge)
			if matchAny(r.requestTypeREs, owner) && matchAny(r.writerTypeREs, arg.GetType()) {
				// A context that is itself a writer supplies the media rule
				// even through c.Response().BodyWriter().
				if matchAny(r.writerTypeREs, owner) {
					return selector.X, nil
				}
				return arg, nil
			}
			if !matchAny(r.writerTypeREs, owner) {
				return nil, buffer
			}
			arg = selector.X
		default:
			return nil, buffer
		}
	}
	return nil, nil
}

// Sibling inline handlers share a name-keyed assignment map. Only the
// handler printing to dst can establish that its own dst is the response.
func (r *responseDestResolver) printAlias(arg *metadata.CallArgument, writes []metadata.Assignment, at readPoint, incoming string) (*metadata.CallArgument, readPoint) {
	c, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok {
		return nil, readPoint{}
	}
	var value *metadata.CallArgument
	var latest codePos
	flow := c.controlFlow()
	for i := range writes {
		a := &writes[i]
		pos := assignmentPos(c.meta, a)
		if pos.valid() && !flow.sameLiteral(pos, at.pos) {
			continue
		}
		// A later store can reach the print on the next trip around a loop.
		if pos.valid() && !pos.beforeOrAt(at.pos) && !flow.loopHolds(pos, at.pos, codePos{}) {
			continue
		}
		if _, ok := c.writeReaches(a, at); !ok {
			return nil, readPoint{}
		}
		if value == nil || latest.beforeOrAt(pos) {
			value, latest = &a.Value, pos
		}
	}
	if value == nil && arg.Param && ((incoming != "" && arg.GetName() == incoming) || matchAny(r.writerTypeREs, arg.GetType())) {
		return arg, at
	}
	return value, readPoint{pos: latest, strict: true}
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
		if t := r.leafType(arg, edge, make(map[string]bool, 4)); t == "" || matchAny(r.compatibleREs, t) {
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

	case metadata.KindCompositeLit, metadata.KindKeyValue:
		// A struct wrapping the writer: &loggingWriter{w} or
		// loggingWriter{ResponseWriter: w}. Any element (or key-value value)
		// that reaches the writer makes the wrapper a writer.
		for _, el := range arg.Args {
			if r.reachesWriter(el, edge, visited) {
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
