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
)

// Forwarded parameter bindings (issue #636).
//
// A helper that hands its own parameter on to another registering helper
//
//	func IdReg(g *gin.RouterGroup, p string)        { g.GET(p, h) }
//	func WrapReg(parent *gin.RouterGroup, p string) { IdReg(parent, p) }
//
// binds IdReg's `g` to whatever WrapReg's caller passed — and WrapReg has one
// caller per group: WrapReg(a, "/one"), WrapReg(b, "/two"). The binding at the
// IdReg call site is not one fact but one per invocation of WrapReg. Tracing
// `parent` to its origin answers with the FIRST call site only, so every
// caller's routes were hung under `a`'s group, and the call site that passed
// an inline group lost its routes altogether (the trace found no variable).
//
// A forwarded binding is therefore resolved through every call site of the
// forwarding function, recursively, into a DAG of frames: each call site's
// argument node (the same frame a direct binding uses, see bindingFrames)
// hangs beneath the frame or producer of the invocation that called it. The
// group's prefix reaches the registration by containment under its own
// producer, and every argument the registration reads from a forwarded
// parameter — the path above — resolves through the frames above it, one
// invocation at a time.
//
// Every frame is shared by the invocations that pass through it, so the
// structure is linear in the call sites, not in the chains through them.

// forwardLink is one call site of a forwarding function: the call, the
// argument it passes for the forwarded parameter, and where that argument
// comes from — a producer in the caller's own scope (top) or the caller's own
// forwarded parameter in turn (up).
type forwardLink struct {
	edge     *metadata.CallGraphEdge
	frame    childSpec
	hasFrame bool
	top      returnPlace
	up       *forwardParam
	// inline is the argument itself when it is a call that is its own
	// producer (`WrapReg(r.Group("/rc"))`): see forwardAttach.inline.
	inline *metadata.CallArgument
}

// forwardParam is a parameter of one function forwarded from its call sites.
// full reports that every call site resolved; tops lists every producer the
// parameter can hold, outermost. deferred records that some call site's answer
// waited on a pending binding, so a memoised copy defers its reader as the
// first computation did (see returnResolver.defers).
type forwardParam struct {
	links    []forwardLink
	tops     []returnPlace
	full     bool
	deferred bool
}

// forwards reports whether arg, passed at edge, is a parameter of edge's
// caller: the value is then whatever each invocation of the caller passed.
// A same-named local (recorded among the call-result assignments) shadows the
// parameter, as paramPlace reads it.
func (r *returnResolver) forwards(arg metadata.CallArgument, edge *metadata.CallGraphEdge) bool {
	if arg.GetKind() != metadata.KindIdent {
		return false
	}
	name := arg.GetName()
	if len(r.localRels[name+"\x00"+edge.Caller.BaseID()]) > 0 {
		return false
	}
	callers := r.t.meta.Callees[edge.Caller.BaseID()]
	if len(callers) == 0 {
		return false
	}
	_, isParam := callers[0].ParamArgMap[name]
	return isParam
}

// forwardOf resolves the parameter name of the caller of edge through every
// call site of that caller. ok is false while some call site's answer waits
// on a pending binding (see resolvePending).
func (r *returnResolver) forwardOf(name string, edge *metadata.CallGraphEdge, hops int) (fp *forwardParam, ok bool) {
	before := r.defers
	fp = r.forwardParamOf(name, &edge.Caller, hops)
	return fp, r.defers == before
}

// forwardParamOf builds the forwardParam for parameter name of fn, memoised
// per resolvePending pass. A nil answer is a parameter reached again while it
// is being resolved.
func (r *returnResolver) forwardParamOf(name string, fn *metadata.Call, hops int) *forwardParam {
	if hops > maxReturnHops {
		r.capped++
		return &forwardParam{}
	}
	mk := name + "\x00" + fn.BaseID()
	if fp, seen := r.forwardMemo[mk]; seen {
		// nil: reached again while it is being resolved — a recursive helper
		// forwarding its own parameter, which no invocation chain ends.
		//
		// A deferred answer is replayed as a deferral: a second claim on the
		// same parameter would otherwise take the incomplete answer as settled
		// and be dropped while the first waits for the binding.
		if fp != nil && fp.deferred {
			r.defers++
		}
		return fp
	}
	if r.forwardMemo == nil {
		r.forwardMemo = map[string]*forwardParam{}
	}
	r.forwardMemo[mk] = nil
	capped, deferred := r.capped, r.defers
	fp := &forwardParam{full: true}
	callers := r.t.meta.Callees[fn.BaseID()]
	if len(callers) == 0 || r.t.assignsParam(callers[0], name) {
		// A parameter the function assigns to holds the caller's argument only
		// on the paths that skip the assignment: no invocation says where it is.
		fp.full = false
		r.forwardMemo[mk] = fp
		return fp
	}
	for _, c := range callers {
		arg, has := c.ParamArgMap[name]
		if !has {
			fp.full = false
			continue
		}
		link := forwardLink{edge: c}
		link.frame, link.hasFrame = r.t.bindingFrame(c, arg)
		if r.forwards(arg, c) {
			up := r.forwardParamOf(arg.GetName(), &c.Caller, hops+1)
			// A frame is what carries this invocation's arguments to the frames
			// below; without one the levels above would have nothing to hang
			// it from.
			if up == nil || len(up.tops) == 0 || !link.hasFrame {
				fp.full = false
				continue
			}
			if !up.full {
				fp.full = false
			}
			link.up = up
			for _, t := range up.tops {
				fp.tops = appendPlace(fp.tops, t)
			}
		} else {
			// One link per group the argument may hold: usually one, several
			// where a variable was handed on after an `if` (#1071).
			for _, write := range r.t.argWritesOf(arg, c) {
				l := link
				place, ok := r.bindPlace(paramBind{arg: arg, edge: c, write: write}, hops+1)
				if !ok {
					fp.full = false
					continue
				}
				l.top = place
				if len(place.path) > 0 {
					// A value a helper returned (`sa := Suffixed(mk, "/sa")`) is
					// placed at a copy of a call inside the helper, and its argument
					// node still stands for the producers its variable traces to —
					// mk, whose other calls (`mk.Group("/sb")`) a frame there would
					// nest under /mk/sa. A direct binding hangs no frame beneath such
					// a place either: the level below hangs beneath the place itself.
					l.hasFrame = false
				}
				if !l.hasFrame && len(place.path) == 0 && place.key == arg.ID() {
					// Listed twice, the call has no one argument node to hang
					// beneath, and its callee copy carries no invocation.
					if l.inline = argOf(c, arg); l.inline == nil {
						fp.full = false
						continue
					}
				}
				fp.tops = appendPlace(fp.tops, place)
				fp.links = append(fp.links, l)
			}
			continue
		}
		fp.links = append(fp.links, link)
	}
	if r.capped != capped {
		delete(r.forwardMemo, mk) // the bound's answer, not the parameter's
		return fp
	}
	fp.deferred = r.defers != deferred
	r.forwardMemo[mk] = fp
	return fp
}

// appendPlace adds p to places unless the same node is already listed.
func appendPlace(places []returnPlace, p returnPlace) []returnPlace {
	if slices.ContainsFunc(places, func(q returnPlace) bool { return samePlace(p, q) }) {
		return places
	}
	return append(places, p)
}

// forwardAttach is where a frame of the level below hangs: beneath a producer
// in the caller's scope, or beneath an argument frame of an invocation above.
//
// inline is a call argument that produces the group itself. Its node key is the
// call's, so the same key is also the callee copy beneath the enclosing
// function, outside the invocation; only the copy beneath the forwarding call
// carries that invocation's other arguments, so only it takes the frame.
type forwardAttach struct {
	place  *returnPlace
	frame  *childSpec
	inline *metadata.CallArgument
}

// forwardHanger materialises forwardParams as tree relations, each level once
// however many claims reach it.
type forwardHanger struct {
	t        *LazyTree
	attaches map[*forwardParam][]forwardAttach
	hung     map[hungKey]bool
}

// attachments hangs fp's frames and returns the points beneath which the
// level below fp hangs.
func (h *forwardHanger) attachments(fp *forwardParam) []forwardAttach {
	if a, ok := h.attaches[fp]; ok {
		return a
	}
	var out []forwardAttach
	for i := range fp.links {
		link := &fp.links[i]
		if link.up == nil {
			if !link.hasFrame {
				// A call argument (`WrapReg(r.Group("/rc"))`) is its own
				// producer's node: the level below hangs beneath it directly.
				out = append(out, forwardAttach{place: &link.top, inline: link.inline})
				continue
			}
			h.hangFrame(forwardAttach{place: &link.top}, link.frame)
		} else {
			for _, a := range h.attachments(link.up) {
				h.hangFrame(a, link.frame)
			}
		}
		// An argument that may hold several groups has one frame, hung under each.
		if !slices.ContainsFunc(out, func(a forwardAttach) bool { return a.frame != nil && a.frame.arg == link.frame.arg }) {
			out = append(out, forwardAttach{frame: &link.frame})
		}
	}
	h.attaches[fp] = out
	return out
}

// hangFrame lists frame beneath a, once: claims resolved in different
// resolvePending passes reach the same levels through separate answers.
func (h *forwardHanger) hangFrame(a forwardAttach, frame childSpec) {
	t := h.t
	k := hungKey{child: frame.arg}
	switch {
	case a.frame != nil:
		k.parent = a.frame.arg
	case a.inline != nil:
		k.parent = a.inline
	default:
		k.place = a.place.key + "\x00" + strings.Join(a.place.path, "\x00")
	}
	if h.hung[k] {
		return
	}
	h.hung[k] = true
	switch {
	case a.frame != nil:
		t.forwardSpecs[a.frame.arg] = append(t.forwardSpecs[a.frame.arg], frame)
	case a.inline != nil:
		t.inlineSpecs[a.inline] = append(t.inlineSpecs[a.inline], frame)
	case len(a.place.path) == 0:
		t.bindingFrames[a.place.key] = append(t.bindingFrames[a.place.key], frame)
	default:
		t.bindSpecs(*a.place, []childSpec{frame})
	}
}

// hungKey identifies a frame hung beneath a frame or a place.
type hungKey struct {
	parent, child *metadata.CallArgument
	place         string
}

// hangEdges lists a helper's calls on its parameter beneath a.
func (h *forwardHanger) hangEdges(a forwardAttach, edges []*metadata.CallGraphEdge) {
	t := h.t
	var into map[*metadata.CallArgument][]childSpec
	var arg *metadata.CallArgument
	switch {
	case a.frame != nil:
		into, arg = t.forwardSpecs, a.frame.arg
	case a.inline != nil:
		into, arg = t.inlineSpecs, a.inline
	default:
		t.bindReturned(*a.place, edges)
		return
	}
	for _, e := range edges {
		k := strings.TrimPrefix(e.Callee.ID(), "*")
		into[arg] = append(into[arg], childSpec{key: k, keyID: t.internKey(k), edge: e})
	}
}

// framesBinding reports whether a binding at edge hangs the helper's calls
// beneath the call's argument frame. A helper that returns a value may hand
// back one its calls produced (issue #633): that placement is read from the
// producer's direct children, so a frame in between would hide the producing
// call.
func (t *LazyTree) framesBinding(edge *metadata.CallGraphEdge) bool {
	return len(t.calleeBody(edge).returns) == 0
}

// hangForwarded hangs a forwarded claim's edges beneath every invocation of
// the forwarding function it resolved for. Only a claim every invocation
// resolved for moves the edges out of the helper's body; the others leave them
// there too, where the invocations no frame reaches still find them.
func (t *LazyTree) hangForwarded(h *forwardHanger, c paramClaim) {
	fp := c.forward
	if !t.framesBinding(c.bind.edge) {
		shared, framed := t.framePerInvocation(h, c)
		// Moved straight under each producer, the edges no longer show the
		// invocation they run in, which a Mount inside the helper needs to
		// carry the caller's routes on the router it returns (see
		// argInvocation): `api(pub)` mounting and returning its own router
		// lost the mount prefix for every forwarded caller (issue #680).
		//
		// The framed edges still count as moved there by this site: a direct
		// call site of the helper moving the same edge under the same producer
		// (`MountAt(x, "/a")` beside `via(x)`) must learn it is not alone, or
		// its shared copy stays listed as the only one and documents the
		// forwarded invocation's routes under a placeholder (see noteMoved).
		for _, top := range fp.tops {
			t.bindReturned(top, shared)
			t.noteMoved(c.bind.edge, c.bind.arg, top, shared)
			t.noteFramed(c.bind.edge, c.bind.arg, top, framed)
		}
	} else {
		frame, ok := t.bindingFrame(c.bind.edge, c.bind.arg)
		for _, a := range h.attachments(fp) {
			if ok {
				h.hangFrame(a, frame)
			} else {
				h.hangEdges(a, c.edges)
			}
		}
		if ok {
			h.hangEdges(forwardAttach{frame: &frame}, c.edges)
		}
	}
	if fp.full {
		t.markBound(c.site, c.edges)
	}
}

// framePerInvocation hangs, beneath a frame of each invocation of the
// forwarding chain, the helper's calls on its parameter that read another of
// its parameters, and returns the calls left to move straight under the
// producers.
//
// A helper that returns a value has its calls moved under each producer with
// no frame between, so the placement of what it returns is read from the
// producer's direct children (issue #633). A call that reads one of the
// helper's other parameters — `parent.Mount(pre, s)`, `parent.Group(at)` —
// cannot run there: the argument is whatever the forwarding call passed,
// typically a parameter of the forwarding function in turn, which only an
// invocation of it binds. Moved under the producer, the copy named none, so
// it documented /{pre}/own however many invocations there were, and an
// argument node standing for the producer listed it once more outside the
// producer's own prefix (issue #753). Hung as the binding into a helper that
// returns nothing hangs it, one frame per invocation, each copy reads its own
// invocation's arguments through the frames above it.
//
// Only a call that can document a route is framed (see framesInvocation).
//
// Frames are shared by the invocations that pass through them (see
// forwardHanger), so the work is linear in the call sites. It returns the
// framed calls as well.
func (t *LazyTree) framePerInvocation(h *forwardHanger, c paramClaim) (shared, framed []*metadata.CallGraphEdge) {
	shared, framed = t.splitPerInvocation(c)
	if len(framed) == 0 {
		return shared, nil
	}
	frame, _ := t.bindingFrame(c.bind.edge, c.bind.arg)
	for _, a := range h.attachments(c.forward) {
		h.hangFrame(a, frame)
	}
	h.hangEdges(forwardAttach{frame: &frame}, framed)
	return shared, framed
}

// splitPerInvocation splits a forwarded claim's edges into those moved
// straight under the producers and those framed per invocation (see
// framePerInvocation), without hanging anything.
func (t *LazyTree) splitPerInvocation(c paramClaim) (shared, framed []*metadata.CallGraphEdge) {
	if _, ok := t.bindingFrame(c.bind.edge, c.bind.arg); !ok {
		return c.edges, nil
	}
	for _, e := range c.edges {
		if t.framesInvocation(e, c.bind.edge) {
			framed = append(framed, e)
		} else {
			shared = append(shared, e)
		}
	}
	return shared, framed
}

// framesInvocation reports whether a forwarded binding hangs e, a call in
// helper's callee body on the bound parameter, beneath a frame per invocation
// (see framePerInvocation); the returned-value placement then reads it there
// (see returnResolver.framedPath).
//
// It takes a call that reads one of the helper's other parameters and is, or
// leads to, a route registration, mount or group. The frame exists to carry
// such an argument — a prefix, a path — to the registration one invocation at
// a time, since routing facts reach a route only by containment. A call that
// cannot reach a registration has no routing fact to bind, yet framing it
// still reshapes the handler subtrees it runs in, and their copies are
// charged to the handler's instance budget — which a handler argument's
// wiring-level copy shares with its copy inside the route, and spends first.
// On a large service framing every such call (markup renderers reading their
// input, repository loaders reading an ID) grew one handler's wiring-level
// copy past the cap on its own, so the route's copy got no request-header
// read at all: two operations lost five header parameters each, and nothing
// anywhere gained. Those calls keep the shared placement (issue #633).
//
// The reach set is a hint (see routeReachSet), and deciding by it is safe for
// the same reason ordering by it is: a call it misses keeps the shared
// placement it had before issue #753, so nothing is dropped. It answers "yes"
// when no route matcher is installed, so a tree built without one frames every
// call that reads a helper parameter.
func (t *LazyTree) framesInvocation(e, helper *metadata.CallGraphEdge) bool {
	if !slices.ContainsFunc(e.Args, func(a *metadata.CallArgument) bool { return readsParam(a, helper.ParamArgMap) }) {
		return false
	}
	if t.routeMatch != nil && t.routeMatch(e) {
		return true
	}
	return t.leadsToRoute(e.Callee.BaseID())
}

// forwardedSpecs returns what forwarded bindings hang beneath this argument
// node, when it is hung as a frame: beneath a producer or another frame, not
// beneath its own call. The copy beneath its call sits outside the group whose
// prefix the frame carries; listing the forwarded calls there documented each
// route a second time, unprefixed, which only the mount de-duplication hid.
func (n *LazyNode) forwardedSpecs() []childSpec {
	if !n.isArgument || n.arg == nil || n.parent == nil {
		return nil
	}
	if specs := n.tree.inlineSpecs[n.arg]; len(specs) > 0 {
		return specs // an inline producer: always beneath its own call
	}
	specs := n.tree.forwardSpecs[n.arg]
	if len(specs) == 0 {
		return nil
	}
	if p := n.parent; !p.isArgument && p.edge == n.edge {
		return nil
	}
	return specs
}

// argOf returns the argument of edge that arg renders, when exactly one does:
// the pointer an argument node of that call is built from.
func argOf(edge *metadata.CallGraphEdge, arg metadata.CallArgument) *metadata.CallArgument {
	id := arg.ID()
	var found *metadata.CallArgument
	for _, a := range edge.Args {
		if a == nil || a.ID() != id {
			continue
		}
		if found != nil {
			return nil
		}
		found = a
	}
	return found
}
