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
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// headerOrigin is what a header map was shown to belong to.
type headerOrigin int

const (
	// headerOriginUnknown could not be placed, so it is kept: the resolver
	// drops only what it can prove is not the response (golden rule #7).
	headerOriginUnknown headerOrigin = iota
	// headerOriginResponse traces to the handler's response writer.
	headerOriginResponse
	// headerOriginDetached was built where the handler's writer never reached
	// it — an outbound request, a literal header map, a recorder.
	headerOriginDetached
)

// maxHeaderOriginHops bounds the walk back through chains, assignments,
// selectors and parameter bindings; it is also what ends a cycle.
const maxHeaderOriginHops = 16

// maxApartVisits bounds the values one WriterDetached call looks at, and so
// ends a cycle too. A count, not a depth: a literal reads every one of its
// parts, so a few levels that each name the one below many times over are
// shallow and still exponential (golden rule #6). Real wrappers take a handful.
const maxApartVisits = 256

// HeaderWriteDetached reports whether a Content-Type header write is PROVABLY
// made on something other than the response, so it declares nothing about this
// operation's body (issue #543).
//
// The generic write-destination gate cannot answer this. It resolves a
// destination through resolveReceiverSource, which is built for the factory
// shape — `json.NewEncoder(w).Encode(v)`, the writer being the factory's first
// argument — and a header write is not one: `w.Header().Set` hands `Header()`
// no argument, `req.Header.Set` is made on a field, and `h.Set` on a variable
// holding a literal. It returned nothing for all three, the pattern does not
// drop an unresolved destination, and so the gate admitted every header write
// in a handler's call graph: an outbound request's
// `req.Header.Set("Content-Type", "application/x-www-form-urlencoded")` three
// calls from a redirect-only handler was documented as its 200 body.
//
// What decides a header write is where the header MAP came from, followed back
// through what each call is made on:
//
//   - a method's result is its receiver's (`w.Header()` → `w`);
//   - a variable is its assignment's, and a parameter its caller's argument;
//   - a map read as a FIELD belongs to the field's owner, and an owner that
//     carries a REQUEST and is no writer (`r.Header`, `c.Request.Header`) is
//     the request's header — a proxy rewriting what it forwards, not a
//     response;
//   - a composite literal or `make` is detached, and so is an owner a plain
//     function builds whose type is neither the writer nor the header map
//     (`httptest.NewRecorder()`, `http.NewRequest(…)`).
//
// Only detached is dropped. Every rule above is read from configuration —
// request types, writer types, the types a Content-Type write is made on — so
// a framework context that both carries the request and writes the response
// (gin's `c.Header(k, v)`, echo's `c.Response().Header()`) is never mistaken for
// either one: it is only ever the RECEIVER of the write, which is not a
// position any of those rules reads.
func (r *responseDestResolver) HeaderWriteDetached(node TrackerNodeInterface) bool {
	if r == nil || !r.Enabled() || node == nil || node.GetEdge() == nil {
		return false
	}
	return r.callOrigin(node.GetEdge(), node, 0) == headerOriginDetached
}

// WriterDetached reports whether the writer a status is written to is PROVABLY
// not the response's (issue #828): a recorder handed to a helper that takes an
// http.ResponseWriter, or a buffer handed to a renderer that writes a status only
// when its io.Writer is one (`if resp, ok := w.(http.ResponseWriter); ok`).
//
// Asked only of a write made on a writer. A framework context's `c.Status(n)`
// is made on the context, and a responder's `p.Respond(w, n)` on the responder:
// how either value was built says nothing about where the response goes.
func (r *responseDestResolver) WriterDetached(node TrackerNodeInterface) bool {
	if r == nil || !r.Enabled() || node == nil || node.GetEdge() == nil || !r.madeOnWriter(node.GetEdge()) {
		return false
	}
	// The write's own argument is a node too and carries the write's edge, but
	// the frame's parameters are bound one node up, at the call itself.
	for p := node.GetParent(); p != nil && node.GetArgument() != nil && p.GetEdge() == node.GetEdge(); p = node.GetParent() {
		node = p
	}
	return r.builtApart(node.GetEdge().Receiver, node, &apartWalk{visits: maxApartVisits, stores: map[apartVar]bool{}})
}

// apartWalk is the state of one WriterDetached call.
type apartWalk struct {
	// visits is what is left of maxApartVisits; once spent, nothing more is
	// proven and the value may hold the response.
	visits int
	// stores are the variables whose stores were taken up. Each is read once: a
	// variable stored into another leads back to itself through it, and every
	// answer is only conjoined with the rest, so the first reading settles it.
	stores map[apartVar]bool
}

// apartVar is a variable in the frame a node belongs to.
type apartVar struct {
	frame TrackerNodeInterface
	name  string
}

// calleeFrame evaluates a value in the body of a function that a call made in
// caller's frame runs. The function may have no node of its own to read from:
// one that only stores an argument makes no call.
type calleeFrame struct {
	callSiteFrame
	caller TrackerNodeInterface
	// bound is what each parameter was given, and the receiver among them.
	bound map[string]*metadata.CallArgument
}

// madeOnWriter reports whether a call is a method of a type configured as a
// response writer, or as one a response writer satisfies. The owner is rendered
// without its pointer, which the two configurations place differently.
func (r *responseDestResolver) madeOnWriter(call *metadata.CallGraphEdge) bool {
	isWriter := func(owner string) bool {
		return matchAny(r.writerTypeREs, owner) || matchAny(r.compatibleREs, owner)
	}
	recv := strings.TrimPrefix(r.contextProvider.GetString(call.Callee.RecvType), "*")
	return recv != "" && isWriter(qualifyOwner(r.contextProvider.GetString(call.Callee.Pkg), recv)) ||
		slices.ContainsFunc(recvForms(r.contextProvider, &call.Callee), isWriter)
}

// builtApart reports whether a value, evaluated in node's frame, was built in
// sight from nothing that can hold the response: a literal, or a constructor's
// result, all of whose parts were too. Anything that came from elsewhere — a
// field (`ctx.Resp`, gin's `c.Writer`), a parameter no caller in sight binds, a
// captured variable — may hold it, and so may whatever wraps it:
// `&statusWriter{c.Writer}`, `newStatusWriter(c)`. That is not judged by type,
// since any application type can carry the writer (golden rule #7).
func (r *responseDestResolver) builtApart(arg *metadata.CallArgument, node TrackerNodeInterface, walk *apartWalk) bool {
	addressed := false
	for arg != nil {
		switch arg.GetKind() {
		case metadata.KindUnary:
			addressed = true
			arg = arg.X
			continue
		case metadata.KindStar, metadata.KindParen, metadata.KindTypeAssert:
			arg = arg.X
			continue
		}
		break
	}
	if arg == nil || node == nil || node.GetEdge() == nil {
		return false
	}
	if plainData(arg.TypeRef()) || basicValue(arg) {
		return true
	}
	if walk.visits--; walk.visits < 0 {
		return false
	}
	allApart := func(parts []*metadata.CallArgument) bool {
		return !slices.ContainsFunc(parts, func(part *metadata.CallArgument) bool {
			if part != nil && part.GetKind() == metadata.KindKeyValue {
				part = part.Fun
			}
			return !r.builtApart(part, node, walk)
		})
	}
	edge := node.GetEdge()
	switch arg.GetKind() {
	case metadata.KindLiteral:
		return true
	case metadata.KindIdent:
		if rhs := latestAssignment(r.contextProvider, edge, arg.GetName()); rhs != nil {
			return r.builtApart(rhs, node, walk) && r.storesApart(arg.GetName(), node, walk)
		}
		if frame, ok := node.(*calleeFrame); ok {
			return r.builtApart(frame.bound[arg.GetName()], frame.caller, walk)
		}
		// One call at a time: a frame the value passes through can store into it.
		if passed, at := argViaParent(arg, node); passed != nil && at != nil {
			return r.builtApart(passed, at, walk) && (!r.projectValue(arg) || r.storesApart(arg.GetName(), node, walk))
		}
		// `var buf bytes.Buffer`, then `render(&buf, …)`: nothing is assigned to
		// read an origin from, so the type answers. One the project declares
		// may have been given the writer since.
		return addressed && r.libraryValue(arg)
	case metadata.KindCompositeLit:
		return allApart(arg.Args)
	case metadata.KindCall:
		fun := arg.Fun
		if fun != nil && fun.GetKind() == metadata.KindSelector && fun.ReceiverType != nil {
			return r.builtApart(fun.X, node, walk) && allApart(arg.Args)
		}
		// A local function can return what it captured, as no argument shows.
		if fun != nil && fun.GetKind() == metadata.KindIdent &&
			latestAssignment(r.contextProvider, edge, fun.GetName()) != nil {
			return false
		}
		return r.functionResultOrigin(arg) == headerOriginDetached && allApart(arg.Args)
	}
	return false
}

// plainData reports whether a type is made of basic values alone (`[]byte`), and
// so holds no writer whatever it was read from.
func plainData(ref *typemodel.TypeRef) bool {
	for ref != nil && ref.Elem != nil && (ref.Key == nil || plainData(ref.Key)) {
		ref = ref.Elem
	}
	return ref.IsNamed() && ref.Pkg == "" && basicTypes[ref.Name]
}

// storesApart reports whether nothing the function stores into the variable
// name can hold the response: `x := &statusWriter{}`, then
// `x.ResponseWriter = w`, wraps it as the literal would, and so do
// `x.inner.ResponseWriter = w` and `*x = statusWriter{w}`. A function it hands
// the variable to can store there too (handedApart).
//
// A store through another variable counts when that one may lead to the same
// value: `y := x`, then `y.ResponseWriter = w`. Any variable given a value that
// mentions name is taken to, whether assigned it (`o := outer{x}`, `y :=
// wrap(x)`) or stored it (`o.in = x`): one too many only leaves the writer
// unproven. The stores are only conjoined, so their order does not matter.
func (r *responseDestResolver) storesApart(name string, node TrackerNodeInterface, walk *apartWalk) bool {
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	self := apartVar{node, name}
	if !ok || impl.meta == nil || walk.stores[self] {
		return true
	}
	walk.stores[self] = true
	// Not by name where the function is declared: a parameter that is only stored
	// into is assigned nowhere. A literal's are its enclosing declaration's.
	assignments := callerAssignmentMap(impl, node.GetEdge(), name)
	if body := r.declaredBody(&node.GetEdge().Caller); body.found {
		assignments = body.assigns
	}
	// Every assignment in scope, by the variable it goes into or through.
	into := map[string][]*metadata.Assignment{}
	for _, assigns := range assignments {
		for i := range assigns {
			root := &assigns[i].Lhs
			for root != nil && root.GetKind() != metadata.KindIdent {
				root = root.X
			}
			if root != nil {
				into[root.GetName()] = append(into[root.GetName()], &assigns[i])
			}
		}
	}
	leads := map[string]bool{name: true}
	mentions := func(a *metadata.Assignment) bool { return mentionsAny(&a.Value, leads) }
	for grown := true; grown; {
		grown = false
		for v, assigns := range into {
			if !leads[v] && slices.ContainsFunc(assigns, mentions) {
				leads[v], grown = true, true
			}
		}
	}
	for v := range leads {
		for _, a := range into[v] {
			if a.Lhs.GetKind() != metadata.KindIdent && !r.builtApart(&a.Value, node, walk) {
				return false
			}
		}
	}
	for _, call := range impl.meta.Callers[node.GetEdge().Caller.BaseID()] {
		if !r.handedApart(call, leads, node, walk) {
			return false
		}
	}
	return true
}

// handedApart reports whether a call, made in node's frame, leaves what the
// variables in leads hold apart from the response. `attach(x, w)` may store w
// into x, and so may `x.Reset(w)`: what the function stores there is judged as
// the caller's own stores are. One whose body is not analyzed is taken to store
// any writer it is given.
//
// An argument is followed only as a value of a concrete type the project
// declares. A library's own, such as a recorder, has no field to give away, and
// `io.Copy(w, rec.Body)` hands both over without storing either. A receiver can
// be an interface too, whose method may be the one that stores:
// `var y resetter = x`, then `y.Reset(w)`.
func (r *responseDestResolver) handedApart(call *metadata.CallGraphEdge, leads map[string]bool, node TrackerNodeInterface, walk *apartWalk) bool {
	handed := func(arg *metadata.CallArgument) bool {
		return arg != nil && mentionsAny(arg, leads) && r.projectValue(arg)
	}
	onLead := call.Receiver != nil && mentionsAny(call.Receiver, leads) && !r.libraryValue(call.Receiver)
	if !onLead && !slices.ContainsFunc(call.Args, handed) {
		return true
	}
	body := r.declaredBody(&call.Callee)
	if !body.found {
		return !slices.ContainsFunc(call.Args, func(arg *metadata.CallArgument) bool {
			return arg != nil && !mentionsAny(arg, leads) && r.writerTyped(arg) && !r.builtApart(arg, node, walk)
		})
	}
	if walk.visits--; walk.visits < 0 {
		return false
	}
	frame := &calleeFrame{
		callSiteFrame: callSiteFrame{edge: &metadata.CallGraphEdge{Caller: call.Callee}},
		caller:        node,
		bound:         map[string]*metadata.CallArgument{},
	}
	for param, arg := range call.ParamArgMap {
		frame.bound[param] = &arg
	}
	if body.recv != "" && call.Receiver != nil {
		frame.bound[body.recv] = call.Receiver
	}
	for param, arg := range frame.bound {
		if (handed(arg) || onLead && param == body.recv) && !r.storesApart(param, frame, walk) {
			return false
		}
	}
	return true
}

// storingBody is what storesApart reads of a function's declaration.
type storingBody struct {
	found   bool
	recv    string // the receiver's name, "" for a function
	assigns map[string][]metadata.Assignment
}

// declaredBody finds the declaration of a function or method among the analyzed
// packages.
func (r *responseDestResolver) declaredBody(fn *metadata.Call) storingBody {
	meta := r.metadata()
	if meta == nil {
		return storingBody{}
	}
	pkg, name := r.contextProvider.GetString(fn.Pkg), r.contextProvider.GetString(fn.Name)
	if recv := r.contextProvider.GetString(fn.RecvType); recv != "" {
		if m := findMethodByName(meta, pkg, recv, name); m != nil {
			return storingBody{found: true, recv: m.RecvName, assigns: m.AssignmentMap}
		}
		return storingBody{}
	}
	if f := meta.FunctionInPackage(pkg, name); f != nil {
		return storingBody{found: true, assigns: f.AssignmentMap}
	}
	return storingBody{}
}

// mentionsAny reports whether an expression names one of the variables.
func mentionsAny(arg *metadata.CallArgument, names map[string]bool) bool {
	return slices.ContainsFunc(identsIn(arg, wrapperExprDepth), func(id string) bool { return names[id] })
}

// projectValue reports whether a value is of a concrete type the analyzed
// project declares, or points to one.
func (r *responseDestResolver) projectValue(arg *metadata.CallArgument) bool {
	meta := r.metadata()
	if meta == nil {
		return false
	}
	pkg, name := namedTypeOf(arg)
	t := findType(meta, pkg, name)
	return t != nil && r.contextProvider.GetString(t.Kind) != "interface"
}

// namedTypeOf is the named type a value is of, or points to, "" when it has no
// name. A type the value's own package declares is recorded bare (`statusWriter`,
// and `Header` for an http.Request's field) where a pointer to it is qualified,
// so a bare name is read as that package's. That takes in predeclared names
// (`error`), which neither caller mistakes for a type declared there.
func namedTypeOf(arg *metadata.CallArgument) (pkg, name string) {
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindParen) {
		arg = arg.X
	}
	ref := arg.TypeRef()
	for ref != nil && ref.Kind == typemodel.KindPointer {
		ref = ref.Elem
	}
	if !ref.IsNamed() {
		return "", ""
	}
	if ref.Pkg == "" {
		return arg.GetPkg(), ref.Name
	}
	return ref.Pkg, ref.Name
}

// writerTyped reports whether a value's static type is a configured response
// writer, or one a response writer satisfies.
func (r *responseDestResolver) writerTyped(arg *metadata.CallArgument) bool {
	t := arg.GetType()
	return matchAny(r.writerTypeREs, t) || matchAny(r.compatibleREs, t)
}

// libraryValue reports whether a value is of a named type that is no writer and
// that a package outside the analyzed project declares, or points to one.
func (r *responseDestResolver) libraryValue(arg *metadata.CallArgument) bool {
	meta := r.metadata()
	pkg, name := namedTypeOf(arg)
	if meta == nil || pkg == "" || meta.Packages[pkg] != nil {
		return false
	}
	owner := qualifyOwner(pkg, name)
	return !matchAny(r.writerTypeREs, owner) && !matchAny(r.compatibleREs, owner)
}

// callOrigin is the origin of what a call is made on: the root of its chain,
// then that root's recorded receiver. The write call's own receiver IS the
// header map, unless the call was chained — then the map is a method result,
// and the root is its owner.
func (r *responseDestResolver) callOrigin(call *metadata.CallGraphEdge, node TrackerNodeInterface, hops int) headerOrigin {
	isMap := true
	for call != nil && call.ChainParent != nil && hops < maxHeaderOriginHops {
		call = call.ChainParent
		isMap = false
		hops++
	}
	if call == nil || call.Receiver == nil || hops >= maxHeaderOriginHops {
		return headerOriginUnknown
	}
	return r.valueOrigin(call.Receiver, node, isMap, hops+1)
}

// valueOrigin places one value, evaluated in node's frame. isMap says the value
// IS the header map rather than something that produced it, which is the one
// position where a field read says whose header it is.
func (r *responseDestResolver) valueOrigin(arg *metadata.CallArgument, node TrackerNodeInterface, isMap bool, hops int) headerOrigin {
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar || arg.GetKind() == metadata.KindParen) {
		arg = arg.X
	}
	if arg == nil || node == nil || hops >= maxHeaderOriginHops {
		return headerOriginUnknown
	}
	edge := node.GetEdge()
	if edge == nil {
		return headerOriginUnknown
	}
	// Provenance to the writer wins over any construction on the way: a
	// wrapper built around w (`&loggingWriter{w}`) IS the response.
	if r.reachesWriter(arg, edge, make(map[string]bool, 4)) {
		return headerOriginResponse
	}
	switch arg.GetKind() {
	case metadata.KindIdent:
		if rhs := latestAssignment(r.contextProvider, edge, arg.GetName()); rhs != nil {
			return r.valueOrigin(rhs, node, isMap, hops+1)
		}
		// No assignment in scope: a parameter, whose value is the caller's
		// argument for it — `setType(req.Header)` reaching `h.Set(…)`.
		if resolved, at := resolveArgThroughParams(arg, node); resolved != nil && resolved != arg && at != nil {
			return r.valueOrigin(resolved, at, isMap, hops+1)
		}
		return headerOriginUnknown
	case metadata.KindSelector:
		if arg.X == nil {
			return headerOriginUnknown
		}
		// The map is a FIELD, so it is its owner's. An owner that carries the
		// request and is no writer makes it the request's header. Not read for
		// a selector that merely leads to the map (`c.Writer` in
		// `c.Writer.Header()`): there the owner exposes a writer, and gin's
		// context carries the request too.
		if isMap {
			owner := r.declaredType(arg.X, edge)
			if owner != "" && matchAny(r.requestTypeREs, owner) && !matchAny(r.writerTypeREs, owner) {
				return headerOriginDetached
			}
		}
		return r.valueOrigin(arg.X, node, false, hops+1)
	case metadata.KindCompositeLit:
		return headerOriginDetached
	case metadata.KindCall:
		fun := arg.Fun
		// A METHOD's result belongs to its receiver — unless the result is
		// itself the writer (`resp := c.Response()`), which answers outright.
		// handleSelector records the receiver type only when the selected
		// object is a method, which is what tells `w.Header()` from the
		// package-qualified `http.NewRequest(…)`.
		if fun != nil && fun.GetKind() == metadata.KindSelector && fun.ReceiverType != nil {
			if matchAny(r.writerTypeREs, arg.GetType()) {
				return headerOriginResponse
			}
			return r.valueOrigin(fun.X, node, false, hops+1)
		}
		return r.functionResultOrigin(arg)
	}
	return headerOriginUnknown
}

// functionResultOrigin places the result of a plain function call none of
// whose arguments reaches the writer, by what it returns.
//
// A result that IS a header map — or anything else a Content-Type write is made
// on — can be anyone's: `hdr := func() http.Header { return w.Header() }`
// returns the response's through a capture no argument shows, so it stays
// unknown (review of #545). An OWNER the function builds is judged the way the
// encoder gate judges a destination (ShouldDrop): the writer is kept, and a
// concrete type with no provenance to it — a recorder, a request — is not the
// response. `make`/`new` construct in place and are detached outright.
func (r *responseDestResolver) functionResultOrigin(call *metadata.CallArgument) headerOrigin {
	if fun := call.Fun; fun != nil && fun.GetKind() == metadata.KindIdent && fun.GetPkg() == "" {
		switch fun.GetName() {
		case "make", "new":
			return headerOriginDetached
		}
	}
	t := call.GetType()
	switch {
	case t == "":
		return headerOriginUnknown
	case matchAny(r.writerTypeREs, t):
		return headerOriginResponse
	case matchAny(r.headerRecvREs, t), matchAny(r.compatibleREs, t):
		return headerOriginUnknown
	}
	return headerOriginDetached
}

// declaredType is a value's static type: the one it was declared with when
// metadata recorded it, else the one leafType reaches. Declared first, because
// the question is what the owner IS — `req, err := http.NewRequest(…)` assigns
// from a tuple, which records no type on the call, and leafType would then
// render the call expression rather than name a type.
func (r *responseDestResolver) declaredType(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) string {
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar || arg.GetKind() == metadata.KindParen) {
		arg = arg.X
	}
	if arg == nil {
		return ""
	}
	if t := arg.GetResolvedType(); t != "" {
		return t
	}
	if t := arg.GetType(); t != "" {
		return t
	}
	return r.leafType(arg, edge, make(map[string]bool, 4))
}
