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
	"go/types"
	"reflect"
	"testing"
)

// TestLocalDecls covers what is recorded about a body's local declarations:
// how many variables share a name, which nilable ones start at nil, and which
// have their address taken (#914).
func TestLocalDecls(t *testing.T) {
	src := `package p
type T struct{ n int }
type L []int
func (l *L) Fill() {}
func fetch() []int { return nil }
func Fn(x any) {
	var a []int
	var b, c map[string]int
	var d = []int{}
	var e *T
	_ = &e
	var f []int
	_ = &f[0]
	var g *T
	_ = &g.n
	var h L
	h.Fill()
	var _ []int
	func() { var i []int; _ = i }()
	var k []int = nil
	var n int
	m := fetch()
	o := fetch()
	_ = &o
	var r []int
	for _, r := range [][]int{{}} { _ = r }
	s := fetch()
	switch s := x.(type) { default: _ = s }
	func(u []int) { _ = u }(nil)
	var u = fetch()
	_, _, _, _, _, _, _, _, _, _, _, _ = a, b, c, d, f, g, k, n, m, r, u, s
}
func (T) M() {
	var j []int
	var q []int = nil
	var v = fetch()
	_, _, _ = j, q, v
}
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)
	got := md.FunctionInPackage("p", "Fn").LocalDecls
	want := map[string]LocalDecl{
		"a": {Decls: 1, Unset: true},
		"b": {Decls: 1, Unset: true},
		"c": {Decls: 1, Unset: true},
		// Taking the variable's address, by & or by a pointer method.
		"e": {Decls: 1, Unset: true, Addressed: true},
		"h": {Decls: 1, Unset: true, Addressed: true},
		"o": {Decls: 1, Addressed: true},
		// An element's or the pointee's address leaves the variable alone.
		"f": {Decls: 1, Unset: true},
		"g": {Decls: 1, Unset: true},
		// A closure's declarations are the enclosing body's.
		"i": {Decls: 1, Unset: true},
		// Initialised to the predeclared nil.
		"k": {Decls: 1, Unset: true},
		// A range variable, a type switch's symbol and a closure parameter
		// each declare the name again.
		"r": {Decls: 2, Unset: true},
		"s": {Decls: 2},
		"u": {Decls: 2},
		// Not listed: d and m (one declaration with a value), n (an int
		// cannot be nil).
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Fn's local declarations = %v, want %v", got, want)
	}
	found := false
	for _, m := range md.TypeInPackage("p", "T").Methods {
		if md.StringPool.GetString(m.Name) != "M" {
			continue
		}
		found = true
		// A method records the same facts, its `= nil` initialiser included.
		if want := map[string]LocalDecl{"j": {Decls: 1, Unset: true}, "q": {Decls: 1, Unset: true}}; !reflect.DeepEqual(m.LocalDecls, want) {
			t.Errorf("M's local declarations = %v, want %v", m.LocalDecls, want)
		}
	}
	if !found {
		t.Error("method M not recorded on T")
	}
}
