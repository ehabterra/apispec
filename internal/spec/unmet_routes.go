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

// walkUnmet finds the routes that the program serves and the walk did not come
// to. The walk follows calls from main, so it does not reach a registration in a
// function that is only called through a variable that may hold one of several, or
// that returns its router as an http.Handler. The router model does, and tells
// which call registers the route: that call is read for its own sake, and the
// route placed as any other.
func (e *Extractor) walkUnmet(routes []*RouteInfo) []*RouteInfo {
	tree, ok := e.tree.(interface {
		CallNode(edge *metadata.CallGraphEdge) TrackerNodeInterface
	})
	if !ok || len(e.placed) == 0 {
		return routes
	}
	unmet := e.unmet(routes)
	if len(unmet) == 0 {
		return routes
	}
	edges := e.fileEdges(e.tree.GetMetadata())
	read := map[string][]*RouteInfo{}
	at := func(site string, only bool) []*RouteInfo {
		if found, ok := read[site]; ok {
			return found
		}
		var found []*RouteInfo
		file, _, _ := parsePosition(site)
		for _, edge := range edges[file] {
			if e.contextProvider.GetString(edge.Position) == site && (!only || e.isRegistration(edge)) {
				e.traverseForRoutes(tree.CallNode(edge), "", nil, nil, nil, &found)
			}
		}
		read[site] = found
		return found
	}
	taken := map[string]bool{}
	used := map[*RouteInfo]bool{}
	for _, p := range unmet {
		e.takeVerbs(slices.ContainsFunc(p.Verbs, isHTTPMethod))
		// From the registration outwards, until the handler is known: a helper is
		// handed the one it registers.
		var best *RouteInfo
		for i := len(p.Sites) - 1; i >= 0; i-- {
			last := i == len(p.Sites)-1
			for _, r := range at(p.Sites[i], last) {
				if !slices.Contains(p.Sites, registrationPosition(r)) {
					continue
				}
				named := p.Handler == "" || handlerName(r) == p.Handler
				if best == nil || named {
					best = r
				}
				if named {
					i = 0
					break
				}
			}
			if best == nil {
				break
			}
		}
		if best == nil {
			continue
		}
		taken[registrationPosition(best)] = true
		if !used[best] {
			used[best] = true
			routes = append(routes, best)
		}
	}
	e.takeVerbs(false)
	documented := map[string]bool{}
	for _, r := range routes {
		documented[servedPath(r)] = true
	}
	for _, p := range unmet {
		// Not one that OpenAPI has no operation for, that has no path, that another
		// call documents, or that is in a package the analysis did not read, which
		// is reported.
		if !p.NoPath && (len(p.Verbs) == 0 || slices.ContainsFunc(p.Verbs, isHTTPMethod)) && !documented[plainPath(p.Path)] &&
			!slices.ContainsFunc(p.Sites, func(s string) bool {
				file, _, _ := parsePosition(s)
				return taken[s] || len(edges[file]) == 0
			}) {
			e.unmetRoutes = append(e.unmetRoutes, p)
		}
	}
	return routes
}

// unmet lists the served routes that none of routes stands for.
func (e *Extractor) unmet(routes []*RouteInfo) (missing []PlacedRoute) {
	found := map[string]bool{}
	for _, r := range routes {
		found[registrationPosition(r)] = true
	}
	met := map[string][]int{}
	var left []int
	for i, p := range e.placed {
		switch {
		case p.Mount:
		case slices.ContainsFunc(p.Sites, func(s string) bool { return found[s] }):
			met[plainPath(p.Path)] = append(met[plainPath(p.Path)], i)
		default:
			left = append(left, i)
		}
	}
	for _, i := range left {
		p := e.placed[i]
		// A helper with a call in each branch: the walk names one of them, and the
		// other registers the same route, maybe behind another guard.
		same := slices.IndexFunc(met[plainPath(p.Path)], func(j int) bool {
			return e.placed[j].Handler == p.Handler && sameSet(e.placed[j].Verbs, p.Verbs)
		})
		if same < 0 {
			missing = append(missing, p)
			continue
		}
		q := &e.placed[met[plainPath(p.Path)][same]]
		q.Guards = append(slices.Clone(q.Guards), p.Guards...)
	}
	return missing
}

func (e *Extractor) isRegistration(edge *metadata.CallGraphEdge) bool {
	return slices.ContainsFunc(e.routeMatchers, func(m RoutePatternMatcher) bool { return m.RegistersRoute(edge) })
}

// takeVerbs tells the route patterns whether the verbs of what they read are
// known already.
func (e *Extractor) takeVerbs(known bool) {
	for _, m := range e.routeMatchers {
		if impl, ok := m.(*RoutePatternMatcherImpl); ok {
			impl.verbsPlaced = known
		}
	}
}

// unmetReports are the served routes that the document lacks.
func (e *Extractor) unmetReports() (out []UnresolvedPathRoute) {
	for _, p := range e.unmetRoutes {
		method, at := "", ""
		if len(p.Verbs) > 0 {
			method = p.Verbs[0]
		}
		if len(p.Sites) > 0 {
			at = p.Sites[len(p.Sites)-1]
		}
		out = append(out, UnresolvedPathRoute{
			Path: p.Path, Method: method, Handler: p.Handler, Position: at,
			Reason: "the program serves it, but the call that registers it is not read",
		})
	}
	return out
}
