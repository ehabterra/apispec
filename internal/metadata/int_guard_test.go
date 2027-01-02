// Copyright 2027 Ehab Terra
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
	"testing"
)

// A comparison of a variable with a constant integer is recorded on its arm,
// written either way round; any other condition is not.
func TestIntGuard(t *testing.T) {
	const src = `package p
const limit = 500
func f(code int, s string, on bool) {
	if code == 0 {
	} else if 500 <= code {
	}
	if code := 1; code > limit {
	}
	if code != 0 {
	}
	if s == "" {
	}
	if on && code < 0 {
	}
}`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	if _, err := (&types.Config{Importer: importer.Default()}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	var got []IntGuard
	for _, b := range collectBlocks(file.Decls[1].(*ast.FuncDecl).Body, fset, info) {
		if b.Guard != nil {
			got = append(got, *b.Guard)
		}
	}
	want := []IntGuard{
		{Var: "code", Op: token.EQL, Value: 0},
		{Var: "code", Op: token.GEQ, Value: 500, Later: true},
		{Var: "code", Op: token.GTR, Value: 500, Later: true},
	}
	if len(got) != len(want) {
		t.Fatalf("guards %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("guard %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}
