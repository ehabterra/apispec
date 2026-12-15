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

package metadata

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

// The package var is declared in one file and read bare from another, where
// the parser's per-file resolution leaves the ident without an object.
const pkgVarLibA = `package lib

type Group struct{}

func (g *Group) GET(p string) {}

type Engine struct{}

func (e *Engine) Group(p string) *Group { return &Group{} }

var Root = &Engine{}

var API *Group

func Setup() { API = Root.Group("/api") }
var LoopKey string
var LoopValue int
var Counter int
var Shadowed int
var UntouchedMember int
func MutateRange() { for LoopKey, LoopValue = range map[string]int{} {} }
func MutateCounter() { Counter++; Counter-- }
func ShadowedLoop() { for Shadowed := range []int{} { Shadowed++ } }
type CounterHolder struct { UntouchedMember int }
func (h *CounterHolder) Touch() { h.UntouchedMember++ }

`

const pkgVarLibB = `package lib

func Local() { API.GET("/same") }

func Shadow() {
	API := Root.Group("/local")
	API.GET("/shadow")
}

type Holder struct{ API *Group }

func Field(h Holder) { h.API.GET("/field") }

func Mount(g *Group) {}

func Pass() { Mount(API) }

func ParenBare() { (API) = Root.Group("/pb") }
`

const pkgVarApp = `package app

import "example.com/lib"

// API here is app's own, and a different variable from lib's.
var API *lib.Group

func Cross() {
	lib.API.GET("/cross")
	API.GET("/own")
}

func Reset() { lib.API = lib.Root.Group("/reset") }

func pair() (*lib.Group, *lib.Group) { return nil, nil }

func SetPair() { _, lib.API = pair() }

func Paren() { (lib.API) = lib.Root.Group("/paren") }
`

func packageVarMeta(t *testing.T) *Metadata {
	t.Helper()
	fset := token.NewFileSet()
	newInfo := func() *types.Info {
		return &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
		}
	}
	parse := func(name, src string) *ast.File {
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		return f
	}
	a, b, app := parse("a.go", pkgVarLibA), parse("b.go", pkgVarLibB), parse("app.go", pkgVarApp)
	libInfo, appInfo := newInfo(), newInfo()
	libPkg, err := (&types.Config{}).Check("example.com/lib", fset, []*ast.File{a, b}, libInfo)
	if err != nil {
		t.Fatalf("typecheck lib: %v", err)
	}
	conf := types.Config{Importer: importerFunc(func(string) (*types.Package, error) { return libPkg, nil })}
	if _, err := conf.Check("example.com/app", fset, []*ast.File{app}, appInfo); err != nil {
		t.Fatalf("typecheck app: %v", err)
	}
	return GenerateMetadata(
		map[string]map[string]*ast.File{
			"example.com/lib": {"a.go": a, "b.go": b},
			"example.com/app": {"app.go": app},
		},
		map[*ast.File]*types.Info{a: libInfo, b: libInfo, app: appInfo},
		map[string]string{"a.go": "example.com/lib", "b.go": "example.com/lib", "app.go": "example.com/app"},
		fset,
	)
}

// TestPackageVarFacts locks in the facts issue #582's binding reads: which
// package-level variable an assignment writes, a method call is made on, and a
// call argument names — decided by the type checker's object, so a shadowing
// local, a field of the same name and another package's same-named variable
// are each told apart from it.
func TestPackageVarFacts(t *testing.T) {
	meta := packageVarMeta(t)
	sp := meta.StringPool
	render := func(pv *PackageVar) string {
		if pv == nil {
			return ""
		}
		return sp.GetString(pv.Pkg) + "." + sp.GetString(pv.Name)
	}
	const libAPI, appAPI = "example.com/lib.API", "example.com/app.API"

	targets := map[string]string{} // function -> Target of its write to API / lib.API
	returnIndex := map[string]int{}
	for _, pkg := range meta.Packages {
		for _, file := range pkg.Files {
			for name, fn := range file.Functions {
				for _, list := range fn.AssignmentMap {
					for i := range list {
						v := sp.GetString(list[i].VariableName)
						if v == "API" || v == "lib.API" {
							targets[name] = render(list[i].Target)
							returnIndex[name] = list[i].ReturnIndex
						}
					}
				}
			}
		}
	}
	for fn, want := range map[string]string{
		"Setup":     libAPI,
		"Reset":     libAPI,
		"Shadow":    "",
		"SetPair":   libAPI, // a selector taking a call's second result
		"Paren":     libAPI, // a parenthesized selector target
		"ParenBare": libAPI, // a parenthesized bare target
	} {
		got, ok := targets[fn]
		if !ok {
			t.Errorf("%s: no assignment to API recorded", fn)
			continue
		}
		if got != want {
			t.Errorf("%s: assignment Target = %q, want %q", fn, got, want)
		}
	}
	if returnIndex["SetPair"] != 1 {
		t.Errorf("SetPair: `_, lib.API = pair()` ReturnIndex = %d, want 1", returnIndex["SetPair"])
	}

	// Keyed by each call's route literal, never by the recorded identity, so
	// two calls whose identities were swapped fail both.
	receivers := map[string]string{} // route -> ReceiverVar of its GET call
	var mountArgs []*PackageVar
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		caller, callee := sp.GetString(e.Caller.Name), sp.GetString(e.Callee.Name)
		switch {
		case callee == "GET":
			if len(e.Args) != 1 {
				t.Fatalf("%s -> GET: %d args recorded, want 1", caller, len(e.Args))
			}
			receivers[strings.Trim(e.Args[0].GetValue(), `"`)] = render(e.ReceiverVar)
		case callee == "Mount" && caller == "Pass":
			mountArgs = e.ArgVars
		case e.ArgVars != nil && callee != "Mount":
			t.Errorf("%s -> %s: ArgVars %v recorded for a call passing no package var", caller, callee, e.ArgVars)
		}
	}
	for route, want := range map[string]string{
		"/same":   libAPI, // bare, from another file of the package
		"/cross":  libAPI, // through the package
		"/own":    appAPI, // app's own API, not lib's
		"/shadow": "",     // the local, not the package var
		"/field":  "",     // a field named API
	} {
		got, ok := receivers[route]
		if !ok {
			t.Errorf("GET(%q) not recorded", route)
			continue
		}
		if got != want {
			t.Errorf("GET(%q) ReceiverVar = %q, want %q", route, got, want)
		}
	}
	if len(mountArgs) != 1 || render(mountArgs[0]) != libAPI {
		t.Errorf("Pass -> Mount ArgVars = %v, want [%s]", mountArgs, libAPI)
	}
}

// TestVariableTupleInit pins Variable.TupleInit: set for a name a multi-value
// call initializes, never for one with its own initializer or none.
func TestVariableTupleInit(t *testing.T) {
	const src = `package lib

func pair() (int, int) { return 1, 2 }

var _, Tuple = pair()

var Single = 3

var Bare int

var Left, Right = 1, 2
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "v.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{},
		Defs:  map[*ast.Ident]types.Object{},
		Uses:  map[*ast.Ident]types.Object{},
	}
	if _, err := (&types.Config{}).Check("example.com/lib", fset, []*ast.File{f}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	meta := GenerateMetadata(
		map[string]map[string]*ast.File{"example.com/lib": {"v.go": f}},
		map[*ast.File]*types.Info{f: info},
		map[string]string{"v.go": "example.com/lib"},
		fset,
	)
	vars := meta.Packages["example.com/lib"].Files["v.go"].Variables
	for name, want := range map[string]bool{"Tuple": true, "Single": false, "Bare": false, "Left": false, "Right": false} {
		v := vars[name]
		if v == nil {
			t.Errorf("%s: no variable recorded", name)
			continue
		}
		if v.TupleInit != want {
			t.Errorf("%s: TupleInit = %v, want %v", name, v.TupleInit, want)
		}
	}
}

func TestPackageVarRangeAndIncrementWrites(t *testing.T) {
	meta := packageVarMeta(t)
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"LoopKey", true}, {"LoopValue", true}, {"Counter", true},
		{"Shadowed", false}, {"UntouchedMember", false}, {"Root", false},
	} {
		if got := meta.PackageVarWrittenWithoutAssign("example.com/lib", tc.name); got != tc.want {
			t.Errorf("%s written=%v, want %v", tc.name, got, tc.want)
		}
	}
	if (&Metadata{}).PackageVarWrittenWithoutAssign("example.com/lib", "Counter") {
		t.Fatal("empty metadata reports a write")
	}
}
