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

	"github.com/ehabterra/apispec/internal/metadata"
)

// maxHelperHops bounds how many literals a helper may be called through.
const maxHelperHops = 8

// helperRoute is a registration written in a route helper, and the calls that
// stand for it among the calls on its router.
type helperRoute struct {
	edge  *metadata.CallGraphEdge
	calls []*metadata.CallGraphEdge
}

// routeHelpers finds the function literals that only register, on one variable
// they capture, what they are called with:
//
//	handle := func(path string, h http.HandlerFunc) { mux.Handle(path, wrap(h)) }
//	handle("/a", a)
//	handle("/b", b)
//
// The registration alone, moved to the calls on mux, has lost the call that
// says what path and h are, and with two calls no one value is right. Moving
// the calls of the helper there instead keeps both: the prefix of mux from
// above, the arguments from the call in between.
type routeHelpers struct {
	t *LazyTree
	// on is the variable each captured call is made on, by call site: a
	// ChainParent is not the edge stored in the call graph.
	on map[string]string
	// writes are the calls each local variable gets its value from.
	writes func(call *metadata.CallGraphEdge) []*metadata.AssignmentLink
	// mixed lists the variables a literal also makes a call on that registers
	// nothing, such as `Use`. What such a call guards is read from the calls
	// beside it, so the routes stay beside it too.
	mixed map[string]bool
	// makes are the calls whose result a local variable keeps, by call site,
	// and whether anything is registered on that variable
	// (`q := r.With(auth)`, then `q.Get(…)`).
	makes map[string]bool
}

func (t *LazyTree) newRouteHelpers(captured []*metadata.CallGraphEdge, varOf func(*metadata.CallGraphEdge) string,
	writes func(*metadata.CallGraphEdge) []*metadata.AssignmentLink, makes map[string]bool) *routeHelpers {
	h := &routeHelpers{t: t, on: map[string]string{}, writes: writes, mixed: map[string]bool{}, makes: makes}
	for _, edge := range captured {
		v := varOf(edge)
		h.on[edge.Callee.ID()] = v
		if _, kept := makes[edge.Callee.ID()]; !kept && !t.registersOrLeads(edge, 0) {
			h.mixed[v] = true
		}
	}
	return h
}

// routersMade lists the calls a local variable keeps the result of, by call
// site, and whether something is registered on the variable.
func (t *LazyTree) routersMade(writes map[string][]*metadata.AssignmentLink, callsOn map[string][]*metadata.CallGraphEdge) map[string]bool {
	made := map[string]bool{}
	for variable, rels := range writes {
		used := slices.ContainsFunc(callsOn[variable], func(call *metadata.CallGraphEdge) bool { return t.registersOrLeads(call, 0) })
		for _, rel := range rels {
			for link := rel.Edge; link != nil; link = link.ChainParent {
				made[link.Callee.ID()] = made[link.Callee.ID()] || used
			}
		}
	}
	return made
}

// callsFor returns the calls that stand for the registration at edge, all of
// them written in the function that declares its router, or nil when edge is not
// in such a helper or not every call of it is known.
func (h *routeHelpers) callsFor(edge *metadata.CallGraphEdge) []*metadata.CallGraphEdge {
	if h.t.routeMatch == nil || h.mixed[h.on[edge.Callee.ID()]] {
		return nil
	}
	calls := h.t.meta.Callees[edge.Caller.BaseID()]
	if len(calls) == 0 || len(calls[0].ParamArgMap) == 0 {
		return nil // nothing to read from the call
	}
	return h.outerCalls(edge.Caller.BaseID(), edge, map[string]bool{})
}

// outerCalls returns the calls of literal in the function that declares edge's
// router, following a helper that calls another one (`get := func(p string, h
// H) { handle("GET", p, h) }`).
func (h *routeHelpers) outerCalls(literal string, edge *metadata.CallGraphEdge, through map[string]bool) []*metadata.CallGraphEdge {
	if through[literal] || len(through) >= maxHelperHops {
		return nil
	}
	through[literal] = true
	defer delete(through, literal)
	if !h.registersOnlyOn(literal, h.on[edge.Callee.ID()], through) {
		return nil
	}
	var out []*metadata.CallGraphEdge
	for _, call := range h.t.meta.Callees[literal] {
		if !call.CalleeOnlyCalled {
			return nil
		}
		at := []*metadata.CallGraphEdge{call}
		if call.Caller.BaseID() != edge.Capture.From.BaseID() {
			if at = h.outerCalls(call.Caller.BaseID(), edge, through); at == nil {
				return nil
			}
		}
		for _, c := range at {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

// registersOnlyOn reports whether everything literal registers is registered on
// variable, or on a group or router made in the literal: what is registered on
// another router from outside would take the prefix of the first. A call of
// another such helper is judged by what that one registers.
func (h *routeHelpers) registersOnlyOn(literal, variable string, seen map[string]bool) bool {
	return !slices.ContainsFunc(h.t.meta.Callers[literal], func(call *metadata.CallGraphEdge) bool {
		callee := call.Callee.BaseID()
		if seen[callee] || !h.t.registersOrLeads(call, 0) || h.within(call, variable, 0) {
			return false
		}
		if !call.CalleeOnlyCalled || len(seen) >= maxHelperHops {
			return true
		}
		seen[callee] = true
		defer delete(seen, callee)
		return !h.registersOnlyOn(callee, variable, seen)
	})
}

// within reports whether call is made on variable, or on a local that holds
// what calls in the same literal made: a group of variable, or a new router
// that the literal mounts on it. A new router served on its own is not within.
func (h *routeHelpers) within(call *metadata.CallGraphEdge, variable string, depth int) bool {
	head := chainHead(call)
	if on, ok := h.on[head.Callee.ID()]; ok {
		return on == variable
	}
	if head.CalleeVarName == "" || depth >= maxHelperHops {
		return false
	}
	made := h.writes(head)
	return len(made) > 0 && !slices.ContainsFunc(made, func(rel *metadata.AssignmentLink) bool {
		return !h.within(rel.Edge, variable, depth+1) && !h.mountedWithin(head, variable, depth+1)
	})
}

// mountedWithin reports whether the literal hands the local that call is made
// on to a registering call within variable (`r.Mount(path, q)`).
func (h *routeHelpers) mountedWithin(call *metadata.CallGraphEdge, variable string, depth int) bool {
	return slices.ContainsFunc(h.t.meta.Callers[call.Caller.BaseID()], func(mount *metadata.CallGraphEdge) bool {
		return slices.ContainsFunc(mount.Args, func(a *metadata.CallArgument) bool { return holdsVar(a, call.CalleeVarName, 0) }) &&
			h.t.registersOrLeads(mount, 0) && h.within(mount, variable, depth)
	})
}

// holdsVar reports whether arg is the variable name or a call given it.
func holdsVar(arg *metadata.CallArgument, name string, depth int) bool {
	if arg == nil || depth > maxHelperHops {
		return false
	}
	if arg.GetKind() == metadata.KindIdent {
		return arg.GetName() == name
	}
	return arg.GetKind() == metadata.KindCall && slices.ContainsFunc(arg.Args, func(a *metadata.CallArgument) bool { return holdsVar(a, name, depth+1) })
}

// mountUnknown reports whether the prefix of the registration at n holds a
// placeholder (one of dynamic) for a parameter of a function that is only called
// through variables, and whose calls do not agree on it: a helper that makes a
// group on each of two routers from the path it is given. pathUnknown is the
// same for the registration's own path.
func (n *LazyNode) mountUnknown(dynamic []string) bool {
	for p := n.parent; p != nil; p = p.parent {
		if p.edge == nil || p.isArgument || !slices.ContainsFunc(p.edge.Args, func(a *metadata.CallArgument) bool {
			return slices.ContainsFunc(dynamic, func(name string) bool { return readsPathParam(a, "{"+name+"}") })
		}) {
			continue
		}
		calls := n.tree.meta.Callees[p.edge.Caller.BaseID()]
		if len(calls) > 0 && !slices.ContainsFunc(calls, func(c *metadata.CallGraphEdge) bool { return !c.ThroughVariable }) {
			return true
		}
	}
	return false
}

// placeHelperRoutes leaves out, and has reported, a helper's registration on a
// parameter whose router is not known, as placeCapturedParams does for one that
// is placed without its calls.
func (t *LazyTree) placeHelperRoutes() {
	for _, r := range t.helperRoutes {
		if !r.edge.Capture.Param || r.edge.Capture.FromFunc == "" || t.reachKnown(r.edge) {
			continue
		}
		if slices.ContainsFunc(r.calls, func(call *metadata.CallGraphEdge) bool { return !t.claimed[call] && !t.boundSomewhere(call) }) {
			t.markGroupUnknown(r.edge)
		}
	}
}

// boundSomewhere reports whether a call site's argument moved edge under its
// producer.
func (t *LazyTree) boundSomewhere(edge *metadata.CallGraphEdge) bool {
	for _, at := range t.boundAt {
		if at[edge] {
			return true
		}
	}
	return false
}
