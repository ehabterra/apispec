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
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// A registrar reached through one, two and three forwarding calls. Every
// function that can be handed down has one call of its own, named for it, so
// the bodies beneath a registration say which handler it was given.
const handedSrc = `package main

type H func()

type API interface {
	Register(p string, h H)
	Use(p string, hs ...H)
	Sub() API
}

type Router struct{ api API }

func (a *Router) Post(p string, h H) { a.handle(p, h) }

// deep forwards through Post, under a third name.
func (a *Router) Deep(p string, f H) { a.Post(p, f) }

// list is also the name of a function, which is not what it is passed.
func (a *Router) Shadow(p string, list H) { a.handle(p, list) }

// Two forwards each other, so the parameter graph has a cycle.
func (a *Router) Ping(p string, h H, n int) {
	if n > 0 {
		a.Pong(p, h, n-1)
	}
	a.handle(p, h)
}
func (a *Router) Pong(p string, h H, n int) { a.Ping(p, h, n) }

func (a *Router) handle(p string, h H) { a.api.Register(p, h) }

// Nested and Held register the parameter inside another call, and on a value
// another call produced.
func (a *Router) Nested(p string, h H) { a.nested(p, h) }
func (a *Router) nested(p string, h H) { a.api.Register(p, wrap(h)) }
func (a *Router) Held(p string, h H)   { a.held(p, h) }
func (a *Router) held(p string, h H) {
	g := a.api.Sub()
	g.Register(p, h)
}

// Converted and Around register the parameter inside a conversion, alone and
// in another call. Around's is named like a function it is not passed.
func (a *Router) Converted(p string, h func()) { a.converted(p, h) }
func (a *Router) converted(p string, h func()) { a.api.Register(p, H(h)) }
func (a *Router) Around(p string, list H)      { a.around(p, list) }
func (a *Router) around(p string, list H)      { a.api.Register(p, wrap(H(list))) }

// Shadowed converts a closure of its own, whatever its parameter holds.
func (a *Router) Shadowed(p string, h H) {
	{
		h := func() { mwBody() }
		a.api.Register(p, H(h))
	}
}

// Picked and PickedChain register a value of their own, in a variable named
// like their parameter.
func (a *Router) Picked(p string, h H) {
	{
		h := pick()
		a.api.Register(p, H(h))
		a.api.Register(p, h)
		a.api.Register(p, wrap(h))
	}
}
func (a *Router) PickedChain(p string, hs ...H) {
	{
		hs := []H{pick()}
		a.api.Use(p, hs...)
		a.chain(p, hs...)
	}
}

// Kept, KeptOn and KeptChain do the same with a value made from the parameter.
func (a *Router) Kept(p string, h H) {
	{
		h := wrap(h)
		a.api.Register(p, H(h))
		a.api.Register(p, h)
	}
}
func (a *Router) KeptOn(p string, h H) {
	{
		h := h
		a.handle(p, h)
	}
}
func (a *Router) KeptChain(p string, hs ...H) {
	{
		hs := append([]H{mw}, hs...)
		a.api.Use(p, hs...)
		a.chain(p, hs...)
	}
}

// Ended ends its chain with a handler of its own.
func (a *Router) Ended(p string, hs ...H) {
	{
		hs := append(hs, list)
		a.api.Use(p, hs...)
	}
}

// Listed lists a value of its own in a chain.
func (a *Router) Listed(p string, h H) {
	{
		h := pick()
		a.api.Use(p, append([]H{mw}, h)...)
	}
}

// Wrapped hands down a value that is itself written around its parameter.
func (a *Router) Wrapped(p string, h H) { a.handle(p, wrap(h)) }

// Local passes a variable of its own, whatever its parameter holds.
func (a *Router) Local(p string, h H) {
	{
		h := pick()
		a.handle(p, h)
	}
}

// Chain passes its variadic chain on as a slice, First lists a parameter in it.
func (a *Router) Chain(p string, hs ...H) { a.chain(p, hs...) }
func (a *Router) First(p string, h H)     { a.chain(p, mw, h) }
func (a *Router) chain(p string, hs ...H) { a.api.Use(p, hs...) }

func wrap(h H) H { return func() { wrapBody(); h() } }
func produce() H { return func() { produceBody() } }
func pick() H    { return nil }

func list()   { listBody() }
func create() { createBody() }
func mw()     { mwBody() }

func listBody()    {}
func createBody()  {}
func mwBody()      {}
func wrapBody()    {}
func produceBody() {}

func main() {
	var api API
	a := &Router{api: api}
	%s
}
`

// handedBodies walks the tree of handedSrc with main making the given calls,
// pruned as a real run is, and returns the handler bodies found beneath each
// call main makes, in call order.
func handedBodies(t *testing.T, calls ...string) []string {
	t.Helper()
	meta := typedMeta(t, fmt.Sprintf(handedSrc, strings.Join(calls, "\n\t")))
	name := func(e *metadata.CallGraphEdge) string { return getString(meta, e.Callee.Name) }
	registers := func(e *metadata.CallGraphEdge) bool { return name(e) == "Register" || name(e) == "Use" }

	tree := NewLazyTree(meta, metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	}, WithTerminalRouteMatcher(registers))
	tree.SetEdgeMatcher(func(e *metadata.CallGraphEdge) bool {
		return e != nil && (registers(e) || strings.HasSuffix(name(e), "Body"))
	})

	out := make([]string, len(calls))
	var walk func(n TrackerNodeInterface, depth int, found map[string]bool)
	walk = func(n TrackerNodeInterface, depth int, found map[string]bool) {
		if ln := n.(*LazyNode); !ln.isArgument && ln.edge != nil && ln.routeScope != 0 {
			if body, ok := strings.CutSuffix(name(ln.edge), "Body"); ok {
				found[body] = true
			}
		}
		if depth > 30 {
			return
		}
		for _, c := range n.GetChildren() {
			walk(c, depth+1, found)
		}
	}
	for _, root := range tree.GetRoots() {
		for _, c := range root.GetChildren() {
			ln := c.(*LazyNode)
			_, line, _ := positionOfInstanceID(ln.edge.Callee.ID())
			src := strings.Split(fmt.Sprintf(handedSrc, strings.Join(calls, "\n\t")), "\n")
			i := slices.Index(calls, strings.TrimSpace(src[line-1]))
			if i < 0 {
				continue
			}
			found := map[string]bool{}
			walk(c, 0, found)
			out[i] = strings.Join(slices.Sorted(maps.Keys(found)), " ")
		}
	}
	return out
}

// TestHandedDownHandlers covers a handler a registrar receives through several
// calls (issue #850): the registration holds the body of the function its own
// call site passed, and no other.
func TestHandedDownHandlers(t *testing.T) {
	for _, tc := range []struct {
		name  string
		calls []string
		want  []string
	}{
		{"two calls", []string{`a.Post("/a", create)`}, []string{"create"}},
		{"three calls", []string{`a.Deep("/a", create)`}, []string{"create"}},
		{
			"two call sites keep their own handler",
			[]string{`a.Post("/a", create)`, `a.Post("/b", list)`, `a.Deep("/c", list)`},
			[]string{"create", "list", "list"},
		},
		{
			"a parameter is not the function it is named after",
			[]string{`a.Shadow("/a", create)`, `a.Shadow("/b", list)`},
			[]string{"create", "list"},
		},
		{"a literal", []string{`a.Post("/a", func() { createBody() })`}, []string{"create"}},
		{"a factory's result", []string{`a.Post("/a", produce())`}, []string{"produce"}},
		{"methods that forward to each other", []string{`a.Ping("/a", create, 1)`}, []string{"create"}},
		{"nested in a call", []string{`a.Nested("/a", create)`}, []string{"create wrap"}},
		{
			"converted",
			[]string{`a.Converted("/a", create)`, `a.Converted("/b", list)`},
			[]string{"create", "list"},
		},
		{
			"converted in a call",
			[]string{`a.Around("/a", create)`, `a.Around("/b", list)`},
			[]string{"create wrap", "list wrap"},
		},
		{"a converted local", []string{`a.Shadowed("/a", create)`}, []string{"mw"}},
		{"a local where it is registered", []string{`a.Picked("/a", create)`}, []string{"wrap"}},
		{"a local slice", []string{`a.PickedChain("/a", create)`}, []string{""}},
		{
			"a local made from the parameter",
			[]string{`a.Kept("/a", create)`, `a.KeptOn("/b", create)`, `a.KeptChain("/c", create)`},
			[]string{"create", "create", "create"},
		},
		{"a chain ending in its own handler", []string{`a.Ended("/a", create)`}, []string{"list"}},
		{"a local listed in a chain", []string{`a.Listed("/a", create)`}, []string{""}},
		{"registered on a held value", []string{`a.Held("/a", create)`}, []string{"create"}},
		{"wrapped on the way", []string{`a.Wrapped("/a", create)`}, []string{"create wrap"}},
		{"a local of the forwarding method", []string{`a.Local("/a", create)`}, []string{""}},
		{
			"a chain passed on as a slice",
			[]string{`a.Chain("/a", mw, create)`, `a.Chain("/b", list)`},
			[]string{"create mw", "list"},
		},
		{
			"a parameter listed in a chain",
			[]string{`a.First("/a", create)`, `a.First("/b", list)`},
			[]string{"create mw", "list mw"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := handedBodies(t, tc.calls...); !slices.Equal(got, tc.want) {
				t.Errorf("handlers beneath %q = %q, want %q", tc.calls, got, tc.want)
			}
		})
	}
}

// TestHandedValues checks the search behind the walk: it ends on a cycle, and
// a parameter no function reaches is settled once for every parameter the
// search passed through.
func TestHandedValues(t *testing.T) {
	meta := typedMeta(t, fmt.Sprintf(handedSrc, "a.Ping(\"/a\", create, 1)\n\ta.Deep(\"/b\", list)"))
	tree := NewLazyTree(meta, metadata.TrackerLimits{MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100})
	handle := ""
	for i := range meta.CallGraph {
		if e := &meta.CallGraph[i]; getString(meta, e.Callee.Name) == "handle" {
			handle = e.Callee.BaseID()
		}
	}

	names := map[string]bool{}
	for _, v := range tree.handedValues(paramKey{fn: handle, name: "h"}) {
		names[v.GetName()] = true
	}
	if got := strings.Join(slices.Sorted(maps.Keys(names)), " "); !strings.Contains(got, "create") || !strings.Contains(got, "list") {
		t.Errorf("handle's h can hold %q, want create and list among them", got)
	}

	if got := tree.handedValues(paramKey{fn: handle, name: "p"}); len(got) != 0 {
		t.Errorf("handle's path can hold %d functions, want none", len(got))
	}
	settled := 0
	for p, values := range tree.handed {
		if p.name == "p" && len(values) == 0 {
			settled++
		}
	}
	if settled < 3 {
		t.Errorf("one search settled %d path parameters, want every one it passed through", settled)
	}
}
