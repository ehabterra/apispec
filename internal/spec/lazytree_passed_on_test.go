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

// passedOnSrc calls a helper returning the group it makes at its prefix
// parameter from several sites on one group, and passes some sites' results
// on to functions that register on them (issue #760): through a variable,
// through two hops, and inline. Mux and New have no bodies, as a framework's
// have none to the analysis, so each Group call is a producer.
const passedOnSrc = `package main

type Mux struct{}

func (m *Mux) Group(p string) *Mux
func (m *Mux) GET(p string)

func New() *Mux

func dirAt(parent *Mux, at string) *Mux {
	g := parent.Group(at)
	g.GET("/own")
	return g
}

func reg(g *Mux)    { g.GET("/reg") }
func reg2(g *Mux)   { regHop(g) }
func regHop(g *Mux) { g.GET("/hop") }
func regInl(g *Mux) { g.GET("/inl") }

func main() {
	r := New()
	gt := r.Group("/gt")
	gc := dirAt(gt, "/c")
	reg(gc)
	gd := dirAt(gt, "/d")
	reg2(gd)
	regInl(dirAt(gt, "/e"))
	dirAt(gt, "/f")
}
`

// passedOnCopies lists, per GET path, every copy of the registration as the
// source lines of the Group calls and the dirAt call sites above it, nearest
// first ("G11 S20 G18": beneath dirAt's Group, inside the frame of the dirAt
// call on line 20, beneath the Group on line 18). Sorted, each listed once.
func passedOnCopies(t *testing.T) map[string][]string {
	t.Helper()
	tree, meta := buildModuleTree(t, passedOnSrc)
	got := map[string][]string{}
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if depth > 40 {
			return
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil && getString(meta, e.Callee.Name) == "GET" {
			var above []string
			for p := n.GetParent(); p != nil; p = p.GetParent() {
				pe := p.GetEdge()
				if pe == nil {
					continue
				}
				line := lineOf(t, getString(meta, pe.Position))
				switch callee := getString(meta, pe.Callee.Name); {
				case callee == "Group" && p.GetArgument() == nil:
					above = append(above, fmt.Sprintf("G%d", line))
				case callee == "dirAt" && getString(meta, pe.Caller.Name) == "main":
					if s := fmt.Sprintf("S%d", line); !slices.Contains(above, s) {
						above = append(above, s)
					}
				}
			}
			path := strings.Trim(e.Args[0].GetValue(), `"`)
			if c := strings.Join(above, " "); !slices.Contains(got[path], c) {
				got[path] = append(got[path], c)
			}
		}
		for _, c := range n.GetChildren() {
			walk(c, depth+1)
		}
	}
	for _, root := range tree.GetRoots() {
		walk(root, 0)
	}
	for _, copies := range got {
		slices.Sort(copies)
	}
	return got
}

// TestLazyTreeReturnedGroupPassedOn checks where the routes registered on a
// helper's returned group hang when the group is passed on (issue #760). Each
// copy must sit inside the frame of the one dirAt call site whose result
// reached the registering function, and that site's frame must sit beneath
// gt; no copy may sit outside every site's frame.
//
// Read before the helper's sites had framed their copies of its Group, the
// binding for reg's parameter found none of them and hung /reg beneath the
// Group node all four sites share, so it was documented under each. The
// two-hop form resolved reg2's forwarded parameter just as early. The inline
// form was never followed into dirAt, and its route sat beneath no Group.
// And the argument node of the passed variable listed dirAt's moved Group
// once more outside every frame, where `at` reads from no call site.
func TestLazyTreeReturnedGroupPassedOn(t *testing.T) {
	line := func(text string) int { return srcLine(t, passedOnSrc, text) }
	group := fmt.Sprintf("G%d", line(`g := parent.Group(at)`))
	gt := fmt.Sprintf("G%d", line(`gt := r.Group("/gt")`))
	site := func(text string) string { return fmt.Sprintf("S%d", line(text)) }
	c, d, e, f := site(`gc := dirAt(gt, "/c")`), site(`gd := dirAt(gt, "/d")`), site(`regInl(dirAt(gt, "/e"))`), site(`dirAt(gt, "/f")`)

	want := map[string][]string{
		"/reg": {c},
		"/hop": {d},
		"/inl": {e},
		"/own": {c, d, e, f},
	}
	got := passedOnCopies(t)
	for path, sites := range want {
		copies := got[path]
		for _, s := range sites {
			if full := group + " " + s + " " + gt; !slices.Contains(copies, full) {
				t.Errorf("GET(%q): no copy beneath %s's frame under gt; copies %q", path, s, copies)
			}
		}
		for _, cp := range copies {
			fields := strings.Fields(cp)
			in := slices.ContainsFunc(sites, func(s string) bool { return slices.Contains(fields, s) })
			others := slices.ContainsFunc([]string{c, d, e, f}, func(s string) bool {
				return !slices.Contains(sites, s) && slices.Contains(fields, s)
			})
			if !in || others {
				t.Errorf("GET(%q) has a copy at %q, outside the frames of %q", path, cp, sites)
			}
		}
	}
	if len(got) != len(want) {
		t.Errorf("GET paths %v, want %d", got, len(want))
	}
}
