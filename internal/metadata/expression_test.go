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

	"github.com/stretchr/testify/assert"
)

// TestHandleCallExpr_CapturesReturnType pins the fix for the
// err.Error() / generic-call-as-body-arg bug: handleCallExpr must set
// the CallArgument's Type field to the call's *return* type (from
// types.Info.TypeOf(callExpr)) so that downstream body-type derivation
// can use the actual returned type instead of stringifying the call
// (which produced unresolvable names like "error.Error").
func TestHandleCallExpr_CapturesReturnType(t *testing.T) {
	fset := token.NewFileSet()
	meta := &Metadata{StringPool: NewStringPool()}

	// Build an info whose Types map answers `info.TypeOf(callExpr)`
	// with a concrete return type, the way the type checker would.
	stringType := types.Typ[types.String]
	callExpr := &ast.CallExpr{
		Fun: &ast.SelectorExpr{
			X:   &ast.Ident{Name: "err"},
			Sel: &ast.Ident{Name: "Error"},
		},
	}
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{
			callExpr: {Type: stringType},
		},
	}

	arg := handleCallExpr(callExpr, info, "pkg", fset, meta)
	assert.NotNil(t, arg)
	assert.Equal(t, KindCall, arg.GetKind())
	assert.Equal(t, "string", arg.GetType(),
		"call argument must carry the call's return type")
}

// TestHandleCallExpr_SkipsTupleReturn confirms that handleCallExpr
// does NOT collapse a multi-return call (types.Tuple) to a single
// type string — using just one element would silently drop info.
// The arg.Type stays empty and downstream falls back to the
// stringified form.
func TestHandleCallExpr_SkipsTupleReturn(t *testing.T) {
	fset := token.NewFileSet()
	meta := &Metadata{StringPool: NewStringPool()}

	callExpr := &ast.CallExpr{
		Fun: &ast.Ident{Name: "split"},
	}
	tuple := types.NewTuple(
		types.NewVar(token.NoPos, nil, "", types.Typ[types.String]),
		types.NewVar(token.NoPos, nil, "", types.Universe.Lookup("error").Type()),
	)
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{
			callExpr: {Type: tuple},
		},
	}

	arg := handleCallExpr(callExpr, info, "pkg", fset, meta)
	assert.NotNil(t, arg)
	assert.Equal(t, KindCall, arg.GetKind())
	assert.Empty(t, arg.GetType(),
		"tuple-returning calls must not collapse to a single Type")
}

// TestExprToCallArgument_FuncLitCallWithoutTypesInfo pins that a syntax-only
// caller (no go/types info) can convert an immediately-invoked function
// literal without panicking when parameter binding is skipped.
func TestExprToCallArgument_FuncLitCallWithoutTypesInfo(t *testing.T) {
	fset := token.NewFileSet()
	meta := &Metadata{StringPool: NewStringPool()}
	call, err := parser.ParseExprFrom(fset, "expr.go", "func() {}()", 0)
	if err != nil {
		t.Fatalf("ParseExprFrom: %v", err)
	}

	arg := ExprToCallArgument(call, nil, "pkg", fset, meta)
	assert.NotNil(t, arg)
	assert.Equal(t, KindCall, arg.GetKind())
}

func TestHandleIndexListExpr(t *testing.T) {
	fset := token.NewFileSet()
	info := &types.Info{}
	meta := &Metadata{}

	// Create an index list expression: x[1, 2, 3]
	indexListExpr := &ast.IndexListExpr{
		X: &ast.Ident{Name: "x"},
		Indices: []ast.Expr{
			&ast.BasicLit{Kind: token.INT, Value: "1"},
			&ast.BasicLit{Kind: token.INT, Value: "2"},
			&ast.BasicLit{Kind: token.INT, Value: "3"},
		},
	}

	result := handleIndexListExpr(indexListExpr, info, "", fset, meta)
	assert.NotNil(t, result)
}

// TestExprToCallArgument_DropsParens pins issue #884: parentheses record the
// value inside them, never a KindParen wrapper, so every consumer sees the
// same argument the bare form produces.
func TestExprToCallArgument_DropsParens(t *testing.T) {
	fset := token.NewFileSet()
	info := &types.Info{}
	meta := &Metadata{StringPool: NewStringPool()}

	lit := &ast.BasicLit{Kind: token.STRING, Value: `"/items"`}
	paren := &ast.ParenExpr{X: lit}
	result := ExprToCallArgument(paren, info, "", fset, meta)
	assert.Equal(t, KindLiteral, result.GetKind())
	assert.Equal(t, `"/items"`, result.GetValue())

	// Nested parentheses unwrap to the same inner value.
	nested := &ast.ParenExpr{X: &ast.ParenExpr{X: &ast.ParenExpr{X: lit}}}
	result = ExprToCallArgument(nested, info, "", fset, meta)
	assert.Equal(t, KindLiteral, result.GetKind())
	assert.Equal(t, `"/items"`, result.GetValue())

	ident := ExprToCallArgument(&ast.ParenExpr{X: &ast.Ident{Name: "h"}}, info, "", fset, meta)
	assert.Equal(t, KindIdent, ident.GetKind())
	assert.Equal(t, "h", ident.GetName())
}

// TestCallArgToString_PreservesGrouping ensures that dropping *ast.ParenExpr in
// ExprToCallArgument still renders grouped binary and unary expressions with
// their original precedence and associativity.
func TestCallArgToString_PreservesGrouping(t *testing.T) {
	fset := token.NewFileSet()
	info := &types.Info{}
	meta := &Metadata{StringPool: NewStringPool()}

	intLit := func(v string) *ast.BasicLit { return &ast.BasicLit{Kind: token.INT, Value: v} }
	bin := func(x ast.Expr, op token.Token, y ast.Expr) *ast.BinaryExpr {
		return &ast.BinaryExpr{X: x, Op: op, Y: y}
	}
	paren := func(x ast.Expr) *ast.ParenExpr { return &ast.ParenExpr{X: x} }
	unary := func(op token.Token, x ast.Expr) *ast.UnaryExpr { return &ast.UnaryExpr{Op: op, X: x} }

	for _, tc := range []struct {
		name string
		expr ast.Expr
		want string
	}{
		{"left lower precedence", bin(paren(bin(intLit("1"), token.ADD, intLit("2"))), token.MUL, intLit("3")), "(1 + 2) * 3"},
		{"right lower precedence", bin(intLit("3"), token.MUL, paren(bin(intLit("1"), token.ADD, intLit("2")))), "3 * (1 + 2)"},
		{"right equal precedence", bin(intLit("1"), token.SUB, paren(bin(intLit("2"), token.SUB, intLit("3")))), "1 - (2 - 3)"},
		{"left associative flat", bin(bin(intLit("1"), token.SUB, intLit("2")), token.SUB, intLit("3")), "1 - 2 - 3"},
		{"higher precedence right", bin(intLit("1"), token.ADD, bin(intLit("2"), token.MUL, intLit("3"))), "1 + 2 * 3"},
		{"unary over binary", unary(token.SUB, paren(bin(intLit("1"), token.ADD, intLit("2")))), "-(1 + 2)"},
		{"logical not over and", unary(token.NOT, paren(bin(&ast.Ident{Name: "a"}, token.LAND, &ast.Ident{Name: "b"}))), "!(a && b)"},
		{"logical or under and", bin(paren(bin(&ast.Ident{Name: "a"}, token.LOR, &ast.Ident{Name: "b"})), token.LAND, &ast.Ident{Name: "c"}), "(a || b) && c"},
		{"comparison under and", bin(bin(&ast.Ident{Name: "a"}, token.EQL, &ast.Ident{Name: "b"}), token.LAND, &ast.Ident{Name: "c"}), "a == b && c"},
		{"double unary minus", unary(token.SUB, paren(unary(token.SUB, &ast.Ident{Name: "x"}))), "-(-x)"},
		{"distinct nested unary", unary(token.NOT, unary(token.SUB, &ast.Ident{Name: "x"})), "!-x"},
		{"binary index base", &ast.IndexExpr{X: paren(bin(&ast.BasicLit{Kind: token.STRING, Value: `"ab"`}, token.ADD, &ast.BasicLit{Kind: token.STRING, Value: `"cd"`})), Index: intLit("0")}, "(ab + cd)[0]"},
		{"star slice base", &ast.SliceExpr{X: paren(&ast.StarExpr{X: &ast.Ident{Name: "p"}}), Low: intLit("1"), High: intLit("3")}, "(*p)[1:3]"},
		{"star call base", &ast.CallExpr{Fun: paren(&ast.StarExpr{X: &ast.Ident{Name: "f"}})}, "(*f)()"},
		{"star type assert base", &ast.TypeAssertExpr{X: paren(&ast.StarExpr{X: &ast.Ident{Name: "v"}}), Type: &ast.Ident{Name: "string"}}, "(*v).(string)"},
		{"star index list base", &ast.IndexListExpr{X: paren(&ast.StarExpr{X: &ast.Ident{Name: "g"}}), Indices: []ast.Expr{&ast.Ident{Name: "int"}, &ast.Ident{Name: "string"}}}, "(*g)[int, string]"},
		{"unary index base", &ast.IndexExpr{X: paren(unary(token.AND, &ast.Ident{Name: "s"})), Index: intLit("0")}, "(&s)[0]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			arg := ExprToCallArgument(tc.expr, info, "", fset, meta)
			assert.Equal(t, tc.want, CallArgToString(arg))
		})
	}

	assert.False(t, binaryOperandNeedsParens("+", nil, false))
	assert.False(t, unaryOperandNeedsParens("-", nil))
	assert.False(t, postfixOperandNeedsParens(nil))
	unknownBin := NewCallArgument(meta)
	unknownBin.SetKind(KindBinary)
	unknownBin.SetValue("?")
	assert.False(t, binaryOperandNeedsParens("+", unknownBin, true))
}

func TestHandleSliceExpr(t *testing.T) {
	fset := token.NewFileSet()
	info := &types.Info{}
	meta := &Metadata{}

	// Create a slice expression: x[1:3]
	sliceExpr := &ast.SliceExpr{
		X:    &ast.Ident{Name: "x"},
		Low:  &ast.BasicLit{Kind: token.INT, Value: "1"},
		High: &ast.BasicLit{Kind: token.INT, Value: "3"},
	}

	result := handleSliceExpr(sliceExpr, info, "", fset, meta)
	assert.NotNil(t, result)
}

func TestHandleTypeAssertExpr(t *testing.T) {
	fset := token.NewFileSet()
	info := &types.Info{}
	meta := &Metadata{}

	// Create a type assertion: x.(string)
	typeAssertExpr := &ast.TypeAssertExpr{
		X:    &ast.Ident{Name: "x"},
		Type: &ast.Ident{Name: "string"},
	}

	result := handleTypeAssertExpr(typeAssertExpr, info, "", fset, meta)
	assert.NotNil(t, result)
}

func TestHandleChanType(t *testing.T) {
	fset := token.NewFileSet()
	info := &types.Info{}
	meta := &Metadata{}

	// Create a channel type: chan int
	chanType := &ast.ChanType{
		Dir:   ast.SEND | ast.RECV,
		Value: &ast.Ident{Name: "int"},
	}

	result := handleChanType(chanType, info, "", fset, meta)
	assert.NotNil(t, result)
}

func TestHandleStructType(t *testing.T) {
	fset := token.NewFileSet()
	info := &types.Info{}
	meta := &Metadata{}

	// Create a struct type
	structType := &ast.StructType{
		Fields: &ast.FieldList{
			List: []*ast.Field{
				{
					Names: []*ast.Ident{{Name: "Name"}},
					Type:  &ast.Ident{Name: "string"},
				},
				{
					Names: []*ast.Ident{{Name: "Age"}},
					Type:  &ast.Ident{Name: "int"},
				},
			},
		},
	}

	result := handleStructType(structType, info, "", fset, meta)
	assert.NotNil(t, result)
}

func TestHandleInterfaceType(t *testing.T) {
	meta := &Metadata{}

	// Create an interface type
	interfaceType := &ast.InterfaceType{
		Methods: &ast.FieldList{
			List: []*ast.Field{
				{
					Names: []*ast.Ident{{Name: "String"}},
					Type: &ast.FuncType{
						Params: &ast.FieldList{},
						Results: &ast.FieldList{
							List: []*ast.Field{
								{Type: &ast.Ident{Name: "string"}},
							},
						},
					},
				},
			},
		},
	}

	result := handleInterfaceType(interfaceType, meta)
	assert.NotNil(t, result)
}

func TestHandleEllipsis(t *testing.T) {
	fset := token.NewFileSet()
	info := &types.Info{}
	meta := &Metadata{}

	// Create an ellipsis: ...
	ellipsis := &ast.Ellipsis{
		Elt: &ast.Ident{Name: "int"},
	}

	result := handleEllipsis(ellipsis, info, "", fset, meta)
	assert.NotNil(t, result)
}

func TestExprToString(t *testing.T) {

	// Test with a simple identifier
	ident := &ast.Ident{Name: "testVar"}
	result := ExprToString(ident)
	assert.Contains(t, result, "testVar") // The function returns the full AST representation

	// Test with nil
	result = ExprToString(nil)
	assert.Equal(t, "", result)
}

// TestHandleBinaryExpr_RecordsResultType pins issue #661: a binary
// expression's CallArgument carries the result type go/types computed for it,
// so a body written as `"bad path "+p` is a string the same way `"nope"` is.
// The source is type-checked for real so each case asserts what go/types
// records, not what a rule would infer: a constant sum converted by its use
// takes the converted type, one that stays constant stays untyped, and a
// comparison or arithmetic is its own type, never its operands'.
func TestHandleBinaryExpr_RecordsResultType(t *testing.T) {
	const src = `package p

func sink(s string) {}
func any1(v any)    {}

const joined = "a" + "b"

func f(p string, n int) {
	sink("bad path " + p)
	sink("a: " + (p + "b"))
	sink("x" + "y")
	any1(p == "/x")
	any1(n * 2)
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{},
		Defs:  map[*ast.Ident]types.Object{},
		Uses:  map[*ast.Ident]types.Object{},
	}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	meta := &Metadata{StringPool: NewStringPool()}

	got := map[string]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		if e, ok := n.(*ast.BinaryExpr); ok {
			arg := ExprToCallArgument(e, info, "p", fset, meta)
			assert.Equal(t, KindBinary, arg.GetKind())
			assert.Equal(t, e.Op.String(), arg.GetValue(), "the operator stays the node's value")
			got[types.ExprString(e)] = arg.GetType()
		}
		return true
	})

	assert.Equal(t, map[string]string{
		`"a" + "b"`:         "untyped string", // a constant declaration keeps it untyped
		`"bad path " + p`:   "string",
		`"a: " + (p + "b")`: "string",
		`p + "b"`:           "string",
		`"x" + "y"`:         "string", // converted by the string parameter it is passed to
		`p == "/x"`:         "bool",
		`n * 2`:             "int",
	}, got)
}

// TestHandleBinaryExpr_NoInfoNoType guards the nil-info path: without type
// information there is no fact to record, and the node is otherwise intact.
func TestHandleBinaryExpr_NoInfoNoType(t *testing.T) {
	e := &ast.BinaryExpr{X: &ast.Ident{Name: "a"}, Op: token.ADD, Y: &ast.Ident{Name: "b"}}
	arg := handleBinaryExpr(e, nil, "p", token.NewFileSet(), &Metadata{StringPool: NewStringPool()})
	assert.Equal(t, KindBinary, arg.GetKind())
	assert.Equal(t, "+", arg.GetValue())
	assert.Empty(t, arg.GetType())
}

// TestHandleCompositeLit_RecordsNamedType pins issue #783: a literal of a NAMED
// type records the type go/types proved for it, so a value written as a literal
// (`mux.Handle("/x", health{})`) carries its type exactly as a variable holding
// it does. Unnamed map and slice literals stay described by their type
// expression, and an inline anonymous struct keeps its synthetic key. A literal
// of an alias (`type alias = health`) records the target: the alias declares no
// methods of its own, so `alias{}` must resolve health's ServeHTTP.
func TestHandleCompositeLit_RecordsNamedType(t *testing.T) {
	const src = `package p

type health struct{}
type alias = health
type list []int

func sink(v any) {}

func f() {
	sink(health{})
	sink(alias{})
	sink(list{})
	sink(map[string]int{})
	sink([]int{})
	sink(&health{})
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{},
		Defs:  map[*ast.Ident]types.Object{},
		Uses:  map[*ast.Ident]types.Object{},
	}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	meta := &Metadata{StringPool: NewStringPool()}

	got := map[string]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		if e, ok := n.(*ast.CompositeLit); ok {
			arg := ExprToCallArgument(e, info, "p", fset, meta)
			assert.Equal(t, KindCompositeLit, arg.GetKind())
			got[types.ExprString(e)] = arg.GetType()
		}
		return true
	})

	assert.Equal(t, map[string]string{
		`health{}`:         "p.health",
		`alias{}`:          "p.health", // an alias is its target: the methods live there
		`list{}`:           "p.list",
		`map[string]int{}`: "",
		`[]int{}`:          "",
	}, got)

	// Without type information there is no fact to record.
	lit := &ast.CompositeLit{Type: &ast.Ident{Name: "health"}}
	assert.Empty(t, handleCompositeLit(lit, nil, "p", fset, meta).GetType())
}

func TestHandleCompositeLit_RecordsElidedElementTypes(t *testing.T) {
	const src = `package p

type Item struct{}

var _ = [][2]*Item{1: {0: {}}}
var _ = []Item{{}}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	meta := &Metadata{StringPool: NewStringPool()}

	var got []string
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if ok && lit.Type == nil {
			arg := ExprToCallArgument(lit, info, "p", fset, meta)
			assert.Equal(t, KindCompositeLit, arg.GetKind())
			assert.Equal(t, arg.GetType(), arg.X.GetRaw())
			got = append(got, arg.GetType())
		}
		return true
	})
	assert.Equal(t, []string{"[2]*p.Item", "*p.Item", "p.Item"}, got)

	arg := handleCompositeLit(&ast.CompositeLit{}, nil, "p", fset, meta)
	assert.Empty(t, arg.GetType())
	assert.Empty(t, arg.X.GetRaw())
}
