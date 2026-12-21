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

// A body read through a struct field is the same component a composite
// literal of its type names, qualified by its package. The field selector's
// type had its own package trimmed (`res.Body` -> `Article`), so it keyed a
// second, bare-named component — and another package's `Article`, read through
// that package's own struct, landed on the same bare key and documented the
// main package's fields (issue #906).
func TestTestdata_FieldSelectorQualified(t *testing.T) {
	out := loadTestdata(t, "field_selector_qualified", intspec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	const (
		mainArticle  = "#/components/schemas/example_com_sel_Article"
		otherArticle = "#/components/schemas/example_com_sel_other_Article"
	)
	refs := map[string]string{
		"/direct":      mainArticle, // composite literal
		"/from-field":  mainArticle, // field through a var
		"/from-index":  mainArticle, // field read inline off an index
		"/from-ptr":    mainArticle, // *Article field
		"/from-nested": mainArticle, // res.Inner.Body
		"/generic":     mainArticle, // type-parameter field on wrap[Article]
		"/method":      mainArticle, // method value as handler
		"/from-other":  otherArticle,
	}
	for _, path := range []string{
		"/direct", "/from-field", "/from-index", "/from-ptr", "/from-list", "/from-nested",
		"/from-other", "/stamp", "/names", "/bag", "/raw", "/generic", "/method",
	} {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing", path)
			continue
		}
		if item.Get == nil {
			t.Errorf("%s: no GET operation", path)
		}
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

	// A []Article field qualifies the element.
	if s := firstResponseSchemaAtStatus(t, out, "/from-list", "200"); s == nil || s.Items == nil || s.Items.Ref != mainArticle {
		t.Errorf("/from-list: want an array of %s, got %+v", mainArticle, s)
	}

	// No bare-named component survives next to the qualified one.
	for name := range out.Components.Schemas {
		if !strings.HasPrefix(name, "example_com_sel") {
			t.Errorf("component %q is not package-qualified", name)
		}
	}

	// The other package's Article is its own type, with its own fields.
	other := out.Components.Schemas["example_com_sel_other_Article"]
	if other == nil {
		t.Fatalf("other package's Article component missing")
	}
	if _, ok := other.Properties["slug"]; !ok {
		t.Errorf("other Article lacks its own field slug: %v", mapSchemaPropKeys(other.Properties))
	}
	if _, ok := other.Properties["title"]; ok {
		t.Errorf("other Article carries the main package's field title")
	}

	// Negative: stdlib and builtin field types are not qualified with the
	// local package; they stay inline schemas.
	inline := map[string]string{
		"/stamp": "string",
		"/names": "array",
		"/bag":   "object",
	}
	for path, typ := range inline {
		s := firstResponseSchemaAtStatus(t, out, path, "200")
		if s == nil {
			t.Errorf("%s: no response schema", path)
			continue
		}
		if s.Ref != "" || s.Type != typ {
			t.Errorf("%s: schema ref=%q type=%v, want inline %s", path, s.Ref, s.Type, typ)
		}
	}
	if s := firstResponseSchemaAtStatus(t, out, "/stamp", "200"); s != nil && s.Format != "date-time" {
		t.Errorf("/stamp: format %q, want date-time", s.Format)
	}
	if s := firstResponseSchemaAtStatus(t, out, "/raw", "200"); s == nil || s.Ref != "" || s.Type != "" {
		t.Errorf("/raw: want an untyped inline schema for json.RawMessage, got %+v", s)
	}
}
