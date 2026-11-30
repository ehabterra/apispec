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
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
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
				p := metadata.CallArgToString(e.Args[0])
				if under[p] == nil {
					under[p] = map[string]bool{}
				}
				for _, g := range groups {
					under[p][g] = true
				}
				if len(groups) == 0 {
					under[p][""] = true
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
		"path":       "",     // plugin's call reads its own parameter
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

	// The producer index holds exactly the vars with one assignment site.
	names := map[string]bool{}
	for pv := range tree.pkgVarProducer {
		names[getString(meta, pv.Name)] = true
	}
	if !names["api"] || names["ambig"] {
		t.Errorf("package var producers = %v, want api and not ambig", names)
	}
}

func packageVarMeta(t *testing.T) *metadata.Metadata {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", packageVarSrc, parser.ParseComments)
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
