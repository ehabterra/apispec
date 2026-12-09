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
	"testing"
)

// TestMultiValueAssignmentRecordsEveryName pins a gap that made ordinary Go
// invisible: `a, b := f()` has one right-hand side for two names, and pairing
// them by position recorded `a` and dropped `b`.
//
// Anything assigned from the second result of a call therefore had no recorded
// origin at all — `middlewares, handlerFunc := wrap(h)` is how gitea unwraps its
// handlers, and nothing could trace `handlerFunc` back to `h` (issue #235).
func TestMultiValueAssignmentRecordsEveryName(t *testing.T) {
	src := `package p

func wrap(h any) (int, any) { return 0, h }

func caller(h any) {
	middlewares, handlerFunc := wrap(h)
	_, _ = middlewares, handlerFunc

	single := wrap
	_ = single

	x, y := 1, 2 // one right-hand side per name: unchanged behaviour
	_, _ = x, y
}
`
	file, info, fset := sweepTypeCheck(t, src)
	meta := &Metadata{StringPool: NewStringPool()}

	var assignments []Assignment
	ast.Inspect(file, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		assignments = append(assignments, processAssignment(assign, file, info, "p", fset, nil, nil, meta)...)
		return true
	})

	byName := map[string][]Assignment{}
	for _, a := range assignments {
		name := meta.StringPool.GetString(a.VariableName)
		byName[name] = append(byName[name], a)
	}

	// Both names of the tuple assignment are recorded, and both point at the call
	// they came from — that is what lets a value be traced back to a parameter.
	for i, name := range []string{"middlewares", "handlerFunc"} {
		got := byName[name]
		if len(got) == 0 {
			t.Errorf("%q has no recorded assignment; a value from result %d of a call cannot be traced", name, i)
			continue
		}
		if got[0].CalleeFunc != "wrap" {
			t.Errorf("%q came from %q, want the call `wrap`", name, got[0].CalleeFunc)
		}
		// Which result it takes is what tells a consumer how to resolve its type.
		if got[0].ReturnIndex != i {
			t.Errorf("%q has ReturnIndex %d, want %d", name, got[0].ReturnIndex, i)
		}
		// Index 0 alone cannot tell the first of several results from a
		// call's only one (issue #717).
		if !got[0].Tuple {
			t.Errorf("%q is not marked as taken from a multi-value call", name)
		}
	}
	if got := byName["single"]; len(got) == 0 || got[0].Tuple {
		t.Errorf("single: want an assignment not marked Tuple, got %+v", got)
	}

	// A name-per-value assignment is untouched: each name keeps its own value and
	// index 0.
	for _, name := range []string{"x", "y"} {
		got := byName[name]
		if len(got) == 0 {
			t.Fatalf("%q lost its assignment", name)
		}
		if got[0].ReturnIndex != 0 {
			t.Errorf("%q has ReturnIndex %d, want 0 — it is not a tuple", name, got[0].ReturnIndex)
		}
		if got[0].Tuple {
			t.Errorf("%q is marked Tuple — it has a value of its own", name)
		}
	}
}

// TestMultiValueAssignmentTypesEachName pins issue #717: each name of
// `d, _ := Direct()` holds one result, and its recorded type is that result's
// — not the call's whole tuple, `(*Mux, error)`, which no name holds. Keyed by
// the tuple, a router built in a multi-value constructor was found by no
// lookup by its own type and lost its mount prefix.
//
// A local `var` declaration is the same statement: `var v, err = Direct()`
// records both names from one call, each with its slot, and the call is the
// producer of its variable as it is for `:=`.
func TestMultiValueAssignmentTypesEachName(t *testing.T) {
	src := `package main

type Mux struct{}

func Direct() (*Mux, error) { return &Mux{}, nil }

func Second() (error, *Mux) { return nil, &Mux{} }

func Single() *Mux { return &Mux{} }

func main() {
	d, derr := Direct()
	_, s := Second()
	var v, verr = Direct()
	var sv = Single()
	_, _, _, _, _, _ = d, derr, s, v, verr, sv
}
`
	file, info, fset := sweepTypeCheck(t, src)
	meta := GenerateMetadata(
		map[string]map[string]*ast.File{"main": {"main.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"main": "main"}, fset,
	)
	var fn *Function
	for _, f := range meta.SortedFiles("main") {
		if fn = f.Functions["main"]; fn != nil {
			break
		}
	}
	if fn == nil {
		t.Fatal("main not recorded")
	}

	type want struct {
		typ    string
		slot   int
		callee string
	}
	cases := map[string]want{
		"d":    {"*p.Mux", 0, "Direct"},
		"derr": {"error", 1, "Direct"},
		"s":    {"*p.Mux", 1, "Second"},
		"v":    {"*p.Mux", 0, "Direct"},
		"verr": {"error", 1, "Direct"},
		"sv":   {"*p.Mux", 0, "Single"},
	}
	for name, w := range cases {
		got := fn.AssignmentMap[name]
		if len(got) != 1 {
			t.Errorf("%q: %d assignments recorded, want 1", name, len(got))
			continue
		}
		if typ := meta.StringPool.GetString(got[0].ConcreteType); typ != w.typ {
			t.Errorf("%q has type %q, want %q", name, typ, w.typ)
		}
		if got[0].ReturnIndex != w.slot {
			t.Errorf("%q has ReturnIndex %d, want %d", name, got[0].ReturnIndex, w.slot)
		}
	}

	// Each name is linked to the call it takes its result from — under its
	// own type, the key a lookup by the variable's type composes.
	linked := map[string]string{}
	for key, link := range meta.BuildAssignmentRelationships() {
		if key.Container == "main" && link.Edge != nil {
			linked[key.Name+" "+key.Type] = meta.StringPool.GetString(link.Edge.Callee.Name)
		}
	}
	for name, w := range cases {
		if got := linked[name+" "+w.typ]; got != w.callee {
			t.Errorf("%q (%s) is linked to %q, want %q", name, w.typ, got, w.callee)
		}
	}
}
