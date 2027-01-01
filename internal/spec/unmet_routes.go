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
// which calls lead to the registration: the one that names the route's handler is
// read for its own sake, and the route placed as any other.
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
	at := func(site string) (out []*metadata.CallGraphEdge) {
		file, _, _ := parsePosition(site)
		for _, edge := range edges[file] {
			if e.contextProvider.GetString(edge.Position) == site {
				out = append(out, edge)
			}
		}
		return out
	}
	// A call is read once, whichever routes go through it.
	type call struct {
		edge  *metadata.CallGraphEdge
		verbs bool
	}
	calls := map[call][]*RouteInfo{}
	read := func(edge *metadata.CallGraphEdge, verbs bool) []*RouteInfo {
		key := call{edge, verbs}
		found, ok := calls[key]
		if !ok {
			e.takeVerbs(verbs)
			e.traverseForRoutes(tree.CallNode(edge), "", nil, nil, nil, &found)
			calls[key] = found
		}
		return found
	}
	added := map[*RouteInfo]bool{}
	for _, p := range unmet {
		verbs := slices.ContainsFunc(p.Verbs, isHTTPMethod)
		// take reads a call for the routes that stand for p, and with told only
		// for those that say what its handler does.
		var stands []*RouteInfo
		take := func(edge *metadata.CallGraphEdge, told bool) {
			for _, r := range read(edge, verbs) {
				// The route is named by the innermost registration, which for a
				// wrapper is a site below the one read.
				if slices.Contains(p.Sites, registrationPosition(r)) && !ofAnotherCall(r, p, e.placed) && (!told || tellsHandler(r)) {
					stands = append(stands, r)
				}
			}
		}
		// The call that names the handler says the most of it, whether or not it
		// registers itself: a wrapper shared by many routes lies below it.
		for i := len(p.Sites) - 1; i >= 0; i-- {
			if named := slices.DeleteFunc(at(p.Sites[i]), func(edge *metadata.CallGraphEdge) bool { return !passes(edge, p.Handlers) }); len(named) > 0 {
				for _, edge := range named {
					take(edge, true)
				}
				break
			}
		}
		// Where that does not tell, the registrations are read from the outermost
		// in, and the first that reads as one stands for the route.
		for i := 0; i < len(p.Sites) && len(stands) == 0; i++ {
			for _, edge := range at(p.Sites[i]) {
				if e.isRegistration(edge) {
					take(edge, false)
				}
			}
		}
		for _, r := range stands {
			if !added[r] {
				added[r] = true
				routes = append(routes, r)
			}
		}
		// Not one that OpenAPI has no operation for, that has no path, or that is in
		// a package the analysis did not read, which is reported.
		if len(stands) == 0 && !p.NoPath && (len(p.Verbs) == 0 || verbs) &&
			!slices.ContainsFunc(p.Sites, func(s string) bool {
				file, _, _ := parsePosition(s)
				return len(edges[file]) == 0
			}) {
			e.unmetRoutes = append(e.unmetRoutes, p)
		}
	}
	e.takeVerbs(false)
	return routes
}

// tellsHandler reports whether the route says something of its handler. A copy
// without a path does not count: it can be dropped later for one that has it.
func tellsHandler(r *RouteInfo) bool {
	return len(r.DynamicParams) == 0 && (len(r.Response) > 0 || r.Request != nil || len(r.Params) > 0)
}

// passes reports whether the call is handed one of the handlers by its name.
func passes(edge *metadata.CallGraphEdge, handlers []PlacedFunc) bool {
	var named func(arg *metadata.CallArgument) bool
	named = func(arg *metadata.CallArgument) bool {
		if arg == nil {
			return false
		}
		if name := arg.GetName(); name != "" && slices.ContainsFunc(handlers, func(h PlacedFunc) bool { return h.Name == name }) {
			return true
		}
		return named(arg.Sel) || named(arg.X) || named(arg.Fun) || slices.ContainsFunc(arg.Args, named)
	}
	return slices.ContainsFunc(edge.Args, named)
}

// unmet lists the served routes that none of routes stands for.
func (e *Extractor) unmet(routes []*RouteInfo) (missing []PlacedRoute) {
	found := map[string][]*RouteInfo{}
	for _, r := range routes {
		at := registrationPosition(r)
		found[at] = append(found[at], r)
	}
	met := map[string][]int{}
	var left []int
	for i, p := range e.placed {
		switch {
		case p.Mount:
		case slices.ContainsFunc(p.Sites, func(s string) bool {
			return slices.ContainsFunc(found[s], func(r *RouteInfo) bool { return !ofAnotherCall(r, p, e.placed) })
		}):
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

// dropDocumented takes the routes that another call documents off the unmet ones.
func (e *Extractor) dropDocumented(routes []*RouteInfo) {
	if len(e.unmetRoutes) == 0 {
		return
	}
	documented := map[string][]string{} // the verbs of a path
	for _, r := range routes {
		verb := r.Method
		if !r.MethodExplicit {
			verb = "" // of a registration for every verb
		}
		documented[servedPath(r)] = append(documented[servedPath(r)], verb)
	}
	e.unmetRoutes = slices.DeleteFunc(e.unmetRoutes, func(p PlacedRoute) bool {
		verbs := documented[plainPath(p.Path)]
		return slices.Contains(verbs, "") || len(p.Verbs) > 0 && !slices.ContainsFunc(p.Verbs, func(v string) bool { return isHTTPMethod(v) && !slices.Contains(verbs, v) })
	})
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

// unreadHandlerReports are the documented routes that say nothing of their
// handler: what was read at their registration belongs to other routes of the
// same wrapper.
func (e *Extractor) unreadHandlerReports() (out []UnresolvedPathRoute) {
	seen := map[string]bool{}
	for _, p := range e.unreadHandlers {
		method, at := "", ""
		if len(p.Verbs) > 0 {
			method = p.Verbs[0]
		}
		if len(p.Sites) > 0 {
			at = p.Sites[len(p.Sites)-1]
		}
		if key := method + " " + p.Path; !seen[key] {
			seen[key] = true
			out = append(out, UnresolvedPathRoute{
				Path: p.Path, Method: method, Position: at,
				Reason: "its handler is not known at the call that registers it",
			})
		}
	}
	return out
}
