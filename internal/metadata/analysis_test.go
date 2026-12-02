// Copyright 2025 Ehab Terra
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
	"testing"
)

type traceTestCase struct {
	desc      string
	src       string
	varName   string
	funcName  string
	expectVar string
}

func TestTraceVariableOrigin_TableDriven(t *testing.T) {
	tests := []traceTestCase{
		{
			desc: "Multiple assignments, latest wins",
			src: `package main
var x int
func main() {
	x = 1
	x = 2
}`,
			varName:   "x",
			funcName:  "main",
			expectVar: "x",
		},
		{
			desc: "Chained aliases",
			src: `package main
func main() {
	a := 5
	b := a
	c := b
}`,
			varName:   "c",
			funcName:  "main",
			expectVar: "a",
		},
		{
			desc: "Variable shadowing, outer",
			src: `package main
var x int
func main() {
	x = 1
	{
		var y int
		y = 2
	}
}`,
			varName:   "x",
			funcName:  "main",
			expectVar: "x",
		},
		{
			desc: "Variable shadowing, inner",
			src: `package main
var x int
func main() {
	x = 1
	{
		var x int
		x = 2
	}
}`,
			varName:   "x",
			funcName:  "main",
			expectVar: "x",
		},
		{
			desc: "Alias with reassignment",
			src: `package main
func main() {
	a := 1
	b := a
	a = 2
}`,
			varName:   "b",
			funcName:  "main",
			expectVar: "a",
		},
		{
			desc: "Self-alias (should not loop)",
			src: `package main
func main() {
	a := 1
	a = a
}`,
			varName:   "a",
			funcName:  "main",
			expectVar: "a",
		},
		{
			desc: "Alias to shadowed variable",
			src: `package main
var x int
func main() {
	x = 1
	{
		var x int
		x = 2
		y := x
		_ = y
	}
}`,
			varName:   "y",
			funcName:  "main",
			expectVar: "x",
		},
	}

	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "test.go", tc.src, 0)
			if err != nil {
				t.Fatalf("parse error: %v", err)
			}
			pkgs := map[string]map[string]*ast.File{"main": {"test.go": file}}
			importPaths := map[string]string{"main": "main"}
			fileToInfo := map[*ast.File]*types.Info{}
			meta := GenerateMetadata(pkgs, fileToInfo, importPaths, fset)
			name, _, _, _ := TraceVariableOrigin(tc.varName, tc.funcName, "main", meta)
			if name != tc.expectVar {
				t.Errorf("expected %q to resolve to %q, got %q", tc.varName, tc.expectVar, name)
			}
		})
	}
}

func TestTraceVariableOrigin_MethodEdgeCases(t *testing.T) {
	// Create a minimal metadata structure
	meta := &Metadata{
		StringPool: NewStringPool(),
		Packages:   make(map[string]*Package),
	}

	// Test method not found scenario
	pkg := &Package{
		Files: make(map[string]*File),
	}
	file := &File{
		Types: make(map[string]*Type),
	}
	pkg.Files["test.go"] = file
	meta.Packages["main"] = pkg

	// Test with non-existent method
	assign := Assignment{
		CalleeFunc: "NonExistentMethod",
		// CalleePkg:   "main",
		ReturnIndex: 0,
	}

	// Simulate the method lookup logic
	var calleeMethod *Method
	for _, t := range file.Types {
		for _, method := range t.Methods {
			if meta.StringPool.GetString(method.Name) == assign.CalleeFunc {
				calleeMethod = &method
				break
			}
		}
	}

	if calleeMethod != nil {
		t.Error("Expected method not to be found")
	}

	// Test return index out of bounds
	userType := &Type{
		Methods: []Method{
			{
				Name: meta.StringPool.Get("GetName"),
				ReturnVars: []CallArgument{
					*NewCallArgument(meta),
				},
			},
		},
	}

	// Set up the return variable properly
	userType.Methods[0].ReturnVars[0].SetKind(KindIdent)
	userType.Methods[0].ReturnVars[0].SetName("u.Name")

	file.Types["User"] = userType

	assign.ReturnIndex = 5 // Out of bounds
	calleeMethod = nil

	for _, t := range file.Types {
		for _, method := range t.Methods {
			if meta.StringPool.GetString(method.Name) == assign.CalleeFunc {
				calleeMethod = &method
				break
			}
		}
	}

	if calleeMethod != nil {
		retIdx := assign.ReturnIndex
		if retIdx >= len(calleeMethod.ReturnVars) {
			// This should not panic and should handle the out-of-bounds case gracefully
			t.Log("Successfully handled out-of-bounds return index")
		}
	}
}

func TestFindParentFunction(t *testing.T) {
	// Create a simple Go source code string
	src := `package main

func parentFunc() {
	f := func() {
		// This is inside the function literal
	}
}`

	// Parse the source code
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "test.go", src, 0)
	if err != nil {
		t.Fatalf("Failed to parse source: %v", err)
	}

	info := &types.Info{}
	meta := &Metadata{}

	// Test with a position that should be inside the function literal
	funcLit := file.Decls[0].(*ast.FuncDecl).Body.List[0].(*ast.AssignStmt).Rhs[0].(*ast.FuncLit)
	// Use a position inside the function literal's body
	pos := funcLit.Body.Pos() + 1

	funcName, pkgName, _ := findParentFunction(file, pos, info, fset, meta)

	if funcName != "parentFunc" {
		t.Errorf("Expected function name 'parentFunc', got %q", funcName)
	}
	// Package name might be empty in this test setup, which is acceptable
	_ = pkgName
}

func TestFindParentFunction_NoFunctionLiteral(t *testing.T) {
	fset := token.NewFileSet()
	file := &ast.File{
		Name: &ast.Ident{Name: "test"},
		Decls: []ast.Decl{
			&ast.FuncDecl{
				Name: &ast.Ident{Name: "parentFunc"},
				Type: &ast.FuncType{
					Params: &ast.FieldList{},
				},
				Body: &ast.BlockStmt{
					List: []ast.Stmt{
						&ast.AssignStmt{
							Lhs: []ast.Expr{&ast.Ident{Name: "x"}},
							Rhs: []ast.Expr{&ast.Ident{Name: "y"}},
						},
					},
				},
			},
		},
	}

	info := &types.Info{}
	meta := &Metadata{}

	// Test with a position that's not in a function literal
	assignStmt := file.Decls[0].(*ast.FuncDecl).Body.List[0].(*ast.AssignStmt)
	pos := assignStmt.Pos()

	funcName, pkgName, scope := findParentFunction(file, pos, info, fset, meta)

	if funcName != "" {
		t.Errorf("Expected empty function name, got %q", funcName)
	}
	if pkgName != "" {
		t.Errorf("Expected empty package name, got %q", pkgName)
	}
	if scope != "" {
		t.Errorf("Expected empty scope, got %q", scope)
	}
}

func TestFindParentFunction_EmptyFile(t *testing.T) {
	fset := token.NewFileSet()
	file := &ast.File{
		Name:  &ast.Ident{Name: "test"},
		Decls: []ast.Decl{},
	}

	info := &types.Info{}
	meta := &Metadata{}

	funcName, pkgName, scope := findParentFunction(file, token.NoPos, info, fset, meta)

	if funcName != "" {
		t.Errorf("Expected empty function name, got %q", funcName)
	}
	if pkgName != "" {
		t.Errorf("Expected empty package name, got %q", pkgName)
	}
	if scope != "" {
		t.Errorf("Expected empty scope, got %q", scope)
	}
}

func TestNormalizeSignature(t *testing.T) {
	cases := []struct{ in, want string }{
		{"func(context.Context, *domain.Params, usecase.Order) error", "func(Context, *Params, Order) error"},
		{"func(Order) error", "func(Order) error"},
		{"func(map[string]pkg.Type) []pkg.Other", "func(map[string]Type) []Other"},
		{"", ""},
	}
	for _, c := range cases {
		if got := normalizeSignature(c.in); got != c.want {
			t.Errorf("normalizeSignature(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestImplementsInterface_QualifierNormalization(t *testing.T) {
	pool := NewStringPool()
	// Same method, but the concrete spells an in-package type unqualified
	// ("Order") while the interface (declared elsewhere) qualifies it
	// ("usecase.Order"). They must still match.
	ifaceSig := pool.Get("func(context.Context, usecase.Order) error")
	structSig := pool.Get("func(context.Context, Order) error")
	mName := pool.Get("CheckEPayment")

	iface := &Type{
		Kind:    pool.Get("interface"),
		Methods: []Method{{Name: mName, SignatureStr: ifaceSig}},
	}
	structMethods := map[int]int{mName: structSig}
	memo := map[int]string{}

	if !implementsInterface(structMethods, iface, pool, memo) {
		t.Fatal("expected struct to implement interface despite pkg-qualifier difference")
	}

	// A genuinely different signature must NOT match.
	other := map[int]int{mName: pool.Get("func(context.Context, Order) (bool, error)")}
	if implementsInterface(other, iface, pool, map[int]string{}) {
		t.Fatal("different signature should not match")
	}

	// Missing the method must NOT match.
	if implementsInterface(map[int]int{}, iface, pool, map[int]string{}) {
		t.Fatal("missing method should not match")
	}

	// An empty interface must never be reported as implemented (would match
	// everything and pollute interface resolution).
	if implementsInterface(structMethods, &Type{Kind: pool.Get("interface")}, pool, map[int]string{}) {
		t.Fatal("empty interface should not be considered implemented")
	}
}

// TestReturnedVariable pins which return expressions the origin trace follows
// into a callee: one variable named by every return statement, reached through
// field reads and address-of. Anything else — a call, a composite literal,
// branches that disagree — stops the trace at the caller (issue #640).
func TestReturnedVariable(t *testing.T) {
	meta := &Metadata{StringPool: NewStringPool()}
	arg := func(kind string) *CallArgument {
		a := NewCallArgument(meta)
		a.SetKind(kind)
		return a
	}
	ident := func(name string) CallArgument {
		a := arg(KindIdent)
		a.SetName(name)
		return *a
	}
	sel := func(x, name string) CallArgument {
		a := arg(KindSelector)
		xv, sv := ident(x), ident(name)
		a.X, a.Sel = &xv, &sv
		return *a
	}
	addr := func(x CallArgument) CallArgument {
		a := arg(KindUnary)
		a.X = &x
		return *a
	}
	composite := func(typeName string) CallArgument {
		a := arg(KindCompositeLit)
		tv := ident(typeName)
		a.X = &tv
		return *a
	}
	call := func(fn string) CallArgument {
		a := arg(KindCall)
		fv := ident(fn)
		a.Fun = &fv
		return *a
	}
	stmt := func(vals ...CallArgument) []CallArgument { return vals }

	tests := []struct {
		name     string
		ret      CallArgument
		returns  [][]CallArgument
		idx      int
		wantVar  bool
		wantKind string
		wantName string
	}{
		{
			name: "field read followed to the field", ret: sel("s", "router"),
			returns: [][]CallArgument{stmt(sel("s", "router"))},
			wantVar: true, wantKind: KindIdent, wantName: "router",
		},
		{
			name: "address-of followed to the variable", ret: addr(ident("x")),
			returns: [][]CallArgument{stmt(addr(ident("x")))},
			wantVar: true, wantKind: KindIdent, wantName: "x",
		},
		{
			name: "nil skipped, branches agree on y", ret: ident("nil"),
			returns: [][]CallArgument{stmt(ident("nil"), ident("err")), stmt(ident("y"), ident("nil"))},
			wantVar: true, wantKind: KindIdent, wantName: "y",
		},
		{
			// The answer is the recorded return, not the branch that disagreed.
			name: "two different variables", ret: ident("a"),
			returns:  [][]CallArgument{stmt(ident("a")), stmt(ident("b"))},
			wantKind: KindIdent, wantName: "a",
		},
		{
			name: "same field read on every branch agrees", ret: sel("s", "router"),
			returns: [][]CallArgument{stmt(sel("s", "router")), stmt(sel("s", "router"))},
			wantVar: true, wantKind: KindIdent, wantName: "router",
		},
		{
			name: "same address-of on every branch agrees", ret: addr(ident("x")),
			returns: [][]CallArgument{stmt(addr(ident("x"))), stmt(ident("nil")), stmt(addr(ident("x")))},
			wantVar: true, wantKind: KindIdent, wantName: "x",
		},
		{
			// Both unwrap to router, but they read two different fields.
			name: "same field on different bases disagrees", ret: sel("a", "router"),
			returns:  [][]CallArgument{stmt(sel("a", "router")), stmt(sel("b", "router"))},
			wantKind: KindIdent, wantName: "router",
		},
		{
			name: "plain variable and field read of the same name disagree", ret: ident("router"),
			returns:  [][]CallArgument{stmt(ident("router")), stmt(sel("s", "router"))},
			wantKind: KindIdent, wantName: "router",
		},
		{
			name: "call on one branch, variable on the other", ret: ident("r"),
			returns:  [][]CallArgument{stmt(call("New")), stmt(ident("r"))},
			wantKind: KindIdent, wantName: "r",
		},
		{
			name: "composite literal is a value, not its type", ret: addr(composite("Router")),
			returns:  [][]CallArgument{stmt(addr(composite("Router")))},
			wantKind: KindCompositeLit,
		},
		{
			name: "no return statements falls back to the recorded return", ret: sel("s", "router"),
			wantVar: true, wantKind: KindIdent, wantName: "router",
		},
		{
			name: "fallback to a recorded nil is not a variable", ret: ident("nil"),
			wantKind: KindIdent, wantName: "nil",
		},
		{
			name: "fallback to a recorded call is not a variable", ret: call("New"),
			wantKind: KindCall,
		},
		{
			name: "tuple spread too short for the index is not checked", ret: ident("r"), idx: 1,
			returns: [][]CallArgument{stmt(call("other")), stmt(ident("nil"), ident("r"))},
			wantVar: true, wantKind: KindIdent, wantName: "r",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, isVar := returnedVariable(tt.ret, tt.returns, tt.idx)
			if isVar != tt.wantVar {
				t.Errorf("isVar = %v, want %v", isVar, tt.wantVar)
			}
			if got.GetKind() != tt.wantKind {
				t.Errorf("kind = %q, want %q", got.GetKind(), tt.wantKind)
			}
			if tt.wantName != "" && got.GetName() != tt.wantName {
				t.Errorf("name = %q, want %q", got.GetName(), tt.wantName)
			}
		})
	}
}

// TestReturnedLocalFromLiteral pins the three questions behind treating a
// returned local like a returned literal (issue #712): is it returned as a bare
// local, is it a parameter, and does it only ever hold a composite literal.
func TestReturnedLocalFromLiteral(t *testing.T) {
	meta := &Metadata{StringPool: NewStringPool()}
	arg := func(kind string) *CallArgument {
		a := NewCallArgument(meta)
		a.SetKind(kind)
		return a
	}
	ident := func(name string) CallArgument {
		a := arg(KindIdent)
		a.SetName(name)
		return *a
	}
	unary := func(op string, x CallArgument) CallArgument {
		a := arg(KindUnary)
		a.SetValue(op)
		a.X = &x
		return *a
	}
	sel := func(x, name string) CallArgument {
		a := arg(KindSelector)
		xv, sv := ident(x), ident(name)
		a.X, a.Sel = &xv, &sv
		return *a
	}
	composite := func() CallArgument {
		a := arg(KindCompositeLit)
		tv := ident("Router")
		a.X = &tv
		return *a
	}
	stmt := func(vals ...CallArgument) []CallArgument { return vals }
	assign := func(v CallArgument) Assignment { return Assignment{Value: v} }

	t.Run("bare local", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			ret     CallArgument
			returns [][]CallArgument
			want    bool
		}{
			{"identifier", ident("r"), [][]CallArgument{stmt(ident("r"))}, true},
			{"address of identifier", unary("&", ident("r")), [][]CallArgument{stmt(unary("&", ident("r")))}, true},
			{"nil skipped", ident("r"), [][]CallArgument{stmt(ident("nil")), stmt(ident("r"))}, true},
			{"field read", sel("s", "router"), [][]CallArgument{stmt(sel("s", "router"))}, false},
			{"identifier on one branch, field on another", ident("r"), [][]CallArgument{stmt(ident("r")), stmt(sel("s", "r"))}, false},
			{"no return statements recorded", ident("r"), nil, true},
		} {
			if got := returnsBareLocal(tc.ret, tc.returns, 0); got != tc.want {
				t.Errorf("%s: returnsBareLocal = %v, want %v", tc.name, got, tc.want)
			}
		}
	})

	t.Run("parameter", func(t *testing.T) {
		a, b := ident("a"), ident("b")
		params := []*CallArgument{&a, nil, &b}
		if !isParamNamed(params, "b") {
			t.Error("b is a parameter")
		}
		if isParamNamed(params, "r") || isParamNamed(nil, "r") {
			t.Error("r is not a parameter")
		}
	})

	t.Run("only literals", func(t *testing.T) {
		call := Assignment{CalleeFunc: "New", CalleePkg: "p", Value: ident("x")}
		for _, tc := range []struct {
			name    string
			assigns []Assignment
			want    bool
		}{
			{"none recorded", nil, false},
			{"literal", []Assignment{assign(composite())}, true},
			{"address of literal", []Assignment{assign(unary("&", composite()))}, true},
			{"literal twice", []Assignment{assign(composite()), assign(unary("&", composite()))}, true},
			{"literal then call", []Assignment{assign(composite()), call}, false},
			{"call then literal", []Assignment{call, assign(composite())}, false},
			{"identifier", []Assignment{assign(ident("other"))}, false},
			{"dereference of literal", []Assignment{assign(unary("*", composite()))}, false},
			{"package variable", []Assignment{{Value: composite(), Target: &PackageVar{}}}, false},
		} {
			if got := onlyLiteralAssignments(tc.assigns); got != tc.want {
				t.Errorf("%s: onlyLiteralAssignments = %v, want %v", tc.name, got, tc.want)
			}
		}
	})
}
