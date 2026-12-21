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

package generator

import (
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// A body read through a package-level variable is the same component a
// composite literal of its type names, qualified by its package. The
// selector's type had its own package trimmed (`models.Default` -> `Article`),
// so it keyed a second, bare-named component next to the qualified one — and
// another package's `Article` read through its own package variable landed on
// that same bare key (issue #935).
func TestTestdata_PkgVarSelectorQualified(t *testing.T) {
	out := loadTestdata(t, "pkgvar_selector_qualified", intspec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	const (
		modelsArticle = "#/components/schemas/example_com_pv_models_Article"
		mainArticle   = "#/components/schemas/example_com_pv_Article"
		otherArticle  = "#/components/schemas/example_com_pv_other_Article"
	)
	refs := map[string]string{
		"/via-literal":   modelsArticle, // composite literal
		"/via-var":       modelsArticle, // package-level var
		"/via-ptr":       modelsArticle, // pointer package-level var
		"/local-literal": mainArticle,   // main package literal
		"/local-var":     mainArticle,   // main package-level var
		"/other-var":     otherArticle,  // another package's own Article
	}
	for path, want := range refs {
		s := firstResponseSchemaAtStatus(t, out, path, "200")
		if s == nil || s.Ref != want {
			got := "<none>"
			if s != nil {
				got = s.Ref
			}
			t.Errorf("%s: response schema %s, want $ref %s", path, got, want)
		}
		if name := strings.TrimPrefix(want, "#/components/schemas/"); out.Components == nil || out.Components.Schemas[name] == nil {
			t.Errorf("%s: $ref target %q has no component", path, name)
		}
	}

	// A []Article package-level var qualifies the element.
	if s := firstResponseSchemaAtStatus(t, out, "/via-list", "200"); s == nil || s.Items == nil || s.Items.Ref != modelsArticle {
		t.Errorf("/via-list: want an array of %s, got %+v", modelsArticle, s)
	}

	// No bare-named component survives next to the qualified ones.
	for name := range out.Components.Schemas {
		if !strings.HasPrefix(name, "example_com_pv") {
			t.Errorf("component %q is not package-qualified", name)
		}
	}

	// The other package's Article is its own type, with its own fields.
	other := out.Components.Schemas["example_com_pv_other_Article"]
	if other == nil {
		t.Fatalf("other package's Article component missing")
	}
	if _, ok := other.Properties["slug"]; !ok {
		t.Errorf("other Article lacks its own field slug: %v", mapSchemaPropKeys(other.Properties))
	}
	if _, ok := other.Properties["title"]; ok {
		t.Errorf("other Article carries the models package's field title")
	}
}
