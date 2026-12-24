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
	"slices"
	"testing"
)

// TestSwitchTagValues checks what the last `use(…)` of each body is known to
// hold. Whatever may have written the tag since the switch tested it leaves
// nothing known.
func TestSwitchTagValues(t *testing.T) {
	const decls = `package p

type inner struct{ Code int }

func (i *inner) reset()  { i.Code = 0 }
func (i inner) show()    {}

type outer struct {
	In  inner
	Ptr *inner
}

var global int

func use(...any)       {}
func set(*int)         {}
func share(*inner)     {}
func copied(inner)     {}
func whole(outer)      {}
func get() int         { return 0 }

func f(code int, name string, e inner, p *inner, o outer, codes []int) {
`
	for _, tc := range []struct {
		name string
		body string
		want KnownInts
	}{
		{"one value", `switch code { case 404: use(code) }`, KnownInts{404}},
		{"several, one twice over a fallthrough", `switch code { case 400: fallthrough; case 401, 403: use(code) }`, KnownInts{400, 401, 403}},
		{"parentheses", `switch (code) { case 404: use((code)) }`, KnownInts{404}},
		{"a field", `switch e.Code { case 404: use(e.Code) }`, KnownInts{404}},
		{"a field behind two", `switch o.In.Code { case 404: use(o.In.Code) }`, KnownInts{404}},
		{"the inner switch", `switch code { case 1, 2: switch code { case 2: use(code) } }`, KnownInts{2}},
		{"read in a condition", `switch code { case 404: if code > 1 { }; use(code) }`, KnownInts{404}},
		{"a copy handed on", `switch e.Code { case 404: copied(e); use(e.Code) }`, KnownInts{404}},
		{"a value method", `switch e.Code { case 404: e.show(); use(e.Code) }`, KnownInts{404}},
		{"a copy without its pointer on the way", `switch o.In.Code { case 404: whole(o); use(o.In.Code) }`, KnownInts{404}},

		{"default", `switch code { case 1: default: use(code) }`, nil},
		{"fallthrough from a case not read", `switch code { case get(): fallthrough; case 2: use(code) }`, nil},
		{"fallthrough after a write", `switch code { case 1: code = 5; fallthrough; case 2: use(code) }`, nil},
		{"a string", `switch name { case "a": use(name) }`, nil},
		{"no constant", `switch code { case get(): use(code) }`, nil},
		{"out of range", `var u uint64; switch u { case 1<<63: use(u) }`, nil},
		{"no tag", `switch { case code == 1: use(code) }`, nil},
		{"a call as the tag", `switch get() { case 1: use(get()) }`, nil},
		{"a field of a call", `switch (func() inner { return e })().Code { case 1: use(code) }`, nil},
		{"a method value as the tag", `switch any(e.show) { case 1: use(code) }`, nil},
		{"a package variable", `switch global { case 1: use(global) }`, nil},
		{"another variable", `other := 1; switch code { case 1: use(other) }`, nil},
		{"in a function literal", `switch code { case 1: func() { use(code) }() }`, nil},
		{"assigned", `switch code { case 1: code = 2; use(code) }`, nil},
		{"incremented", `switch code { case 1: code++; use(code) }`, nil},
		{"ranged into", `switch code { case 1: for _, code = range codes { }; use(code) }`, nil},
		{"changed later in a loop", `switch code { case 1: for { use(code); code++ } }`, nil},
		{"address taken", `switch code { case 1: set(&code); use(code) }`, nil},
		{"pointer handed on", `switch p.Code { case 1: share(p); use(p.Code) }`, nil},
		{"pointer kept", `switch p.Code { case 1: q := p; q.reset(); use(p.Code) }`, nil},
		{"a pointer method", `switch e.Code { case 1: e.reset(); use(e.Code) }`, nil},
		{"a copy with the pointer on the way", `switch o.Ptr.Code { case 1: whole(o); use(o.Ptr.Code) }`, nil},
		{"written by a literal", `later := func() { code = 9 }; switch code { case 1: later(); use(code) }`, nil},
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
			}
			conf := types.Config{Importer: importer.Default()}
			if _, err := conf.Check("p", fset, []*ast.File{file}, info); err != nil {
				t.Fatal(err)
			}
			var read ast.Expr
			ast.Inspect(file, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if fn, ok := call.Fun.(*ast.Ident); ok && fn.Name == "use" {
						read = call.Args[0]
					}
				}
				return true
			})
			var got KnownInts
			if known := switchTagValues(file, info)[read]; known != nil {
				got = *known
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("known %v, want %v", got, tc.want)
			}
		})
	}
	if switchTagValues(nil, nil) != nil {
		t.Error("no file knows nothing")
	}
}
