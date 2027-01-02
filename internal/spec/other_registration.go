// Copyright 2027 Ehab Terra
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

// A wrapper registers every route at one call, so the position of that call does
// not say whose handler was read there: the calls that led to it do (issue #1319).

package spec

import (
	"slices"

	"github.com/ehabterra/apispec/internal/metadata"
)

// ofAnotherRegistration reports whether r was read through a call that hands a
// handler to another route and not to p. A route that names p's handler is p's
// whatever led to it, and a call that no route of the model goes through says
// nothing. Neither does one that hands on no handler: a helper called once per
// group of paths, with a handler of its own, registers the same one each time.
func (e *Extractor) ofAnotherRegistration(r *RouteInfo, p PlacedRoute, placed []PlacedRoute) bool {
	if r.Node == nil || r.Metadata == nil || r.Node.GetEdge() == nil ||
		r.Function != "" && !r.HandlerVariable && !r.HandlerUnbound && handlerName(r) == p.Handler {
		return false
	}
	inside := r.Node.GetEdge().Caller.BaseID()
	for n := r.Node.GetParent(); n != nil; n = n.GetParent() {
		edge := n.GetEdge()
		if edge == nil || edge.Callee.BaseID() != inside {
			continue
		}
		at := r.Metadata.StringPool.GetString(edge.Position)
		if !slices.Contains(p.Sites, at) && e.handsHandler(edge) && slices.ContainsFunc(placed, func(q PlacedRoute) bool {
			return !q.Mount && slices.Contains(q.Sites, at)
		}) {
			return true
		}
		inside = edge.Caller.BaseID()
	}
	return false
}

// handsHandler reports whether the call is given a handler: a function, or a
// value of a type with one of the framework's handler methods. An interface is
// left out: a router handed to a helper implements http.Handler too, and it is
// what the route is registered on, not what answers it.
func (e *Extractor) handsHandler(edge *metadata.CallGraphEdge) bool {
	tree, ok := e.tree.(interface {
		funcValued(arg *metadata.CallArgument) bool
	})
	return ok && slices.ContainsFunc(edge.Args, func(arg *metadata.CallArgument) bool {
		if tree.funcValued(arg) {
			return true
		}
		pkg, name, pointer := handlerValueTypeOf(arg)
		return name != "" && !handlerInterfaceType(arg.Meta, pkg, name) &&
			len(handlerMethodKeys(arg.Meta, e.cfg.Framework.HandlerInterfaceMethods, pkg, name, pointer)) > 0
	})
}

// ownReading reads routes whose registration the walk came to through another
// one: p's own call is read for its sake, as walkUnmet does for a route that the
// walk did not come to at all.
type ownReading struct {
	extractor *Extractor
	placed    []PlacedRoute
	edges     map[string][]*metadata.CallGraphEdge // by file
	found     map[*metadata.CallGraphEdge][]*RouteInfo
}

// of is the route read at p's own call: the innermost of its calls that every
// route through it comes to by the same calls. A call below that one is shared
// with routes registered elsewhere.
func (o *ownReading) of(p PlacedRoute) *RouteInfo {
	tree, ok := o.extractor.tree.(interface {
		CallNode(edge *metadata.CallGraphEdge) TrackerNodeInterface
		ownBudget(read func())
	})
	if !ok {
		return nil
	}
	if o.edges == nil {
		o.edges = o.extractor.fileEdges(o.extractor.tree.GetMetadata())
		o.found = map[*metadata.CallGraphEdge][]*RouteInfo{}
	}
	for i := len(p.Sites) - 1; i >= 0; i-- {
		site := p.Sites[i]
		if !ownSite(p, i, o.placed) {
			continue
		}
		file, _, _ := parsePosition(site)
		var best *RouteInfo
		score := 0
		for _, edge := range o.edges[file] {
			if o.extractor.contextProvider.GetString(edge.Position) != site {
				continue
			}
			found, ok := o.found[edge]
			if !ok {
				// The walk extracted this registration already, under another
				// handler: this reading is not to be taken as a repeat of it.
				seen := o.extractor.extractedRouteIDs
				o.extractor.extractedRouteIDs = nil
				tree.ownBudget(func() {
					o.extractor.traverseForRoutes(tree.CallNode(edge), "", nil, nil, nil, &found)
				})
				o.extractor.extractedRouteIDs = seen
				o.found[edge] = found
			}
			for _, r := range found {
				if !slices.Contains(p.Sites, registrationPosition(r)) || o.extractor.ofAnotherRegistration(r, p, o.placed) ||
					otherHandler(r, p, o.placed) || len(p.Verbs) > 0 && !slices.Contains(p.Verbs, r.Method) {
					continue
				}
				if s := fits(r, p); s > score {
					best, score = r, s
				}
			}
		}
		if best != nil {
			return best
		}
	}
	return nil
}

// ownSite reports whether every route through p's i-th call comes to it by the
// same calls, so that the call is p's own rather than one it shares.
func ownSite(p PlacedRoute, i int, placed []PlacedRoute) bool {
	return !slices.ContainsFunc(placed, func(q PlacedRoute) bool {
		return !q.Mount && slices.Contains(q.Sites, p.Sites[i]) &&
			(len(q.Sites) <= i || !slices.Equal(q.Sites[:i+1], p.Sites[:i+1]))
	})
}

// watchPlacedCalls has the tree record what becomes of the calls that lead to
// the placed routes.
func (e *Extractor) watchPlacedCalls() {
	tree, ok := e.tree.(interface{ watchCalls(positions []string) })
	if !ok || len(e.placed) == 0 {
		return
	}
	var positions []string
	for _, p := range e.placed {
		positions = append(positions, p.Sites...)
	}
	tree.watchCalls(positions)
}

// mayBeStarved reports whether the walk can have missed p's own handler: a copy
// limit dropped one of the calls that lead to p, or the walk never expanded the
// call that is p's own. Where neither happened, what was read for p is kept.
func (e *Extractor) mayBeStarved(p PlacedRoute, placed []PlacedRoute) bool {
	tree, ok := e.tree.(interface{ seen(at string) watchedCall })
	if !ok {
		return false
	}
	if slices.ContainsFunc(p.Sites, func(at string) bool { return tree.seen(at)&watchedCut != 0 }) {
		return true
	}
	for i := len(p.Sites) - 1; i >= 0; i-- {
		if ownSite(p, i, placed) {
			return tree.seen(p.Sites[i])&watchedBuilt == 0
		}
	}
	return false
}

// withoutHandler is r with nothing that was read from its handler.
func withoutHandler(r *RouteInfo) *RouteInfo {
	c := *r
	c.Function, c.Handler, c.Summary, c.Description = "", "", "", ""
	c.HandlerVariable, c.handlerVar = false, ""
	c.Request, c.Response, c.Params, c.indexParams, c.requestReads = nil, map[string]*ResponseInfo{}, nil, nil, nil
	c.Multipart, c.Connection, c.ConnectionSites = false, "", nil
	return &c
}
