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
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"sort"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// packageVarSrc is issue #582's shape in one package: groups stored in package
// vars by setup functions, registered on by others.
const packageVarSrc = `package main

type Group struct{}

func (g *Group) GET(p string, h func()) {}

type Engine struct{}

func (e *Engine) Group(p string) *Group { return &Group{} }

func New() *Engine { return &Engine{} }

var root *Engine

var (
	api   *Group
	ambig *Group
)

func h() {}

func setupRoot() { root = New() }

func setup() { api = root.Group("/api") }

func setupA() { ambig = root.Group("/a") }

func setupB() { ambig = root.Group("/b") }

func register() {
	api.GET("/x", h)
	ambig.GET("/y", h)
}

func plugin(path string) { api.GET(path, h) }

func helper(g *Group) { g.GET("/helped", h) }

func registerOn(g *Group) { g.GET("/forwarded", h) }

func forward(g *Group) { registerOn(g) }

var docs func(g *Group)

type Req struct{}

func (r *Req) Path() string { return "" }

func join(s string) string { return s }

func pluginLit(path string) { api.GET("/lit", func() {}) }

func pluginCall(path string) { api.GET(join(path), h) }

func pluginRecv(r *Req) { api.GET(r.Path(), h) }

func pluginConst(path string) { api.GET("/const", h) }

var ret *Group

func newGroup() *Group { return root.Group("/ret") }

func setupRet() { ret = newGroup() }

func registerRet(g *Group) { g.GET("/retfwd", h) }

func forwardRet(g *Group) { registerRet(g) }

func pass() {
	helper(api)
	forward(api)
	if docs != nil {
		docs(api)
	}
}

func main() {
	setupRoot()
	setup()
	setupA()
	setupB()
	register()
	plugin("/p")
	pass()
	pluginLit("/l")
	pluginCall("/c")
	pluginRecv(&Req{})
	pluginConst("/k")
	setupRet()
	forwardRet(ret)
}
`

// TestLazyTreePackageVarClaims checks where each registration hangs: under the
// Group call that produced the one value its package var ever held, or, with
// no single such call, where it was written.
func TestLazyTreePackageVarClaims(t *testing.T) {
	meta := packageVarMeta(t)
	tree := NewLazyTree(meta, metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	})

	// path argument of each GET reached -> the Group prefixes above it.
	under := map[string]map[string]bool{}
	byCaller := map[string]map[string]bool{} // the same, by the function making the GET
	var walk func(n TrackerNodeInterface, groups []string, depth int)
	walk = func(n TrackerNodeInterface, groups []string, depth int) {
		if depth > 30 {
			return
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil && len(e.Args) > 0 {
			switch getString(meta, e.Callee.Name) {
			case "Group":
				groups = append(groups[:len(groups):len(groups)], metadata.CallArgToString(e.Args[0]))
			case "GET":
				for p, m := range map[string]map[string]map[string]bool{
					metadata.CallArgToString(e.Args[0]): under,
					getString(meta, e.Caller.Name):      byCaller,
				} {
					if m[p] == nil {
						m[p] = map[string]bool{}
					}
					for _, g := range groups {
						m[p][g] = true
					}
					if len(groups) == 0 {
						m[p][""] = true
					}
				}
			}
		}
		for _, c := range n.GetChildren() {
			walk(c, groups, depth+1)
		}
	}
	for _, root := range tree.GetRoots() {
		walk(root, nil, 0)
	}

	// A route moved under its group hangs there only. The helper's argument
	// under its own call (helper(api)), a helper forwarding it to another one
	// in the module (forward(api)), and an argument to a func-typed variable
	// (docs(api)) list none of the group's routes: each copy would be a
	// second, unprefixed extraction of every one, discarded only after its
	// requests and responses were read.
	for path, want := range map[string]string{
		"/x":         "/api", // read in register, assigned in setup
		"/helped":    "/api", // the var passed to a helper
		"/forwarded": "/api", // and on, to a second helper
		"/y":         "",     // two groups were stored in ambig
		"path":       "/api", // plugin's call reads its own parameter: framed
	} {
		got := under[path]
		if got == nil {
			t.Errorf("GET %s never reached; have %v", path, under)
			continue
		}
		if !got[want] {
			t.Errorf("GET %s hangs under groups %v, want %q among them", path, got, want)
		}
		if len(got) != 1 {
			t.Errorf("GET %s hangs under groups %v, want only %q", path, got, want)
		}
	}

	// A call reading its invocation (readsFrame) — a func literal, which may
	// capture a parameter, a call passed a parameter, a method called on one —
	// is claimed inside a frame of that invocation, and one reading nothing
	// the invocation binds is claimed directly. ret holds the group newGroup
	// returns, built on root: the route forwarded to it hangs under that Group
	// call, wherever root's claim put it.
	for fn, want := range map[string]string{
		"pluginLit":   "/api",
		"pluginCall":  "/api",
		"pluginRecv":  "/api",
		"pluginConst": "/api",
		"registerRet": "/ret",
	} {
		got := byCaller[fn]
		if !got[want] || len(got) != 1 {
			t.Errorf("%s's GET hangs under groups %v, want only %q", fn, got, want)
		}
	}

	// The producer index holds exactly the vars with one assignment site.
	names := map[string]bool{}
	for pv := range tree.pkgVarProducer {
		names[getString(meta, pv.Name)] = true
	}
	if !names["api"] || names["ambig"] {
		t.Errorf("package var producers = %v, want api and not ambig", names)
	}
}

// TestLazyTreePackageVarEdges covers the lookups' refusals, which the program
// above never takes: an argument matching no recorded one, a forwarding chain
// past the hop bound, a site linked to two calls, a var of no analysed package.
func TestLazyTreePackageVarEdges(t *testing.T) {
	meta := packageVarMeta(t)
	tree := NewLazyTree(meta, metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	})
	edgeTo := func(callee string) *metadata.CallGraphEdge {
		for i := range meta.CallGraph {
			if e := &meta.CallGraph[i]; getString(meta, e.Callee.Name) == callee && len(e.ArgVars) > 0 {
				return e
			}
		}
		t.Fatalf("no call of %s passing a package var", callee)
		return nil
	}
	tree.GetRoots() // builds the relations
	helper, forward := edgeTo("helper"), edgeTo("forward")

	if tree.packageVarArgRel(*helper.Args[0], helper) == nil {
		t.Fatal("helper(api): no producer for api")
	}
	moved := *helper.Args[0]
	moved.Position = -1
	if rel := tree.packageVarArgRel(moved, helper); rel != nil {
		t.Errorf("an argument at no recorded position resolved to %v", rel.Edge.Callee.ID())
	}

	if tree.reachesExternalCall(helper, helper.Args[0], maxReturnHops) {
		t.Error("reachesExternalCall followed a call past the hop bound")
	}
	for range 2 { // the second answer is the memo's
		if tree.reachesExternalCall(forward, forward.Args[0], 0) {
			t.Error("forward(api) reaches no call outside the module, only registerOn's receiver")
		}
	}

	var apiVar metadata.PackageVar
	var apiRel *metadata.AssignmentLink
	for pv, rel := range tree.pkgVarProducer {
		if getString(meta, pv.Name) == "api" {
			apiVar, apiRel = pv, rel
		}
	}
	if apiRel == nil {
		t.Fatal("api has no producer")
	}
	other := *apiRel
	other.Edge = forward
	read := map[metadata.PackageVar]bool{apiVar: true}
	if got := tree.packageVarProducers([]*metadata.AssignmentLink{apiRel, &other}, read); got[apiVar] != nil {
		t.Error("one site linked to two calls kept a producer")
	}
	if got := tree.packageVarProducers([]*metadata.AssignmentLink{apiRel}, read); got[apiVar] != apiRel {
		t.Error("api's one link lost its producer")
	}

	if tree.packageVarInitialized(metadata.PackageVar{Pkg: apiVar.Name, Name: apiVar.Name}) {
		t.Error("a var of no analysed package reported initialized")
	}
}

func packageVarMeta(t *testing.T) *metadata.Metadata {
	t.Helper()
	return packageVarMetaOf(t, packageVarSrc)
}

func packageVarMetaOf(t *testing.T, src string) *metadata.Metadata {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	if _, err := (&types.Config{}).Check("main", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	meta := metadata.GenerateMetadata(map[string]map[string]*ast.File{"main": {"main.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"main": ""}, fset)
	meta.BuildCallGraphMaps()
	return meta
}

// forwardingSrc forwards a package var through helpers to ext.Mount, a call
// outside the analysed packages: a cycle that mounts once it re-enters (a, b),
// a cycle that never mounts (c, d), and a chain k1..k17 whose mount sits one
// hop past the bound from k1 and just within it from k2.
func forwardingSrc() string {
	var b strings.Builder
	b.WriteString(`package main

import "example.com/ext"

var api *ext.Group

func setup() { api = ext.New().Group("/api") }

func a(g *ext.Group) { b(g); ext.Mount(g) }

func b(g *ext.Group) { a(g) }

func c(g *ext.Group) { d(g) }

func d(g *ext.Group) { c(g) }

func k17(g *ext.Group) { ext.Mount(g) }
`)
	for i := 1; i < 17; i++ {
		fmt.Fprintf(&b, "\nfunc k%d(g *ext.Group) { k%d(g) }\n", i, i+1)
	}
	b.WriteString("\nfunc main() { setup(); a(api); b(api); c(api); k1(api); k2(api) }\n")
	return b.String()
}

const forwardingExt = `package ext

type Group struct{}

type Engine struct{}

func New() *Engine { return &Engine{} }

func (e *Engine) Group(p string) *Group { return &Group{} }

func Mount(g *Group) {}
`

// TestReachesExternalCallOrderIndependent checks that a lookup answers the
// same whichever lookups ran before it: an answer cut short by the hop bound
// deep in one walk, or one read while its helper was still being walked in a
// cycle, must not stand for a fresh lookup of that helper.
func TestReachesExternalCallOrderIndependent(t *testing.T) {
	fset := token.NewFileSet()
	newInfo := func() *types.Info {
		return &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
		}
	}
	extFile, err := parser.ParseFile(fset, "ext.go", forwardingExt, 0)
	if err != nil {
		t.Fatalf("parse ext: %v", err)
	}
	extPkg, err := (&types.Config{}).Check("example.com/ext", fset, []*ast.File{extFile}, newInfo())
	if err != nil {
		t.Fatalf("typecheck ext: %v", err)
	}
	file, err := parser.ParseFile(fset, "main.go", forwardingSrc(), 0)
	if err != nil {
		t.Fatalf("parse main: %v", err)
	}
	info := newInfo()
	conf := types.Config{Importer: pkgImporter{extPkg}}
	if _, err := conf.Check("main", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck main: %v", err)
	}
	// Only main is analysed: ext.Mount is the call outside.
	meta := metadata.GenerateMetadata(map[string]map[string]*ast.File{"main": {"main.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"main": ""}, fset)
	meta.BuildCallGraphMaps()

	want := map[string]bool{"a": true, "b": true, "c": false, "k1": false, "k2": true}
	for _, order := range [][]string{{"a", "b", "c", "k1", "k2"}, {"k2", "k1", "c", "b", "a"}} {
		tree := NewLazyTree(meta, metadata.TrackerLimits{
			MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
			MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
		})
		for _, callee := range order {
			var edge *metadata.CallGraphEdge
			for i := range meta.CallGraph {
				e := &meta.CallGraph[i]
				if getString(meta, e.Caller.Name) == "main" && getString(meta, e.Callee.Name) == callee {
					edge = e
				}
			}
			if edge == nil || len(edge.Args) != 1 {
				t.Fatalf("no call main -> %s(api)", callee)
			}
			if got := tree.reachesExternalCall(edge, edge.Args[0], 0); got != want[callee] {
				t.Errorf("order %v: %s(api) reaches ext.Mount = %v, want %v", order, callee, got, want[callee])
			}
		}
	}
}

// pkgImporter resolves every import to one package.
type pkgImporter struct{ pkg *types.Package }

func (i pkgImporter) Import(string) (*types.Package, error) { return i.pkg, nil }

// invocationFrameSrc registers on a package var with the path and handler a
// function's call sites pass (issue #685).
const invocationFrameSrc = `package main

type Group struct{}

func (g *Group) GET(p string, h func()) {}

func (g *Group) Sub(p string) *Group { return g }

type Engine struct{}

func (e *Engine) Group(p string) *Group { return &Group{} }

var api *Group

func h1() {}

func h2() {}

func setup() { api = (&Engine{}).Group("/api") }

func plugin(path string, h func()) { api.GET(path, h) }

func single(path string) { api.GET(path, h1) }

func nested(p string) { plugin(p, h2) }

func recur(path string, n int) {
	if n > 0 {
		recur(path, n-1)
		return
	}
	api.GET(path, h1)
}

func sub(path string) *Group { return api.Sub(path) }

func main() {
	setup()
	plugin("/a", h1)
	plugin("/b", h2)
	single("/s")
	nested("/n")
	recur("/r", 1)
	sub("/x").GET("/y", h1)
}
`

// TestLazyTreeInvocationFrames checks that a package var read made with its
// function's parameters hangs under the var's producer once per call site of
// that function, each copy binding the path and handler its own call site
// passed — through a further call site when that one forwards its parameter —
// and that a chain of call sites that never ends, or a value that outlives its
// statement, keeps its invocation instead.
func TestLazyTreeInvocationFrames(t *testing.T) {
	meta := packageVarMetaOf(t, invocationFrameSrc)
	tree := NewLazyTree(meta, metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	})
	got := framedGETs(meta, tree)

	for fn, want := range map[string][]string{
		// Two call sites, two frames, each with its own path and handler; the
		// third reached through nested's call site, which forwards its p.
		"plugin": {"/a h1 /api true", "/b h2 /api true", "/n h2 /api true"},
		// One call site: one frame.
		"single": {"/s h1 /api true"},
		// recur reaches its call through itself: no frame chain ends, so the
		// call stays in recur's body, outside the group, bound by its call —
		// once in each of recur's two invocations.
		"recur": {"/r h1  false", "/r h1  false"},
	} {
		have := append([]string(nil), got[fn]...)
		sort.Strings(have)
		if strings.Join(have, "|") != strings.Join(want, "|") {
			t.Errorf("%s's GET reached as %q, want %q", fn, have, want)
		}
	}

	// One frame per call site: plugin's three, single's, and the frame of
	// nested's call that plugin's frame inside nested hangs beneath.
	if len(tree.invFrames) != 5 {
		t.Errorf("%d invocation frames, want 5", len(tree.invFrames))
	}

	// sub returns the group its read builds: where that value is placed is
	// read from the call's own position, so the call keeps it.
	for i := range meta.CallGraph {
		if e := &meta.CallGraph[i]; getString(meta, e.Callee.Name) == "Sub" && tree.claimed[e] {
			t.Error("api.Sub(path), returned by sub, was claimed into a frame")
		}
	}
}

// framedGETs walks tree and lists every GET reached, by the function it is
// written in, as "path handler group framed".
func framedGETs(meta *metadata.Metadata, tree *LazyTree) map[string][]string {
	unquote := func(a *metadata.CallArgument) string {
		return strings.Trim(metadata.CallArgToString(a), "\"")
	}

	got := map[string][]string{}
	var walk func(n TrackerNodeInterface, group string, depth int)
	walk = func(n TrackerNodeInterface, group string, depth int) {
		if depth > 30 {
			return
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil && len(e.Args) > 0 {
			switch getString(meta, e.Callee.Name) {
			case "Group":
				group = unquote(e.Args[0])
			case "GET":
				path, _ := resolveArgThroughParams(e.Args[0], n)
				handler, _ := resolveArgThroughParams(e.Args[1], n)
				framed := false
				if p, ok := n.GetParent().(*LazyNode); ok && p.isArgument {
					framed = tree.frameArgs[p.arg]
				}
				fn := getString(meta, e.Caller.Name)
				got[fn] = append(got[fn], fmt.Sprintf("%s %s %s %v", unquote(path), metadata.CallArgToString(handler), group, framed))
			}
		}
		for _, c := range n.GetChildren() {
			walk(c, group, depth+1)
		}
	}
	for _, root := range tree.GetRoots() {
		walk(root, "", 0)
	}

	return got
}

// twoGroupFrameSrc registers one helper's parameters on two package groups
// (issue #685).
const twoGroupFrameSrc = `package main

type Group struct{}

func (g *Group) GET(p string, h func()) {}

type Engine struct{}

func (e *Engine) Group(p string) *Group { return &Group{} }

var api, admin *Group

func h1() {}

func setup() {
	e := &Engine{}
	api = e.Group("/api")
	admin = e.Group("/admin")
}

func both(path string) {
	api.GET(path, h1)
	admin.GET(path, h1)
}

func main() {
	setup()
	both("/b")
}
`

// TestLazyTreeInvocationFramesPerOwner checks that one call site framed for
// two package groups keeps a frame under each, even at one instance per key:
// the frames are two nodes, and must not count as copies of one.
func TestLazyTreeInvocationFramesPerOwner(t *testing.T) {
	meta := packageVarMetaOf(t, twoGroupFrameSrc)
	tree := NewLazyTree(meta, metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100, MaxInstancesPerKey: 1,
	})
	have := framedGETs(meta, tree)["both"]
	sort.Strings(have)
	want := []string{"/b h1 /admin true", "/b h1 /api true"}
	if strings.Join(have, "|") != strings.Join(want, "|") {
		t.Errorf("both's GETs reached as %q, want %q", have, want)
	}
	if len(tree.invFrames) != 2 {
		t.Errorf("%d invocation frames, want 2", len(tree.invFrames))
	}
}
