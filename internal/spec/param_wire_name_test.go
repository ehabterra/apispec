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

// wireNameMeta builds metadata declaring one string constant in each of two
// packages, plus an external package that is NOT analysed.
func wireNameMeta() *metadata.Metadata {
	m := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	constFile := &metadata.File{Variables: map[string]*metadata.Variable{
		"CSRFHeader": {Value: m.StringPool.Get(`"X-CSRF-Token"`)},
	}}
	// Two files in one package, the constant in the later one, to prove the
	// lookup does not depend on map order.
	m.Packages = map[string]*metadata.Package{
		"example.com/pkg/csrf": {Files: map[string]*metadata.File{
			"aaa.go": {Variables: map[string]*metadata.Variable{}},
			"zzz.go": constFile,
		}},
	}
	return m
}

// TestConstantValue covers the resolution a parameter's wire name depends on:
// what the client actually sends, or nothing.
func TestConstantValue(t *testing.T) {
	m := wireNameMeta()
	cp := NewContextProvider(m)

	lit := metadata.NewCallArgument(m)
	lit.SetKind(metadata.KindLiteral)
	lit.SetValue(`"page"`)
	if got, ok := cp.ConstantValue(lit); !ok || got != "page" {
		t.Errorf("literal = (%q, %v), want (page, true)", got, ok)
	}

	// A constant this project declares resolves to its VALUE — the header a
	// client must send, not the Go identifier.
	sel := metadata.NewCallArgument(m)
	sel.SetKind(metadata.KindSelector)
	base := metadata.NewCallArgument(m)
	base.SetKind(metadata.KindIdent)
	base.SetName("csrf")
	base.SetPkg("example.com/pkg/csrf")
	name := metadata.NewCallArgument(m)
	name.SetKind(metadata.KindIdent)
	name.SetName("CSRFHeader")
	name.SetPkg("example.com/pkg/csrf")
	sel.X = base
	sel.Sel = name
	if got, ok := cp.ConstantValue(sel); !ok || got != "X-CSRF-Token" {
		t.Errorf("project constant = (%q, %v), want (X-CSRF-Token, true)", got, ok)
	}

	// A constant from a package outside the analysed set has no recorded value.
	// Rendering it produced `name: github.com/labstack/echo.HeaderXRequestID`,
	// a header no request can carry — so it must resolve to nothing instead.
	external := metadata.NewCallArgument(m)
	external.SetKind(metadata.KindSelector)
	extBase := metadata.NewCallArgument(m)
	extBase.SetKind(metadata.KindIdent)
	extBase.SetName("echo")
	extBase.SetPkg("github.com/labstack/echo/v4")
	extName := metadata.NewCallArgument(m)
	extName.SetKind(metadata.KindIdent)
	extName.SetName("HeaderXRequestID")
	extName.SetPkg("github.com/labstack/echo/v4")
	external.X = extBase
	external.Sel = extName
	if got, ok := cp.ConstantValue(external); ok {
		t.Errorf("external constant resolved to %q; it is not knowable", got)
	}

	// A plain variable is not a constant, and neither is a nil argument.
	varArg := metadata.NewCallArgument(m)
	varArg.SetKind(metadata.KindIdent)
	varArg.SetName("field")
	varArg.SetPkg("example.com/pkg/csrf")
	if got, ok := cp.ConstantValue(varArg); ok {
		t.Errorf("undeclared ident resolved to %q", got)
	}
	if _, ok := cp.ConstantValue(nil); ok {
		t.Error("nil argument resolved")
	}
	// Kinds that cannot name anything.
	call := metadata.NewCallArgument(m)
	call.SetKind(metadata.KindCall)
	if _, ok := cp.ConstantValue(call); ok {
		t.Error("a call resolved as a constant")
	}
}

// TestConstantValueRejectsReassignedVar: a package variable some function
// overwrites holds its initializer only until then, so the initializer is not
// the value — `var headerName = "X-Initial"` that main sets from the
// environment names no header anyone can document (issue #363). One nothing
// assigns, and a local that merely shares its name, leave it resolving.
func TestConstantValueRejectsReassignedVar(t *testing.T) {
	const pkg = "example.com/app"
	m := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	sp := m.StringPool
	variable := func(value string) *metadata.Variable {
		return &metadata.Variable{Tok: sp.Get("var"), Value: sp.Get(value), ValueKind: sp.Get(metadata.KindLiteral)}
	}
	m.Packages = map[string]*metadata.Package{pkg: {Files: map[string]*metadata.File{
		"main.go": {
			Variables: map[string]*metadata.Variable{
				"headerName": variable(`"X-Initial"`),
				"stable":     variable(`"X-Stable"`),
				"shadowed":   variable(`"X-Shadowed"`),
			},
			Functions: map[string]*metadata.Function{"main": {AssignmentMap: map[string][]metadata.Assignment{
				"headerName": {{VariableName: sp.Get("headerName"), Target: &metadata.PackageVar{Pkg: sp.Get(pkg), Name: sp.Get("headerName")}}},
				// A local of the same name: no Target.
				"shadowed": {{VariableName: sp.Get("shadowed")}},
			}}},
		},
	}}}
	cp := NewContextProvider(m)
	ident := func(name string) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindIdent)
		a.SetName(name)
		a.SetPkg(pkg)
		return a
	}
	if got, ok := cp.ConstantValue(ident("headerName")); ok {
		t.Errorf("reassigned var resolved to %q; its value is decided at runtime", got)
	}
	for name, want := range map[string]string{"stable": "X-Stable", "shadowed": "X-Shadowed"} {
		if got, ok := cp.ConstantValue(ident(name)); !ok || got != want {
			t.Errorf("%s = (%q, %v), want (%s, true)", name, got, ok, want)
		}
	}
}

// TestParamWireNameRejectsUnknown pins the extraction rule: a parameter whose
// wire name is unknown is not emitted at all.
func TestParamWireNameRejectsUnknown(t *testing.T) {
	m := wireNameMeta()
	p := NewParamPatternMatcher(
		ParamPattern{CallRegex: "^Get$", ParamIn: "header"},
		&APISpecConfig{}, NewContextProvider(m),
	)

	lit := metadata.NewCallArgument(m)
	lit.SetKind(metadata.KindLiteral)
	lit.SetValue(`"X-Tenant"`)
	if got, ok := p.paramWireName(lit, nil); !ok || got != "X-Tenant" {
		t.Errorf("literal = (%q, %v), want (X-Tenant, true)", got, ok)
	}

	// The shape that produced the bogus header: an external constant, with no
	// node to trace a parameter through.
	external := metadata.NewCallArgument(m)
	external.SetKind(metadata.KindSelector)
	base := metadata.NewCallArgument(m)
	base.SetKind(metadata.KindIdent)
	base.SetName("echo")
	base.SetPkg("github.com/labstack/echo/v4")
	sel := metadata.NewCallArgument(m)
	sel.SetKind(metadata.KindIdent)
	sel.SetName("HeaderXRequestID")
	external.X = base
	external.Sel = sel
	if got, ok := p.paramWireName(external, nil); ok {
		t.Errorf("external constant produced the name %q; want no name", got)
	}

	if _, ok := p.paramWireName(nil, nil); ok {
		t.Error("nil argument produced a name")
	}
}

// TestConstantValueRejectsLoopWrites exercises live metadata through value resolution.
func TestConstantValueRejectsLoopWrites(t *testing.T) {
	for _, tc := range []struct {
		name, declaration, body string
		known                   bool
	}{
		{"range key", `var value = "X-A"`, `for value = range map[string]int{} {}`, false},
		{"range value", `var value = "X-A"`, `for _, value = range []string{} {}`, false},
		{"increment", `var value = 7`, `value++`, false},
		{"decrement", `var value = 7`, `value--`, false},
		{"closure", `var value = 7`, `f := func(){value++}; f()`, false},
		{"shadowed range", `var value = "X-A"`, `for value := range map[string]int{} { _ = value }`, true},
		{"shadowed increment", `var value = "X-A"`, `value := 0; value++`, true},
		{"unchanged", `var value = "X-A"`, ``, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "main.go", "package p\n"+tc.declaration+"\nfunc mutate(){"+tc.body+"}", 0)
			if err != nil {
				t.Fatal(err)
			}
			info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
			if _, err := (&types.Config{}).Check("example.com/p", fset, []*ast.File{file}, info); err != nil {
				t.Fatal(err)
			}
			m := metadata.GenerateMetadata(map[string]map[string]*ast.File{"example.com/p": {"main.go": file}}, map[*ast.File]*types.Info{file: info}, map[string]string{"main.go": "example.com/p"}, fset)
			arg := metadata.NewCallArgument(m)
			arg.SetKind(metadata.KindIdent)
			arg.SetName("value")
			arg.SetPkg("example.com/p")
			got, known := NewContextProvider(m).ConstantValue(arg)
			if known != tc.known {
				t.Errorf("ConstantValue=%q,%v; known want %v", got, known, tc.known)
			}
			if known && got != "X-A" {
				t.Errorf("known value=%q", got)
			}
		})
	}
}
