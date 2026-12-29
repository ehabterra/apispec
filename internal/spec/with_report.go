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
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// This file reports, and changes nothing. chi's `a := r.With(auth)` returns a
// router that carries the middleware, and `a.Get(...)` is documented without
// it: only a With called directly in front of a registration reaches the route
// through its chain. The document stays as it was (issues #1169 to #1172 track
// reading the variable); what a reader needs meanwhile is to be told.
//
// The decision is made once the routes are final, so it cannot move what they
// say. A With call is reported when its middleware maps to a scheme or looks
// like authentication, its result is not only the head of a direct chain, and a
// documented route that registers through it lacks that security. A route that
// the same middleware already guards through a Use is not reported, and a call
// whose routes cannot be named (a router kept in a field) is left silent. Where
// the router is one of several arguments and the one a route uses is not known,
// it is reported: the message says "may".

// withCall is one With call whose result is held or passed on.
type withCall struct {
	edge *metadata.CallGraphEdge
	// schemes are the schemes its middleware maps to (none for middleware that
	// only looks like authentication), and labels name the guarding middleware.
	schemes map[string]bool
	labels  []string
	lacking bool
	seen    bool
	// file, line and col place the call, so a name is read only where a later
	// call is made on it: `a := r; a.Get("/o", h); a = r.With(auth)` guards
	// nothing above the write.
	file      string
	line, col int
	// name is the variable the result is written to, empty for one passed on.
	name string
}

// laterThan reports whether a call made at edge comes after the With call, or
// cannot be placed against it.
func (c *withCall) laterThan(edge *metadata.CallGraphEdge) bool {
	file, line, col := positionOfInstanceID(edge.Callee.ID())
	return file != c.file || line > c.line || line == c.line && col > c.col
}

// passedTo reports whether the call takes the With's result as an argument.
func (c *withCall) passedTo(edge *metadata.CallGraphEdge) bool {
	return slices.ContainsFunc(edge.Args, func(arg *metadata.CallArgument) bool {
		if arg == nil || arg.Edge != nil {
			return arg != nil && arg.Edge.Callee.ID() == c.edge.Callee.ID()
		}
		return c.name != "" && arg.GetKind() == metadata.KindIdent && arg.GetName() == c.name
	})
}

// variableRead is what a router variable can hold where a call reads it: the
// positions of the calls that give the values, and whether they could be placed.
type variableRead struct {
	values map[string]bool
	placed bool
}

// heldAt reports whether the variable the With was written to can still hold it
// where edge reads that variable. One name often serves two routers in a
// function (`g := api.With(auth); …; g = r.With(logger)`), and the routes of the
// second say nothing about the first. A read the facts cannot place counts.
// reads keeps the answer per read, as a name can be written many times.
func (e *Extractor) heldAt(c *withCall, edge *metadata.CallGraphEdge, meta *metadata.Metadata, reads map[string]variableRead) bool {
	if !c.laterThan(edge) {
		return false
	}
	key := edge.Callee.ID() + "\x00" + c.name
	read, ok := reads[key]
	if !ok {
		r := &middlewareReader{edge: edge, meta: meta, flow: e.controlFlow(), body: enclosingBody(meta, edge), open: map[readKey]bool{}}
		ident := metadata.NewCallArgument(meta)
		ident.SetKind(metadata.KindIdent)
		ident.SetName(c.name)
		chosen, _, _, placed := r.chooseWrites(ident, writesInBody(r, c.name), callPoint(edge))
		read = variableRead{values: map[string]bool{}, placed: placed}
		for _, w := range chosen {
			read.values[routerValue(&w.Value).GetPosition()] = true
		}
		reads[key] = read
	}
	return !read.placed || read.values[getString(meta, c.edge.Position)]
}

// routerValue looks through a type assertion and parentheses, which leave the
// router what it is: `r.With(auth).(*chi.Mux)`.
func routerValue(v *metadata.CallArgument) *metadata.CallArgument {
	for v.X != nil && (v.GetKind() == metadata.KindTypeAssert || v.GetKind() == metadata.KindParen) {
		v = v.X
	}
	return v
}

// variableOf names the variable the call's result is written to. The call graph
// names it for a plain `a := r.With(auth)` only; an asserted result is found
// among the function's writes.
func variableOf(w *metadata.CallGraphEdge, meta *metadata.Metadata) string {
	if w.CalleeRecvVarName != "" {
		return w.CalleeRecvVarName
	}
	assigns := enclosingBody(meta, w).assigns
	at := getString(meta, w.Position)
	for _, name := range slices.Sorted(maps.Keys(assigns)) {
		for i := range assigns[name] {
			v := &assigns[name][i].Value
			if inner := routerValue(v); inner != v && inner.GetPosition() == at {
				return name
			}
		}
	}
	return ""
}

// registersOnOther reports whether the route below edge does not register on arg:
// in `mount(open, guarded)` a route on the first parameter is not one of the
// second. on is the variable the route goes through in the function edge calls. A
// call written next to edge, in the same function, is below it only because it
// made another argument, and is judged by its own variable.
func registersOnOther(edge, below *metadata.CallGraphEdge, on string, arg *metadata.CallArgument, meta *metadata.Metadata) bool {
	if below == nil {
		return false
	}
	if below.Caller.BaseID() == edge.Caller.BaseID() && edge.Callee.BaseID() != edge.Caller.BaseID() {
		return true
	}
	taken := argumentFor(edge, below, on, meta)
	return taken != nil && taken.GetPosition() != arg.GetPosition()
}

// argumentFor is the argument of edge that the parameter on of the function it
// calls takes, or nil where that is not known. Called through an interface or a
// function value, the parameters are those of the function that runs; a
// literal's are not recorded.
func argumentFor(edge, below *metadata.CallGraphEdge, on string, meta *metadata.Metadata) *metadata.CallArgument {
	if on == "" || below == nil {
		return nil
	}
	if bound, ok := edge.ParamArgMap[on]; ok {
		return &bound
	}
	at := slices.IndexFunc(bodyOfCall(meta, &below.Caller).params, func(p *metadata.CallArgument) bool {
		return p != nil && p.GetName() == on
	})
	if at < 0 || at >= len(edge.Args) {
		return nil
	}
	return edge.Args[at]
}

// routerOf names the variable a route goes through where edge is written: the
// argument passed for the one it goes through below, or the variable the call is
// made on. It is empty where that is no plain variable.
func routerOf(edge, below *metadata.CallGraphEdge, on string, meta *metadata.Metadata) string {
	if arg := argumentFor(edge, below, on, meta); arg != nil {
		if arg.GetKind() == metadata.KindIdent {
			return arg.GetName()
		}
		return ""
	}
	for edge.ChainParent != nil {
		edge = edge.ChainParent
	}
	return edge.CalleeVarName
}

// reportWithRouters fills e.withUnguarded. It walks only the With calls and
// the routes below them, so a project without a held With costs one scan of
// the callee index.
func (e *Extractor) reportWithRouters(routes []*RouteInfo) {
	var matchers []SecurityPatternMatcher
	for _, m := range e.securityMatchers {
		if m.Scope() == SecurityScopeRoute {
			matchers = append(matchers, m)
		}
	}
	meta := e.tree.GetMetadata()
	if len(matchers) == 0 || meta == nil || len(routes) == 0 {
		return
	}
	guardsRoute := func(edge *metadata.CallGraphEdge) bool {
		return slices.ContainsFunc(matchers, func(m SecurityPatternMatcher) bool { return m.MatchEdge(edge) })
	}
	registers := func(edge *metadata.CallGraphEdge) bool {
		return slices.ContainsFunc(e.routeMatchers, func(m RoutePatternMatcher) bool { return m.RegistersRoute(edge) })
	}
	// By name: gin's chained Use has the same scope, and neither the report's
	// words nor its remedy fit it.
	isWith := func(edge *metadata.CallGraphEdge) bool {
		return getString(meta, edge.Callee.Name) == "With" && guardsRoute(edge) && !registers(edge)
	}

	// Every edge is tested on its own: a pattern may name the function it is
	// called in, so one edge of a callee does not speak for the others.
	var withs []*metadata.CallGraphEdge
	for _, bucket := range meta.Callees {
		for _, edge := range bucket {
			if isWith(edge) {
				withs = append(withs, edge)
			}
		}
	}
	if len(withs) == 0 {
		return
	}
	// Told by instance identity, as the chain parent of an edge may be a copy.
	isHead := make(map[string]bool, len(withs))
	for _, w := range withs {
		isHead[w.Callee.ID()] = true
	}

	// A With whose result is the head of a registration, or of another With,
	// is the direct chain, which the route already carries.
	direct := map[string]bool{}
	for _, caller := range e.callersOf(withs) {
		for _, edge := range meta.Callers[caller] {
			if p := edge.ChainParent; p != nil && isHead[p.Callee.ID()] &&
				(isHead[edge.Callee.ID()] || registers(edge)) {
				direct[p.Callee.ID()] = true
			}
		}
	}

	// The tree holds copies of the call graph's edges, so a call is told by its
	// instance identity, which carries its position.
	byEdge := map[string]*withCall{}
	byVar := map[string][]*withCall{}
	for _, w := range withs {
		if direct[w.Callee.ID()] {
			continue
		}
		c := e.withGuards(w, matchers, meta)
		if c == nil {
			continue
		}
		c.file, c.line, c.col = positionOfInstanceID(w.Callee.ID())
		c.name = variableOf(w, meta)
		byEdge[w.Callee.ID()] = c
		if name := c.name; name != "" {
			key := w.Caller.BaseID() + "\x00" + name
			byVar[key] = append(byVar[key], c)
		}
	}
	if len(byEdge) == 0 {
		return
	}

	attach := func(c *withCall, route *RouteInfo) {
		c.seen = true
		if !c.lacking && !e.carries(route, c) {
			c.lacking = true
		}
	}
	reads := map[string]variableRead{}
	for _, route := range routes {
		if _, dropped := undocumentablePath(route); dropped {
			continue // reported for its path, and not in the document at all
		}
		var below *metadata.CallGraphEdge
		on := "" // the variable the route goes through in below's function
		for n := route.Node; n != nil; n = n.GetParent() {
			node := n.GetEdge()
			if node != nil && below != nil && node.Callee.ID() == below.Callee.ID() {
				continue // the tree nests a call under itself for its arguments
			}
			for edge := node; edge != nil; edge = edge.ChainParent {
				if c := byEdge[edge.Callee.ID()]; c != nil {
					// The tree puts the calls on a name below every write of it,
					// so a call made in the With's own function counts only
					// where that write reaches it. One that is passed the router
					// is judged at its own node, by its arguments.
					held := edge == node && below != nil && below.Caller.BaseID() == edge.Caller.BaseID()
					if !held || !c.passedTo(below) && (c.name == "" && c.laterThan(below) || c.name != "" && e.heldAt(c, below, meta, reads)) {
						attach(c, route)
					}
				}
				if edge.CalleeVarName != "" {
					for _, c := range byVar[edge.Caller.BaseID()+"\x00"+edge.CalleeVarName] {
						if e.heldAt(c, edge, meta, reads) {
							attach(c, route)
						}
					}
				}
				for _, arg := range edge.Args {
					switch {
					case arg == nil || registersOnOther(edge, below, on, arg, meta):
					case arg.Edge != nil:
						if c := byEdge[arg.Edge.Callee.ID()]; c != nil {
							attach(c, route)
						}
					case arg.GetKind() == metadata.KindIdent:
						for _, c := range byVar[edge.Caller.BaseID()+"\x00"+arg.GetName()] {
							if e.heldAt(c, edge, meta, reads) {
								attach(c, route)
							}
						}
					}
				}
			}
			if node != nil {
				on = routerOf(node, below, on, meta)
			}
			below = node
		}
	}

	for _, c := range byEdge {
		if !c.seen || !c.lacking {
			continue
		}
		file, line, col := positionOfInstanceID(c.edge.Callee.ID())
		e.withUnguarded = append(e.withUnguarded,
			fmt.Sprintf("With(%s) at %s:%d:%d", strings.Join(c.labels, ", "), shortFile(file), line, col))
	}
	slices.Sort(e.withUnguarded)
}

// shortFile is the file with the directory it is in, which tells the
// `routes.go` of one package from that of another.
func shortFile(file string) string {
	return filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(file)), filepath.Base(file)))
}

// callersOf lists the distinct functions the calls are made in.
func (e *Extractor) callersOf(edges []*metadata.CallGraphEdge) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range edges {
		if id := w.Caller.BaseID(); !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// withGuards reads the middleware of a With call, and of the Withs chained
// before it, and returns nil when none of it maps to a scheme or looks like
// authentication.
func (e *Extractor) withGuards(w *metadata.CallGraphEdge, matchers []SecurityPatternMatcher, meta *metadata.Metadata) *withCall {
	c := &withCall{edge: w, schemes: map[string]bool{}}
	for edge := w; edge != nil; edge = edge.ChainParent {
		var best SecurityPatternMatcher
		for _, m := range matchers {
			if m.MatchEdge(edge) && (best == nil || m.GetPriority() > best.GetPriority()) {
				best = m
			}
		}
		if best == nil {
			break
		}
		for _, ref := range best.ExtractMiddlewareFromEdge(edge) {
			alts := []MiddlewareRef{ref}
			if ref.Alts != nil {
				alts = ref.Alts.Refs
				// As settledCopy does for a direct With: a mapping on the
				// variable's own name counts where its value has none.
				if named := ref.byName(); (ref.Alts.Copy || ref.Alts.Every) &&
					!slices.ContainsFunc(alts, e.hasMapping) && anyMappingMatches(named, e.cfg.SecurityMappings) {
					alts = []MiddlewareRef{named}
				}
			}
			guards := false
			for _, alt := range alts {
				sec := e.securityOfRef(alt)
				for _, req := range sec.reqs {
					for name := range req {
						c.schemes[name] = true
						guards = true
					}
				}
				// Middleware a mapping decides (Skip) is not asked what its body reads.
				if len(sec.reqs) == 0 && !sec.public && !e.mapped(alt) && e.signalsAuth(alt, meta) {
					guards = true
				}
			}
			if guards {
				label := ref.FunctionName
				if label == "" {
					label = ref.Label()
				}
				c.labels = append(c.labels, label)
			}
		}
	}
	if len(c.labels) == 0 {
		return nil
	}
	return c
}

// mapped reports whether a securityMappings entry decides the middleware,
// itself or what it calls.
func (e *Extractor) mapped(ref MiddlewareRef) bool {
	_, _, unresolved, _ := resolveSecurityWithShapes(e.expandMiddlewareRefs([]MiddlewareRef{ref}), e.cfg.SecurityMappings)
	return len(unresolved) == 0
}

// carries reports whether the route's documented security holds every scheme the
// call's middleware maps to, or any security at all for middleware that maps to
// none. A route with none of its own has the document's; an empty list that is
// not nil is a route declared public, which a With in front of it leaves public.
//
// A scheme counts where it is one of several alternatives: a With directly in
// front of the route adds nothing to them either, so the document is the same.
func (e *Extractor) carries(route *RouteInfo, c *withCall) bool {
	security := route.Security
	if security == nil {
		security = e.cfg.Security
	} else if len(security) == 0 {
		return true
	}
	have := map[string]bool{}
	for _, req := range security {
		for name := range req {
			have[name] = true
		}
	}
	for name := range c.schemes {
		if !have[name] {
			return false
		}
	}
	return len(c.schemes) > 0 || len(have) > 0
}

// UnguardedWith returns the With calls reported by reportWithRouters, sorted.
func (e *Extractor) UnguardedWith() []string {
	return e.withUnguarded
}
