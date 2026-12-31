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
	"net/http"
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// PlacedRoute is where a program serves one route: the answer of the router
// model (internal/routermodel) to "on which router is this registered".
type PlacedRoute struct {
	// Sites are the positions of the calls that led to the registration, itself
	// included. A route found at any of them is this one: a house router's own
	// Get is found where the application calls it.
	Sites []string
	Verbs []string // empty: every verb
	Path  string   // whole, in the framework's notation
	// Group is the part of Path that comes from the router the route is on.
	Group string
	// Holes names the parts of Path, written {name}, that are not known.
	Holes   []string
	Handler string
	// Guards are the calls that can put middleware in front of the route, one
	// list for each way the program can go; empty when they are not known.
	Guards [][]PlacedCall
	// Mount marks a call that is no route: it hands its path to a router.
	Mount bool
}

// PlacedCall is a call by its position and by its place in a chain of calls,
// which all begin at the same position.
type PlacedCall struct {
	At   string
	Link int
}

// placeRoutes gives the routes the walk found the addresses the program serves
// them at. The walk knows what a handler reads and writes, and the router model
// knows where it is served: they meet at the position of the call.
//
// A route the model does not know stays as it is.
func (e *Extractor) placeRoutes(routes []*RouteInfo, placed []PlacedRoute) []*RouteInfo {
	if len(placed) == 0 {
		return routes
	}
	bySite, byPath := map[string][]int{}, map[string][]int{}
	for i, p := range placed {
		if !p.Mount {
			byPath[plainPath(p.Path)] = append(byPath[plainPath(p.Path)], i)
		}
		for _, site := range p.Sites {
			bySite[site] = append(bySite[site], i)
		}
	}
	type group struct {
		routes []*RouteInfo
		placed []int
	}
	var out []*RouteInfo
	groups := map[string]*group{}
	var order []string
	for _, r := range routes {
		site := registrationPosition(r)
		// A helper with a call in each branch: the two may name another one of them
		// for a route they agree on.
		same := !r.verbsUnread() && slices.ContainsFunc(byPath[servedPath(r)], func(i int) bool { return serves(placed[i], r) })
		if site == "" || len(bySite[site]) == 0 || same && !slices.ContainsFunc(bySite[site], func(i int) bool { return serves(placed[i], r) }) {
			out = append(out, r)
			continue
		}
		if groups[site] == nil {
			groups[site] = &group{placed: bySite[site]}
			order = append(order, site)
		}
		groups[site].routes = append(groups[site].routes, r)
	}
	var mounts []*RouteInfo
	for _, site := range order {
		g := groups[site]
		if slices.ContainsFunc(g.placed, func(i int) bool { return !placed[i].Mount }) {
			out = append(out, e.placeSite(g.routes, g.placed, placed)...)
		} else {
			mounts = append(mounts, g.routes...)
		}
	}
	// A mount is the routes of the router behind it. Where none of them is
	// documented (a router of a library that this configuration does not read), it
	// stays the route it looks like.
	paths := make([]string, len(out))
	for i, r := range out {
		paths[i] = servedPath(r) + "/"
	}
	for _, r := range mounts {
		below := strings.TrimSuffix(servedPath(r), "/")
		if strings.ContainsAny(r.Path, "*") || strings.HasSuffix(r.Path, "...}") {
			below = strings.TrimSuffix(below, "/{}")
		}
		if !slices.ContainsFunc(paths, func(p string) bool { return strings.HasPrefix(p, below+"/") }) {
			out = append(out, r)
		}
	}
	return out
}

// serves reports whether p is route r, at the same address.
func serves(p PlacedRoute, r *RouteInfo) bool {
	return !p.Mount && plainPath(p.Path) == servedPath(r) && (len(p.Verbs) == 0 || slices.Contains(p.Verbs, r.Method)) &&
		(p.Handler == "" || r.Function == "" || r.HandlerVariable || r.HandlerUnbound || handlerName(r) == p.Handler)
}

// handlerName is the bare name of a route's handler.
func handlerName(r *RouteInfo) string {
	return r.Function[strings.LastIndexByte(r.Function, '.')+1:]
}

// registrationPosition is where the call a route was found at is written.
func registrationPosition(r *RouteInfo) string {
	if r.Node == nil || r.Metadata == nil {
		return ""
	}
	if edge := r.Node.GetEdge(); edge != nil {
		return r.Metadata.StringPool.GetString(edge.Position)
	}
	return ""
}

// placeSite places the routes found at one call.
func (e *Extractor) placeSite(found []*RouteInfo, at []int, placed []PlacedRoute) []*RouteInfo {
	var out []*RouteInfo
	none := true
	for _, i := range at {
		p := placed[i]
		if p.Mount {
			continue
		}
		if len(p.Verbs) > 0 && !slices.ContainsFunc(p.Verbs, isHTTPMethod) {
			none = false // served under a verb that OpenAPI has no operation for
			continue
		}
		best, score := (*RouteInfo)(nil), 0
		for _, r := range found {
			if s := fits(r, p); s > score {
				best, score = r, s
			}
		}
		if best == nil {
			// Another handler: what it reads and writes was not walked.
			continue
		}
		one := placeOne(best, p)
		e.guardPlaced(one, p)
		out = append(out, one)
	}
	if len(out) == 0 && none {
		return found
	}
	return out
}

// fits scores how well a found route stands for a placed one, 0 for not at all.
func fits(r *RouteInfo, p PlacedRoute) int {
	path := servedPath(r)
	score := 0
	switch {
	case path == plainPath(p.Path):
		score = 1000
	default:
		score = 1 + commonTail(path, plainPath(p.Path))
	}
	if name := handlerName(r); name != "" && name == p.Handler {
		score += 200
	} else if r.Function != "" && p.Handler != "" && !r.HandlerVariable && !r.HandlerUnbound && score < 1000 {
		score = 1
	}
	if len(p.Verbs) == 0 || slices.Contains(p.Verbs, r.Method) {
		score += 100
	}
	return score
}

func servedPath(r *RouteInfo) string { return plainPath(joinPaths(r.MountPath, r.Path)) }

// plainPath is a path without the names of its parameters, to compare two.
func plainPath(path string) string {
	converted, _ := convertPathToOpenAPI(path)
	var b strings.Builder
	depth := 0
	for _, c := range converted {
		switch {
		case c == '{':
			if depth++; depth == 1 {
				b.WriteString("{}")
			}
		case c == '}':
			depth--
		case depth == 0:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// commonTail counts the segments two paths have in common at their ends.
func commonTail(a, b string) int {
	as, bs := strings.Split(strings.Trim(a, "/"), "/"), strings.Split(strings.Trim(b, "/"), "/")
	n := 0
	for n < len(as) && n < len(bs) && as[len(as)-1-n] == bs[len(bs)-1-n] {
		n++
	}
	return n
}

// placeOne is a found route at the address, and with the verbs, it is served at.
func placeOne(r *RouteInfo, p PlacedRoute) *RouteInfo {
	c := *r
	if servedPath(r) != plainPath(p.Path) {
		c.MountPath, c.Path, c.PathEmpty = "", p.Path, false
		c.DynamicParams = slices.Clone(p.Holes)
		c.Tags = nil
		if p.Group != "" {
			c.Tags = []string{p.Group}
		}
		c.PathUnresolved = len(p.Holes) > 0 && pathIsAllPlaceholders(ownedPath(&c, c.OpenAPIPath()), p.Holes)
	}
	c.PrefixUnknown, c.GroupUnknown, c.VariableUnknown = false, false, false
	if len(p.Verbs) > 0 && !r.ownPattern {
		have := append([]string{r.Method}, r.ExtraMethods...)
		verbs := slices.DeleteFunc(slices.Clone(p.Verbs), func(v string) bool {
			// HEAD next to GET, as gin adds it for files, says nothing new.
			return !isHTTPMethod(v) || v == http.MethodHead && slices.Contains(p.Verbs, http.MethodGet) && !slices.Contains(have, v)
		})
		if !sameSet(have, verbs) {
			c.Method, c.ExtraMethods = verbs[0], verbs[1:]
		}
		c.MethodExplicit, c.MethodGuessed = true, false
	}
	return &c
}

// guardPlaced sets the security of a route by the calls that guard it where it is
// served. What each of them adds is read as for any other call.
func (e *Extractor) guardPlaced(r *RouteInfo, p PlacedRoute) {
	if len(e.securityMatchers) == 0 || len(p.Guards) == 0 {
		return
	}
	// A guard that is only there under a condition is documented, as everywhere:
	// the way with every one of them stands for the others.
	most := p.Guards[0]
	for _, way := range p.Guards {
		if len(way) > len(most) {
			most = way
		}
	}
	for _, way := range p.Guards {
		if slices.ContainsFunc(way, func(c PlacedCall) bool { return !slices.Contains(most, c) }) {
			return
		}
	}
	var definite, speculative []MiddlewareRef
	for _, call := range most {
		refs, scope := e.middlewareAt(call)
		if scope == SecurityScopeWrapper {
			speculative = append(speculative, refs...)
		} else {
			definite = append(definite, refs...)
		}
	}
	r.Security, r.SecuritySchemeShapes = nil, nil
	e.secure(r, definite, speculative)
}

// middlewareAt is the middleware that a call adds.
func (e *Extractor) middlewareAt(call PlacedCall) (refs []MiddlewareRef, scope string) {
	file, _, _ := parsePosition(call.At)
	for _, edge := range e.fileEdges(e.tree.GetMetadata())[file] {
		if e.contextProvider.GetString(edge.Position) != call.At || chainLink(edge) != call.Link {
			continue
		}
		best, found := 0, false
		for _, m := range e.securityMatchers {
			if p := m.GetPriority(); m.MatchEdge(edge) && (!found || p > best) {
				refs, scope, best, found = m.ExtractMiddlewareFromEdge(edge), m.Scope(), p, true
			}
		}
		if found {
			return refs, scope
		}
	}
	return nil, ""
}

func chainLink(edge *metadata.CallGraphEdge) (n int) {
	for p := edge.ChainParent; p != nil; p = p.ChainParent {
		n++
	}
	return n
}

func sameSet(a, b []string) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(s string) bool { return !slices.Contains(b, s) })
}
