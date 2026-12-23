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

import "testing"

func TestHandlerDeprecated(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		goConv    bool // isDeprecatedDoc
		want      bool // handlerDeprecated
	}{
		{"empty", "", false, false},
		{"paragraph after synopsis", "ListV1 lists.\n\nDeprecated: use List.", true, true},
		{"only the paragraph", "Deprecated: use List.", true, true},
		{"middle paragraph", "A.\n\nDeprecated: use B.\n\nMore prose.", true, true},
		{"word in prose", "Returns items. This replaces the deprecated ListV1.", false, false},
		{"lowercase", "deprecated: lowercase", false, false},
		{"mid-line", "Foo is not Deprecated: here", false, false},
		{"second line of a paragraph", "Foo does things.\nDeprecated: wrapped, not a paragraph.", false, false},
		{"no space after colon", "Deprecated:use B.", false, false},
		{"indented code block", "Example:\n\n\tDeprecated: inside code", false, false},
		{"swaggo", "Foo godoc\n@Summary Foo\n@Deprecated\n@Router /foo [get]", false, true},
		{"swaggo lowercase", "@deprecated", false, true},
		{"swaggo other annotation", "@DeprecatedSince v2", false, false},
		{"swaggo in prose", "Do not use @Deprecated here.", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDeprecatedDoc(tc.doc); got != tc.goConv {
				t.Errorf("isDeprecatedDoc(%q) = %v, want %v", tc.doc, got, tc.goConv)
			}
			if got := handlerDeprecated(tc.doc); got != tc.want {
				t.Errorf("handlerDeprecated(%q) = %v, want %v", tc.doc, got, tc.want)
			}
		})
	}
}

func TestWithDeprecated(t *testing.T) {
	s := &Schema{Ref: "#/components/schemas/T"}
	if got := withDeprecated(s, false); got != s {
		t.Error("withDeprecated(false) should return the schema unchanged")
	}
	out := withDeprecated(s, true)
	if out == s || s.Deprecated {
		t.Error("withDeprecated mutated the shared schema instead of copying it")
	}
	if !out.Deprecated || out.Ref != s.Ref {
		t.Errorf("withDeprecated = %+v, want the ref kept with deprecated set", out)
	}
	if got := withDeprecated(out, true); got != out {
		t.Error("an already-deprecated schema should be returned as is")
	}
	if got := withDeprecated(nil, true); got == nil || !got.Deprecated {
		t.Errorf("withDeprecated(nil) = %+v, want a deprecated schema", got)
	}
}

// The nullable wrapper lifts the field's flag to the union, beside the
// description: inside the non-null branch a reader would not find it.
func TestNullableWhenNilKeepsDeprecatedOnField(t *testing.T) {
	cfg := &APISpecConfig{}
	cfg.Schema.NullableWhenNil = true
	prop := &Schema{Ref: "#/components/schemas/T", Description: "d", Deprecated: true}
	got := nullableWhenNil(cfg, prop, "*T", `json:"t"`, "", nil)
	if !got.Deprecated || got.Description != "d" || len(got.AnyOf) != 2 {
		t.Fatalf("nullableWhenNil = %+v, want the flag and description on the union", got)
	}
	if inner := got.AnyOf[0]; inner.Deprecated || inner.Ref != prop.Ref {
		t.Errorf("non-null branch = %+v, want the bare ref", inner)
	}
}
