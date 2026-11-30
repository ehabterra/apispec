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

// forwardedCopies builds a lazy tree over src and describes every copy of a
// GET registration as "group@L call@C": L is the line of the nearest Group
// call above it, C the line of the outermost call from main to one of the
// helpers named. Either is 0 when no such call is above the copy. Sorted.
func forwardedCopies(t *testing.T, src string, helpers ...string) []string {
	t.Helper()
	tree, meta := buildReturnsTree(t, src)
	var got []string
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if depth > 40 {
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
				if getString(meta, pe.Caller.Name) == "main" && slices.Contains(helpers, callee) {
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
	return got
}

// TestLazyTreeForwardedParamBindsPerInvocation checks where every copy of
// IdReg's g.GET hangs: beneath the Group its outermost caller passed, inside
// the frames of exactly that caller's call. Tracing the forwarded parameter to
// its first call site put every copy under /a and left the inline group's call
// with none; a copy beneath no group at all is the helper's own body, which a
// binding every invocation resolved must have moved out.
func TestLazyTreeForwardedParamBindsPerInvocation(t *testing.T) {
	line := func(text string) int { return srcLine(t, forwardedSrc, text) }
	got := forwardedCopies(t, forwardedSrc, "WrapReg", "OuterReg", "Swap")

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

// forwardedPartialSrc holds forwarded bindings that not every invocation
// resolves. OuterReg is also called by Orphan, whose own parameter nothing
// passes; WrapReg is also called with a package variable no producer
// assigns. Both reaches one forwarded level through two claims.
const forwardedPartialSrc = `package main

type Mux interface {
	Group(p string) Mux
	GET(p string)
}

var global Mux

func New() Mux { return nil }

func IdReg(g Mux, p string)        { g.GET(p) }
func OtherReg(g Mux, p string)     { g.GET(p) }
func WrapReg(parent Mux, p string) { IdReg(parent, p) }
func OuterReg(top Mux, p string)   { WrapReg(top, p) }
func Orphan(x Mux)                 { OuterReg(x, "/orphan") }
func Both(parent Mux)              { IdReg(parent, "/b1"); OtherReg(parent, "/b2") }

func main() {
	r := New()
	o := r.Group("/o")
	OuterReg(o, "/four")
	WrapReg(global, "/glob")
	Both(r.Group("/bo"))
}
`

// TestLazyTreeForwardedParamPartialResolution checks the invocations a
// forwarded binding cannot place. OuterReg(o) still hangs beneath /o, but
// since Orphan's call has no group, the registration also stays in the body
// of the call where nothing places it; the package variable resolves to no
// group and keeps its body copy only. Both's two helpers share the forwarded
// level of its parameter, and each lands beneath the inline group.
func TestLazyTreeForwardedParamPartialResolution(t *testing.T) {
	line := func(text string) int { return srcLine(t, forwardedPartialSrc, text) }
	got := forwardedCopies(t, forwardedPartialSrc, "OuterReg", "WrapReg", "Both")
	want := []string{
		fmt.Sprintf("group@%d call@%d", line(`o := r.Group("/o")`), line(`OuterReg(o, "/four")`)),
		fmt.Sprintf("group@0 call@%d", line(`OuterReg(o, "/four")`)),
		fmt.Sprintf("group@0 call@%d", line(`WrapReg(global, "/glob")`)),
		fmt.Sprintf("group@%d call@%d", line(`Both(r.Group("/bo"))`), line(`Both(r.Group("/bo"))`)),
		fmt.Sprintf("group@%d call@%d", line(`Both(r.Group("/bo"))`), line(`Both(r.Group("/bo"))`)),
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("g.GET copies:\n got  %v\n want %v", got, want)
	}
}

// TestLazyTreeForwardedParamHopCap forwards a group through more helpers than
// maxReturnHops allows. The resolution gives up rather than guess, so the
// route keeps its unprefixed body copy, and is not lost.
func TestLazyTreeForwardedParamHopCap(t *testing.T) {
	const depth = maxReturnHops + 2
	var b strings.Builder
	b.WriteString("package main\n\ntype Mux interface {\n\tGroup(p string) Mux\n\tGET(p string)\n}\n\nfunc New() Mux { return nil }\n\n")
	b.WriteString("func F0(g Mux) { g.GET(\"/deep\") }\n")
	for i := 1; i <= depth; i++ {
		fmt.Fprintf(&b, "func F%d(g Mux) { F%d(g) }\n", i, i-1)
	}
	fmt.Fprintf(&b, "\nfunc main() {\n\tr := New()\n\tF%d(r.Group(\"/d\"))\n}\n", depth)
	src := b.String()

	got := forwardedCopies(t, src, fmt.Sprintf("F%d", depth))
	want := []string{fmt.Sprintf("group@0 call@%d", srcLine(t, src, "r.Group"))}
	if !slices.Equal(got, want) {
		t.Errorf("g.GET copies:\n got  %v\n want %v", got, want)
	}
}
