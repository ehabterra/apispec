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

// forwardedSrc forwards a group parameter through one and two helpers, from
// several call sites with different groups (issue #636). The router is an
// interface so its Group call is a bodiless producer, as a framework's is.
const forwardedSrc = `package main

type Mux interface {
	Group(p string) Mux
	GET(p string)
}

func New() Mux { return nil }

func IdReg(g Mux, p string)        { g.GET(p) }
func WrapReg(parent Mux, p string) { IdReg(parent, p) }
func OuterReg(top Mux, p string)   { WrapReg(top, p) }

func Swap(g, other Mux, swap bool) {
	if swap {
		g = other
	}
	IdReg(g, "/swap")
}

func main() {
	r := New()
	a := r.Group("/a")
	WrapReg(a, "/one")
	b := r.Group("/b")
	WrapReg(b, "/two")
	WrapReg(a, "/again")
	WrapReg(r.Group("/c"), "/three")
	o := r.Group("/o")
	OuterReg(o, "/four")
	sa := r.Group("/sa")
	Swap(sa, b, false)
}
`

// srcLine is the 1-based line of the first line of src containing text.
func srcLine(t *testing.T, src, text string) int {
	t.Helper()
	for i, l := range strings.Split(src, "\n") {
		if strings.Contains(l, text) {
			return i + 1
		}
	}
	t.Fatalf("%q not in source", text)
	return 0
}

// TestLazyTreeForwardedParamBindsPerInvocation checks where every copy of
// IdReg's g.GET hangs: beneath the Group its outermost caller passed, inside
// the frames of exactly that caller's call. Tracing the forwarded parameter to
// its first call site put every copy under /a and left the inline group's call
// with none; a copy beneath no group at all is the helper's own body, which a
// binding every invocation resolved must have moved out.
func TestLazyTreeForwardedParamBindsPerInvocation(t *testing.T) {
	tree, meta := buildReturnsTree(t, forwardedSrc)
	line := func(text string) int { return srcLine(t, forwardedSrc, text) }

	var got []string
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if depth > 30 {
			return
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil && getString(meta, e.Callee.Name) == "GET" {
			group, call := 0, 0
			for p := n.GetParent(); p != nil; p = p.GetParent() {
				pe := p.GetEdge()
				if pe == nil {
					continue
				}
				callee := getString(meta, pe.Callee.Name)
				if group == 0 && callee == "Group" {
					group = lineOf(t, getString(meta, pe.Position))
				}
				// The outermost helper call above the registration is the
				// invocation the copy belongs to.
				if getString(meta, pe.Caller.Name) == "main" && (callee == "WrapReg" || callee == "OuterReg" || callee == "Swap") {
					call = lineOf(t, getString(meta, pe.Position))
				}
			}
			got = append(got, fmt.Sprintf("group@%d call@%d", group, call))
		}
		for _, c := range n.GetChildren() {
			walk(c, depth+1)
		}
	}
	for _, root := range tree.GetRoots() {
		walk(root, 0)
	}
	slices.Sort(got)

	want := []string{
		fmt.Sprintf("group@%d call@%d", line(`a := r.Group("/a")`), line(`WrapReg(a, "/one")`)),
		fmt.Sprintf("group@%d call@%d", line(`a := r.Group("/a")`), line(`WrapReg(a, "/again")`)),
		fmt.Sprintf("group@%d call@%d", line(`b := r.Group("/b")`), line(`WrapReg(b, "/two")`)),
		fmt.Sprintf("group@%d call@%d", line(`WrapReg(r.Group("/c")`), line(`WrapReg(r.Group("/c")`)),
		fmt.Sprintf("group@%d call@%d", line(`o := r.Group("/o")`), line(`OuterReg(o, "/four")`)),
		// Swap reassigns the parameter it forwards: no group, and the call
		// keeps IdReg's registration in its own body.
		fmt.Sprintf("group@0 call@%d", line(`Swap(sa, b, false)`)),
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("g.GET copies:\n got  %v\n want %v", got, want)
	}
}
