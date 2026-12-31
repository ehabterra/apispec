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
	"strings"
	"testing"
)

// Each case hands the router m to register at the comment /*m*/.
func TestValueUseAt(t *testing.T) {
	const head = `package p

import "net/http"

type holder struct{ mux *http.ServeMux }
type mounter interface{ mount(*http.ServeMux) }

var kept *http.ServeMux

func register(*http.ServeMux) {}
func setup(m *http.ServeMux) { http.Handle("/setup", m) }
func wrap(h http.Handler) http.Handler { return h }
func outer() { x := inner(); http.Handle("/outer", x) }
func call() { f := register; f(nil) }
`
	fset := token.NewFileSet()
	imports := importer.ForCompiler(fset, "source", nil) // net/http is read once
	for _, tt := range []struct {
		name, src string
		calls     []string // the names of the calls the value reaches
		shared    []string
		lost      bool
		unknown   bool
	}{
		{name: "argument", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); http.Handle("/", m); return nil }`, calls: []string{"Handle"}},
		{name: "wrapped", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); h := http.StripPrefix("/a", m); http.Handle("/", wrap(h)); return nil }`, calls: []string{"Handle", "StripPrefix"}},
		{name: "returned", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); return m }`, calls: []string{"Handle"}},
		{name: "named result", src: `func inner() (m *http.ServeMux) { m = http.NewServeMux(); register(/*m*/m); return }`, calls: []string{"Handle"}},
		{name: "parameter", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); setup(m); return nil }`, calls: []string{"Handle"}},
		{name: "field", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); h := &holder{mux: m}; http.Handle("/", h.mux); return nil }`, calls: []string{"Handle"}},
		{name: "field set later", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); var h holder; h.mux = m; http.Handle("/", h.mux); return nil }`, calls: []string{"Handle"}},
		{name: "field of two structs", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); a, b := &holder{mux: m}, &holder{mux: http.NewServeMux()}; _ = a; http.Handle("/", b.mux); return nil }`, shared: []string{"Handle"}},
		{name: "constructor given two", src: `func hold(m *http.ServeMux) *holder { return &holder{mux: m} }; func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); hold(m); b := hold(http.NewServeMux()); http.Handle("/", b.mux); return nil }`, shared: []string{"Handle"}},
		{name: "constructor called twice", src: `func hold() *holder { m := http.NewServeMux(); register(/*m*/m); return &holder{mux: m} }; func inner() *http.ServeMux { hold(); b := hold(); http.Handle("/", b.mux); return nil }`, shared: []string{"Handle"}},
		{name: "another module's variable", src: `func inner() *http.ServeMux { m := http.DefaultServeMux; register(/*m*/m); return nil }`, unknown: true},
		{name: "package variable", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); kept = m; http.Handle("/", kept); return nil }`, calls: []string{"Handle"}},
		{name: "server", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); s := http.Server{Handler: m}; _ = s; return nil }`},
		{name: "unused", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); return nil }`},
		{name: "slice", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); _ = []http.Handler{m}; return nil }`, lost: true},
		{name: "append", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); var all []http.Handler; all = append(all, m); _ = all; return nil }`, lost: true},
		{name: "address", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); p := &m; _ = p; return nil }`, lost: true},
		{name: "channel", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); c := make(chan http.Handler, 1); c <- m; return nil }`, lost: true},
		{name: "own interface", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); var i mounter; i.mount(m); return nil }`, lost: true},
		{name: "function parameter", src: `func with(f func(http.Handler)) { m := http.NewServeMux(); register(/*m*/m); f(m) }; func inner() *http.ServeMux { return nil }`, lost: true},
		{name: "literal result", src: `func inner() *http.ServeMux { m := http.NewServeMux(); register(/*m*/m); g := func() http.Handler { return m }; _ = g; return nil }`, lost: true},
		{name: "through an element", src: `func inner() *http.ServeMux { all := map[string]*http.ServeMux{}; m := all["a"]; register(/*m*/m); return nil }`, unknown: true},
		{name: "from a parameter", src: `func with(q *http.ServeMux) { m := q; register(/*m*/m) }; func inner() *http.ServeMux { return nil }`, unknown: true},
		{name: "made by another function", src: `func make1() *http.ServeMux { return http.NewServeMux() }; func inner() *http.ServeMux { m := make1(); register(/*m*/m); return m }`, calls: []string{"Handle"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := head + tt.src
			file, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			info := &types.Info{
				Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
				Selections: map[*ast.SelectorExpr]*types.Selection{}, Implicits: map[ast.Node]types.Object{},
			}
			if _, err := (&types.Config{Importer: imports}).Check("p", fset, []*ast.File{file}, info); err != nil {
				t.Fatal(err)
			}
			m := &Metadata{}
			recordLocalCallees(file, info, m)
			m.recordValueUses(map[string]map[string]*ast.File{"p": {"p.go": file}}, map[*ast.File]*types.Info{file: info}, fset)
			at := fset.Position(file.FileStart + token.Pos(strings.Index(src, "/*m*/")+len("/*m*/")))
			use, ok := m.ValueUseAt(formatPosition(at))
			if ok == tt.unknown {
				t.Fatalf("known = %v", ok)
			}
			names := func(sites []string) (names []string) {
				for _, c := range sites {
					names = append(names, c[strings.LastIndex(c, " ")+1:])
				}
				slices.Sort(names)
				return names
			}
			calls, shared := names(use.Calls), names(use.Shared)
			if !slices.Equal(calls, tt.calls) || !slices.Equal(shared, tt.shared) || use.Lost != tt.lost {
				t.Errorf("reaches %v, shared %v, lost %v; want %v, %v, %v", calls, shared, use.Lost, tt.calls, tt.shared, tt.lost)
			}
		})
	}
}
