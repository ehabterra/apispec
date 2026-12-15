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

package spec

import (
	"go/constant"
	"strconv"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
	"gopkg.in/yaml.v3"
)

// longRoute is past go/constant's 72-character truncation point.
const longRoute = "/_apis/pipelines/workflows/{run_id}/jobs/{job_id}/steps/{step_index}/summary"

// Variable.Value is the initializer RENDERED, and that is a value only when the
// initializer was one. Returning it regardless put a rendered Go expression
// into the document as a parameter name (issue #452).
func TestDeclaredValue(t *testing.T) {
	pool := metadata.NewStringPool()
	cp := &ContextProviderImpl{meta: &metadata.Metadata{StringPool: pool}}

	cases := []struct {
		name     string
		variable *metadata.Variable
		want     string
		ok       bool
	}{
		{
			name:     "a literal initializer is a value",
			variable: &metadata.Variable{Value: pool.Get(`"X-Thing"`), ValueKind: pool.Get(metadata.KindLiteral)},
			want:     "X-Thing", ok: true,
		},
		{
			// A RAW string literal renders with the backticks it was written
			// with, and `X-Raw` is not a header anyone can send.
			name:     "a raw string literal loses its backticks",
			variable: &metadata.Variable{Value: pool.Get("`X-Raw`"), ValueKind: pool.Get(metadata.KindLiteral)},
			want:     "X-Raw", ok: true,
		},
		{
			name: "a call initializer is not",
			variable: &metadata.Variable{
				Value:     pool.Get(`func(s string) pkg.k(CFG).MustString(X-Default)`),
				ValueKind: pool.Get(metadata.KindCall),
			},
			want: "", ok: false,
		},
		{
			// Knowable in principle, but not from the flattened rendering —
			// and "X- + Joined" is not a header anyone can send.
			name: "a binary expression is not",
			variable: &metadata.Variable{
				Value: pool.Get(`X- + Joined`), ValueKind: pool.Get(metadata.KindBinary),
			},
			want: "", ok: false,
		},
		{
			// THE case that needs the recorded kind. `var Alias = Other`
			// renders as `Other`, which is byte-for-byte what `var X = "Other"`
			// renders as — so no inspection of the rendering can separate them,
			// and reading this one as a value documents a Go identifier as a
			// header name.
			name: "another name is not, and only the kind can say so",
			variable: &metadata.Variable{
				Value: pool.Get(`Other`), ValueKind: pool.Get(metadata.KindIdent),
			},
			want: "", ok: false,
		},
		{
			// The same rendering, declared as a literal, IS a value — which is
			// the half of the pair that proves the two are indistinguishable
			// without the kind.
			name: "the identical rendering, declared as a literal, resolves",
			variable: &metadata.Variable{
				Value: pool.Get(`Other`), ValueKind: pool.Get(metadata.KindLiteral),
			},
			want: "Other", ok: true,
		},
		{
			// A computed constant has no literal to read, and go/types has
			// already evaluated it.
			name:     "a computed constant answers when there is no literal",
			variable: &metadata.Variable{Value: pool.Get(`A + B`), ValueKind: pool.Get(metadata.KindBinary), ComputedValue: "X-Computed"},
			want:     "X-Computed", ok: true,
		},
		{
			// The computed value of a string constant is read through
			// StringVal, never String(), which truncates past 72 characters —
			// on gitea that shortened a 76-character route const and moved an
			// endpoint to a path no client could call.
			name: "a long constant is not truncated by the computed form",
			variable: &metadata.Variable{
				Value:         pool.Get(`"` + longRoute + `"`),
				ValueKind:     pool.Get(metadata.KindLiteral),
				ComputedValue: constant.MakeString(longRoute),
			},
			want: longRoute, ok: true,
		},
		{
			// The rendered literal keeps its escapes as written, its outer
			// quotes trimmed: the constant's value is what a client sees.
			name: "an escaped constant reads its value, not its spelling",
			variable: &metadata.Variable{
				Value:         pool.Get(`</items>; rel=\"next\`),
				ValueKind:     pool.Get(metadata.KindLiteral),
				ComputedValue: constant.MakeString(`</items>; rel="next"`),
			},
			want: `</items>; rel="next"`, ok: true,
		},
		{
			// And when only the computed form exists, it is read without
			// truncating either.
			name: "a long computed string is read in full",
			variable: &metadata.Variable{
				ValueKind:     pool.Get(metadata.KindBinary),
				ComputedValue: constant.MakeString(longRoute),
			},
			want: longRoute, ok: true,
		},
		{
			// Metadata written before ValueKind existed: the rendering is all
			// there is, and regressing every deserialised metadata.yaml at once
			// would be worse than the shapes this declines.
			name:     "no recorded kind keeps resolving",
			variable: &metadata.Variable{Value: pool.Get(`"X-Legacy"`)},
			want:     "X-Legacy", ok: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := cp.declaredValue(tc.variable)
			if got != tc.want || ok != tc.ok {
				t.Errorf("declaredValue = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// A loaded metadata.yaml must read a computed constant exactly as the
// in-process value does; a legacy `computed_value: {}` is unresolved, never
// the text of an empty map (issue #802).
func TestDeclaredValueAfterYAMLRoundTrip(t *testing.T) {
	pool := metadata.NewStringPool()
	cp := &ContextProviderImpl{meta: &metadata.Metadata{StringPool: pool}}
	binary := pool.Get(metadata.KindBinary)

	load := func(t *testing.T, v *metadata.Variable) *metadata.Variable {
		t.Helper()
		b, err := yaml.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var back metadata.Variable
		if err := yaml.Unmarshal(b, &back); err != nil {
			t.Fatal(err)
		}
		return &back
	}

	for name, want := range map[string]string{
		"escaped": `</items>; rel="next"`,
		"long":    longRoute,
	} {
		t.Run(name, func(t *testing.T) {
			back := load(t, &metadata.Variable{ValueKind: binary, ComputedValue: constant.MakeString(want)})
			if got, ok := cp.declaredValue(back); got != want || !ok {
				t.Errorf("declaredValue = (%q, %v), want (%q, true)", got, ok, want)
			}
		})
	}

	t.Run("legacy empty map is unresolved", func(t *testing.T) {
		var legacy metadata.Variable
		src := "value_kind: " + strconv.Itoa(binary) + "\ncomputed_value: {}\n"
		if err := yaml.Unmarshal([]byte(src), &legacy); err != nil {
			t.Fatal(err)
		}
		if got, ok := cp.declaredValue(&legacy); got != "" || ok {
			t.Errorf("declaredValue = (%q, %v), want (\"\", false)", got, ok)
		}
	})

	t.Run("legacy empty map still resolves from a literal", func(t *testing.T) {
		var legacy metadata.Variable
		src := "value: " + strconv.Itoa(pool.Get(`"X-Lit"`)) + "\nvalue_kind: " + strconv.Itoa(pool.Get(metadata.KindLiteral)) + "\ncomputed_value: {}\n"
		if err := yaml.Unmarshal([]byte(src), &legacy); err != nil {
			t.Fatal(err)
		}
		if got, ok := cp.declaredValue(&legacy); got != "X-Lit" || !ok {
			t.Errorf("declaredValue = (%q, %v), want (\"X-Lit\", true)", got, ok)
		}
	})
}
