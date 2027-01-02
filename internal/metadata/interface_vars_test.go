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
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// typeCheckWithImplicits type-checks src with the variables a type switch
// declares per clause recorded, which go/types files apart from the rest.
func typeCheckWithImplicits(t *testing.T, src string) (*token.FileSet, *ast.File, *types.Info) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Implicits:  map[ast.Node]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	return fset, file, info
}

// TestInterfaceVars covers what an assignment list does not show about an
// interface-typed variable: an address taken anywhere, a range clause that
// writes it, another variable of the same name, and a result a closure
// replaces. A variable of any other type says nothing, but a parameter of any
// type that the body never names is listed.
func TestInterfaceVars(t *testing.T) {
	src := `package p
type H interface{ Serve() }
type c struct{}
func (c) Serve() {}
type box struct{ p *H }
func use(...any) {}
var pkg H
func Arg(h H) { use(&h) }
func Return() *H { var h H = c{}; return &h }
func Literal() box { var h H = c{}; return box{p: &h} }
func Send(ch chan *H) { var h H = c{}; ch <- &(h) }
func InClosure() { var h H = c{}; func() { use(&h) }() }
func Range(hs []H) { for _, h := range hs { h.Serve() } }
func RangeAssign(hs []H) { var h H = c{}; for _, h = range hs { }; h.Serve() }
func Block(h H) { { h := H(c{}); h.Serve() } }
func MixedTypes() { { h := c{}; h.Serve() }; var h H; use(h) }
func ClosureParam() { var h H = c{}; use(func(h H) {}, h) }
func Switch(h any) { switch h := h.(type) { case H: h.Serve() } }
func Deferred() (n int, h H) { defer func() { h = c{} }(); return 1, c{} }
func ResultAddr() (h H) { defer use(&h); return c{} }
func Concrete() { h := c{}; use(&h); { h := c{}; use(h) } }
func Blank(_, _ H) { var _ H = c{} }
func Plain(h H) (r H) { r = h; func() { var g H = h; use(g) }(); return r }
func (c) Method(h H) { use(&h) }
func NoBody(h H)
func Jump(h H) { again: h.Serve(); goto again }
func LitParam() { var h H = c{}; h.Serve(); _ = func(h H) (r H) { return h } }
func LitResult() { var h H = c{}; h.Serve(); _ = func() (h H) { return h } }
func RangeBeside(h H, hs []H) { for _, h := range hs { h.Serve() }; h.Serve() }
func Package() { { pkg := H(c{}); use(pkg) }; use(pkg) }
func Qualified(b struct{ h H }) { var h H = c{}; use(b.h, h) }
func Unread(g H, n int, _ c) H { n = 1; return func(h H) H { return g }(nil) }
func Dropped(g, h H, x c) H { return g }
func NoResult(g H) {}
func (c) MethodUnread(g H) (r H) { return r }
func NoValue() { var h H = c{}; h.Serve(); { h.Serve(); var h H; use(h) } }
`
	fset, file, info := typeCheckWithImplicits(t, src)
	// Every function is one line, so a variable is told by its columns: own is
	// one with its name to itself, sharing one of several called h.
	lines := map[string]int{}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok {
			lines[fn.Name.Name] = fset.Position(fn.Pos()).Line
		}
	}
	own := []InterfaceVar{{Name: "h", Indirect: true}}
	// sharing finds its variable's identifiers by their ordinals among the
	// function's identifiers of that name, so that no column is spelled out.
	sharing := func(fn string, v InterfaceVar, ordinals ...int) InterfaceVar {
		text := strings.Split(src, "\n")[lines[fn]-1]
		at := regexp.MustCompile(`\b`+v.Name+`\b`).FindAllStringIndex(text, -1)
		for _, n := range ordinals {
			v.At = append(v.At, SourcePoint{Line: lines[fn], Col: at[n][0] + 1})
		}
		return v
	}
	h, given, ranged := InterfaceVar{Name: "h"}, InterfaceVar{Name: "h", Given: true}, InterfaceVar{Name: "h", Indirect: true}
	want := map[string]*InterfaceVars{
		"Arg":         {Vars: own},
		"Return":      {Vars: own},
		"Literal":     {Vars: own},
		"Send":        {Vars: own},
		"InClosure":   {Vars: own},
		"Range":       {Vars: own},
		"RangeAssign": {Vars: own},
		"Method":      {Vars: own},
		"Deferred":    {RewrittenResults: []int{1}},
		"ResultAddr":  {Vars: own, RewrittenResults: []int{0}},
		"Jump":        {Jumps: true},
		// A write names the parameter too, which is all the fact says.
		"Unread":       {Unread: []string{"_"}},
		"Dropped":      {Unread: []string{"h", "x"}},
		"MethodUnread": {Unread: []string{"g"}},
		"Block":        {Vars: []InterfaceVar{sharing("Block", h, 0), sharing("Block", h, 1, 2)}},
		// The concrete h has writes under the name, and nothing to say.
		"MixedTypes":   {Vars: []InterfaceVar{sharing("MixedTypes", h, 2, 3)}},
		"ClosureParam": {Vars: []InterfaceVar{sharing("ClosureParam", h, 0, 2), sharing("ClosureParam", given, 1)}},
		// The guard's own identifier names no variable.
		"Switch":      {Vars: []InterfaceVar{sharing("Switch", h, 0, 2), sharing("Switch", given, 3)}},
		"RangeBeside": {Vars: []InterfaceVar{sharing("RangeBeside", h, 0, 3), sharing("RangeBeside", ranged, 1, 2)}},
		"Package": {Vars: []InterfaceVar{
			sharing("Package", InterfaceVar{Name: "pkg"}, 0, 1),
			sharing("Package", InterfaceVar{Name: "pkg", Given: true}, 2),
		}},
		"LitParam": {Vars: []InterfaceVar{sharing("LitParam", h, 0, 1), sharing("LitParam", given, 2, 3)}},
		// A result starts out nil, as a local does.
		"LitResult": {Vars: []InterfaceVar{sharing("LitResult", h, 0, 1), sharing("LitResult", h, 2, 3)}},
		"NoValue":   {Vars: []InterfaceVar{sharing("NoValue", h, 0, 1, 2), sharing("NoValue", h, 3, 4)}},
	}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if got := interfaceVars(fn, info, fset); !reflect.DeepEqual(got, want[fn.Name.Name]) {
			t.Errorf("interfaceVars(%s) = %+v, want %+v", fn.Name.Name, got, want[fn.Name.Name])
		}
		if got := interfaceVars(fn, nil, fset); got != nil {
			t.Errorf("interfaceVars(%s) without type facts = %+v, want nil", fn.Name.Name, got)
		}
	}
}

// TestMethodVarDeclarations: a method records the writes its local `var`
// declarations make, as a function does.
func TestMethodVarDeclarations(t *testing.T) {
	src := `package p
type H interface{ Serve() }
type c struct{}
func (c) Serve() {}
func (c) Method() { var h H = c{}; var n = 1; h = nil; _, _ = h, n }
func Func() { var h H = c{}; var n = 1; _, _ = h, n }
`
	fset, file, info := typeCheckWithImplicits(t, src)
	meta := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)

	typ := meta.TypeInPackage("p", "c")
	if typ == nil {
		t.Fatal("type c not recorded")
	}
	var method *Method
	for i := range typ.Methods {
		if m := &typ.Methods[i]; meta.StringPool.GetString(m.Name) == "Method" {
			method = m
		}
	}
	if method == nil {
		t.Fatal("method Method not recorded on c")
	}
	if got := len(method.AssignmentMap["h"]); got != 2 {
		t.Errorf("method AssignmentMap holds %d writes to h, want the declaration and the assignment", got)
	}
	if writes := method.AssignmentMap["h"]; len(writes) == 2 {
		if !writes[0].Decl || writes[0].Value.GetKind() != KindCompositeLit {
			t.Errorf("method h[0] = %+v, want the declared composite literal", writes[0])
		}
		if writes[1].Decl {
			t.Errorf("method h[1] = %+v, want the plain assignment", writes[1])
		}
	}
	if writes := method.AssignmentMap["n"]; len(writes) != 1 || !writes[0].Decl {
		t.Errorf("method AssignmentMap[n] = %+v, want the declared literal", writes)
	}
	fn := meta.FunctionInPackage("p", "Func")
	if fn == nil {
		t.Fatal("function Func not recorded")
	}
	if got := len(fn.AssignmentMap["h"]); got != 1 || !fn.AssignmentMap["h"][0].Decl {
		t.Errorf("function AssignmentMap[h] = %+v, want the declared composite literal", fn.AssignmentMap["h"])
	}
	if got := len(fn.AssignmentMap["n"]); got != 1 || !fn.AssignmentMap["n"][0].Decl {
		t.Errorf("function AssignmentMap[n] = %+v, want the declared literal", fn.AssignmentMap["n"])
	}
}
