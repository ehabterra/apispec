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

func TestTypeRendererAliases(t *testing.T) {
	file, info, _ := sweepTypeCheck(t, `package p

type User struct{}

type Mapped = string

type Account = User

type Listed[T any] = []T

type Page[T any] struct{ Items []T }

func f() {
	type Local = User

	var _ Mapped
	var _ Account
	var _ *Account
	var _ []Mapped
	var _ map[Mapped]Account
	var _ Page[Mapped]
	var _ Local
	var _ Listed[User]
	var _ Listed[Mapped]
	var _ any
	var _ byte
}
`)
	want := []string{
		"p.Mapped",
		"p.Account",
		"*p.Account",
		"[]p.Mapped",
		"map[p.Mapped]p.Account",
		"p.Page[p.Mapped]",
		"p.User",
		"[]p.User",
		"[]p.Mapped",
		"any",
		"byte",
	}
	var got []string
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		r := typeRenderer{}
		s, ok := r.render(info.TypeOf(spec.Type))
		if !ok {
			t.Errorf("%s: not rendered", types.ExprString(spec.Type))
		}
		got = append(got, s)
		return true
	})
	if len(got) != len(want) {
		t.Fatalf("rendered %d types, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("type %d: %s, want %s", i, got[i], want[i])
		}
	}
}
