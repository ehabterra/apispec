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

	"github.com/ehabterra/apispec/internal/metadata"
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

// forwardedReturnSrc hands a forwarded parameter to a helper that returns a
// group made on it (issue #680): the caller's routes on the result belong
// beneath the helper's Group copy under the group the forwarding function's
// own caller passed. Mux and New have no bodies, as a framework's have none
// to the analysis, so each Group call is a producer.
const forwardedReturnSrc = `package main

type Mux struct{}

func (m *Mux) Group(p string) *Mux
func (m *Mux) GET(p string)

func New() *Mux

func api(parent *Mux) *Mux { return parent.Group("/api") }

func mountPub(pub *Mux) {
	g := api(pub)
	g.GET("/a")
}

func mountAdm(adm *Mux) {
	g := api(adm)
	g.GET("/b")
}

func mountTwo(p *Mux) {
	g := api(p)
	g.GET("/two")
}

func main() {
	r := New()
	pub := r.Group("/pub")
	mountPub(pub)
	mountAdm(r.Group("/adm"))
	mountTwo(r.Group("/ta"))
	mountTwo(r.Group("/tb"))
}
`

// TestLazyTreeForwardedReturnedGroup checks the copies of the routes made on
// a group a helper returned for a forwarded parameter: beneath the helper's
// Group under the caller's own group, and under no other caller's. Read
// outside any invocation of the forwarding function, the binding gave up, and
// the routes hung beside the Group under the helper's call, unprefixed.
//
// A copy beneath the argument node of the forwarding call lists only the
// helper's Group: that node stands for the caller's group, a variable's or an
// inline one, without being counted as a Group call itself.
func TestLazyTreeForwardedReturnedGroup(t *testing.T) {
	line := func(text string) int { return srcLine(t, forwardedReturnSrc, text) }
	tree, meta := buildModuleTree(t, forwardedReturnSrc)
	groupsAbove := groupLinesOf(t, tree, meta)
	api := line(`return parent.Group("/api")`)
	for _, c := range []struct {
		arg     string
		own     []int
		allowed [][]int
	}{
		{`"/a"`, []int{api, line(`pub := r.Group("/pub")`)}, [][]int{{api}}},
		{`"/b"`, []int{api, line(`mountAdm(r.Group("/adm"))`)}, [][]int{{api}}},
	} {
		got := groupsAbove[c.arg]
		if !slices.ContainsFunc(got, func(l []int) bool { return slices.Equal(l, c.own) }) {
			t.Errorf("GET(%s) copies sit under groups at lines %v, want one under %v", c.arg, got, c.own)
		}
		for _, lines := range got {
			if !slices.Equal(lines, c.own) && !slices.ContainsFunc(c.allowed, func(l []int) bool { return slices.Equal(l, lines) }) {
				t.Errorf("GET(%s) has a copy under groups at lines %v, want only %v", c.arg, lines, c.own)
			}
		}
	}
	// mountTwo is called with two groups, so its parameter has no one
	// producer outside an invocation: the local assigned from api(p) is
	// placed once per invocation (issue #702), a copy beneath the helper's
	// Group under each caller's group and none under the other's, or beside
	// the Group. TestLazyTreeClaimPlacedPerInvocation covers the shape's
	// variants.
	ta, tb := []int{api, line(`mountTwo(r.Group("/ta"))`)}, []int{api, line(`mountTwo(r.Group("/tb"))`)}
	two := groupsAbove[`"/two"`]
	for _, own := range [][]int{ta, tb} {
		if !slices.ContainsFunc(two, func(l []int) bool { return slices.Equal(l, own) }) {
			t.Errorf("GET(\"/two\") copies sit under groups at lines %v, want one under %v", two, own)
		}
	}
	for _, lines := range two {
		if !slices.Equal(lines, ta) && !slices.Equal(lines, tb) && !slices.Equal(lines, []int{api}) {
			t.Errorf("GET(\"/two\") has a copy under groups at lines %v, want only %v or %v", lines, ta, tb)
		}
	}
}

// TestReturnResolverForwardedPathAtCallerScope covers forwardedPath read at
// the forwarding function's own scope (no invocation above it): the parameter
// is the producer every call site of that function passes, and the place is
// that producer only when it is one of the binding's tops.
func TestReturnResolverForwardedPathAtCallerScope(t *testing.T) {
	tree, meta := buildModuleTree(t, forwardedReturnSrc)
	res := &returnResolver{
		t:        tree,
		boundTo:  map[string]map[*metadata.CallGraphEdge]paramBind{},
		moves:    map[*metadata.CallGraphEdge]int{},
		params:   map[string]paramMemo{},
		memo:     map[returnMemoKey]returnMemo{},
		visiting: map[returnMemoKey]bool{},
	}
	edge := func(caller, callee string) *metadata.CallGraphEdge {
		t.Helper()
		var found *metadata.CallGraphEdge
		for i := range meta.CallGraph {
			e := &meta.CallGraph[i]
			if getString(meta, e.Caller.Name) == caller && getString(meta, e.Callee.Name) == callee {
				found = e
			}
		}
		if found == nil {
			t.Fatalf("no %s -> %s edge", caller, callee)
		}
		return found
	}
	apiAdm, apiTwo := edge("mountAdm", "api"), edge("mountTwo", "api")
	top := func(e *metadata.CallGraphEdge, param string) returnPlace {
		t.Helper()
		p, ok := res.argPlace(e.ParamArgMap[param], e, 0)
		if !ok {
			t.Fatalf("no place for %s's argument", getString(meta, e.Callee.Name))
		}
		return p
	}
	adm := top(edge("main", "mountAdm"), "adm")
	var ta, tb returnPlace
	for i := range meta.CallGraph {
		if e := &meta.CallGraph[i]; getString(meta, e.Callee.Name) == "mountTwo" {
			if p := top(e, "p"); ta.key == "" {
				ta = p
			} else {
				tb = p
			}
		}
	}
	at := func(e *metadata.CallGraphEdge) invocationFrame {
		return invocationFrame{edge: e, site: "site", up: noInvocation}
	}

	b := paramBind{arg: apiAdm.ParamArgMap["parent"], edge: apiAdm, param: "parent", tops: []returnPlace{adm}}
	if got, ok := res.forwardedPath(b, at(apiAdm), 0); !ok || !slices.Equal(got, []string{adm.key}) {
		t.Errorf("forwardedPath with one caller = %v, %v; want [%s]", got, ok, adm.key)
	}
	// The caller's producer is not one the binding moved the edge under.
	other := b
	other.tops = []returnPlace{ta}
	if _, ok := res.forwardedPath(other, at(apiAdm), 0); ok {
		t.Error("forwardedPath under a top the parameter does not hold: want none")
	}
	// A framed binding hangs the edge beneath argument frames, which no
	// ancestry of producers names.
	framed := b
	framed.framed = true
	if _, ok := res.forwardedPath(framed, at(apiAdm), 0); ok {
		t.Error("forwardedPath of a framed binding: want none")
	}
	// Two call sites passing different groups: no one producer to read.
	two := paramBind{arg: apiTwo.ParamArgMap["p"], edge: apiTwo, param: "parent", tops: []returnPlace{ta, tb}}
	if _, ok := res.forwardedPath(two, at(apiTwo), 0); ok {
		t.Error("forwardedPath of a parameter two callers pass differently: want none")
	}
}

// forwardedMountSrc is forwardedReturnSrc's shape for a helper that mounts
// the router it returns (issue #680): the forwarded binding moves api's Mount
// under each caller's router, and the caller's routes on the returned router
// belong beneath that Mount's argument, in that caller's copy only.
const forwardedMountSrc = `package main

type Mux struct{}

func (m *Mux) Mount(p string, sub *Mux)
func (m *Mux) Get(p string)

func NewRouter() *Mux

func api(parent *Mux) *Mux {
	s := NewRouter()
	parent.Mount("/api", s)
	return s
}

func mountPub(pub *Mux) {
	g := api(pub)
	g.Get("/a")
}

func mountAdm(adm *Mux) {
	g := api(adm)
	g.Get("/b")
}

func main() {
	r := NewRouter()
	pub := NewRouter()
	r.Mount("/pub", pub)
	mountPub(pub)
	adm := NewRouter()
	r.Mount("/adm", adm)
	mountAdm(adm)
}
`

// TestLazyTreeForwardedMountedReturn checks every copy of api's Mount: one
// under a caller's router, or under the argument standing for it, carries
// that caller's routes and no other's. The forwarded binding moved the Mount
// without recording the call site that moved it, so no copy could tell which
// invocation it ran in and none carried any route.
func TestLazyTreeForwardedMountedReturn(t *testing.T) {
	copies := mountCopies(t, forwardedMountSrc, map[string]string{
		`pub := NewRouter()`: "pub",
		`adm := NewRouter()`: "adm",
	})
	checkMountCopies(t, copies, map[string][]string{"pub": {`"/a"`}, "adm": {`"/b"`}})
}

// forwardedSharedMountSrc hands api the same router from two forwarding
// functions, and different routers from two others (issue #703).
const forwardedSharedMountSrc = `package main

type Mux struct{}

func (m *Mux) Mount(p string, sub *Mux)
func (m *Mux) Get(p string)

func NewRouter() *Mux

func api(parent *Mux) *Mux {
	s := NewRouter()
	parent.Mount("/api", s)
	return s
}

func mountS1(p *Mux) { g := api(p); g.Get("/s1") }
func mountS2(p *Mux) { g := api(p); g.Get("/s2") }
func mountD1(p *Mux) { g := api(p); g.Get("/d1") }
func mountD2(p *Mux) { g := api(p); g.Get("/d2") }

func main() {
	r := NewRouter()
	sh := NewRouter()
	r.Mount("/sh", sh)
	mountS1(sh)
	mountS2(sh)
	da := NewRouter()
	r.Mount("/da", da)
	mountD1(da)
	db := NewRouter()
	r.Mount("/db", db)
	mountD2(db)
}
`

// TestLazyTreeForwardedSharedMount checks the Mount two call sites moved under
// one router (issue #703). The copy moved there runs in either invocation and
// carries neither's routes; each call site's own copy sits beneath its binding
// argument, hung under the router as a frame, and carries that site's only.
// Without the frames both routes were under no copy of the router at all.
// Different routers keep each route under its own caller's copy.
func TestLazyTreeForwardedSharedMount(t *testing.T) {
	copies := mountCopies(t, forwardedSharedMountSrc, map[string]string{
		`sh := NewRouter()`: "sh",
		`da := NewRouter()`: "da",
		`db := NewRouter()`: "db",
	})
	checkMountCopies(t, copies, map[string][]string{
		"sh":         nil,
		"sh/mountS1": {`"/s1"`},
		"sh/mountS2": {`"/s2"`},
		"da":         {`"/d1"`},
		"db":         {`"/d2"`},
	})
}

// mountCopies builds a lazy tree over src and lists, per copy of a
// Mount("/api"), the Get paths beneath it, keyed by the caller's router above
// the copy — its NewRouter call (routers maps that call's source text to a
// name) or an argument passing it on — and, as "name/fn", by the function fn
// whose call to api is the frame the copy hangs beneath, if any.
func mountCopies(t *testing.T, src string, routers map[string]string) map[string][][]string {
	t.Helper()
	tree, meta := buildModuleTree(t, src)
	byLine := map[int]string{}
	names := map[string]bool{}
	for text, name := range routers {
		byLine[srcLine(t, src, text)] = name
		names[name] = true
	}
	owner := func(n TrackerNodeInterface) string {
		frame := ""
		for p := n.GetParent(); p != nil; p = p.GetParent() {
			pe := p.GetEdge()
			if pe == nil {
				continue
			}
			name := ""
			if a := p.GetArgument(); a != nil {
				if frame == "" && getString(meta, pe.Callee.Name) == "api" {
					frame = "/" + getString(meta, pe.Caller.Name)
				}
				if names[a.GetName()] {
					name = a.GetName()
				}
			} else if getString(meta, pe.Callee.Name) == "NewRouter" {
				name = byLine[lineOf(t, getString(meta, pe.Position))]
			}
			if name != "" {
				return name + frame
			}
		}
		return frame
	}
	var collect func(n TrackerNodeInterface, gets *[]string, depth int)
	collect = func(n TrackerNodeInterface, gets *[]string, depth int) {
		if depth > 20 {
			return
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil && getString(meta, e.Callee.Name) == "Get" && len(e.Args) > 0 {
			*gets = append(*gets, e.Args[0].GetValue())
		}
		for _, c := range n.GetChildren() {
			collect(c, gets, depth+1)
		}
	}
	copies := map[string][][]string{}
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if depth > 20 {
			return
		}
		e := n.GetEdge()
		if e != nil && n.GetArgument() == nil && getString(meta, e.Callee.Name) == "Mount" &&
			len(e.Args) > 0 && e.Args[0].GetValue() == `"/api"` {
			var gets []string
			collect(n, &gets, depth)
			slices.Sort(gets)
			o := owner(n)
			copies[o] = append(copies[o], gets)
			return
		}
		for _, c := range n.GetChildren() {
			walk(c, depth+1)
		}
	}
	for _, root := range tree.GetRoots() {
		walk(root, 0)
	}
	return copies
}

// checkMountCopies requires every Mount("/api") copy under an owner named in
// want to carry exactly that owner's routes, each once, every such owner to
// have a copy, and a copy under any other owner to carry no route.
func checkMountCopies(t *testing.T, copies map[string][][]string, want map[string][]string) {
	t.Helper()
	for o, list := range copies {
		if _, ok := want[o]; ok {
			continue
		}
		for _, gets := range list {
			if len(gets) > 0 {
				t.Errorf("Mount(\"/api\") under %q carries %v, want none", o, gets)
			}
		}
	}
	for o, w := range want {
		if len(copies[o]) == 0 {
			t.Errorf("no Mount(\"/api\") copy under %q, want one carrying %v", o, w)
		}
		for _, gets := range copies[o] {
			if !slices.Equal(gets, w) {
				t.Errorf("Mount(\"/api\") under %q carries %v, want %v", o, gets, w)
			}
		}
	}
}

// TestSameForwardSharedLevels compares answers whose levels are shared by
// every link above them, as forwardParamOf memoises them: forty levels of
// six links each have 6^40 paths, so only a comparison that remembers the
// pairs it has seen finishes. A difference at the bottom level must still
// tell the answers apart.
func TestSameForwardSharedLevels(t *testing.T) {
	edges := make([]*metadata.CallGraphEdge, 6)
	for i := range edges {
		edges[i] = &metadata.CallGraphEdge{}
	}
	build := func(bottom string) *forwardParam {
		fp := &forwardParam{full: true, tops: []returnPlace{{key: bottom}}}
		for range 40 {
			next := &forwardParam{full: true, tops: fp.tops}
			for _, e := range edges {
				next.links = append(next.links, forwardLink{edge: e, hasFrame: true, up: fp})
			}
			fp = next
		}
		return fp
	}
	if !sameForward(build("g"), build("g")) {
		t.Error("equal answers built separately compare unequal")
	}
	a, b := build("g"), build("g")
	bottom := b
	for bottom.links != nil {
		bottom = bottom.links[len(bottom.links)-1].up
	}
	bottom.full = false
	if sameForward(a, b) {
		t.Error("answers differing at the bottom level compare equal")
	}
}
