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
	"go/importer"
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
import "os"
var _ = os.Exit
type S struct{ fn func(int); in *S }
func (S) M(int) {}
func mk() S { return S{} }
type I interface{ M(int) }
func A(int) {}
func B(int) {}
func C(int) {}
var pkgVar = A
var c, d bool
var code, c1 int
func set(*func(int)) {}
func run(func()) {}
func eA(int) error { return nil }
func eB(int) error { return nil }
func bA(int) bool { return c }
func bC(int) bool { return c }
func sA(int) S { return S{} }
func sB(int) S { return S{} }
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
		{"branch that returns", `f := A; if c { f = B; return }; f(1)`, "A"},
		{"branch that panics", `f := A; if c { f = B; panic(c) }; f(1)`, "A"},
		{"branch that exits", `f := A; if c { f = B; os.Exit(code) }; f(1)`, "A"},
		{"branch that never ends", `f := A; if c { f = B; for { run(nil) } }; f(1)`, "A"},
		{"branch that waits for good", `f := A; if c { f = B; select {} }; f(1)`, "A"},
		{"branch whose switch always leaves", `f := A; if c { f = B; switch { case d: return; default: panic(c) } }; f(1)`, "A"},
		{"branch whose switch may go on", `f := A; if c { f = B; switch { case d: return } }; f(1)`, "A|B"},
		{"branch whose loop may end", `f := A; if c { f = B; for { if d { break } } }; f(1)`, "A|B"},
		{"branch that may return", `f := A; if c { f = B; if d { return } }; f(1)`, "A|B"},
		{"branch that returns on both paths", `f := A; if c { f = B; if d { return } else { return } }; f(1)`, "A"},
		{"else that returns", `f := A; if c { f = B } else { return }; f(1)`, "B"},
		{"return before the write", `f := A; if c { if d { return }; f = B }; f(1)`, "A|B"},
		{"overwritten in the branch", `f := A; if c { f = B; f = C }; f(1)`, "A|C"},
		{"overwritten after a nested if", `f := A; if c { if d { f = B }; f = C }; f(1)`, "A|C"},
		{"overwritten in a nested if", `f := A; if c { f = B; if d { f = C } }; f(1)`, "A|B|C"},
		{"overwritten after the if", `f := A; if c { f = B }; f = C; f(1)`, "C"},
		{"overwritten in a later if", `f := A; if c { f = B }; if d { f = C }; f(1)`, "A|B|C"},
		{"nested if on every path", `f := A; if c { if d { f = B } else { f = C } } else { f = B }; f(1)`, "B|C"},
		{"else if without an else", `f := A; if c { f = B } else if d { f = C }; f(1)`, "A|B|C"},
		{"call in the else", `f := A; if c { f = B } else { f(1) }`, "A"},
		{"call in the condition of an else if", `f := A; if c { f = B } else if func(int) bool { return d }(1) { f(1) }`, "- A"},
		{"only assigned on a branch", `var f func(int); if c { f = A }; f(1)`, "-"},
		{"assigned on both branches", `var f func(int); if c { f = A } else { f = B }; f(1)`, "A|B"},
		{"unknown on a branch", `f := A; if c { f = param }; f(1)`, "-"},
		{"unknown on a branch that returns", `f := A; if c { f = param; return }; f(1)`, "A"},
		{"write in a case, then on a branch", `f := A; switch { case c: f = B }; if d { f = C }; f(1)`, "-"},
		{"write in a case, then replaced", `f := A; switch { case c: f = B }; if d { f = A } else { f = C }; f(1)`, "A|C"},
		{"branch inside a case", `switch { case c: f := A; if d { f = B; break }; f(1) }`, "A"},
		{"case fallen into", `f := A; switch { case c: f = B; fallthrough; case d: if c { f = C }; f(1) }`, "-"},
		{"case fallen into twice", `f := A; switch { case c: f = B; fallthrough; case d: fallthrough; default: if c { f = C }; f(1) }`, "-"},
		{"branch after a loop that writes", `f := A; for c { f = B }; if d { f = C }; f(1)`, "-"},
		{"branch in a loop that writes", `f := A; for c { if d { f = B }; f(1) }`, "-"},
		{"branch in a loop, new each iteration", `for c { f := A; if d { f = B; continue }; f(1) }`, "A"},
		{"write in a labelled statement", `f := A; L: for c { if d { f = B; break L }; f(1) }; f(1)`, "- -"},
		{"result is an error", `f := eA; if c { f = eB }; if err := f(1); err != nil { return }`, "eA|eB"},
		{"result is dropped", `f := sA; if c { f = sB }; f(1); defer f(1)`, "sA|sB sA|sB"},
		{"result is read", `f := sA; if c { f = sB }; v := f(1); _ = v; f(1).M(c1)`, "- -"},
		{"captured after a branch", `f := A; if c { f = B }; run(func() { f(1) })`, "-"},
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
		{"method value, two receivers of one name", `add := s.M; if c { s := mk(); add = s.M }; add(1)`, "-"},
		{"call in a loop condition", `f := bA; for f(1) { f = bC }`, "-"},
		{"call in a case expression", `f := bA; if c { f = bC }; switch { case f(1): f = bA }`, "bA|bC"},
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
			conf := types.Config{Importer: importer.Default()}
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
