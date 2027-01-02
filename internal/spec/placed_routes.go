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
	"maps"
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
	Verbs []string // empty: every verb, or not known
	Path  string   // whole, in the framework's notation
	// Group is the part of Path that comes from the router the route is on.
	Group string
	// Holes names the parts of Path, written {name}, that are not known.
	Holes []string
	// Listed marks a route that stands for the entries of a list which is only
	// filled when the program runs.
	Listed bool
	// NoPath marks a route that names no path.
	NoPath  bool
	Handler string
	// Handlers are the functions that can answer the route. Empty when they are
	// not known.
	Handlers []PlacedFunc
	// Guards are the calls that can put middleware in front of the route, one
	// list for each way the program can go; empty when they are not known.
	Guards [][]PlacedGuard
	// Through are the positions of the Mounts that lead to the route.
	Through []string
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
// functions it puts there, and in May the ones it puts there on some runs.
// Partly: there can be more, which are not known.
type PlacedGuard struct {
	PlacedCall
	Passed []PlacedFunc
	May    []PlacedFunc
	Partly bool
}

// PlacedFunc is a function by its name, or by its position when it has none. One
// with both is a literal that the function of that name returns, or another.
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
		e.run.Check()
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
	// A helper can be found at its call, with the handler the call passes, and at
	// the registration inside it, where another call led and the handler is a
	// parameter. A route is placed where the most is known of its handler.
	const named, taken = 2, 1
	twins := newTwins(routes, placed)
	own := &ownReading{extractor: e, placed: placed}
	knows := func(site string, i int) (best int) {
		p := placed[i]
		for _, r := range groups[site].routes {
			switch {
			case r.Function != "" && !r.HandlerVariable && !r.HandlerUnbound &&
				(handlerName(r) == p.Handler || endsIn(plainPath(p.Path), twins.served[r]) && !otherHandler(r, p, placed)):
				return named
			case twins.of(r, p) != nil:
				best = taken
			}
		}
		return best
	}
	sites := map[int][]string{}
	for _, site := range order {
		for _, i := range groups[site].placed {
			sites[i] = append(sites[i], site)
		}
	}
	poorer := map[string]map[int]string{} // site -> route -> the site that knows more
	for i, at := range sites {
		if len(at) < 2 {
			continue
		}
		best, most := "", 0
		known := make([]int, len(at))
		for n, site := range at {
			if known[n] = knows(site, i); known[n] > most {
				best, most = site, known[n]
			}
		}
		for n, site := range at {
			if known[n] < most {
				if poorer[site] == nil {
					poorer[site] = map[int]string{}
				}
				poorer[site][i] = best
			}
		}
	}
	elsewhere := map[string][]string{} // the other sites that the routes of one are placed at
	var mounts []*RouteInfo
	through := map[string]bool{}
	for _, site := range order {
		g := groups[site]
		g.placed = slices.DeleteFunc(slices.Clone(g.placed), func(i int) bool {
			at, ok := poorer[site][i]
			if ok {
				elsewhere[site] = append(elsewhere[site], at)
			}
			return ok
		})
		if len(g.placed) == 0 {
			continue
		}
		for _, i := range g.placed {
			for _, at := range placed[i].Through {
				through[at] = true
			}
		}
		if slices.ContainsFunc(g.placed, func(i int) bool { return !placed[i].Mount }) {
			out = append(out, e.placeSite(g.routes, g.placed, placed, twins, own)...)
		} else {
			mounts = append(mounts, g.routes...)
		}
	}
	for site, others := range elsewhere {
		if len(groups[site].placed) == 0 && !slices.ContainsFunc(others, func(at string) bool { return !e.settledSites[at] }) {
			e.settledSites[site] = true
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
		if through[registrationPosition(r)] {
			continue
		}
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

// preferKnownHandler drops a reading of an operation that says nothing of its
// handler where another reading of the same verb and path knows it, wherever
// each was found (issue #1343): a route the user's own pattern reads at the
// call that names the handler, and one placed at the later call that passes the
// handler as a variable, are one operation. What stood in front of the dropped
// one stands in front of the other too. A reading the document cannot carry is
// left out later, and so takes the place of no other.
func preferKnownHandler(routes []*RouteInfo) []*RouteInfo {
	type operation struct{ method, path string }
	of := func(r *RouteInfo) operation { return operation{r.Method, servedPath(r)} }
	silent := func(r *RouteInfo) bool { return r.Request == nil && len(r.Response) == 0 }
	unknown := func(r *RouteInfo) bool {
		return (r.HandlerVariable || r.HandlerUnbound || r.wrapsVariable) && silent(r)
	}
	known := map[operation]*RouteInfo{}
	for _, r := range routes {
		if _, bad := undocumentablePath(r); !bad && r.Function != "" && !r.HandlerVariable && !r.HandlerUnbound && !unknown(r) {
			known[of(r)] = r
		}
	}
	return slices.DeleteFunc(routes, func(r *RouteInfo) bool {
		winner := known[of(r)]
		if winner == nil || !unknown(r) {
			return false
		}
		keepSilent(winner, r)
		return true
	})
}

// keepSilent puts on r what a reading that is dropped for it can still say: it
// sends and reads no body, but what stands in front of it can ask for
// credentials and read parameters. Its summary and description are left out,
// since they are those of a wrapper or of the registration, not of the handler.
// A path parameter is left out too: r has those of its own path, by its names.
func keepSilent(r, other *RouteInfo) {
	addGuards(r, other)
	params := slices.Clip(r.Params)
	for _, p := range other.Params {
		if p.In != "path" && !slices.ContainsFunc(params, func(have Parameter) bool { return have.Name == p.Name && have.In == p.In }) {
			params = append(params, p)
			used := maps.Clone(r.UsedTypes)
			if used == nil {
				used = map[string]*Schema{}
			}
			maps.Copy(used, other.UsedTypes)
			r.UsedTypes = used
		}
	}
	r.Params = params
	if len(r.Tags) == 0 {
		r.Tags = other.Tags
	}
	r.Multipart = r.Multipart || other.Multipart
	if r.Connection == "" {
		r.Connection, r.ConnectionSites = other.Connection, other.ConnectionSites
	}
}

// addGuards puts the security of another reading of one operation on r. Nil
// says nothing and an empty list says public, so a list of another reading is
// taken only where r says nothing; requirements of both are both asked, as of
// two guards in front of one request.
func addGuards(r, other *RouteInfo) {
	switch {
	case r.Security == nil:
		r.Security, r.SecuritySchemeShapes = other.Security, other.SecuritySchemeShapes
	case len(r.Security) > 0 && len(other.Security) > 0:
		r.Security = bothRequired(slices.Clip(r.Security), other.Security)
		shapes := maps.Clone(r.SecuritySchemeShapes)
		for _, name := range sortedKeys(other.SecuritySchemeShapes) {
			if shapes == nil {
				shapes = map[string][]apiKeyShape{}
			}
			shapes[name] = appendUniqueShapes(slices.Clip(shapes[name]), other.SecuritySchemeShapes[name]...)
		}
		r.SecuritySchemeShapes = shapes
	}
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
func (e *Extractor) placeSite(found []*RouteInfo, at []int, placed []PlacedRoute, twins twins, own *ownReading) []*RouteInfo {
	var out []*RouteInfo
	none, known := true, true
	for n, i := range at {
		p := placed[i]
		same := func(j int) bool {
			q := placed[j]
			return p.Path == q.Path && p.Handler == q.Handler && p.Listed == q.Listed && sameSet(p.Verbs, q.Verbs)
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
			if s := fits(r, p); s > score && !otherHandler(r, p, placed) {
				best, score = r, s
			}
		}
		again := best != nil && e.readForAnother(best, p, placed)
		if again {
			another := best
			if best = own.of(p); best == nil {
				best = withoutHandler(another)
			}
		}
		if best == nil {
			// What its handler reads and writes was not walked.
			e.unmetRoutes = append(e.unmetRoutes, p)
			continue
		}
		if twin := twins.of(best, p); twin != nil {
			best = twin
		}
		// Its own call can be read and still not tell which handler runs there.
		if again && saysNothing(best) {
			e.unreadHandlers = append(e.unreadHandlers, p)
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
		e.settledSites[registrationPosition(found[0])] = true
	}
	if len(out) == 0 && none {
		return found
	}
	return out
}

// twins finds the routes that stand for another one.
type twins struct {
	served map[*RouteInfo]string   // the path of each, as plainPath has it
	at     map[string][]*RouteInfo // those with a variable as the handler, by that path
	placed []PlacedRoute
}

func newTwins(routes []*RouteInfo, placed []PlacedRoute) twins {
	t := twins{map[*RouteInfo]string{}, map[string][]*RouteInfo{}, placed}
	for _, r := range routes {
		path := servedPath(r)
		t.served[r] = path
		if r.handlerVar != "" && r.Node != nil && r.Node.GetEdge() != nil {
			t.at[path] = append(t.at[path], r)
		}
	}
	return t
}

// of is the route that the walk found at another call of the helper that r is
// registered in, and for the same call of that helper. One that takes its verbs in a
// text registers a list of them in a loop, and a single one without: the walk
// comes to one of the two and reads the handler there, and p is served by the
// other. Both register the same path with the same variable as the handler.
func (ts twins) of(r *RouteInfo, p PlacedRoute) *RouteInfo {
	if !r.HandlerVariable || r.handlerVar == "" {
		return nil
	}
	at, path := slices.Index(p.Sites, registrationPosition(r)), plainPath(p.Path)
	if at < 1 || ts.served[r] == path {
		return nil
	}
	for _, t := range ts.at[path] {
		if t == r || t.handlerVar != r.handlerVar ||
			t.Node.GetEdge().Caller.ID() != r.Node.GetEdge().Caller.ID() {
			continue
		}
		for n := t.Node.GetParent(); n != nil; n = n.GetParent() {
			if edge := n.GetEdge(); edge != nil && t.Metadata.StringPool.GetString(edge.Position) == p.Sites[at-1] && !otherHandler(t, p, ts.placed) && readsHandler(n, t.Metadata, p) {
				return t
			}
		}
	}
	return nil
}

// maxTwinNodes bounds how much of a route's calls readsHandler looks at.
const maxTwinNodes = 4000

// readsHandler reports whether the walk came into a handler of p below n. Two
// variables of one name can hold two handlers. Nothing tells them apart where the
// model knows no name of the handler: a function literal can be what a wrapper
// makes of any of them.
func readsHandler(n TrackerNodeInterface, meta *metadata.Metadata, p PlacedRoute) bool {
	if len(p.Handlers) == 0 || slices.ContainsFunc(p.Handlers, func(fn PlacedFunc) bool { return fn.Literal != "" }) {
		return true
	}
	text := meta.StringPool.GetString
	queue := []TrackerNodeInterface{n}
	for seen := 0; seen < len(queue) && seen < maxTwinNodes; seen++ {
		n := queue[seen]
		if edge := n.GetEdge(); edge != nil {
			caller := PlacedFunc{
				Pkg: text(edge.Caller.Pkg), Name: text(edge.Caller.Name), Recv: strings.TrimPrefix(text(edge.Caller.RecvType), "*"),
			}
			if slices.Contains(p.Handlers, caller) {
				return true
			}
		}
		queue = append(queue, n.GetChildren()...)
	}
	return false
}

// saysNothing reports whether r has no handler that can be named, a function or
// a type that serves, and nothing read from one: h.Get(path, picked[name]).
func saysNothing(r *RouteInfo) bool {
	if r.HandlerNone || r.Request != nil || len(r.Params) > 0 || len(r.Response) > 0 {
		return false
	}
	if r.Function == "" || r.HandlerVariable || r.HandlerUnbound || r.Metadata == nil {
		return true
	}
	name := handlerDeclName(r)
	return !strings.HasPrefix(name, metadata.FuncLitPrefix) && r.Metadata.FunctionInPackage(r.Package, name) == nil &&
		handlerMethodDecl(r, name) == nil && handlerMethodDecl(r, name+".ServeHTTP") == nil
}

// otherHandler reports whether a found route has the handler of another placed
// one: register("/b", b) says nothing of what a does. A handler that is of none
// is a name for the same one, as that of the function that returns it.
func otherHandler(r *RouteInfo, p PlacedRoute, placed []PlacedRoute) bool {
	if len(p.Handlers) == 0 || r.Function == "" || r.HandlerVariable || r.HandlerUnbound || r.HandlerNone {
		return false
	}
	name := handlerDeclName(r)
	is := func(PlacedFunc) bool { return false }
	if at, literal := strings.CutPrefix(name, metadata.FuncLitPrefix); literal {
		is = func(fn PlacedFunc) bool { return strings.HasSuffix(fn.Literal, at) }
	} else if m := handlerMethodDecl(r, name); m != nil {
		recv := ""
		if parts := strings.Split(name, "."); len(parts) == 2 {
			recv = strings.TrimPrefix(parts[0], "*")
		}
		is = func(fn PlacedFunc) bool {
			return fn.Name == handlerName(r) && (recv == "" || fn.Recv == "" || fn.Recv == recv)
		}
	} else if r.Metadata != nil && r.Metadata.FunctionInPackage(r.Package, name) != nil {
		is = func(fn PlacedFunc) bool { return fn.Name == name && fn.Recv == "" && fn.Pkg == r.Package }
	}
	return !slices.ContainsFunc(p.Handlers, is) &&
		slices.ContainsFunc(placed, func(q PlacedRoute) bool { return slices.ContainsFunc(q.Handlers, is) })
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

// endsIn reports whether tail is path, or the end of it that a call says when the
// group it is made in has the rest.
func endsIn(path, tail string) bool {
	return path == tail || strings.Trim(tail, "/") != "" && strings.HasPrefix(tail, "/") && strings.HasSuffix(path, tail)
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
	c.PrefixUnknown, c.GroupUnknown, c.VariableUnknown, c.Listed = false, false, false, p.Listed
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
	may := func(g PlacedGuard, fns []PlacedFunc) {
		for _, fn := range fns {
			if !slices.Contains(either[g.PlacedCall], fn) {
				either[g.PlacedCall] = append(either[g.PlacedCall], fn)
			}
		}
	}
	most = slices.Clone(most)
	for _, way := range p.Guards {
		for _, g := range way {
			i := slices.IndexFunc(most, func(m PlacedGuard) bool { return m.PlacedCall == g.PlacedCall })
			if i < 0 {
				return false
			}
			may(g, g.May)
			if slices.ContainsFunc(g.Passed, func(fn PlacedFunc) bool { return !slices.Contains(most[i].Passed, fn) }) {
				// The call passes one thing on this way and another on that.
				may(g, most[i].Passed)
				may(g, g.Passed)
			}
			most[i].Partly = most[i].Partly || g.Partly
		}
	}
	for i, g := range most {
		most[i].May = either[g.PlacedCall]
		most[i].Passed = slices.DeleteFunc(slices.Clone(g.Passed), func(fn PlacedFunc) bool { return slices.Contains(most[i].May, fn) })
	}
	var definite, speculative []MiddlewareRef
	for _, g := range most {
		refs, scope := e.middlewareAt(g.PlacedCall)
		refs = e.withPassed(refs, g)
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

// reportKey tells a report from the others: what is quiet on one route can be a
// likely guard on another, and is on both lists then.
type reportKey struct {
	list *[]MiddlewareRef
	key  string
}

// report puts middleware on one of the lists of what is not known, once.
func (e *Extractor) report(list *[]MiddlewareRef, key string, ref MiddlewareRef) {
	at := reportKey{list, key}
	r := e.securityReports[at]
	if r == nil {
		if e.securityReports == nil {
			e.securityReports = map[reportKey]*securityReport{}
		}
		r = &securityReport{list: list, ref: ref, sites: map[string]bool{}}
		e.securityReports[at] = r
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
func (e *Extractor) withPassed(refs []MiddlewareRef, g PlacedGuard) []MiddlewareRef {
	open := func(r MiddlewareRef) bool {
		return r.Alts != nil && (r.Alts.Undecided || !r.Alts.Every && !e.alternativesAgree(r.Alts.Refs))
	}
	g = e.withoutConfigured(refs, g, open)
	refs = slices.Clone(refs)
	if !g.Partly && len(g.Passed)+len(g.May) > 0 {
		// What the call passes is known to the last one, so a variable the text
		// leaves open is settled, or holds one of May.
		refs = slices.DeleteFunc(refs, func(r MiddlewareRef) bool {
			if !open(r) {
				return false
			}
			_, named := e.mappedByName(r.Alts.through)
			return !named && !anyMappingMatches(r.byName(), e.cfg.SecurityMappings) && len(g.May) == 0
		})
	}
	var known []MiddlewareRef
	variable := -1
	for i, r := range refs {
		switch {
		case open(r):
			variable = i
		case r.Alts != nil:
			known = append(known, r.Alts.Refs...)
		default:
			known = append(known, r)
		}
	}
	says := func(refs []MiddlewareRef) ([]SecurityRequirement, bool, bool) {
		reqs, public, unresolved, _ := e.resolveOrInfer(e.expandMiddlewareRefs(refs))
		return reqs, public, slices.ContainsFunc(unresolved, func(u MiddlewareRef) bool { return e.signalsAuth(u, e.tree.GetMetadata()) })
	}
	said, public, unclear, _ := e.resolveOrInfer(e.expandMiddlewareRefs(known))
	if public {
		return refs
	}
	// news are the functions that say more than is known without them.
	news := func(fns []PlacedFunc) (out []MiddlewareRef) {
		for _, fn := range fns {
			ref := e.placedRef(fn, g.At)
			if slices.ContainsFunc(known, func(k MiddlewareRef) bool { return middlewareBaseID(k) == middlewareBaseID(ref) }) {
				continue
			}
			reqs, isPublic, guards := says([]MiddlewareRef{ref})
			more := slices.ContainsFunc(reqs, func(r SecurityRequirement) bool {
				return !slices.ContainsFunc(said, func(s SecurityRequirement) bool { return requires(s, r) })
			})
			if more || isPublic || len(unclear) == 0 && guards {
				out = append(out, ref)
			}
		}
		return out
	}
	sure := news(g.Passed)
	for _, ref := range sure {
		reqs, _, _ := says([]MiddlewareRef{ref})
		known, said = append(known, ref), append(said, reqs...)
	}
	refs = append(refs, sure...)
	if len(news(g.May)) == 0 {
		if variable >= 0 && !g.Partly && len(g.May) > 0 {
			refs = slices.Delete(refs, variable, variable+1)
		}
		return refs
	}
	alts := MiddlewareAlternatives{Undecided: g.Partly}
	var names []string
	for _, fn := range g.May {
		ref := e.placedRef(fn, g.At)
		alts.Refs, names = append(alts.Refs, ref), append(names, ref.String())
	}
	if variable >= 0 {
		// The text has a name for them, which a mapping can use.
		have := *refs[variable].Alts
		alts.through, alts.Copy, alts.Unreadable = have.through, have.Copy, have.Unreadable && g.Partly
		refs[variable].Alts = &alts
		return refs
	}
	alts.Unnamed = true
	return append(refs, MiddlewareRef{FunctionName: strings.Join(names, " or "), Position: g.At, Alts: &alts})
}

// withoutConfigured leaves out the functions of g that a variable of the text
// holds and whose configuration a mapping reads: which function it is does not
// tell where it was told to look. The variable stays open for them.
func (e *Extractor) withoutConfigured(refs []MiddlewareRef, g PlacedGuard, open func(MiddlewareRef) bool) PlacedGuard {
	variables := 0
	named := map[string]bool{}
	for _, r := range refs {
		if open(r) {
			variables++
		} else {
			named[middlewareBaseID(r)] = true
		}
	}
	if variables == 0 {
		return g
	}
	drop := func(fn PlacedFunc) bool { return e.configured(e.placedRef(fn, g.At)) }
	// With(keyed(a), v) names keyed, and v can be keyed(b). It is not when each
	// variable has a function of its own, one the text does not name.
	others, again, held := 0, false, slices.ContainsFunc(g.May, drop)
	for _, fn := range g.Passed {
		switch isNamed := named[middlewareBaseID(e.placedRef(fn, g.At))]; {
		case !isNamed:
			others++
			held = held || drop(fn)
		case drop(fn):
			again = true
		}
	}
	if len(g.May) > 0 {
		others++
	}
	if !held && (!again || others >= variables) {
		return g
	}
	g.Partly = true
	g.Passed = slices.DeleteFunc(slices.Clone(g.Passed), func(fn PlacedFunc) bool {
		return drop(fn) && !named[middlewareBaseID(e.placedRef(fn, g.At))]
	})
	g.May = slices.DeleteFunc(slices.Clone(g.May), drop)
	return g
}

// configured reports whether a mapping reads the configuration that a middleware
// is made with.
func (e *Extractor) configured(ref MiddlewareRef) bool {
	return slices.ContainsFunc(e.cfg.SecurityMappings, func(m SecurityMapping) bool { return m.LookupField != "" && m.matchesRef(ref) })
}

// requires reports whether one that passes a also shows everything b asks for.
func requires(a, b SecurityRequirement) bool {
	for name, scopes := range b {
		has, ok := a[name]
		if !ok || slices.ContainsFunc(scopes, func(s string) bool { return !slices.Contains(has, s) }) {
			return false
		}
	}
	return true
}

// placedRef is a function as the middleware that the call at passes. A literal is
// known by the function that returns it when a mapping is.
func (e *Extractor) placedRef(f PlacedFunc, at string) MiddlewareRef {
	named := MiddlewareRef{FunctionName: f.Name, Pkg: f.Pkg, RecvType: f.Recv, Position: at}
	if f.Literal == "" || f.Name != "" && anyMappingMatches(named, e.cfg.SecurityMappings) {
		return named
	}
	return MiddlewareRef{Position: f.Literal, FunctionName: metadata.FuncLitPrefix + f.Literal, literal: f.Literal, inline: true}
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
