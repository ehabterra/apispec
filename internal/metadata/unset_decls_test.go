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

// TestUnsetDecls covers which local declarations are recorded as giving their
// variable no value, and when the body takes that variable's address (#914).
func TestUnsetDecls(t *testing.T) {
	src := `package p
type T struct{ n int }
type L []int
func (l *L) Fill() {}
func Fn() {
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
	_, _, _, _, _, _ = a, b, c, d, f, g
}
func (T) M() { var j []int; _ = j }
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)
	got := md.FunctionInPackage("p", "Fn").UnsetDecls
	want := map[string][]UnsetDecl{
		"a": {{}},
		"b": {{}},
		"c": {{}},
		// Taking the variable's address, by & or by a pointer method.
		"e": {{Addressed: true}},
		"h": {{Addressed: true}},
		// An element's or the pointee's address leaves the variable alone.
		"f": {{}},
		"g": {{}},
		// A closure's declarations are the enclosing body's.
		"i": {{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Fn's unset declarations = %v, want %v", got, want)
	}
	for _, m := range md.TypeInPackage("p", "T").Methods {
		if md.StringPool.GetString(m.Name) == "M" && !reflect.DeepEqual(m.UnsetDecls, map[string][]UnsetDecl{"j": {{}}}) {
			t.Errorf("M's unset declarations = %v, want j", m.UnsetDecls)
		}
	}
}
