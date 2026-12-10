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
	"slices"
	"strings"
	"testing"
)

// invocationPlacesSrc forwards a parameter to a helper returning a group made
// on it, from functions called with several different groups (issue #702).
// Mux and New have no bodies, as a framework's have none to the analysis, so
// each Group call is a producer.
const invocationPlacesSrc = `package main

type Mux struct{}

func (m *Mux) Group(p string) *Mux
func (m *Mux) GET(p string)

func New() *Mux

func api(parent *Mux) *Mux { return parent.Group("/api") }

func Two(p *Mux)   { g := api(p); g.GET("/two") }
func Chain(p *Mux) { api(p).GET("/chain") }
func Deep(d *Mux)  { g := api(d); g.GET("/deep") }
func Outer(o *Mux) { Deep(o) }
func Same(p *Mux)  { g := api(p); g.GET("/same") }
func Once(p *Mux)  { g := api(p); g.GET("/once") }
func Mixed(p *Mux) { g := api(p); g.GET("/mixed") }

func Loop(p *Mux, n int) {
	g := api(p)
	g.GET("/loop")
	if n > 0 {
		Loop(p, n-1)
	}
}

func main() {
	r := New()
	Two(r.Group("/ta"))
	Two(r.Group("/tb"))
	Chain(r.Group("/ca"))
	Chain(r.Group("/cb"))
	Outer(r.Group("/oa"))
	Outer(r.Group("/ob"))
	s := r.Group("/s")
	Same(s)
	Same(s)
	Once(r.Group("/one"))
	Mixed(r.Group("/ma"))
	Mixed(nil)
	Loop(r.Group("/la"), 1)
	Loop(r.Group("/lb"), 1)
}
`

// groupedCopies builds a module tree over src and lists, per GET path, the
// distinct places its copies hang: the source lines of the Group calls above
// a copy, nearest first, argument nodes included ("10,22" is a copy beneath
// line 10's Group beneath line 22's). A route has two copies per place, one
// beneath the argument node of the call and one beneath the same Group as
// its enclosing function's callee, so only the places are compared. Sorted.
func groupedCopies(t *testing.T, src string) map[string][]string {
	t.Helper()
	tree, meta := buildModuleTree(t, src)
	got := map[string][]string{}
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if depth > 40 {
			return
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil && getString(meta, e.Callee.Name) == "GET" {
			var lines []string
			for p := n.GetParent(); p != nil; p = p.GetParent() {
				if pe := p.GetEdge(); pe != nil && getString(meta, pe.Callee.Name) == "Group" {
					lines = append(lines, fmt.Sprint(lineOf(t, getString(meta, pe.Position))))
				}
			}
			path := strings.Trim(e.Args[0].GetValue(), `"`)
			if place := strings.Join(lines, ","); !slices.Contains(got[path], place) {
				got[path] = append(got[path], place)
			}
		}
		for _, c := range n.GetChildren() {
			walk(c, depth+1)
		}
	}
	for _, root := range tree.GetRoots() {
		walk(root, 0)
	}
	for _, places := range got {
		slices.Sort(places)
	}
	return got
}

// TestLazyTreeClaimPlacedPerInvocation checks where the routes registered on a
// helper's returned group hang when the function holding it has several
// callers. Read at that function's own scope, its parameter has no one
// producer, so the claim fell back to the helper's call node and every copy
// hung beneath no group at all. Each invocation now places its own copy
// beneath api's Group beneath that invocation's group, and under no other
// caller's: Two directly, Outer one forwarding level up, and Chain without a
// variable.
//
// The negative cases are unchanged by the per-invocation reading: a function
// called twice with one group (Same) or called once (Once) keeps the place
// its scope's own answer gives, and Mixed, whose Mixed(nil) invocation leaves
// api's Group unmoved, stays beneath that Group in api's own body rather than
// beneath the one caller group it can see. Loop, which calls itself with its
// parameter, terminates with the same answer.
func TestLazyTreeClaimPlacedPerInvocation(t *testing.T) {
	line := func(text string) string { return fmt.Sprint(srcLine(t, invocationPlacesSrc, text)) }
	api := line(`return parent.Group("/api")`)
	under := func(group string) string { return api + "," + line(group) }
	got := groupedCopies(t, invocationPlacesSrc)

	want := map[string][]string{
		"/two":  {under(`Two(r.Group("/ta"))`), under(`Two(r.Group("/tb"))`)},
		"/deep": {under(`Outer(r.Group("/oa"))`), under(`Outer(r.Group("/ob"))`)},
		// A chained call is also listed in its function's own body, beneath
		// no group, before and after: the route walk reads it as made on the
		// api call there, which is no router.
		"/chain": {"", under(`Chain(r.Group("/ca"))`), under(`Chain(r.Group("/cb"))`)},
		// The argument node standing for s lists api's Group alone.
		"/same":  {api, under(`s := r.Group("/s")`)},
		"/once":  {under(`Once(r.Group("/one"))`)},
		"/mixed": {api},
		// Loop forwards p to itself: the chains climbing through its own
		// call site end at the hop and chain bounds, unplaced, and the route
		// stays where Mixed's does.
		"/loop": {api},
	}
	for path, places := range want {
		slices.Sort(places)
		if !slices.Equal(got[path], places) {
			t.Errorf("GET(%q) copies hang beneath groups %q, want %q", path, got[path], places)
		}
	}
	if len(got) != len(want) {
		t.Errorf("GET paths %v, want %d", got, len(want))
	}
}
