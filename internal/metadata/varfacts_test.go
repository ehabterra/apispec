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
	"testing"
)

const varFactsSrc = `package p

type R interface{ With(mw ...int) R }

func use(R) {}

func f(r R, on bool) {
	a := r.With(1)
	b := a
	var c R
	c = r.With(2)
	d := r.With(3)
	if on {
		d = r.With(4)
	}
	{
		r := r.With(5)
		use(r)
	}
	e := r.With(6)
	p := &e
	_ = p
	use(a)
	use(b)
	use(c)
	use(d)
}
`

// TestRecordVarFacts pins that a router-like variable is known by its
// declaration: two variables of one name have separate facts, and a variable
// counts every write of the whole program text.
func TestRecordVarFacts(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", varFactsSrc, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	m := &Metadata{StringPool: NewStringPool()}
	m.recordVarFacts(map[string]map[string]*ast.File{"p": {"p.go": file}}, map[*ast.File]*types.Info{file: info}, fset)

	byName := map[string][]*VarFacts{}
	for _, f := range m.varFacts {
		byName[f.Name] = append(byName[f.Name], f)
	}
	for name, want := range map[string][]int{
		"a": {1}, "b": {1}, "c": {1}, // a declaration, or the one write after `var c R`
		"d": {2}, // written again
		"e": {2}, // its address is taken
		"r": {0, 1},
	} {
		got := byName[name]
		if len(got) != len(want) {
			t.Errorf("%s: %d variables, want %d", name, len(got), len(want))
			continue
		}
		have := map[int]bool{}
		for _, f := range got {
			have[f.Writes] = true
		}
		for _, w := range want {
			if !have[w] {
				t.Errorf("%s: no variable with %d writes, have %v", name, w, have)
			}
		}
	}
	for _, f := range byName["r"] {
		if f.Writes == 0 && !f.Param {
			t.Errorf("the parameter r is not marked as one")
		}
	}
	if len(byName["b"]) == 1 && len(byName["b"][0].Aliases) != 1 {
		t.Error("b := a is a copy of a, but no alias is recorded")
	}
	if len(byName["on"]) != 0 || len(byName["p"]) != 0 {
		t.Error("variables that are not router-like have no facts")
	}
}
