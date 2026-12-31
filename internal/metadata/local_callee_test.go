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

// TestRecordLocalCallees checks which function each call through a variable is
// pinned to. Every body calls the variable under test with a number, `f(1)`;
// want lists what those calls run, in source order, "-" for a call left alone.
func TestRecordLocalCallees(t *testing.T) {
	const decls = `package p
type S struct{ fn func(int); in *S }
func (S) M(int) {}
func mk() S { return S{} }
type I interface{ M(int) }
func A(int) {}
func B(int) {}
var pkgVar = A
var c bool
func set(*func(int)) {}
func run(func()) {}
func test(param func(int), s S, i I) {
`
	for _, tc := range []struct{ name, body, want string }{
		{"straight line", `f := A; f(1); f = B; f(1)`, "A B"},
		{"var then assign, parenthesised", `var f func(int); f = A; (f)(1)`, "A"},
		{"declared without a value", `var f func(int); f(1)`, "-"},
		{"copy taken before a reassignment", `f := A; g := f; f = B; g(1); f(1)`, "A B"},
		{"swap", `f, g := A, B; f, g = g, f; f(1); g(1)`, "B A"},
		{"shadows a declared function", `A := B; A(1)`, "B"},
		{"call in a branch", `f := A; if c { f(1) }`, "A"},
		{"write in a branch", `f := A; f(1); if c { f = B; f(1) }; f(1)`, "A B A|B"},
		{"write on both branches", `f := A; if c { f = A } else { f = B }; f(1)`, "A|B"},
		{"both branches write the same function", `f := A; if c { f = B } else { f = B }; f(1)`, "B"},
		{"write in a case", `f := A; switch { case c: f = B; f(1) }; f(1)`, "B -"},
		{"if init", `f := A; if f = B; c { f(1) }`, "B"},
		{"write later in the loop", `f := A; for c { f(1); f = B }; f(1)`, "- -"},
		{"written first in the loop", `f := B; for c { f = A; f(1); f = B }`, "A"},
		{"loop post", `for f := A; c; f = B { f(1) }`, "-"},
		{"range value", `f := A; for _, f = range []func(int){B} { f(1) }`, "-"},
		{"goto", `f := A; if c { goto end }; f = B; end: f(1)`, "-"},
		{"captured", `f := A; run(func() { f(1) })`, "A"},
		{"captured then reassigned", `f := A; run(func() { f(1) }); f = B`, "-"},
		{"captured in a loop that reassigns", `f := A; for c { f = B; f = A; run(func() { f(1) }) }`, "-"},
		{"captured, new each iteration", `for c { f := B; f = A; run(func() { f(1) }) }`, "A"},
		{"assigned in a literal", `f := A; run(func() { f = B }); f(1)`, "-"},
		{"address taken", `f := A; set(&f); f(1)`, "-"},
		{"method value", `f := s.M; f(1)`, "s.M"},
		{"method value, receiver name shadowed", `f := s.M; func(s S) { f(1) }(S{})`, "-"},
		{"method value, receiver reassigned", `r := s; f := r.M; r = S{}; f(1); g := r.M; g(1)`, "- r.M"},
		{"method value of a field", `f := s.in.M; f(1)`, "-"},
		{"method value of a call's result", `f := mk().M; f(1)`, "mk().M"},
		{"interface method value", `f := i.M; f(1)`, "-"},
		{"parameter", `param(1); param = A; param(1); f := param; f(1)`, "- - -"},
		{"package variable", `pkgVar(1); pkgVar = B; pkgVar(1); f := pkgVar; f(1)`, "- - -"},
		{"struct field", `s.fn = A; s.fn(1); f := s.fn; f(1)`, "- -"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "p.go", decls+tc.body+"\n}\n", 0)
			if err != nil {
				t.Fatal(err)
			}
			info := &types.Info{
				Types:      map[ast.Expr]types.TypeAndValue{},
				Defs:       map[*ast.Ident]types.Object{},
				Uses:       map[*ast.Ident]types.Object{},
				Selections: map[*ast.SelectorExpr]*types.Selection{},
				Scopes:     map[ast.Node]*types.Scope{},
			}
			conf := types.Config{}
			if _, err := conf.Check("p", fset, []*ast.File{file}, info); err != nil {
				t.Fatal(err)
			}
			m := &Metadata{}
			recordLocalCallees(file, info, m)

			var got []string
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 1 {
					return true
				}
				if _, ok := call.Args[0].(*ast.BasicLit); !ok {
					return true
				}
				if alts := m.localCalleeAlts[call]; len(alts) > 1 {
					var names []string
					for _, fn := range alts {
						names = append(names, types.ExprString(fn))
					}
					got = append(got, strings.Join(names, "|"))
				} else if called := m.calledAs(call); called != call {
					got = append(got, types.ExprString(called.Fun))
				} else {
					got = append(got, "-")
				}
				return true
			})
			if g := strings.Join(got, " "); g != tc.want {
				t.Errorf("calls run %q, want %q", g, tc.want)
			}
		})
	}
}

// TestRecordOnlyCalled checks which literals of a variable are known to be
// reached by its calls alone.
func TestRecordOnlyCalled(t *testing.T) {
	const decls = "package p\nfunc run(func(int)) {}\nvar kept func(int)\nfunc test(c bool) {\n"
	for _, tc := range []struct {
		name, body string
		want       int
	}{
		{"called", `f := func(int) {}; f(1); f(2)`, 1},
		{"called from another literal", `f := func(int) {}; g := func(int) { f(1) }; g(2)`, 2},
		{"declared with var", `var f func(int) = func(int) {}; f(1)`, 1},
		{"never called", `f := func(int) {}; _ = f`, 0},
		{"handed on", `f := func(int) {}; f(1); run(f)`, 0},
		{"stored", `f := func(int) {}; f(1); kept = f`, 0},
		{"copied", `f := func(int) {}; g := f; f(1); g(1)`, 0},
		{"written twice", `f := func(int) {}; f(1); f = func(int) {}; f(1)`, 0},
		{"a declared function", `f := run; f(nil)`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "p.go", decls+tc.body+"\n}\n", 0)
			if err != nil {
				t.Fatal(err)
			}
			info := &types.Info{
				Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
				Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
				Scopes: map[ast.Node]*types.Scope{},
			}
			conf := types.Config{Error: func(error) {}}
			_, _ = conf.Check("p", fset, []*ast.File{file}, info) // `kept` may be unused
			m := &Metadata{}
			recordLocalCallees(file, info, m)
			if len(m.onlyCalled) != tc.want {
				t.Errorf("%d literals only called, want %d", len(m.onlyCalled), tc.want)
			}
		})
	}
}
