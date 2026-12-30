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
	"maps"
	"slices"
	"strings"
	"testing"
)

// Which functions are used other than by a call that names their router, and
// who hands them one of their own (issue #1133). "" is a use nothing is known
// about; a call is named by its position and callee.
func TestRecordFuncValueUses(t *testing.T) {
	// Literals called on the spot inside each other must not be followed once
	// per path: this one has 2^40 of them.
	deep := strings.Repeat("func(r *R) { ", 40) + "spot(r)" + strings.Repeat(" }(r)", 40)
	file, info, fset := sweepTypeCheck(t, `package p

type R struct{ F *R }
type Page[T any] struct{}
type I interface{ Iface(r *R) }
type J interface{ Iface() }
type A struct{}
type B struct{}

func (A) Iface(r *R) {}
func (B) Iface()     {}

func (Page[T]) Setup(r *R) {}
func (r *R) Sub() *R { return r }

func apply(r *R, f func(*R)) *R { f(r); return r }

func called(r *R)      {}
func value(r *R)       {}
func inner(r *R)       {}
func spot(r *R)        {}
func field(n int, r *R) {}

func outer(r *R, n int) { inner(r.Sub()); called(&R{}) }
func two(r, s *R)        { second(s) }
func second(r *R)       {}
func away(n int, r *R) {}
func apart(c chan *R, p **R, v any) {
	// None of these names the router it hands on.
	away(1, <-c)
	switch x := v.(type) {
	case *R:
		switched(x)
	}
	for k := range map[*R]int{} {
		ranged(k)
	}
	pointed(*p)
}
func switched(r *R) {}
func ranged(r *R)   {}
func pointed(r *R)  {}
func nested(r *R)       { `+deep+` }

func main() {
	r := &R{}
	called(r)
	apply(r, value).Sub()
	apply(r, (Page[int]{}).Setup)
	var i I
	i.Iface(r)
	copied := r.F
	field(1, copied.Sub())
	stored := []func(*R, int){outer}
	_ = stored
}
`)
	m := &Metadata{}
	m.recordFuncValueUses(map[string]map[string]*ast.File{"p": {"p.go": file}}, map[*ast.File]*types.Info{file: info}, fset)

	sites := func(key string) string {
		var callees []string
		for _, at := range slices.Sorted(maps.Keys(m.FuncValueUses[key])) {
			callees = append(callees, at[strings.LastIndex(at, " ")+1:])
		}
		return strings.Join(callees, ",")
	}
	for key, want := range map[string]string{
		"p.value":           "apply",
		"(p.Page[T]).Setup": "apply",
		"(p.A).Iface":       "",
		"p.field r":         "",
		"p.away r":          "",
		"p.switched r":      "",
		"p.ranged r":        "",
		"p.pointed r":       "",
		"p.outer":           "",
	} {
		if _, ok := m.FuncValueUses[key]; !ok || sites(key) != want {
			t.Errorf("uses of %q = %q (recorded %v), want %q", key, sites(key), ok, want)
		}
	}
	for _, key := range []string{"p.called", "p.called r", "p.field", "p.field n", "p.inner", "p.inner r", "p.spot", "(p.B).Iface"} {
		if uses, ok := m.FuncValueUses[key]; ok {
			t.Errorf("%q has uses %v, want none", key, uses)
		}
	}
	for key, want := range map[string][]string{
		"p.inner r":  {"p.outer", "p.outer r"},
		"p.second r": {"p.two", "p.two s"},
		"p.spot r":   {"p.nested", "p.nested r"},
	} {
		if got := slices.Sorted(maps.Keys(m.FuncCallers[key])); !slices.Equal(got, want) {
			t.Errorf("callers of %q = %v, want %v", key, got, want)
		}
	}
}
