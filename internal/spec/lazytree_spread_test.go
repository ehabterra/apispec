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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// gitea's two variadic shapes side by side: a registrar that forwards its own
// chain one call deeper (Router.Post → Methods), and a builder that spreads a
// merged chain INTO the registrar (Combo.Get → Router.Post).
const spreadScopeSrc = `package main

type Router struct{}

func (r *Router) Post(p string, h ...any)       { r.Methods("POST", p, h...) }
func (r *Router) Methods(m, p string, h ...any) {}

// An element the forwarding function writes itself is no argument of the
// call that opened the route, so it is only reachable as the spread's element.
func (r *Router) Put(p string, h ...any) { r.Methods("PUT", p, append(h, extra)...) }

type Combo struct {
	r *Router
	p string
	h []any
}

func (c *Combo) Get(h ...any) { c.r.Post(c.p, append(c.h, h...)...) }

func mw()           { mwBody() }
func handler()      { handlerBody() }
func comboHandler() { comboBody() }
func extra()        { extraBody() }
func mwBody()       {}
func handlerBody()  {}
func comboBody()    {}
func extraBody()    {}

func main() {
	r := &Router{}
	r.Post("/direct", mw, handler)
	r.Put("/put", mw)
	c := &Combo{r: r}
	c.Get(mw, comboHandler)
}
`

// TestLazyTreeSpreadInsideRouteScopeIsNotReexpanded covers issue #722. A
// registrar that forwards its chain (`r.Methods("POST", p, h...)`) sits inside
// the route its own call opened, and that call already lists every element as
// an argument child — so replacing the spread by its elements there walked each
// handler body a second time in the same route. On gitea that copy was 346K
// nodes (12% of the tree) and added nothing a route documents.
//
// The builder's spread is the case the elements exist for: the registration is
// BELOW the call whose arguments they are, so without them the route's subtree
// never holds the handler (issue #612).
func TestLazyTreeSpreadInsideRouteScopeIsNotReexpanded(t *testing.T) {
	meta := typedMeta(t, spreadScopeSrc)
	isRoute := func(e *metadata.CallGraphEdge) bool {
		name := getString(meta, e.Callee.Name)
		return name == "Post" || name == "Put"
	}
	limits := metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	}

	// Bodies walked inside a route, by callee — what the route's extraction
	// sees — and the share of them below the forwarding Methods call.
	tree := NewLazyTree(meta, limits, WithTerminalRouteMatcher(isRoute))
	inRoute, underMethods := map[string]int{}, map[string]int{}
	var walk func(n TrackerNodeInterface, below bool, depth int)
	walk = func(n TrackerNodeInterface, below bool, depth int) {
		if depth > 20 {
			return
		}
		if ln, ok := n.(*LazyNode); ok && !ln.isArgument && ln.edge != nil {
			callee := getString(meta, ln.edge.Callee.Name)
			if ln.routeScope != 0 {
				inRoute[callee]++
				if below {
					underMethods[callee]++
				}
			}
			below = below || callee == "Methods"
		}
		for _, c := range n.GetChildren() {
			walk(c, below, depth+1)
		}
	}
	for _, r := range tree.GetRoots() {
		walk(r, false, 0)
	}

	// The direct route lists its chain as arguments; the forwarding call below
	// it adds no second copy of the handler.
	if inRoute["handlerBody"] != 1 || underMethods["handlerBody"] != 0 {
		t.Errorf("direct route: handler body walked %d times (%d below Methods), want once, as the route's own argument",
			inRoute["handlerBody"], underMethods["handlerBody"])
	}
	// The builder's route holds its handler only through the spread.
	if inRoute["comboBody"] != 1 {
		t.Errorf("builder route: handler body walked %d times, want once", inRoute["comboBody"])
	}
	// Written in the forwarding function, not passed by the route's call: still
	// the spread's element.
	if underMethods["extraBody"] != 1 {
		t.Errorf("an element the forwarding function writes was dropped from the spread: %d below Methods, want 1", underMethods["extraBody"])
	}

}

// TestSpreadElementsMemoMatchesSpreadTail checks the memo spreadSpecs reads
// against spreadTail recomputed without it: the outer flag decides whether a
// chain is declined inside a route (issue #722), so a stale or mismatched
// entry would silently drop or re-walk a handler.
func TestSpreadElementsMemoMatchesSpreadTail(t *testing.T) {
	meta := typedMeta(t, spreadScopeSrc)
	isRoute := func(e *metadata.CallGraphEdge) bool {
		name := getString(meta, e.Callee.Name)
		return name == "Post" || name == "Put"
	}
	limits := metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	}
	tree := NewLazyTree(meta, limits, WithTerminalRouteMatcher(isRoute))
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if depth > 20 {
			return
		}
		for _, c := range n.GetChildren() {
			walk(c, depth+1)
		}
	}
	for _, r := range tree.GetRoots() {
		walk(r, 0)
	}

	if len(tree.spreadElems) == 0 {
		t.Fatal("no spread chain was memoized; the fixture no longer exercises the spread")
	}
	sawOuter, sawInner := false, false
	for key, elems := range tree.spreadElems {
		values, outer, _ := spreadTail(NewContextProvider(meta), key.call, key.inv, key.view)
		if key.inv == nil {
			continue // the prune's index alone asks without a frame
		}
		name := getString(meta, key.call.Callee.Name) + " in " + getString(meta, key.inv.Callee.Name)
		if elems.outer != outer {
			t.Errorf("%s: memoized outer=%v, spreadTail says %v", name, elems.outer, outer)
		}
		if len(elems.specs) > len(values) {
			t.Errorf("%s: memoized %d element children from %d spreadTail values", name, len(elems.specs), len(values))
		}
		sawOuter = sawOuter || outer
		sawInner = sawInner || !outer
	}
	if !sawOuter || !sawInner {
		t.Errorf("want both an outer and an inner chain memoized, got outer=%v inner=%v", sawOuter, sawInner)
	}
}
