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

// ofAnotherRegistration reports whether r was read through a call that leads to
// another route and not to p. A route that names p's handler is p's whatever led
// to it, and a call that no route of the model goes through says nothing.
func ofAnotherRegistration(r *RouteInfo, p PlacedRoute, placed []PlacedRoute) bool {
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
		if !slices.Contains(p.Sites, at) && slices.ContainsFunc(placed, func(q PlacedRoute) bool {
			return !q.Mount && slices.Contains(q.Sites, at)
		}) {
			return true
		}
		inside = edge.Caller.BaseID()
	}
	return false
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

// of is the route read at p's own call: the innermost of its calls that leads to
// no route at another path.
func (o *ownReading) of(p PlacedRoute) *RouteInfo {
	tree, ok := o.extractor.tree.(interface {
		CallNode(edge *metadata.CallGraphEdge) TrackerNodeInterface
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
		if slices.ContainsFunc(o.placed, func(q PlacedRoute) bool {
			return !q.Mount && q.Path != p.Path && slices.Contains(q.Sites, site)
		}) {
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
				o.extractor.traverseForRoutes(tree.CallNode(edge), "", nil, nil, nil, &found)
				o.found[edge] = found
			}
			for _, r := range found {
				if !slices.Contains(p.Sites, registrationPosition(r)) || ofAnotherRegistration(r, p, o.placed) ||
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

// withoutHandler is r with nothing that was read from its handler.
func withoutHandler(r *RouteInfo) *RouteInfo {
	c := *r
	c.Function, c.Handler, c.Summary, c.Description = "", "", "", ""
	c.HandlerVariable, c.handlerVar = false, ""
	c.Request, c.Response, c.Params, c.indexParams, c.requestReads = nil, map[string]*ResponseInfo{}, nil, nil, nil
	c.Multipart, c.Connection, c.ConnectionSites = false, "", nil
	return &c
}
