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

// A scope-only security call (chi's `r.With(mw...)`) returns a router that
// carries the middleware and adds no path. Held in a variable it guards the
// registrations made directly on the variable, or on a helper's parameter it is
// passed to.
//
// Only the routes registered directly on the variable, or on a helper's
// parameter it is passed to, carry the middleware. What is registered below a
// Route, Group or Mount made on it is not given the middleware: the callback
// also registers on routers captured from outside it, and the walk cannot tell
// which router a route belongs to. Those routers are reported instead.
//
// The tracker hangs those registrations under the call only where the
// assignment links it knows, so the producer link is read here from go/types'
// own answer to "which variable is this": a variable is its declaration, never
// its name, so a same-named variable of another block, literal or function is
// not it. A route takes the middleware from a variable only when that variable
// has one write in the whole program (its declaration, or the one assignment
// after `var a R`), and that write is a
// scope-only call (or a copy of such a variable, or a chain). Any other variable
// is undecided: its routes are documented as they were, and it is reported when
// one of its writes carries middleware that would change the answer.

// maxScopedDepth bounds the producer walk. Past it the variable is reported, not
// dropped.
const maxScopedDepth = 64

// scopedRead is what a router variable holds: the middleware it certainly
// carries, and the variables that could not be decided.
//
// unread says the walk could not read the router at all (a literal's parameter,
// a cut cycle, an argument it cannot follow). That is not the same as a router
// known to carry nothing: an unread invocation of an operation must not outvote
// a guard another invocation read.
type scopedRead struct {
	refs   []MiddlewareRef
	lost   []undecidedRouter
	unread bool
}

// undecidedRouter is a router variable with more than one possible value, or
// one the walk could not follow, and the middleware its writes may apply.
type undecidedRouter struct {
	name, position string
	cands          []MiddlewareRef
	seen           map[string]bool // the String of each of cands, while it is built
	forced         bool
}

func (r *scopedRead) add(o scopedRead) {
	r.unread = r.unread || o.unread
	r.refs = append(r.refs, o.refs...)
	for _, l := range o.lost {
		if !slices.ContainsFunc(r.lost, func(h undecidedRouter) bool { return h.name == l.name && h.position == l.position }) {
			r.lost = append(r.lost, l)
		}
	}
}

// addCandidates appends to u what it does not list yet. Variables that are
// written from each other reach one middleware on many paths, and listing it
// for each doubles the list at every step.
func (u *undecidedRouter) addCandidates(refs []MiddlewareRef) {
	if u.seen == nil {
		u.seen = make(map[string]bool, len(refs))
	}
	for _, ref := range refs {
		key := ref.String()
		if ref.FunctionName == "" {
			key += "@" + ref.Position // every literal is <anonymous>
		}
		if !u.seen[key] {
			u.seen[key] = true
			u.cands = append(u.cands, ref)
		}
	}
}

// take adds what a read of one write holds as candidates. A write that was cut
// at maxScopedDepth stays reported: its candidates are unknown.
func (u *undecidedRouter) take(r scopedRead) {
	u.addCandidates(r.candidates())
	for _, l := range r.lost {
		u.forced = u.forced || l.forced
	}
}

// scopedEdgeAt returns the outermost scope-only call written at a position:
// `r.With(a).With(b)` is two calls at one position, and the variable holds the
// outer one.
func (e *Extractor) scopedEdgeAt(pos string) *metadata.CallGraphEdge {
	if e.scopedEdges == nil {
		e.scopedEdges = map[string][]*metadata.CallGraphEdge{}
		if meta := e.tree.GetMetadata(); meta != nil {
			for i := range meta.CallGraph {
				edge := &meta.CallGraph[i]
				if e.isScopeOnly(edge) {
					p := e.contextProvider.GetString(edge.Position)
					e.scopedEdges[p] = append(e.scopedEdges[p], edge)
				}
			}
		}
	}
	var outer *metadata.CallGraphEdge
	for _, edge := range e.scopedEdges[pos] {
		chained := false
		for _, other := range e.scopedEdges[pos] {
			if other.ChainParent == edge {
				chained = true
				break
			}
		}
		if !chained {
			outer = edge
		}
	}
	return outer
}

// isScopeOnly reports whether the edge is a call a scope-only security pattern
// matches.
func (e *Extractor) isScopeOnly(edge *metadata.CallGraphEdge) bool {
	for _, m := range e.securityMatchers {
		if m.ScopeOnly() && m.MatchEdge(edge) {
			return true
		}
	}
	return false
}

// scopedReceiver is what the router a registration or mount is called on holds:
// the variable at the head of its chain, read through the walk's own ancestors
// so each invocation of a helper has its own answer.
func (e *Extractor) scopedReceiver(node TrackerNodeInterface) (read scopedRead) {
	if node == nil || node.GetEdge() == nil || !e.hasScopeOnly {
		return read
	}
	head := node.GetEdge()
	for hops := 0; head.ChainParent != nil && hops < maxChainHops; hops++ {
		head = head.ChainParent
	}
	if head.RecvDecl == 0 {
		return read
	}
	at := len(e.walk)
	for i := len(e.walk) - 1; i >= 0; i-- {
		if e.walk[i] == node {
			at = i
			break
		}
	}
	e.readMemo, e.readStack = nil, nil
	return e.readVar(head.RecvDecl, head, at, 0)
}

// readVar is what the variable with declaration mark decl holds, as read by a
// call use, reached by the walk through the nodes of e.walk below index at.
func (e *Extractor) readVar(decl int, use *metadata.CallGraphEdge, at int, depth int) scopedRead {
	// A declaration read again at the same place while it is being read is a cycle (`r = r.With(a)`
	// reads r): the read in progress already lists every write's candidates, so
	// the inner one adds nothing. A read of one declaration at one place is made
	// once per route, so the walk over writes stays linear.
	key := [2]int{decl, at}
	if r, ok := e.readMemo[key]; ok {
		return r.clone()
	}
	if e.readStack[key] {
		return scopedRead{unread: true}
	}
	if e.readStack == nil {
		e.readStack = map[[2]int]bool{}
	}
	e.readStack[key] = true
	r := e.readVarOnce(decl, use, at, depth)
	delete(e.readStack, key)
	if e.readMemo == nil {
		e.readMemo = map[[2]int]scopedRead{}
	}
	e.readMemo[key] = r.clone()
	return r
}

func (r scopedRead) clone() scopedRead {
	return scopedRead{refs: slices.Clone(r.refs), lost: slices.Clone(r.lost), unread: r.unread}
}

// candidates is every middleware the read holds or may hold.
func (r scopedRead) candidates() []MiddlewareRef {
	out := slices.Clone(r.refs)
	for _, l := range r.lost {
		out = append(out, l.cands...)
	}
	return out
}

func (e *Extractor) readVarOnce(decl int, use *metadata.CallGraphEdge, at int, depth int) (read scopedRead) {
	meta := e.tree.GetMetadata()
	f := meta.Facts(decl)
	if f == nil {
		return scopedRead{unread: true}
	}
	if depth > maxScopedDepth {
		return scopedRead{unread: true, lost: []undecidedRouter{{name: f.Name, position: f.Position, forced: true}}}
	}
	switch {
	case f.Param && f.Writes == 0:
		// A literal's parameter is the router of the Route/Group/Mount call it is
		// handed to; the middleware of that router is not added (see above).
		if f.Lit {
			return scopedRead{unread: true}
		}
		return e.readIncoming(f, use, at, depth)
	case !f.Param && f.Writes == 1 && len(f.Calls) == 1:
		if edge := e.scopedEdgeAt(e.contextProvider.GetString(f.Calls[0])); edge != nil {
			return e.readEdge(edge, at, depth+1)
		}
		return read
	case !f.Param && f.Writes == 1 && len(f.Aliases) == 1:
		return e.readVar(f.Aliases[0], use, at, depth+1)
	case !f.Param && f.Writes == 1:
		return read
	}
	// Written more than once, or a parameter that is also written: which router
	// it holds depends on the path taken.
	u := undecidedRouter{name: f.Name, position: f.Position}
	var common []MiddlewareRef
	for i, c := range f.Calls {
		var own []MiddlewareRef
		if edge := e.scopedEdgeAt(e.contextProvider.GetString(c)); edge != nil {
			own = e.ownRefs(edge)
			// What the router the write is called on holds is a candidate too.
			u.take(e.readEdge(edge, at, depth+1))
		}
		u.addCandidates(own)
		if i == 0 {
			common = own
		} else {
			common = intersectRefs(common, own)
		}
	}
	// A copy, and the value a parameter came in with, may be what it holds too.
	for _, a := range f.Aliases {
		u.take(e.readVar(a, use, at, depth+1))
	}
	if f.Param && !f.Lit {
		u.take(e.readIncoming(f, use, at, depth))
	}
	// What every write applies is carried whichever one ran, provided every write
	// is a call (a write of anything else leaves the router as it was).
	if !f.Param && len(f.Calls) == f.Writes {
		read.refs = common
	}
	read.lost = append(read.lost, u)
	return read
}

// readIncoming is what a function's own parameter holds, as the invocation the
// walk is in passed it. A use inside a literal is read for the function that
// declares the parameter, which the literal's enclosing function is; when that
// cannot be told (a literal in a literal) nothing is read and nothing said.
func (e *Extractor) readIncoming(f *metadata.VarFacts, use *metadata.CallGraphEdge, at, depth int) scopedRead {
	fn := use.Caller.BaseID()
	if strings.Contains(fn, metadata.FuncLitPrefix) {
		if use.ParentFunction == nil || strings.Contains(use.ParentFunction.BaseID(), metadata.FuncLitPrefix) {
			return scopedRead{unread: true}
		}
		fn = use.ParentFunction.BaseID()
	}
	return e.readParam(f.Name, fn, at, depth)
}

// intersectRefs is the refs of a that b has as well.
func intersectRefs(a, b []MiddlewareRef) (out []MiddlewareRef) {
	for _, x := range a {
		if slices.ContainsFunc(b, func(y MiddlewareRef) bool { return x.String() == y.String() }) {
			out = append(out, x)
		}
	}
	return out
}

// ownRefs is the middleware the scope-only call and the calls chained before it
// apply, without what the router they are called on holds.
func (e *Extractor) ownRefs(edge *metadata.CallGraphEdge) (refs []MiddlewareRef) {
	for call := edge; call != nil; call = call.ChainParent {
		for _, m := range e.securityMatchers {
			if m.ScopeOnly() && m.MatchEdge(call) {
				refs = append(refs, m.ExtractMiddlewareFromEdge(call)...)
				break
			}
		}
	}
	return refs
}

// readEdge is the middleware a scope-only call applies, which holds whatever the
// router it is called on holds. The call's own middleware is certain even when
// that router is not decided.
func (e *Extractor) readEdge(edge *metadata.CallGraphEdge, at int, depth int) (read scopedRead) {
	read.refs = e.ownRefs(edge)
	head := edge
	for hops := 0; head.ChainParent != nil && hops < maxChainHops; hops++ {
		head = head.ChainParent
	}
	if head.RecvDecl != 0 {
		read.add(e.readVar(head.RecvDecl, head, at, depth+1))
	}
	return read
}

// readParam is what the argument bound to parameter name holds for function fn,
// as the walk reached it through the nodes of e.walk below index at. The call that reached the
// function is an ancestor, or, when the argument is itself a scope-only call
// (`reg(r.With(auth))`), the scope-only call the walk descended through.
func (e *Extractor) readParam(name, fn string, at int, depth int) (read scopedRead) {
	// The nearest call to the function wins. A scope-only call written as its
	// argument is the producer only when no call to the function is above: the
	// walk also reaches the function below the scope-only calls of another
	// invocation, which is not the invocation it is in.
	for pass := 0; pass < 2; pass++ {
		for i := at - 1; i >= 0; i-- {
			call := e.invocationOf(e.walk[i].GetEdge(), fn, pass == 1)
			if call == nil {
				continue
			}
			arg, ok := call.ParamArgMap[name]
			if !ok {
				return scopedRead{unread: true}
			}
			switch arg.GetKind() {
			case metadata.KindIdent:
				if decl := e.tree.GetMetadata().ArgDecl(&arg); decl != 0 {
					return e.readVar(decl, call, i, depth+1)
				}
				// Not a router-like variable: nothing scope-only is held in it.
			case metadata.KindCall:
				if with := e.scopedEdgeAt(e.contextProvider.GetString(arg.Position)); with != nil {
					return e.readEdge(with, i, depth+1)
				}
			}
			return read
		}
	}
	return scopedRead{unread: true}
}

// invocationOf returns the call to function fn that an ancestor edge is: the
// call itself, or with viaArg the call a scope-only edge is written as an
// argument of.
func (e *Extractor) invocationOf(edge *metadata.CallGraphEdge, fn string, viaArg bool) *metadata.CallGraphEdge {
	if edge == nil {
		return nil
	}
	if !viaArg {
		if edge.Callee.BaseID() == fn {
			return edge
		}
		return nil
	}
	if !e.isScopeOnly(edge) {
		return nil
	}
	if e.scopedArgUsers == nil {
		e.scopedArgUsers = map[string][]*metadata.CallGraphEdge{}
		if meta := e.tree.GetMetadata(); meta != nil {
			for i := range meta.CallGraph {
				call := &meta.CallGraph[i]
				for _, arg := range call.ParamArgMap {
					if arg.GetKind() == metadata.KindCall {
						p := e.contextProvider.GetString(arg.Position)
						if e.scopedEdgeAt(p) != nil {
							e.scopedArgUsers[p] = append(e.scopedArgUsers[p], call)
						}
					}
				}
			}
		}
	}
	for _, call := range e.scopedArgUsers[e.contextProvider.GetString(edge.Position)] {
		if call.Callee.BaseID() == fn {
			return call
		}
	}
	return nil
}

// recordUndecidedRouters reports the router variables a read could not settle,
// when a candidate would change the answer: it maps to a scheme or looks like
// authentication, and the operation does not carry it already (carried is what
// the route or mount is guarded with by other means).
func (e *Extractor) recordUndecidedRouters(lost []undecidedRouter, carried []MiddlewareRef) {
	meta := e.tree.GetMetadata()
	for _, u := range lost {
		report := u.forced
		for _, c := range u.cands {
			if report {
				break
			}
			if sec := e.securityOfRef(c); len(sec.reqs) == 0 && !sec.public && !e.signalsAuth(c, meta) {
				continue
			}
			report = true
			for _, have := range carried {
				if have.String() == c.String() {
					report = false
					break
				}
			}
		}
		if report {
			e.recordVariable(&e.securityUndecided, MiddlewareRef{FunctionName: u.name, Position: u.position})
		}
	}
}

// pendingMount is a mount made on a router a scope-only call produced, held
// while its subtree is walked: the middleware it would have added is reported
// unless every route below carries it another way.
type pendingMount struct {
	key     string
	u       undecidedRouter
	carried []MiddlewareRef
	below   int
	lacking bool
}

// pushScopedMount starts the report of a mount made on a router a scope-only
// call produced, when that middleware would change the answer for the routes
// below it. The caller pops it once the subtree is walked.
func (e *Extractor) pushScopedMount(node TrackerNodeInterface, carried []MiddlewareRef) *pendingMount {
	if !e.hasScopeOnly {
		return nil
	}
	chain := e.collectChainSecurity(node)
	read := e.scopedReceiver(node)
	e.recordUndecidedRouters(read.lost, carried)
	cands := append(slices.Clone(chain), read.refs...)
	if len(cands) == 0 {
		return nil
	}
	name, pos := "With(...)", ""
	if edge := node.GetEdge(); edge != nil {
		head := edge
		for hops := 0; head.ChainParent != nil && hops < maxChainHops; hops++ {
			head = head.ChainParent
		}
		pos = e.contextProvider.GetString(head.Position)
		if f := e.tree.GetMetadata().Facts(head.RecvDecl); f != nil && len(read.refs) > 0 && len(chain) == 0 {
			name, pos = f.Name, f.Position
		}
	}
	key := name + "@" + pos
	if edge := node.GetEdge(); edge != nil {
		key += "#" + e.contextProvider.GetString(edge.Position)
	}
	p := &pendingMount{key: key, u: undecidedRouter{name: name, position: pos, cands: cands}, carried: carried}
	e.pendingMounts = append(e.pendingMounts, p)
	return p
}

// popScopedMount ends the walk of a mount's subtree and adds what it saw to the
// mount's total: the walk reaches one mount more than once, and a visit whose
// subtree was walked already through another call sees no route.
func (e *Extractor) popScopedMount(p *pendingMount) {
	if p == nil {
		return
	}
	e.pendingMounts = e.pendingMounts[:len(e.pendingMounts)-1]
	if e.mountTotals == nil {
		e.mountTotals = map[string]*pendingMount{}
	}
	t := e.mountTotals[p.key]
	if t == nil {
		e.mountTotals[p.key] = p
		return
	}
	t.below += p.below
	t.lacking = t.lacking || p.lacking
}

// reportScopedMounts reports each mount made on a router a scope-only call
// produced when a route below it lacks the middleware, or none was registered
// below it in any visit.
func (e *Extractor) reportScopedMounts() {
	for _, p := range e.mountTotals {
		if p.below == 0 || p.lacking {
			e.recordUndecidedRouters([]undecidedRouter{p.u}, p.carried)
		}
	}
}

// noteRouteBelowMounts tells every mount being walked that a route was
// registered below it, and whether the route lacks the middleware the mount's
// router would have added: it does not carry the requirements the middleware
// maps to, or, where it maps to none, the middleware itself.
func (e *Extractor) noteRouteBelowMounts(routeInfo *RouteInfo, definite []MiddlewareRef) {
	meta := e.tree.GetMetadata()
	for _, p := range e.pendingMounts {
		p.below++
		if p.lacking {
			continue
		}
		for _, c := range p.u.cands {
			sec := e.securityOfRef(c)
			switch {
			case len(sec.reqs) > 0:
				for _, q := range sec.reqs {
					if !satisfies(routeInfo.Security, q) {
						p.lacking = true
					}
				}
			case sec.public || e.signalsAuth(c, meta):
				if !slices.ContainsFunc(definite, func(d MiddlewareRef) bool { return d.String() == c.String() }) {
					p.lacking = true
				}
			}
		}
	}
}

// satisfies reports whether one of the requirement objects holds every scheme of
// q, with at least its scopes: a route guarded by {A, B} satisfies {A}.
func satisfies(have []SecurityRequirement, q SecurityRequirement) bool {
	return slices.ContainsFunc(have, func(h SecurityRequirement) bool { return requirementWithin(q, h) })
}

// requirementWithin reports whether every scheme of x is in y with its scopes.
func requirementWithin(x, y SecurityRequirement) bool {
	for k, scopes := range x {
		got, ok := y[k]
		if !ok {
			return false
		}
		for _, sc := range scopes {
			if !slices.Contains(got, sc) {
				return false
			}
		}
	}
	return true
}
