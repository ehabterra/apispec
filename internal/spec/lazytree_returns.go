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

// Returned producers (issue #633).
//
// A variable assigned from a helper call — `v1 := V1(r)` — is claimed by that
// call: the caller's `v1.GET(...)` hangs under the V1 call node. That is right
// only when the helper's call node is itself the router. When V1 builds a group
// inside its body and returns it,
//
//	func V1(r *gin.Engine) *gin.RouterGroup { g := r.Group("/v1"); return g }
//
// the value the caller holds is the Group call's result, and the prefix lives
// on the Group node, which is V1's CHILD. Prefixes flow by containment (golden
// rule #11), so routes hung beside it rather than beneath it were documented
// at the root.
//
// The binding added here follows the returned value to the call that produced
// it — a returned local to its own assignment, a returned call to itself, a
// returned call of another helper through that helper's return in turn, and a
// returned parameter to the value the call site passed — and hangs the
// caller's edges under THAT node.
//
// The producing node is not unique, though. V1's Group call has one key, but
// V1 can be invoked from several places with different parents (`a :=
// Version(pub); b := Version(adm)`), and every invocation materialises its own
// copy of that key. A plain receiverChildren entry would put a's routes under
// b's group too. So a binding records the ANCESTRY that identifies the
// invocation it belongs to — the keys of the nodes above the producing node, up
// to the first one that belongs to the caller's scope — and GetChildren adds
// the edges only beneath a copy with that ancestry. The ancestry is short (one
// key per hop the value made), so checking it costs no per-child O(depth) work.

// maxReturnHops bounds how far a returned value is followed through helpers.
// It is a cycle guard as much as a cost bound: a recursive helper returns its
// own call.
const maxReturnHops = 16

// returnBinding is one set of edges claimed by a variable whose value a helper
// returned, to be added under a copy of the producing node whose ancestors are
// exactly path (nearest first). A path element matches a node with that key,
// or an argument node whose producer is that key — the copy a Mount of the
// variable expands, which is where a mount prefix applies.
type returnBinding struct {
	path  []int32
	specs []childSpec
	// producer is the producing call's edge, which an argument node standing
	// for it materialises a copy of (see producerCopies).
	producer *metadata.CallGraphEdge
}

// returnPlace is where a value lives in the tree: the node key that produces
// it and, when that node is shared by several invocations, the ancestry that
// selects this one. An empty path means the producer belongs to a scope with
// one instance per caller (the value was passed in by the caller), so a plain
// receiverChildren entry is already exact.
type returnPlace struct {
	key  string
	path []string
	// edge is the producing call, known for a place with a path.
	edge *metadata.CallGraphEdge
}

// invocation identifies the chain of helper calls a value is being resolved
// in, nearest first: the call that invoked the function being read, the call
// that invoked ITS function, and so on up to the caller's own scope, which is
// noInvocation. Every node a helper builds has one copy per such chain, so
// whatever names one of them — a parameter's argument, a local's producer, a
// call site's position — is read in the whole chain, never in a truncated one:
// cut it anywhere and the answer is the same for every invocation above the
// cut, which binds each caller's routes beneath all of their copies.
//
// Chains are interned so a memo key carries one, not a composed string.
type invocation int32

const noInvocation invocation = 0

// invocationFrame is one link of an invocation chain: the call site, its edge,
// and the chain of the function that call sits in.
type invocationFrame struct {
	edge *metadata.CallGraphEdge
	site string
	up   invocation
}

// returnResolver follows returned values to their producers. It reads indexes
// buildRelations has already finished, so every answer is a pure function of
// the metadata and can be memoised.
type returnResolver struct {
	t             *LazyTree
	producerByVar map[recvKey]string
	// relsByVar: every assignment producerByVar was built from, per variable.
	relsByVar map[recvKey][]*metadata.AssignmentLink
	// localRels: same-scope assignments by (variable, function BaseID), the
	// key edgesByRecvVar uses — what a returned local resolves through.
	localRels map[string][]*metadata.AssignmentLink
	// claimedBy: the same-scope assignment whose variable an edge is called on;
	// nil when several assignments claim it (the variable is reassigned), which
	// leaves the edge's parent ambiguous.
	claimedBy map[*metadata.CallGraphEdge]*metadata.AssignmentLink
	// boundTo: per helper call site, the argument each of the helper's
	// parameter-receiver edges was bound to there (see LazyTree.boundAt).
	boundTo map[string]map[*metadata.CallGraphEdge]paramBind
	// moves counts, per helper edge, the call sites whose parameter binding
	// moved that edge under a producer — any producer: two bindings name
	// different keys for one node (`pub` and `Identity(pub)`), and a moved
	// call reads its arguments from no single one of them (see parentPath).
	moves map[*metadata.CallGraphEdge]int
	// moved is movedBy as the parameter bindings will leave it, decided
	// before any returned value is placed (see LazyTree.planMoved): which
	// call sites hang a moved call beneath a frame of their own.
	moved map[movedEdge][]movedSite
	// pending counts, per helper edge, the parameter bindings that may still
	// move it once resolved, and pendingAt marks them per call site. A
	// binding is pending from before the first one is resolved until it is
	// bound or known never to resolve, so no answer counts moves that later
	// bindings would raise (see resolvePending).
	pending   map[*metadata.CallGraphEdge]int
	pendingAt map[string]map[*metadata.CallGraphEdge]int
	// frames holds the interned invocation chains (frames[0] is the caller's
	// own scope); frameIDs finds a chain by its frame.
	frames   []invocationFrame
	frameIDs map[invocationFrame]invocation
	// params memoises paramPlace by (function BaseID, parameter name).
	params map[string]paramMemo
	// forwardMemo memoises forwardParamOf the same way (see lazytree_forward.go).
	forwardMemo map[string]*forwardParam
	// placesMemo memoises places per call and result index; frameNames is
	// readsFrame's memo for the invocations places climbs through.
	placesMemo map[returnMemoKey]placesMemo
	frameNames map[string]map[string]bool

	memo     map[returnMemoKey]returnMemo
	visiting map[returnMemoKey]bool
	// dead counts the helpers returned followed into without finding a place
	// for their value — it recurses into itself, it is past the hop bound, or
	// what it returns is placed in no one invocation — so holder can tell
	// "this call is not a helper to follow" (its own node is the producer)
	// from "this helper's value has no place" (neither does its node: the
	// value is not produced there, and a copy of a node deep in a helper is,
	// for the route walk, indistinguishable from the same copy in another
	// invocation, so edges bound beneath it are dropped).
	dead int
	// defers counts the answers that depended on a pending binding: a failure
	// that may turn into a place once that binding is decided.
	defers int
	// capped counts the lookups refused for the hop bound. An answer reached
	// while it tripped says how deep the question was asked, not what the
	// call returns, so it is not memoised: the same call asked with budget
	// left is resolved again. That holds for a place as much as a failure —
	// a refused follow falls back to the call node itself, a place that a
	// lookup with budget would have carried on to the helper's group.
	capped int
}

type paramBind struct {
	arg   metadata.CallArgument
	edge  *metadata.CallGraphEdge
	param string // the callee's parameter arg was passed for
	key   string
	// write is set when arg may hold one of several groups: the write this
	// binding is for (see LazyTree.argWrites).
	write *metadata.AssignmentLink
	// tops is set for a forwarded binding (arg is a parameter of edge's
	// caller): every producer an invocation can pass. framed says the edges
	// hang beneath invocation frames rather than beneath those producers.
	tops   []returnPlace
	framed bool
}

type paramMemo struct {
	place    returnPlace
	ok, done bool
	deferred bool
}

type returnMemoKey struct {
	edge *metadata.CallGraphEdge
	idx  int
	in   invocation
}

type returnMemo struct {
	place    returnPlace
	ok       bool
	dead     bool // failed after following the helper (see returnResolver.dead)
	deferred bool // failed on a pending binding (see returnResolver.defers)
}

// enter returns the chain of a call at site, by edge, inside a function
// invoked through up.
func (r *returnResolver) enter(edge *metadata.CallGraphEdge, site string, up invocation) invocation {
	if len(r.frames) == 0 {
		r.frames = []invocationFrame{{}}
		r.frameIDs = map[invocationFrame]invocation{}
	}
	f := invocationFrame{edge: edge, site: site, up: up}
	if id, ok := r.frameIDs[f]; ok {
		return id
	}
	id := invocation(len(r.frames))
	r.frames = append(r.frames, f)
	r.frameIDs[f] = id
	return id
}

// frame returns the innermost link of in; ok is false for noInvocation.
func (r *returnResolver) frame(in invocation) (invocationFrame, bool) {
	if in == noInvocation {
		return invocationFrame{}, false
	}
	return r.frames[in], true
}

// returned resolves where the value at index idx returned by the call pe lives,
// for pe inside a function invoked through in (noInvocation at the caller's own
// scope). ok is false when pe's callee has no recorded body, returns something
// that is not a variable or a call, or returns different values on different
// paths — then the call node itself is the honest producer.
func (r *returnResolver) returned(pe *metadata.CallGraphEdge, idx int, in invocation, hops int) (returnPlace, bool) {
	if pe == nil || pe.CalleeVariable {
		return returnPlace{}, false
	}
	if hops > maxReturnHops {
		r.dead++
		r.capped++
		return returnPlace{}, false
	}
	mk := returnMemoKey{edge: pe, idx: idx, in: in}
	if m, ok := r.memo[mk]; ok {
		if m.dead {
			r.dead++
		}
		if m.deferred {
			r.defers++
		}
		return m.place, m.ok
	}
	// A recursive helper re-enters its own call in a longer chain each time,
	// so the cycle is the call itself being resolved again, in any chain.
	vk := returnMemoKey{edge: pe, idx: idx}
	if r.visiting[vk] {
		r.dead++ // recursive helper: its own call is not a producer to follow
		return returnPlace{}, false
	}
	before, deferred, capped := r.dead, r.defers, r.capped
	r.visiting[vk] = true
	place, ok := r.resolveReturned(pe, idx, in, hops)
	delete(r.visiting, vk)
	if r.capped != capped {
		return place, ok // the bound's answer, not the call's (see capped)
	}
	r.memo[mk] = returnMemo{place: place, ok: ok, dead: !ok && r.dead != before, deferred: !ok && r.defers != deferred}
	return place, ok
}

func (r *returnResolver) resolveReturned(pe *metadata.CallGraphEdge, idx int, in invocation, hops int) (returnPlace, bool) {
	rv, ok := r.t.returnValue(pe, idx)
	if !ok {
		return returnPlace{}, false
	}
	self := r.enter(pe, strings.TrimPrefix(pe.Callee.ID(), "*"), in)
	var inner returnPlace
	switch rv.GetKind() {
	case metadata.KindIdent:
		name := rv.GetName()
		if rels := r.localRels[name+"\x00"+pe.Callee.BaseID()]; len(rels) > 0 {
			if !sameProducer(rels) {
				return returnPlace{}, false // reassigned on some path: no one producer
			}
			inner, ok = r.holder(rels[0].Edge, rels[0].Assignment.ReturnIndex, self, hops+1)
			break
		}
		arg, isParam := pe.ParamArgMap[name]
		if !isParam {
			return returnPlace{}, false
		}
		// A returned parameter is the caller's own value, so its producer is in
		// the caller's scope and as exact as any receiver claim there.
		inner, ok = r.paramArgPlace(arg, pe, in, hops+1)
		if !ok {
			r.dead++
		}
		return inner, ok
	case metadata.KindCall:
		e := r.t.calleeBodyEdge(pe, rv)
		if e == nil {
			return returnPlace{}, false
		}
		inner, ok = r.holder(e, 0, self, hops+1)
	default:
		return returnPlace{}, false
	}
	if ok {
		inner, ok = r.anchor(inner, pe, in, hops)
	}
	if !ok {
		r.dead++
	}
	return inner, ok
}

// anchor completes inner, a place found inside the callee of pe, for pe inside
// a function invoked through in: anchored at pe's own node, the path goes on
// with where pe sits in ITS invocation.
func (r *returnResolver) anchor(inner returnPlace, pe *metadata.CallGraphEdge, in invocation, hops int) (returnPlace, bool) {
	site := strings.TrimPrefix(pe.Callee.ID(), "*")
	if n := len(inner.path); n > 0 && inner.path[n-1] == site {
		up, ok := r.parentPath(pe, in, hops+1)
		if !ok {
			return returnPlace{}, false
		}
		inner.path = append(inner.path[:n:n], up...)
	}
	return inner, true
}

// paramArgPlace resolves arg, a value the call pe passes, for pe inside a
// function invoked through in. A parameter of that function is whatever the
// invocation passed, read in turn in the invocation's own chain: without it,
// `Wrap(pub)` and `Wrap(adm)` around `return Identity(parent)` would share
// whichever producer tracing `parent` lands on. A parameter the function
// assigns to (`parent = other` on some path) holds that invocation's argument
// only on the paths that skip the assignment, so it has no place.
//
// A local of that function (`g := p.Group("/v"); return Identity(g)`) has a
// producer of its own, but one node per invocation too: it is followed in the
// chain, as a returned local is, or the copies made for LocalWrap(pub) and
// LocalWrap(adm) would both take every caller's routes.
//
// At the caller's own scope (no invocation) the value is resolved as argPlace
// does, which reads a parameter only where every call site agrees.
func (r *returnResolver) paramArgPlace(arg metadata.CallArgument, pe *metadata.CallGraphEdge, in invocation, hops int) (returnPlace, bool) {
	f, inside := r.frame(in)
	if !inside {
		return r.argPlace(arg, pe, hops)
	}
	if hops > maxReturnHops {
		r.capped++
		return returnPlace{}, false
	}
	switch arg.GetKind() {
	case metadata.KindIdent:
	case metadata.KindSelector:
		// `return identity(server.API)`: a package variable read through its
		// package is one value for every invocation, as the bare form is. Any
		// other selector reads a local or parameter of this invocation.
		return r.packageVarPlace(arg, pe, hops)
	default:
		// A call argument inside an invocation names a node of that
		// invocation, which argPlace places for none in particular.
		return returnPlace{}, false
	}
	name := arg.GetName()
	// The parameter test comes first: `p = q.Group("/x")` on one path is a
	// call result, recorded among the locals' producers like any other, and
	// would place p at that Group on every path.
	if passed, isParam := f.edge.ParamArgMap[name]; isParam {
		if r.t.assignsParam(f.edge, name) {
			return returnPlace{}, false
		}
		return r.paramArgPlace(passed, f.edge, f.up, hops+1)
	}
	if rels := r.localRels[name+"\x00"+pe.Caller.BaseID()]; len(rels) > 0 {
		if !sameProducer(rels) {
			return returnPlace{}, false // reassigned on some path: no one producer
		}
		inner, ok := r.holder(rels[0].Edge, rels[0].Assignment.ReturnIndex, in, hops+1)
		if !ok {
			return returnPlace{}, false
		}
		return r.anchor(inner, f.edge, f.up, hops)
	}
	return r.argPlace(arg, pe, hops) // package-level: one value for every invocation
}

// follow is returned for a caller that falls back on another answer when the
// value cannot be followed. wait reports a failure that depended on a pending
// binding: the value may yet have a place, so no fallback may stand in for it.
func (r *returnResolver) follow(pe *metadata.CallGraphEdge, idx int, in invocation, hops int) (place returnPlace, ok, wait bool) {
	before := r.defers
	place, ok = r.returned(pe, idx, in, hops)
	return place, ok, !ok && r.defers != before
}

// Per-invocation places (issue #702).
//
// A value read at the caller's own scope is placed only where every
// invocation of that scope agrees: `func mountTwo(p) { g := api(p);
// g.GET("/two", h) }` reads p, and with mountTwo called for /ta and for /tb,
// the group api returns has no one place there. Every invocation has one,
// though — api's Group copy beneath that invocation's argument — and the
// resolver already answers in an invocation's chain. So a value without a
// place at its own scope is resolved once per call site of the function it is
// in, and placed beneath each answer: each caller's route under its own group.
//
// A call site whose own arguments read ITS caller's invocation (`func
// outerTwo(o) { mountODeep(o) }`) is no more one place than the scope was, so
// it is read once per call site of that caller in turn, in the longer chain.
// One invocation with no place leaves the value with none: the others' groups
// are no answer for it (golden rule #7), and the call node stays its holder.
// The chains tried are bounded by the call sites of the scope times the hop
// bound, so a function reached through many callers costs at most that.

// placesMemo is a memoised answer of places.
type placesMemo struct {
	places []returnPlace
	ok     bool
}

// places resolves where the value at index idx returned by pe lives, for pe at
// its caller's own scope: one place when every invocation of that scope agrees
// (returned with noInvocation), otherwise one per invocation, distinct places
// listed once. ok is false when some invocation has no place, or the answer
// waited on a pending binding.
func (r *returnResolver) places(pe *metadata.CallGraphEdge, idx int, hops int) ([]returnPlace, bool) {
	if pe == nil || pe.CalleeVariable {
		return nil, false
	}
	before := r.defers
	if p, ok := r.returned(pe, idx, noInvocation, hops); ok {
		return []returnPlace{p}, true
	}
	if r.defers != before {
		return nil, false // the scope's answer may yet change
	}
	mk := returnMemoKey{edge: pe, idx: idx}
	if m, ok := r.placesMemo[mk]; ok {
		return m.places, m.ok
	}
	capped := r.capped
	places, ok := r.invocationPlaces(pe, idx, hops)
	if !ok && r.defers != before {
		return nil, false // not memoised: a pending binding may decide it
	}
	if r.capped != capped {
		return places, ok // the bound's answer, not the call's (see capped)
	}
	if r.placesMemo == nil {
		r.placesMemo = map[returnMemoKey]placesMemo{}
	}
	r.placesMemo[mk] = placesMemo{places: places, ok: ok}
	return places, ok
}

// invocationPlaces is places for a value with no place at its own scope: the
// value's place in every invocation chain of pe's caller, climbing past a call
// site that reads its own caller's invocation (see readsFrame).
func (r *returnResolver) invocationPlaces(pe *metadata.CallGraphEdge, idx int, hops int) ([]returnPlace, bool) {
	sites := r.t.meta.Callees[pe.Caller.BaseID()]
	if len(sites) == 0 {
		return nil, false
	}
	if r.frameNames == nil {
		r.frameNames = map[string]map[string]bool{}
	}
	budget := len(sites) * maxReturnHops
	var places []returnPlace
	// chain is the invocation's call sites, nearest first.
	var place func(chain []*metadata.CallGraphEdge) bool
	place = func(chain []*metadata.CallGraphEdge) bool {
		if budget--; budget < 0 {
			return false
		}
		in := noInvocation
		for i := len(chain) - 1; i >= 0; i-- {
			in = r.enter(chain[i], strings.TrimPrefix(chain[i].Callee.ID(), "*"), in)
		}
		before := r.defers
		if p, ok := r.returned(pe, idx, in, hops); ok {
			places = appendPlace(places, p)
			return true
		}
		top := chain[len(chain)-1]
		if r.defers != before || len(chain) >= maxReturnHops || !r.t.readsFrame(top, r.frameNames) {
			return false
		}
		up := r.t.meta.Callees[top.Caller.BaseID()]
		if len(up) == 0 {
			return false
		}
		for _, c := range up {
			if !place(append(chain[:len(chain):len(chain)], c)) {
				return false
			}
		}
		return true
	}
	for _, c := range sites {
		if !place([]*metadata.CallGraphEdge{c}) {
			return nil, false
		}
	}
	return places, true
}

// holder is the place of the value at index idx of the call e, for e inside a
// function invoked through in: what e's result resolves to when e is itself a
// helper returning a producer, otherwise e's own node.
//
// A helper followed into whose value has no place has no holder either (see
// returnResolver.dead). One that recurses into itself is the plainest case:
// expansion stops at the recursive call, so a node keyed by it, beneath a copy
// of itself, never materialises, and edges bound there would vanish.
func (r *returnResolver) holder(e *metadata.CallGraphEdge, idx int, in invocation, hops int) (returnPlace, bool) {
	before := r.dead
	if p, ok, wait := r.follow(e, idx, in, hops); ok || wait {
		return p, ok
	}
	if r.dead != before {
		return returnPlace{}, false
	}
	key := strings.TrimPrefix(e.Callee.ID(), "*")
	if r.t.argInstanceIDs[key] {
		return returnPlace{}, false // materialised as an argument node, not as a callee child
	}
	path, ok := r.parentPath(e, in, hops)
	if !ok {
		return returnPlace{}, false
	}
	return returnPlace{key: key, path: path, edge: e}, true
}

// parentPath is the ancestry of e's node for e inside a function invoked
// through in, nearest first, up to the first node of the caller's scope.
// Mirrors how expansion places an edge: under the producer a parameter binding
// moved it to (boundAt), under the producer of the local it is called on
// (claimed), or in the function's own body under the call site.
//
// A moved or claimed edge hangs where buildRelations bound it, which it decided
// with no invocation to read from (its tree place). The ancestry read in the
// chain picks one invocation's copy among those, so it must extend the tree
// place; when it does not, the tree has no such copy and there is no place.
func (r *returnResolver) parentPath(e *metadata.CallGraphEdge, in invocation, hops int) ([]string, bool) {
	if e.ChainParent != nil {
		// A chained call is listed under its chain parent but parented at the
		// call-site scope (chainChildren), so its ancestry is the parent's. The parent is found by identity:
		// ChainParent is taken while the call graph is still being built.
		parent := r.t.chainParentOf(e)
		if parent == nil {
			return nil, false
		}
		// A parent that is a helper returning a router hands the chain over: its
		// links hang beneath the call that made the returned value, as
		// bindChainedReturns binds them.
		if p, ok, wait := r.follow(parent, 0, in, hops+1); ok {
			return append([]string{p.key}, p.path...), true
		} else if wait {
			return nil, false
		}
		return r.parentPath(parent, in, hops+1)
	}
	f, inside := r.frame(in)
	if inside {
		if b, ok := r.boundTo[f.site][e]; ok {
			// A parameter the helper assigns to (`if swap { p = q }`) holds the
			// bound argument only on the paths that skip the assignment, so
			// the binding does not say where e runs.
			if r.t.assignsParam(b.edge, b.param) {
				return nil, false
			}
			// Moved at another call site too, e is one node shared with it.
			// That is exact while e's arguments are the same in every
			// invocation (`Ident(r)` twice: one /ident group), but not when
			// they come from the invocation: `Version(pub, "/a")` and
			// `Version(pub, "/b")` returning `parent.Group(suffix)` are one
			// Group node under pub that carries neither suffix, and binding
			// both callers' routes beneath it merges them. No single
			// invocation owns that node. The count is per edge, not per
			// producer: `pub` and `Identity(pub)` are two keys for one node,
			// and even under distinct producers (`Version(adm, "/b")`) the
			// moved calls resolve the suffix from no one invocation.
			//
			// A pending binding may yet move e under the same producer, so it
			// counts as one: an answer given now must stay true once every
			// binding is in, whichever statement came first.
			// A forwarded call that reads the helper's parameters hangs in
			// a copy per invocation, beneath that invocation's frames: one
			// copy, whatever the other invocations pass.
			if b.tops != nil && !b.framed && r.t.framesInvocation(e, b.edge) {
				if frame, ok := r.t.bindingFrame(b.edge, b.arg); ok {
					return r.framedPath(frame, b.arg, f.up, hops)
				}
			}
			if r.argsVary(e, b.edge) {
				moves := r.moves[e]
				if moves > 1 {
					return r.movedFramePath(b, e, f, hops)
				}
				if moves+r.pending[e] > 1 {
					r.defers++
					return nil, false
				}
			}
			if b.tops != nil {
				return r.forwardedPath(b, f, hops)
			}
			p, ok := r.bindPlace(b, hops+1)
			if !ok {
				p = returnPlace{key: b.key}
			}
			if f.up != noInvocation {
				// b.edge's caller is itself invoked through f.up: read the
				// argument there, among the copies p names.
				tree := p
				p, ok = r.paramArgPlace(b.arg, b.edge, f.up, hops+1)
				if !ok || !extends(p, tree) {
					return nil, false
				}
			}
			return append([]string{p.key}, p.path...), true
		}
		if r.pendingAt[f.site][e] > 0 {
			r.defers++ // not yet known whether this call site moves e
			return nil, false
		}
	}
	if rel, claimed := r.claimedBy[e]; claimed {
		if rel == nil {
			return nil, false
		}
		// A package variable claimed from another function holds one value
		// for every invocation, made where its one assignment runs: none of
		// this chain. Read in the chain, its producer was placed beneath the
		// invoked function's site, an ancestry no node has, and a helper
		// returning `root.Group("/x")` lost every route bound to its result.
		hin := in
		if r.t.packageVarClaim(rel, e) {
			hin = noInvocation
		}
		h, ok := r.holder(rel.Edge, rel.Assignment.ReturnIndex, hin, hops+1)
		if !ok {
			return nil, false
		}
		if inside && hin != noInvocation {
			// The claim hung e beneath one place per invocation of its scope
			// when the scope had none of its own (issue #702).
			trees, ok := r.places(rel.Edge, rel.Assignment.ReturnIndex, hops+1)
			if !ok {
				trees = []returnPlace{{key: strings.TrimPrefix(rel.Edge.Callee.ID(), "*")}}
			}
			if !slices.ContainsFunc(trees, func(tree returnPlace) bool { return extends(h, tree) }) {
				return nil, false
			}
		}
		return append([]string{h.key}, h.path...), true
	}
	if !inside {
		return nil, true
	}
	return []string{f.site}, true
}

// movedFramePath is parentPath for e, moved by the binding b at the call site
// f along with other call sites: beneath the frame that site hangs under the
// producer, when it hangs one (see noteMoved). That frame's copy of e runs in
// the site's invocation alone, so the value e makes there is the one the
// site's call returns.
//
// `c := MountAt(t, "/c"); c.GET("/more", h)` beside `MountAt(t, "/d")` gave
// up here: both sites move MountAt's `parent.Group(at)` under t, so the
// shared copy names neither. But each site's Group sits beneath its own
// frame (issue #703) and the shared copy is not listed at all, so the
// caller's routes had no place and fell back to MountAt's call node,
// documented with no prefix (issue #756). A site with no frame still has no
// one copy: its moved call runs in the shared one.
func (r *returnResolver) movedFramePath(b paramBind, e *metadata.CallGraphEdge, f invocationFrame, hops int) ([]string, bool) {
	if b.tops != nil {
		return nil, false
	}
	p, ok := r.bindPlace(b, hops+1)
	if !ok {
		p = returnPlace{key: b.key}
	}
	key, ok := r.t.keyIDs[p.key]
	if !ok {
		return nil, false
	}
	site, ok := r.t.keyIDs[f.site]
	if !ok || !slices.ContainsFunc(r.moved[movedEdge{edge: e, key: key}], func(s movedSite) bool {
		return s.site == site && s.framed
	}) {
		return nil, false
	}
	frame, ok := r.t.siteFrame(movedSite{helper: b.edge, bound: b.arg, place: p})
	if !ok {
		return nil, false
	}
	if f.up != noInvocation {
		// The frame hangs beneath every copy of the producer: read the
		// argument in the invocation b.edge's caller runs in, among them.
		tree := p
		p, ok = r.paramArgPlace(b.arg, b.edge, f.up, hops+1)
		if !ok || !extends(p, tree) {
			return nil, false
		}
	}
	return append([]string{frame.key, p.key}, p.path...), true
}

// forwardedPath is parentPath for an edge a forwarded binding moved: beneath
// the producer the invocation f.up passed. A framed binding hangs the edge
// beneath that invocation's argument frames, which no ancestry of producers
// describes.
//
// With no invocation above (the helper is called from the forwarding
// function's own scope, `func mountPub(pub) { g := api(pub) }`), the
// parameter is read as argPlace reads one: the producer every call site of
// the forwarding function passes, when they all agree. Giving up there left
// the helper's returned group with no place, and the caller's routes on it
// fell back to the helper's call node, documented without either prefix
// (issue #680). Callers that disagree still have no one producer.
func (r *returnResolver) forwardedPath(b paramBind, f invocationFrame, hops int) ([]string, bool) {
	if b.framed {
		return nil, false
	}
	p, ok := r.paramArgPlace(b.arg, b.edge, f.up, hops+1)
	if !ok {
		return nil, false
	}
	for _, tree := range b.tops {
		if extends(p, tree) {
			return append([]string{p.key}, p.path...), true
		}
	}
	return nil, false
}

// framedPath is parentPath for a call a forwarded binding hung beneath a frame
// per invocation (see LazyTree.framePerInvocation): the frames of the
// invocation in, nearest first, down to the producer the outermost of them
// hangs beneath. arg is the parameter of the function in entered that frame
// passes on. The frames are the ones forwardParamOf links and forwardHanger
// hangs, so the path names exactly the copy that invocation's arguments bind.
func (r *returnResolver) framedPath(frame childSpec, arg metadata.CallArgument, in invocation, hops int) ([]string, bool) {
	f, inside := r.frame(in)
	if !inside {
		return nil, false // every invocation has a copy of its own: none is this one
	}
	if hops > maxReturnHops {
		r.capped++
		return nil, false
	}
	name := arg.GetName()
	passed, isParam := f.edge.ParamArgMap[name]
	if !isParam || r.t.assignsParam(f.edge, name) {
		return nil, false
	}
	up, hasFrame := r.t.bindingFrame(f.edge, passed)
	if r.forwards(passed, f.edge) {
		if !hasFrame {
			return nil, false
		}
		rest, ok := r.framedPath(up, passed, f.up, hops+1)
		if !ok {
			return nil, false
		}
		return append([]string{frame.key}, rest...), true
	}
	place, ok := r.argPlace(passed, f.edge, hops+1)
	if !ok {
		return nil, false
	}
	path := []string{frame.key}
	if hasFrame && len(place.path) == 0 {
		path = append(path, up.key)
	}
	return append(append(path, place.key), place.path...), true
}

// extends reports whether p is one of the copies tree names: the same node,
// with tree's ancestry as the start of its own.
func extends(p, tree returnPlace) bool {
	if p.key != tree.key || len(p.path) < len(tree.path) {
		return false
	}
	for i := range tree.path {
		if p.path[i] != tree.path[i] {
			return false
		}
	}
	return true
}

// argsVary reports whether any argument of e, a call in helper's callee body,
// can differ between invocations of the helper: it mentions one of the helper's
// parameters or locals. Literals and package-level names cannot.
func (r *returnResolver) argsVary(e, helper *metadata.CallGraphEdge) bool {
	assigns := r.t.calleeBody(helper).assigns
	var varies func(a *metadata.CallArgument) bool
	varies = func(a *metadata.CallArgument) bool {
		if a == nil {
			return false
		}
		if a.GetKind() == metadata.KindIdent {
			name := a.GetName()
			_, isParam := helper.ParamArgMap[name]
			return isParam || len(assigns[name]) > 0
		}
		if varies(a.X) || varies(a.Fun) {
			return true
		}
		for _, sub := range a.Args {
			if varies(sub) {
				return true
			}
		}
		return false
	}
	for _, a := range e.Args {
		if varies(a) {
			return true
		}
	}
	return false
}

// bind records that, at the helper call site, the helper's calls on a parameter
// were bound to b.
func (r *returnResolver) bind(site string, b paramBind, edges []*metadata.CallGraphEdge) {
	bound := r.boundTo[site]
	if bound == nil {
		bound = map[*metadata.CallGraphEdge]paramBind{}
		r.boundTo[site] = bound
	}
	for _, e := range edges {
		bound[e] = b
		r.moves[e]++
	}
}

// paramClaim is one call site's binding of a helper's calls on a parameter.
type paramClaim struct {
	bind  paramBind
	site  string
	edges []*metadata.CallGraphEdge
	// forward is the resolved forwarded parameter for a claim whose argument
	// is the caller's own parameter (see lazytree_forward.go).
	forwarded bool
	forward   *forwardParam
}

// resolvePending resolves the parameter bindings whose argument had no
// producer of its own, binds those that resolve and returns them.
//
// Resolving one binding can read how others moved a helper's calls
// (parentPath), so they are all pending before the first is resolved, and an
// answer that depended on a pending one is retried once the others are
// decided. Without that the answer followed statement order: a group returned
// by Suffixed(mk, "/oa") and passed on before the second Suffixed(mk, "/ob")
// call took the moved Group as its own and documented /mk/{suffix}/o.
// Each pass decides at least one binding or stops; the bindings still waiting
// on each other then stay unbound, where expansion leaves them anyway.
func (r *returnResolver) resolvePending(claims []paramClaim) []paramClaim {
	for _, c := range claims {
		r.pend(c.site, c.edges, 1)
	}
	var resolved []paramClaim
	for len(claims) > 0 {
		r.forget()
		var retry []paramClaim
		for _, c := range claims {
			before := r.defers
			if c.forwarded {
				fp, ok := r.forwardOf(c.bind.arg.GetName(), c.bind.edge, 0)
				if !ok {
					retry = append(retry, c)
					continue
				}
				r.pend(c.site, c.edges, -1)
				if fp == nil || len(fp.tops) == 0 {
					continue
				}
				r.bindForward(&c, fp)
				resolved = append(resolved, c)
				continue
			}
			place, ok := r.argPlace(c.bind.arg, c.bind.edge, 0)
			if !ok && r.defers != before {
				retry = append(retry, c)
				continue
			}
			r.pend(c.site, c.edges, -1)
			if !ok {
				continue
			}
			c.bind.key = place.key
			resolved = append(resolved, c)
			r.bind(c.site, c.bind, c.edges)
		}
		if len(retry) == len(claims) {
			for _, c := range retry {
				r.pend(c.site, c.edges, -1)
			}
			break
		}
		claims = retry
	}
	r.forget()
	return resolved
}

// bindForward resolves the forwarded claim c to fp. Only a binding every
// invocation shares moves the helper's calls out of its body; otherwise the
// invocations it could not place keep them there (see LazyTree.boundAt).
func (r *returnResolver) bindForward(c *paramClaim, fp *forwardParam) {
	c.forward = fp
	c.bind.tops, c.bind.framed = nil, false
	if !fp.full {
		return
	}
	c.bind.tops = fp.tops
	c.bind.framed = r.t.framesBinding(c.bind.edge)
	r.bind(c.site, c.bind, c.edges)
	for _, e := range c.edges {
		r.moves[e] += len(fp.tops) - 1
	}
}

// unbindForward undoes bindForward for c.
func (r *returnResolver) unbindForward(c *paramClaim) {
	if c.forward == nil || !c.forward.full {
		return
	}
	for _, e := range c.edges {
		delete(r.boundTo[c.site], e)
		r.moves[e] -= len(c.forward.tops)
	}
}

// reforward resolves the forwarded claims again, against the frames
// res.moved holds, and rebinds those whose answer changed (see planMoved).
// A claim whose parameter no longer resolves keeps its answer. It reports
// whether any claim was rebound.
func (r *returnResolver) reforward(claims []paramClaim) bool {
	changed := false
	for i := range claims {
		c := &claims[i]
		if c.forward == nil {
			continue
		}
		fp, ok := r.forwardOf(c.bind.arg.GetName(), c.bind.edge, 0)
		if !ok || fp == nil || len(fp.tops) == 0 || sameForward(fp, c.forward) {
			continue
		}
		r.unbindForward(c)
		r.bindForward(c, fp)
		changed = true
	}
	if changed {
		r.forget()
	}
	return changed
}

// sameForward reports whether two answers for a forwarded parameter place
// every call site alike, through the forwarding levels above. The answers
// are rebuilt on every reading, so the levels are compared by content.
//
// A level is shared by every link that reaches its parameter (forwardParamOf
// memoises it), so the answer is a DAG whose paths multiply with each helper
// that calls the next several times; pairs already compared are remembered,
// as forwardHanger.attachments remembers the levels it hung.
func sameForward(a, b *forwardParam) bool {
	return sameForwardSeen(a, b, map[[2]*forwardParam]bool{})
}

func sameForwardSeen(a, b *forwardParam, seen map[[2]*forwardParam]bool) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.full != b.full || !slices.EqualFunc(a.tops, b.tops, samePlace) {
		return false
	}
	pair := [2]*forwardParam{a, b}
	if same, ok := seen[pair]; ok {
		return same
	}
	same := slices.EqualFunc(a.links, b.links, func(x, y forwardLink) bool {
		return x.edge == y.edge && x.hasFrame == y.hasFrame && x.inline == y.inline &&
			samePlace(x.top, y.top) && sameForwardSeen(x.up, y.up, seen)
	})
	seen[pair] = same
	return same
}

// pend adds delta to the pending bindings of edges at site.
func (r *returnResolver) pend(site string, edges []*metadata.CallGraphEdge, delta int) {
	if r.pending == nil {
		r.pending = map[*metadata.CallGraphEdge]int{}
		r.pendingAt = map[string]map[*metadata.CallGraphEdge]int{}
	}
	at := r.pendingAt[site]
	if at == nil {
		at = map[*metadata.CallGraphEdge]int{}
		r.pendingAt[site] = at
	}
	for _, e := range edges {
		r.pending[e] += delta
		at[e] += delta
	}
}

// forget drops every memoised answer, for when the bindings they were computed
// against have changed.
func (r *returnResolver) forget() {
	clear(r.memo)
	clear(r.params)
	clear(r.forwardMemo)
	clear(r.placesMemo)
}

// writePlace resolves the value one write gives a variable.
func (r *returnResolver) writePlace(rel *metadata.AssignmentLink, hops int) (returnPlace, bool) {
	if p, ok, wait := r.follow(rel.Edge, rel.Assignment.ReturnIndex, noInvocation, hops+1); ok || wait {
		return p, ok
	}
	return returnPlace{key: producerKeyOf(rel)}, true
}

// bindPlace is argPlace for the argument of a parameter binding, read from the
// write the binding is for when the argument may hold one of several groups.
func (r *returnResolver) bindPlace(b paramBind, hops int) (returnPlace, bool) {
	if b.write != nil {
		return r.writePlace(b.write, hops)
	}
	return r.argPlace(b.arg, b.edge, hops)
}

// argPlace resolves the value passed as arg at the call edge, following it
// through a helper's return when it was produced by one, else to the producer
// argProducerKey names.
func (r *returnResolver) argPlace(arg metadata.CallArgument, edge *metadata.CallGraphEdge, hops int) (returnPlace, bool) {
	if hops > maxReturnHops {
		r.capped++
		return returnPlace{}, false
	}
	switch arg.GetKind() {
	case metadata.KindIdent:
		// A local of the calling function first, read from its own assignment:
		// the origin trace below steps INTO a helper's return and, for a
		// returned call (`return r.Group("/x")`), comes out at the helper's
		// receiver — the router the group was made from, not the group. An
		// alias (`alias := g`) is resolved as the local it copies.
		name := arg.GetName()
		if rel := r.t.argWrite[argSite{edge, name}]; rel != nil {
			// A variable reused for several values is the one it holds here.
			return r.writePlace(rel, hops)
		}
		if rels := r.t.argWrites[argSite{edge, name}]; len(rels) > 0 {
			// One of several: the one its binding is read as (see buildRelations).
			return r.writePlace(rels[0], hops)
		}
	local:
		for aliases := 0; ; aliases++ {
			rels := r.localRels[name+"\x00"+edge.Caller.BaseID()]
			if len(rels) > 0 && sameProducer(rels) {
				if p, ok, wait := r.follow(rels[0].Edge, rels[0].Assignment.ReturnIndex, noInvocation, hops+1); ok || wait {
					return p, ok
				}
			}
			if len(rels) > 0 {
				break
			}
			if p, ok, isParam := r.paramPlace(name, &edge.Caller, hops+1); isParam {
				return p, ok
			}
			e, idx, alias, local := r.t.localProducer(name, &edge.Caller)
			switch {
			case !local:
				break local
			case alias != "" && aliases < maxReturnHops:
				name = alias
			case e == nil:
				return returnPlace{}, false
			default:
				return r.holder(e, idx, noInvocation, hops+1)
			}
		}
		originVar, originPkg, originFunc := r.t.traceOrigin(
			name,
			getString(r.t.meta, edge.Caller.Name),
			getString(r.t.meta, edge.Caller.Pkg),
		)
		k := recvKey{name: originVar, pkg: originPkg, fn: originFunc}
		key, ok := r.producerByVar[k]
		if !ok {
			return r.packageVarPlace(arg, edge, hops)
		}
		if rel := r.producerRel(k); rel != nil {
			if p, ok, wait := r.follow(rel.Edge, rel.Assignment.ReturnIndex, noInvocation, hops+1); ok || wait {
				return p, ok
			}
		}
		return returnPlace{key: key}, true
	case metadata.KindCall:
		if arg.Fun == nil {
			return returnPlace{}, false
		}
		if arg.Edge != nil {
			if p, ok, wait := r.follow(arg.Edge, 0, noInvocation, hops+1); ok || wait {
				return p, ok
			}
		}
		return returnPlace{key: arg.ID()}, true
	case metadata.KindSelector:
		return r.packageVarPlace(arg, edge, hops)
	}
	return returnPlace{}, false
}

// packageVarPlace is argPlace for an argument naming a package-level variable
// assigned in another scope (issue #582), which the scope-keyed lookups above
// never reach: the place of the one call that gave it its value. A helper that
// forwards the variable to another (`fwd(API)`, `func fwd(g) { reg(g) }`)
// reads its parameter here, and without it the registrations the inner helper
// makes stayed in its body, outside the group.
func (r *returnResolver) packageVarPlace(arg metadata.CallArgument, edge *metadata.CallGraphEdge, hops int) (returnPlace, bool) {
	rel := r.t.packageVarArgRel(arg, edge)
	if rel == nil {
		return returnPlace{}, false
	}
	if p, ok, wait := r.follow(rel.Edge, rel.Assignment.ReturnIndex, noInvocation, hops+1); ok || wait {
		return p, ok
	}
	return returnPlace{key: producerKeyOf(rel)}, true
}

// paramPlace resolves the parameter name of the function fn with no invocation
// to read it from: through every call site of fn, and only when they all agree.
// isParam is false when name is not one of fn's parameters.
//
// Tracing the parameter's origin instead follows fn's first call site and
// answers with that caller's argument for every invocation — a helper called
// as Via(vx) and Via(vy) put both callers' routes under /vx.
func (r *returnResolver) paramPlace(name string, fn *metadata.Call, hops int) (place returnPlace, ok, isParam bool) {
	callers := r.t.meta.Callees[fn.BaseID()]
	if len(callers) == 0 {
		return returnPlace{}, false, false
	}
	if _, isParam := callers[0].ParamArgMap[name]; !isParam {
		return returnPlace{}, false, false
	}
	if r.t.assignsParam(callers[0], name) {
		return returnPlace{}, false, true // not every path holds a caller's argument
	}
	mk := name + "\x00" + fn.BaseID()
	if m, seen := r.params[mk]; seen {
		// A parameter reached again while it is being resolved forwards itself
		// through a recursive call: no producer along that path.
		if m.deferred {
			r.defers++
		}
		return m.place, m.ok && m.done, true
	}
	r.params[mk] = paramMemo{}
	deferred, capped := r.defers, r.capped
	var first returnPlace
	ok = true
	for i, c := range callers {
		arg, has := c.ParamArgMap[name]
		if !has {
			ok = false
			break
		}
		p, pok := r.argPlace(arg, c, hops)
		if !pok || (i > 0 && !samePlace(first, p)) {
			ok = false
			break
		}
		first = p
	}
	if !ok {
		first = returnPlace{}
	}
	if r.capped != capped {
		delete(r.params, mk) // the bound's answer, not the parameter's (see capped)
		return first, ok, true
	}
	r.params[mk] = paramMemo{place: first, ok: ok, done: true, deferred: !ok && r.defers != deferred}
	return first, ok, true
}

// samePlace reports whether two places are the same node.
func samePlace(a, b returnPlace) bool {
	if a.key != b.key || len(a.path) != len(b.path) {
		return false
	}
	for i := range a.path {
		if a.path[i] != b.path[i] {
			return false
		}
	}
	return true
}

// producerRel returns the assignment producerByVar recorded for k, when there
// is exactly one: it is what lets a variable's value be followed into the
// helper that produced it.
func (r *returnResolver) producerRel(k recvKey) *metadata.AssignmentLink {
	rels := r.relsByVar[k]
	if len(rels) == 0 || !sameProducer(rels) {
		return nil
	}
	return rels[0]
}

// sameProducer reports whether every assignment comes from one call result.
func sameProducer(rels []*metadata.AssignmentLink) bool {
	for _, rel := range rels[1:] {
		if rel.Edge != rels[0].Edge || rel.Assignment.ReturnIndex != rels[0].Assignment.ReturnIndex {
			return false
		}
	}
	return true
}

// returnValue is the value at index idx the callee of pe returns, provided every
// return statement that returns something other than nil there returns the same
// variable or the same call, and that variable is assigned once. Two different
// values (a branch returning another group, or reassigning the returned local)
// leave the result ambiguous, and golden rule #7 says not to pick one.
//
// The reassignment is read from the callee's own assignment list: the
// assignment links the resolver follows keep one assignment per variable, so
// they cannot tell a reassigned local from a single one.
func (t *LazyTree) returnValue(pe *metadata.CallGraphEdge, idx int) (metadata.CallArgument, bool) {
	body := t.calleeBody(pe)
	var picked *metadata.CallArgument
	for i := range body.returns {
		if idx < 0 || idx >= len(body.returns[i]) {
			continue
		}
		v := &body.returns[i][idx]
		if v.GetKind() == metadata.KindIdent && v.GetName() == "nil" {
			continue
		}
		if picked == nil {
			picked = v
			continue
		}
		if !sameReturnedValue(picked, v) {
			return metadata.CallArgument{}, false
		}
	}
	if picked == nil {
		return metadata.CallArgument{}, false
	}
	if picked.GetKind() == metadata.KindIdent {
		// A local is assigned once where it is declared; a parameter is
		// declared by the signature, so any assignment reassigns it.
		limit := 1
		if _, isParam := pe.ParamArgMap[picked.GetName()]; isParam {
			limit = 0
		}
		if len(body.assigns[picked.GetName()]) > limit {
			return metadata.CallArgument{}, false
		}
	}
	return *picked, true
}

// assignsParam reports whether the body of pe's callee assigns to its
// parameter name. Assignment links record only call results, so `parent =
// other` is read from the callee's own assignment list.
func (t *LazyTree) assignsParam(pe *metadata.CallGraphEdge, name string) bool {
	return len(t.calleeBody(pe).assigns[name]) > 0
}

// sameReturnedValue compares two return expressions: a variable by name (each
// return statement mentions it at its own position), a call by identity.
func sameReturnedValue(a, b *metadata.CallArgument) bool {
	if a.GetKind() != b.GetKind() {
		return false
	}
	if a.GetKind() == metadata.KindIdent {
		return a.GetName() == b.GetName()
	}
	return a.ID() == b.ID()
}

// calleeBody is what resolving a returned value reads from a callee's body.
// Every return statement, not ReturnVars: that is one of them, picked by arity.
type calleeBody struct {
	// recv is a method's receiver identifier, which Signature.Args leaves out.
	recv    string
	returns [][]metadata.CallArgument
	assigns map[string][]metadata.Assignment
	params  []*metadata.CallArgument
	// addressed names the parameters whose address the body takes, which a
	// write through that address can change without an assignment.
	addressed []string
	// shadowed names the parameters a declaration in the body shadows, so an
	// identifier spelled like one may name the local.
	shadowed []string
	// naked records a bare `return` of named results, which returns lists
	// nothing for: returns is then only part of what the callee can return.
	naked bool
	// vars says where assigns is not the whole story of an interface-typed
	// variable, nil when it is.
	vars *metadata.InterfaceVars
	// locals says, by name, what the body's declarations of a local variable
	// add to assigns: whether its address is taken, whether it starts unset.
	locals map[string]metadata.LocalDecl
	// varDecls is the body's ShadowDecls: the `var` declarations and range
	// clauses of variables that hold a function, which a method's assigns leave
	// out.
	varDecls map[string][]metadata.Assignment
	// shared is the body's SharedElements.
	shared map[string]bool
	// found reports that a declaration was recorded at all.
	found bool
}

// calleeBody returns the recorded body facts of pe's callee, a method or a
// plain function. A callee outside the analysed packages has none, which keeps
// framework calls (`r.Group`) as producers rather than descending into their
// internals.
func (t *LazyTree) calleeBody(pe *metadata.CallGraphEdge) calleeBody {
	return t.bodyOf(&pe.Callee)
}

// bodyOf returns the recorded body facts of the function or method c names.
// A function literal has no record of its own, so it has none.
func (t *LazyTree) bodyOf(c *metadata.Call) calleeBody {
	return bodyOfCall(t.meta, c)
}

// bodyOfCall is bodyOf for any reader of metadata, the path ladder included.
func bodyOfCall(meta *metadata.Metadata, c *metadata.Call) calleeBody {
	if meta == nil || c == nil {
		return calleeBody{}
	}
	return bodyOfNamed(meta, getString(meta, c.Pkg), getString(meta, c.RecvType), getString(meta, c.Name))
}

// bodyOfNamed is bodyOfCall for a callee known by name: a function, or with
// recv a method of that type.
func bodyOfNamed(meta *metadata.Metadata, pkg, recv, name string) calleeBody {
	if meta == nil || name == "" {
		return calleeBody{}
	}
	if recv != "" {
		typ := typeByName(pkg, bareTypeName(recv), meta)
		if typ == nil {
			return calleeBody{}
		}
		for i := range typ.Methods {
			if m := &typ.Methods[i]; getString(meta, m.Name) == name {
				return calleeBody{recv: m.RecvName, returns: m.Returns, assigns: m.AssignmentMap, params: m.Signature.Args, addressed: m.AddressedParams, shadowed: m.ShadowedParams, naked: m.NakedReturn, vars: m.InterfaceVars, locals: m.LocalDecls, varDecls: m.ShadowDecls, shared: m.SharedElements, found: true}
			}
		}
		return calleeBody{}
	}
	if fn := meta.FunctionInPackage(pkg, name); fn != nil {
		return calleeBody{returns: fn.Returns, assigns: fn.AssignmentMap, params: fn.Signature.Args, addressed: fn.AddressedParams, shadowed: fn.ShadowedParams, naked: fn.NakedReturn, vars: fn.InterfaceVars, locals: fn.LocalDecls, varDecls: fn.ShadowDecls, shared: fn.SharedElements, found: true}
	}
	return calleeBody{}
}

// calleeBodyEdge finds the call edge in pe's callee body that the returned call
// expression rv is: the call to the same name at the same position, or the root
// of the chain it ends.
//
// Matched on position and name, not on the expression's own ID: the edge
// records the callee as its receiver's method set resolves it, while the
// expression names the method where it is declared — a gin Engine's Group is
// promoted from the embedded RouterGroup, so `return r.Group("/x")` renders as
// RouterGroup.Group and its edge as Engine.Group.
func (t *LazyTree) calleeBodyEdge(pe *metadata.CallGraphEdge, rv metadata.CallArgument) *metadata.CallGraphEdge {
	return t.bodyEdge(&pe.Callee, rv)
}

// bodyEdge is calleeBodyEdge for the body of the function c names.
func (t *LazyTree) bodyEdge(c *metadata.Call, rv metadata.CallArgument) *metadata.CallGraphEdge {
	name, pos := calleeNameOf(rv.Fun), rv.GetPosition()
	if name == "" || pos == "" {
		return nil
	}
	var found *metadata.CallGraphEdge
	bucket := t.meta.Callers[c.BaseID()]
	for _, e := range bucket {
		if getString(t.meta, e.Position) != pos || getString(t.meta, e.Callee.Name) != name {
			continue
		}
		if found != nil {
			return nil // two candidates: not one producer to follow
		}
		found = e
	}
	// A chained expression (`r.PathPrefix("/api").Subrouter()`) is one value
	// produced by its chain, and the chain hangs under its root call — the node
	// an assignment of the same expression is linked to, and the one whose
	// prefix the chain carries.
	//
	// ChainParent is followed by identity, not by pointer: it is taken while the
	// call graph is still being appended to, so it can point into a superseded
	// backing array, and an index keyed by edge pointer would not recognise it.
	return t.chainRoot(found, bucket)
}

// chainParentOf returns the edge of e's chain parent among the calls of e's
// function body, or nil when e is not chained or the parent has no edge there.
func (t *LazyTree) chainParentOf(e *metadata.CallGraphEdge) *metadata.CallGraphEdge {
	if e.ChainParent == nil {
		return nil
	}
	id := e.ChainParent.Callee.ID()
	for _, c := range t.meta.Callers[e.Caller.BaseID()] {
		// A parent never has e's own identity: were two links to share one, the
		// walk up the chain would meet itself and never end. (ChainDepth cannot
		// tell them apart: past the second link it restarts at 1.)
		if c.Callee.ID() == id && id != e.Callee.ID() {
			return c
		}
	}
	return nil
}

// chainRoot returns the root call of the chain e ends, found in bucket (the
// calls of one function body), or e itself when it is not chained. A returned
// chain expression is one value produced by the chain hanging under its root.
//
// ChainParent is followed by identity, not by pointer: it is taken while the
// call graph is still being appended to, so it can point into a superseded
// backing array, and an index keyed by edge pointer would not recognise it.
func (t *LazyTree) chainRoot(e *metadata.CallGraphEdge, bucket []*metadata.CallGraphEdge) *metadata.CallGraphEdge {
	found := e
	for i := 0; found != nil && found.ChainParent != nil; i++ {
		if i >= maxReturnHops {
			return nil
		}
		parentID := found.ChainParent.Callee.ID()
		found = nil
		for _, e := range bucket {
			if e.Callee.ID() == parentID {
				found = e
				break
			}
		}
	}
	return found
}

// localProducer reads the caller's own body for the call whose result its
// local name holds. local reports that the body assigns name and it is not a
// parameter; e is nil when the local holds no one call's result (a literal, an
// alias, a reassigned variable). alias names the local an alias copies
// (`alias := g`): its producer is that local's, so callers resolve alias in
// turn rather than conclude there is none.
//
// This is the fact an assignment link records for a local, read where no link
// was recorded: links come from the call edges INTO a function, so a function
// nothing calls — a handler registered as a value — has none for its locals.
// The origin trace that stood in for it steps into the producing helper's body
// (`v := requestValues(r)` traced to the ParseQuery call inside it), and that
// node is one key shared by every invocation of the helper: whatever a binding
// hung there was walked by every route calling requestValues, not only by the
// one whose helper call made the binding (issue #649). Read here, the value is
// the caller's own call, followed into its return per invocation.
func (t *LazyTree) localProducer(name string, caller *metadata.Call) (e *metadata.CallGraphEdge, idx int, alias string, local bool) {
	body := t.bodyOf(caller)
	assigns := body.assigns[name]
	if len(assigns) == 0 {
		return nil, 0, "", false
	}
	for _, p := range body.params {
		if p != nil && p.GetName() == name {
			return nil, 0, "", false
		}
	}
	if len(assigns) > 1 {
		return nil, 0, "", true
	}
	switch v := assigns[0].Value; v.GetKind() {
	case metadata.KindCall:
		return t.bodyEdge(caller, v), assigns[0].ReturnIndex, "", true
	case metadata.KindIdent:
		if base := v.GetName(); base != name {
			return nil, 0, base, true
		}
	}
	return nil, 0, "", true
}

// bindChainedReturns places a call made on a helper's result inline,
// `Sub(r).Get("/y", h)`, where the assigned form `s := Sub(r); s.Get(...)`
// places it: beneath the call that produced the returned value. A chained call
// is listed under the call it is made on, which for a helper is the helper's
// call node — beside the group or router its body builds, not beneath it, so
// the prefix that value carries never reached the route (golden rule #11: the
// inline form needs the same producer link as the variable). Issue #639.
//
// Only a chain parent with a body that returns a value is followed: any other
// call is its own producer, which is where the chain already hangs.
func (t *LazyTree) bindChainedReturns(res *returnResolver) {
	keys := make([]string, 0, len(t.chainChildren))
	for k := range t.chainChildren {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		edges := t.chainChildren[k]
		parent := edges[0].ChainParent
		if len(t.calleeBody(parent).returns) == 0 {
			continue
		}
		places, ok := res.places(parent, 0, 0)
		if !ok || slices.ContainsFunc(places, func(p returnPlace) bool { return p.key == k }) {
			continue
		}
		for _, place := range places {
			t.bindReturned(place, edges)
		}
		delete(t.chainChildren, k)
	}
}

// bindReturned hangs edges under the node at place: a plain receiverChildren
// entry when the producer is unique to the caller's scope, otherwise a binding
// to the copies whose ancestry is place.path.
func (t *LazyTree) bindReturned(place returnPlace, edges []*metadata.CallGraphEdge) {
	if len(place.path) == 0 {
		t.receiverChildren[place.key] = append(t.receiverChildren[place.key], edges...)
		return
	}
	specs := make([]childSpec, 0, len(edges))
	for _, e := range edges {
		k := strings.TrimPrefix(e.Callee.ID(), "*")
		specs = append(specs, childSpec{key: k, keyID: t.internKey(k), edge: e})
	}
	t.bindSpecs(place, specs)
}

// bindSpecs adds specs beneath the copies of place.key whose ancestry is
// place.path (see returnBinding).
func (t *LazyTree) bindSpecs(place returnPlace, specs []childSpec) {
	keyID := t.internKey(place.key)
	path := make([]int32, len(place.path))
	for i, p := range place.path {
		path[i] = t.internKey(p)
	}
	for int(keyID) >= len(t.returnBound) {
		t.returnBound = append(t.returnBound, nil)
	}
	t.returnBound[keyID] = append(t.returnBound[keyID], returnBinding{path: path, specs: specs, producer: place.edge})
}

// returnBoundSpecs returns the edges bound beneath this copy of a returned
// producer (see returnBinding).
func (n *LazyNode) returnBoundSpecs() []childSpec {
	t := n.tree
	if n.isArgument {
		return n.producerCopies()
	}
	if int(n.key) >= len(t.returnBound) || len(t.returnBound[n.key]) == 0 {
		return nil
	}
	var out []childSpec
	for _, b := range t.returnBound[n.key] {
		if n.hasAncestry(b.path) || n.mountedAncestry(b.path) {
			out = append(out, b.specs...)
		}
	}
	return out
}

// Mounted returned values (issue #639).
//
// A helper can consume the value it returns as well as build it:
//
//	func Sub(parent chi.Router) chi.Router {
//		s := chi.NewRouter()
//		parent.Mount("/sub", s)
//		return s
//	}
//
// The caller's `s.Get("/x")` is bound beneath Sub's NewRouter copy, which sits
// under Sub's call, outside every mount. The Mount's argument node stands for
// that producer (argProducerIDs) and is where "/sub" applies, but it lists
// what the producer's BODY holds, and chi.NewRouter has none to hold the
// caller's call. So the argument node materialises a copy of the producing
// call beneath itself, and that copy carries the bindings of the invocation
// the Mount runs in — the same shape a factory with a body already has
// (`r.Mount("/api", NewAPI())` expands NewAPI's own NewRouter there).
//
// Which invocation that is cannot be read off the Mount's parent alone: a
// parameter binding moves the Mount under the caller's router, out of Sub's
// call (see argInvocation).

// movedSite is a call site whose parameter binding moved a helper's edge under
// a producer: the helper call's node key handle, the call, the argument it
// bound, and the place it moved the edge to.
type movedSite struct {
	site   int32
	helper *metadata.CallGraphEdge
	bound  metadata.CallArgument
	place  returnPlace
	// framed records that the site's frame beneath the producer carries the
	// edge (see frameMoved).
	framed bool
}

// movedFrame identifies a call site's frame hung beneath a producer.
type movedFrame struct {
	frame *metadata.CallArgument
	key   string
}

type movedEdge struct {
	edge *metadata.CallGraphEdge
	key  int32
}

type argEdge struct {
	arg  *metadata.CallArgument
	edge *metadata.CallGraphEdge
}

// mountInvocation is the invocation an argument node's call runs in (see
// argInvocation): the key of the call into the function that makes it, and
// that call's node when the tree shows it.
type mountInvocation struct {
	site int32
	node *LazyNode
	ok   bool
}

// matches reports whether a binding's ancestry names this invocation. With no
// node, only a binding that names nothing above the invocation can match.
func (m mountInvocation) matches(path []int32) bool {
	if !m.ok || len(path) == 0 || path[0] != m.site {
		return false
	}
	return len(path) == 1 || (m.node != nil && m.node.hasAncestry(path[1:]))
}

// noteMoved records that the binding of bound at helper moved edges under
// place (see LazyTree.movedBy).
//
// A copy moved there by one call site runs in that site's invocation. Once a
// second call site moves the same edge under the same producer
// (`mountS1(sh)` and `mountS2(sh)`, each calling `api(p)`), the copy runs in
// either and can name neither: its other arguments read the invocation's
// parameters (`parent.Mount(prefix, s)`), so carrying both sites' routes
// would document each under every site's prefix. Each call site then gets a
// copy of its own instead, beneath its binding argument hung as a frame under
// the producer, as a binding into a helper that returns nothing hangs its
// edges (see bindingFrames): the frame names the invocation (argInvocation)
// and binds its parameters, so every site's routes sit under the producer's
// prefix with their own (issue #703).
//
// The shared copy then belongs to no invocation. One that reads nothing of its
// invocation but the router it is made on stays: it is the same in every
// invocation, and a returned group's routes are bound beneath it
// (`return parent.Group("/api")`). One that reads a parameter as well cannot
// be bound there, and once every site has a frame of its own it is not listed
// at all (see framedApart): the router `parent.Mount(at, base())` mounts
// brings routes of its own, and with no invocation to bind `at` they were
// documented a second time under a placeholder, /{at}/own beside /a/own and
// /b/own (issue #697). A site without a frame keeps it, as its only copy.
func (t *LazyTree) noteMoved(helper *metadata.CallGraphEdge, bound metadata.CallArgument, place returnPlace, edges []*metadata.CallGraphEdge) {
	t.recordMoved(helper, bound, place, edges, false)
}

// noteFramed records that the forwarded binding of bound at helper would have
// moved edges under place, but hung them beneath a frame per invocation of the
// forwarding chain instead (see framePerInvocation). The site needs no frame
// beneath the producer, yet it is one of the sites moving the edge there: a
// direct call site beside it then frames its own copy, and the shared copy,
// which stood for that site alone, is not listed (issue #753).
func (t *LazyTree) noteFramed(helper *metadata.CallGraphEdge, bound metadata.CallArgument, place returnPlace, edges []*metadata.CallGraphEdge) {
	t.recordMoved(helper, bound, place, edges, true)
}

// recordMoved adds the site to movedBy for each of edges, framing every site
// once a second one moves the same edge (see noteMoved). A site framed per
// invocation already is not framed again.
func (t *LazyTree) recordMoved(helper *metadata.CallGraphEdge, bound metadata.CallArgument, place returnPlace, edges []*metadata.CallGraphEdge, framed bool) {
	if len(edges) == 0 {
		return
	}
	if t.movedBy == nil {
		t.movedBy = map[movedEdge][]movedSite{}
	}
	t.addMoved(t.movedBy, t.frameMoved, helper, bound, place, edges, framed)
}

// addMoved is recordMoved into the map into, with frame deciding, and
// hanging, each site's frame.
func (t *LazyTree) addMoved(into map[movedEdge][]movedSite, frame func(movedSite, *metadata.CallGraphEdge) bool,
	helper *metadata.CallGraphEdge, bound metadata.CallArgument, place returnPlace, edges []*metadata.CallGraphEdge, framed bool) {
	site := movedSite{site: t.internKey(strings.TrimPrefix(helper.Callee.ID(), "*")), helper: helper, bound: bound, place: place, framed: framed}
	keyID := t.internKey(place.key)
	for _, e := range edges {
		k := movedEdge{edge: e, key: keyID}
		sites := into[k]
		if slices.ContainsFunc(sites, func(s movedSite) bool { return s.site == site.site }) {
			continue
		}
		sites = append(sites, site)
		if len(sites) == 2 && !sites[0].framed {
			sites[0].framed = frame(sites[0], e)
		}
		if len(sites) >= 2 && !framed {
			sites[len(sites)-1].framed = frame(site, e)
		}
		into[k] = sites
	}
}

// planMoved decides how the parameter bindings in claims will move the
// helpers' calls, as the hanging of those claims records it (noteMoved,
// noteFramed), but before anything is hung: a value a helper returns is
// placed before the bindings are applied (see buildRelations), and in a
// helper called from several sites it lives in the frame the site hangs
// (see returnResolver.movedFramePath). Nothing is hung here, so the order
// in which frames join the tree is unchanged.
//
// It returns, per claim, the place a claim that is not forwarded moves its
// edges under, which hanging it must reuse: read once every returned value
// can be placed, the place could differ from the one the frames were
// decided for.
//
// A claim's place can itself depend on the frames: `gc := dirAt(gt, "/c");
// reg(gc)` binds reg's calls to the group dirAt returns, and with dirAt
// called from several sites that group lives only in the frame this site
// hangs under gt (movedFramePath). Read before any frame was decided, the
// place fell back to the group's node shared by every site, and reg's
// routes were documented under all of them (issue #760). So the places are
// read again against the frames the previous reading decided, until they
// stop changing (one more reading, nearly always; the hop bound caps it);
// the frames returned with them are always the ones decided for them.
func (t *LazyTree) planMoved(res *returnResolver, claims []paramClaim) []returnPlace {
	places := t.claimPlaces(res, claims)
	for round := 0; ; round++ {
		res.moved = t.movedFor(claims, places)
		res.forget()
		if round == maxReturnHops {
			return places
		}
		rebound := res.reforward(claims)
		next := t.claimPlaces(res, claims)
		if !rebound && slices.EqualFunc(places, next, samePlace) {
			return places
		}
		places = next
	}
}

// claimPlaces reads, per claim that is not forwarded, the place its argument
// moves its edges under, against the frames res.moved holds.
func (t *LazyTree) claimPlaces(res *returnResolver, claims []paramClaim) []returnPlace {
	places := make([]returnPlace, len(claims))
	for i, c := range claims {
		if c.forward != nil {
			continue
		}
		place, ok := res.bindPlace(c.bind, 0)
		if !ok {
			place = returnPlace{key: c.bind.key}
		}
		places[i] = place
	}
	return places
}

// movedFor is the moved map the claims, hung at places, leave behind (see
// planMoved).
func (t *LazyTree) movedFor(claims []paramClaim, places []returnPlace) map[movedEdge][]movedSite {
	moved := map[movedEdge][]movedSite{}
	frames := func(s movedSite, _ *metadata.CallGraphEdge) bool {
		_, ok := t.siteFrame(s)
		return ok
	}
	for i, c := range claims {
		if c.forward != nil {
			if t.framesBinding(c.bind.edge) {
				continue
			}
			shared, framed := t.splitPerInvocation(c)
			for _, top := range c.forward.tops {
				if len(shared) > 0 {
					t.addMoved(moved, frames, c.bind.edge, c.bind.arg, top, shared, false)
				}
				if len(framed) > 0 {
					t.addMoved(moved, frames, c.bind.edge, c.bind.arg, top, framed, true)
				}
			}
			continue
		}
		if len(c.edges) > 0 {
			t.addMoved(moved, frames, c.bind.edge, c.bind.arg, places[i], c.edges, false)
		}
	}
	return moved
}

// framedApart reports whether edge, moved under the producer key by parameter
// bindings, runs beneath a frame of its own at every call site that moved it
// and reads a parameter of the function it is written in, so the shared copy
// listed with the producer's receiver calls stands for no invocation and
// binds nothing it reads (see noteMoved).
func (t *LazyTree) framedApart(edge *metadata.CallGraphEdge, key int32) bool {
	sites := t.movedBy[movedEdge{edge: edge, key: key}]
	if len(sites) < 2 {
		return false
	}
	for _, s := range sites {
		if !s.framed {
			return false
		}
	}
	bound := sites[0].helper.ParamArgMap
	return slices.ContainsFunc(edge.Args, func(a *metadata.CallArgument) bool { return readsParam(a, bound) })
}

// frameMoved hangs edge beneath a frame of site's binding argument under the
// producer site moved it to (see noteMoved). A call site with no frame — its
// argument a call, or listed twice — keeps only the shared copy. So does one
// that moved the edge to a copy of a call inside a helper that returned it
// (a place with a path, issue #633): the argument there still stands for the
// producers its variable traces to, and a frame beneath that copy would nest
// their other calls under it, as forwardParamOf records for the same place.
// A binding into a helper that returns nothing hung its own frame already.
// It reports whether the frame lists edge.
func (t *LazyTree) frameMoved(site movedSite, edge *metadata.CallGraphEdge) bool {
	frame, ok := t.siteFrame(site)
	if !ok {
		return false
	}
	if mf := (movedFrame{frame: frame.arg, key: site.place.key}); !t.movedFrames[mf] {
		if t.movedFrames == nil {
			t.movedFrames = map[movedFrame]bool{}
		}
		t.movedFrames[mf] = true
		t.bindingFrames[site.place.key] = append(t.bindingFrames[site.place.key], frame)
	}
	// One frame can be hung under several producers (`mountTwo(ta)`,
	// `mountTwo(tb)`): it lists each edge once.
	if slices.ContainsFunc(t.forwardSpecs[frame.arg], func(c childSpec) bool { return c.edge == edge }) {
		return true
	}
	k := strings.TrimPrefix(edge.Callee.ID(), "*")
	t.forwardSpecs[frame.arg] = append(t.forwardSpecs[frame.arg], childSpec{key: k, keyID: t.internKey(k), edge: edge})
	return true
}

// siteFrame is the frame frameMoved hangs for site, if it hangs one.
func (t *LazyTree) siteFrame(site movedSite) (childSpec, bool) {
	if len(site.place.path) > 0 || t.framesBinding(site.helper) {
		return childSpec{}, false
	}
	return t.bindingFrame(site.helper, site.bound)
}

// producerCopies returns, for an argument node, a copy of each producer it
// stands for that has bindings in the invocation its call runs in.
func (n *LazyNode) producerCopies() []childSpec {
	producers := n.boundProducers()
	if len(producers) == 0 {
		return nil
	}
	inv := n.argInvocation()
	if !inv.ok {
		return nil
	}
	var out []childSpec
	for _, id := range producers {
		for _, b := range n.tree.returnBound[id] {
			if b.producer != nil && inv.matches(b.path) {
				out = append(out, childSpec{key: n.tree.keyString(id), keyID: id, edge: b.producer})
				break
			}
		}
	}
	return out
}

// producerCopySpecs lists every producer copy an argument node can
// materialise, in any invocation: the prune's index enumerates identities, not
// paths (see buildReachIndex).
func (t *LazyTree) producerCopySpecs(n *LazyNode) []childSpec {
	var out []childSpec
	for _, id := range n.boundProducers() {
		for _, b := range t.returnBound[id] {
			if b.producer != nil {
				out = append(out, childSpec{key: t.keyString(id), keyID: id, edge: b.producer})
				break
			}
		}
	}
	return out
}

// mountedAncestry reports whether path names this copy through a mounted
// argument above it: one that stands for the producer at some point of the
// path, while the rest of the path, the invocation that producer's call ran
// in, is the invocation the Mount runs in (see argInvocation). The argument is
// either this copy's parent standing for the copy itself (producerCopies), or
// an ancestor standing for a factory whose body built it: `s := base();
// parent.Mount("/sub", s)` expands base's own NewRouter beneath the argument,
// and the caller's routes on Sub's result are bound to that NewRouter through
// base's call, not to base's.
//
// The walk is the one hasAncestry makes, bounded by the path; only an argument
// on it costs an invocation lookup.
func (n *LazyNode) mountedAncestry(path []int32) bool {
	if len(path) == 0 {
		return false
	}
	t := n.tree
	cur := n.parent
	if cur != nil && cur.isArgument && slices.Contains(cur.boundProducers(), n.key) &&
		cur.argInvocation().matches(path) {
		return true
	}
	for i, want := range path[:len(path)-1] {
		if cur == nil {
			return false
		}
		if cur.key != want {
			if !cur.isArgument || !cur.producedBy(t.keyString(want)) {
				return false
			}
			if cur.argInvocation().matches(path[i+1:]) {
				return true
			}
		}
		cur = cur.parent
	}
	return false
}

// boundProducers lists the producers of this argument that have bindings,
// memoised per argument: the lookup runs per copy of every argument node, and
// nearly all of them have none.
func (n *LazyNode) boundProducers() []int32 {
	t := n.tree
	if len(t.returnBound) == 0 || n.arg == nil || n.edge == nil {
		return nil
	}
	k := argEdge{arg: n.arg, edge: n.edge}
	if ids, ok := t.argBound[k]; ok {
		return ids
	}
	var ids []int32
	for _, p := range n.argProducerIDs() {
		id, ok := t.keyIDs[p]
		if ok && int(id) < len(t.returnBound) && len(t.returnBound[id]) > 0 && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if t.argBound == nil {
		t.argBound = map[argEdge][]int32{}
	}
	t.argBound[k] = ids
	return ids
}

// argInvocation names the invocation this argument node's call runs in.
//
// The call — or the receiver it is made on, a group the function builds —
// sits in one of three places:
//
//   - beneath that invocation's own node: the tree shows it;
//   - beneath the argument the invocation passed for its receiver, the copy a
//     parameter's value lists: that argument's call is the invocation;
//   - beneath the producer a parameter binding moved it under: the call site
//     that moved it is the invocation, if only one did. Two call sites that
//     pass the same router leave the copy belonging to both, so it carries
//     neither's routes (golden rule #7); each finds its own beneath its own
//     binding argument, hung under the producer as a frame (see noteMoved).
//
// The walk stays inside the function's body, so it is bounded by how deeply
// one function nests its own calls, not by the depth of the tree.
func (n *LazyNode) argInvocation() mountInvocation {
	t := n.tree
	fn := n.edge.Caller.BaseID()
	cur := n.parent
	if cur == nil || cur.isArgument || cur.edge != n.edge {
		return mountInvocation{}
	}
	for q := cur.parent; q != nil && q.edge != nil; cur, q = q, q.parent {
		if !q.isArgument && q.edge.Callee.BaseID() == fn {
			return mountInvocation{site: q.key, node: q, ok: true}
		}
		// A chained call (`parent.With(mw).Mount(...)`) is made on whatever
		// its chain's head is made on.
		recv := cur.edge
		for recv.ChainParent != nil {
			recv = recv.ChainParent
		}
		if q.isArgument && q.edge.Callee.BaseID() == fn && q.passedAs(recv.CalleeVarName) {
			if p := q.parent; p != nil && !p.isArgument && p.edge == q.edge {
				return mountInvocation{site: p.key, node: p, ok: true}
			}
			id, ok := t.keyIDs[strings.TrimPrefix(q.edge.Callee.ID(), "*")]
			return mountInvocation{site: id, ok: ok}
		}
		if site, ok := q.movedSite(recv); ok {
			return mountInvocation{site: site, ok: true}
		}
		if q.isArgument || q.edge.Caller.BaseID() != fn {
			break
		}
	}
	return mountInvocation{}
}

// passedAs reports whether this argument node is the one its call passes for
// the callee's parameter param.
func (n *LazyNode) passedAs(param string) bool {
	if param == "" || n.arg == nil {
		return false
	}
	a, ok := n.edge.ParamArgMap[param]
	return ok && a.ID() == n.arg.ID()
}

// movedSite returns the one call site whose parameter binding moved edge under
// the producer this node is, or stands for.
func (n *LazyNode) movedSite(edge *metadata.CallGraphEdge) (int32, bool) {
	t := n.tree
	if len(t.movedBy) == 0 {
		return 0, false
	}
	lookup := func(key int32) (int32, bool) {
		sites := t.movedBy[movedEdge{edge: edge, key: key}]
		if len(sites) != 1 {
			return 0, false
		}
		return sites[0].site, true
	}
	if !n.isArgument {
		return lookup(n.key)
	}
	for _, p := range n.argProducerIDs() {
		if id, ok := t.keyIDs[p]; ok {
			if site, ok := lookup(id); ok {
				return site, true
			}
		}
	}
	return 0, false
}

// hasAncestry reports whether the node's ancestors, nearest first, are path.
// An argument node stands for its producer: `r.Mount("/x", sub)` expands the
// factory that produced sub beneath the argument, and that copy is the one the
// mount prefix applies to.
func (n *LazyNode) hasAncestry(path []int32) bool {
	cur := n.parent
	for _, want := range path {
		if cur == nil {
			return false
		}
		if cur.key != want && (!cur.isArgument || !cur.producedBy(n.tree.keyString(want))) {
			return false
		}
		cur = cur.parent
	}
	return true
}

// producedBy reports whether this argument node's value was produced by key.
func (n *LazyNode) producedBy(key string) bool {
	for _, id := range n.argProducerIDs() {
		if id == key {
			return true
		}
	}
	return false
}
