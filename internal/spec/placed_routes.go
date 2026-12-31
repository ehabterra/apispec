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
	Guards [][]PlacedGuard
	// Mount marks a call that is no route: it hands its path to a router.
	Mount bool
}

// PlacedCall is a call by its position and by its place in a chain of calls,
// which all begin at the same position.
type PlacedCall struct {
	At   string
	Link int
}

// PlacedGuard is a call that puts middleware in front of a route, with the
// functions it puts there. Partly: there are more, which are not known.
type PlacedGuard struct {
	PlacedCall
	Passed []PlacedFunc
	Partly bool
}

// PlacedFunc is a function by its name, or by its position when it has none.
type PlacedFunc struct {
	Pkg, Recv, Name string
	Literal         string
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
	defer e.withdrawReports()
	var out []*RouteInfo
	groups := map[string]*group{}
	var order []string
	at := map[string]bool{}
	for _, r := range routes {
		at[registrationPosition(r)] = true
	}
	for _, r := range routes {
		site := registrationPosition(r)
		// A helper with a call in each branch: the two may name another one of them
		// for a route they agree on. Not when a route was found at that other call:
		// then these are two, and one of them is served somewhere else.
		same := !r.verbsUnread() && slices.ContainsFunc(byPath[servedPath(r)], func(i int) bool {
			return serves(placed[i], r) && !slices.ContainsFunc(placed[i].Sites, func(s string) bool { return at[s] })
		})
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
	none, known := true, true
	for n, i := range at {
		p := placed[i]
		same := func(j int) bool {
			q := placed[j]
			return p.Path == q.Path && p.Handler == q.Handler && sameSet(p.Verbs, q.Verbs)
		}
		if slices.ContainsFunc(at[:n], same) {
			continue
		}
		// One call that registers a path twice, with another guard in each round
		// of a loop: which of them serves is up to the library.
		p.Guards = slices.Clone(p.Guards)
		for _, j := range at[n+1:] {
			if same(j) {
				p.Guards = append(p.Guards, placed[j].Guards...)
			}
		}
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
		e.placing = true
		known = e.guardPlaced(one, p) && known
		e.placing = false
		out = append(out, one)
	}
	if known && len(out) > 0 {
		if e.settledSites == nil {
			e.settledSites = map[string]bool{}
		}
		e.settledSites[registrationPosition(out[0])] = true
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
// served, and reports whether they are known. What each of them adds is read as
// for any other call.
func (e *Extractor) guardPlaced(r *RouteInfo, p PlacedRoute) bool {
	if len(e.securityMatchers) == 0 || len(p.Guards) == 0 {
		return false
	}
	// A guard that is only there under a condition is documented, as everywhere:
	// the way with every one of them stands for the others.
	most := p.Guards[0]
	for _, way := range p.Guards {
		if weight(way) > weight(most) {
			most = way
		}
	}
	either := map[PlacedCall][]PlacedFunc{}
	for _, way := range p.Guards {
		for _, g := range way {
			i := slices.IndexFunc(most, func(m PlacedGuard) bool { return m.PlacedCall == g.PlacedCall })
			if i < 0 {
				return false
			}
			for _, fn := range g.Passed {
				if !slices.Contains(most[i].Passed, fn) {
					either[g.PlacedCall] = append(either[g.PlacedCall], fn)
				}
			}
		}
	}
	var definite, speculative []MiddlewareRef
	for _, g := range most {
		refs, scope := e.middlewareAt(g.PlacedCall)
		refs = e.withPassed(refs, g, either[g.PlacedCall])
		if scope == SecurityScopeWrapper {
			speculative = append(speculative, refs...)
		} else {
			definite = append(definite, refs...)
		}
	}
	r.Security, r.SecuritySchemeShapes = nil, nil
	e.secure(r, definite, speculative)
	return true
}

// securityReport is middleware that is listed as not known, and the registrations
// it was met at.
type securityReport struct {
	list   *[]MiddlewareRef
	ref    MiddlewareRef
	sites  map[string]bool
	placed bool // met again when the routes were at their places
}

// report puts middleware on one of the lists of what is not known, once.
func (e *Extractor) report(list *[]MiddlewareRef, key string, ref MiddlewareRef) {
	r := e.securityReports[key]
	if r == nil {
		if e.securityReports == nil {
			e.securityReports = map[string]*securityReport{}
		}
		r = &securityReport{list: list, ref: ref, sites: map[string]bool{}}
		e.securityReports[key] = r
		*list = append(*list, ref)
	}
	r.sites[e.securingAt] = true
	r.placed = r.placed || e.placing
}

// withdrawReports takes back what the walk did not know and the router model did:
// the guards of every route it was met at are known, and it is none of them.
func (e *Extractor) withdrawReports() {
	for _, r := range e.securityReports {
		settled := !r.placed
		for site := range r.sites {
			settled = settled && e.settledSites[site]
		}
		if settled {
			*r.list = slices.DeleteFunc(*r.list, func(m MiddlewareRef) bool { return m == r.ref })
		}
	}
}

func weight(way []PlacedGuard) (n int) {
	for _, g := range way {
		n += 1 + len(g.Passed)
	}
	return n
}

// withPassed adds to the middleware that the text of a call names the functions
// it is known to pass. The text does not name them all: With(all...) only names a
// list, and the call of a package variable, var api = r.With(auth), is in no
// function the walk reads. The ones that document something the text does not are
// added, so what the text says, a mapping on a variable's name with it, stays.
//
// others are what the same call passes when the program goes another way.
func (e *Extractor) withPassed(refs []MiddlewareRef, g PlacedGuard, others []PlacedFunc) []MiddlewareRef {
	open := func(r MiddlewareRef) bool {
		return r.Alts != nil && (r.Alts.Undecided || !r.Alts.Every && !e.alternativesAgree(r.Alts.Refs))
	}
	if !g.Partly && len(g.Passed) > 0 {
		// What the call passes is known to the last one, so a variable the text
		// leaves open is settled.
		refs = slices.DeleteFunc(slices.Clone(refs), func(r MiddlewareRef) bool {
			if !open(r) {
				return false
			}
			_, named := e.mappedByName(r.Alts.through)
			return !named && !anyMappingMatches(r.byName(), e.cfg.SecurityMappings)
		})
	}
	var known []MiddlewareRef
	for _, r := range refs {
		if open(r) {
			continue
		}
		if r.Alts != nil {
			known = append(known, r.Alts.Refs...)
			continue
		}
		known = append(known, r)
	}
	said, public, unclear, _ := e.resolveOrInfer(e.expandMiddlewareRefs(known))
	if public {
		return refs
	}
	var adds []MiddlewareRef
	for _, fn := range slices.Concat(g.Passed, others) {
		ref := fn.ref()
		if slices.ContainsFunc(known, func(k MiddlewareRef) bool { return middlewareBaseID(k) == middlewareBaseID(ref) }) {
			continue
		}
		reqs, isPublic, unresolved, _ := e.resolveOrInfer(e.expandMiddlewareRefs([]MiddlewareRef{ref}))
		news := slices.ContainsFunc(reqs, func(r SecurityRequirement) bool {
			return !slices.ContainsFunc(said, func(s SecurityRequirement) bool { return requires(s, r) })
		})
		if news || isPublic || len(unclear) == 0 && slices.ContainsFunc(unresolved, func(u MiddlewareRef) bool { return e.signalsAuth(u, e.tree.GetMetadata()) }) {
			adds = append(adds, ref)
		}
	}
	if len(adds) > 0 && len(others) > 0 {
		// One of them, so they count when they ask for the same.
		one := adds[0]
		one.Alts = &MiddlewareAlternatives{Undecided: len(g.Passed) > 1 || len(others) > 1}
		for _, fn := range slices.Concat(g.Passed, others) {
			one.Alts.Refs = append(one.Alts.Refs, fn.ref())
		}
		adds = []MiddlewareRef{one}
	}
	return append(slices.Clone(refs), adds...)
}

// requires reports whether one that passes a also shows everything b asks for.
func requires(a, b SecurityRequirement) bool {
	for name := range b {
		if _, ok := a[name]; !ok {
			return false
		}
	}
	return true
}

func (f PlacedFunc) ref() MiddlewareRef {
	if f.Literal != "" {
		return MiddlewareRef{Position: f.Literal, FunctionName: metadata.FuncLitPrefix + f.Literal, literal: f.Literal, inline: true}
	}
	return MiddlewareRef{FunctionName: f.Name, Pkg: f.Pkg, RecvType: f.Recv}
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
