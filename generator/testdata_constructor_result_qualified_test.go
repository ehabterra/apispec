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

// A type returned by a constructor is the same component a composite literal
// of it names, qualified by its package. The call's result used to be taken
// as written in the callee's signature (`*listResponse`), so it keyed a second,
// bare-named component — and another package's own `listResponse` landed on
// that same bare key, an external stub in place of its fields (issue #908).
func TestTestdata_ConstructorResultQualified(t *testing.T) {
	out := loadTestdata(t, "constructor_result_qualified", intspec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	const (
		mainList  = "#/components/schemas/example_com_naming_listResponse"
		otherList = "#/components/schemas/example_com_naming_other_listResponse"
		otherPage = "#/components/schemas/example_com_naming_other_Page"
		boxItem   = "#/components/schemas/example_com_naming_box_item"
	)
	refs := map[string]string{
		"/items":        mainList, // function constructor
		"/items/lit":    mainList, // composite literal
		"/items/method": mainList, // method constructor
		"/other":        otherList,
		"/other/page":   otherPage,
		"/box":          boxItem, // generic constructor, instantiated
		// Generic method result: the instantiated item, never the bare T.
		"/held": "#/components/schemas/example_com_naming_item",
		// Interface-returning helper: the single concrete value it returns,
		// package-qualified.
		"/shape": "#/components/schemas/example_com_naming_circle",
	}
	// Every route documented here is a GET: assert it, so a path that lost its
	// GET (or only kept another verb) fails instead of being read through a
	// helper that takes whichever operation it finds.
	mustGet := func(path string) {
		t.Helper()
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing", path)
			return
		}
		if item.Get == nil {
			t.Errorf("%s: no GET operation", path)
		}
	}
	for path := range refs {
		mustGet(path)
	}
	for _, path := range []string{"/list", "/names", "/bag", "/now", "/other/stamp"} {
		mustGet(path)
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
		// noDanglingRefs walks component schemas only, so check that the
		// response's own target exists too.
		if name := strings.TrimPrefix(want, "#/components/schemas/"); out.Components == nil || out.Components.Schemas[name] == nil {
			t.Errorf("%s: $ref target %q has no component", path, name)
		}
	}

	if s := firstResponseSchemaAtStatus(t, out, "/held", "200"); s != nil && (s.Ref == "" || strings.Contains(s.Ref, "_T")) {
		t.Errorf("/held: documented %q, want the instantiated item, not T", s.Ref)
	}

	// No bare-named component for any of these types survives next to the
	// qualified one.
	for name := range out.Components.Schemas {
		if !strings.Contains(name, "example_com_naming") {
			t.Errorf("component %q is not package-qualified", name)
		}
	}

	// The other package's listResponse is its own type, with its own fields.
	other := out.Components.Schemas["example_com_naming_other_listResponse"]
	if other == nil {
		t.Fatalf("other package's listResponse component missing")
	}
	if _, ok := other.Properties["total"]; !ok {
		t.Errorf("other listResponse lacks its own field total: %v", mapSchemaPropKeys(other.Properties))
	}
	if _, ok := other.Properties["items"]; ok {
		t.Errorf("other listResponse carries the main package's field items")
	}

	// A slice of a local type qualifies the element.
	if s := firstResponseSchemaAtStatus(t, out, "/list", "200"); s == nil || s.Items == nil ||
		s.Items.Ref != "#/components/schemas/example_com_naming_item" {
		t.Errorf("/list: want an array of example_com_naming_item, got %+v", s)
	}

	// Negative: builtin and stdlib results are not qualified with the local
	// package; they stay inline schemas.
	inline := map[string]string{
		"/names":       "array",
		"/bag":         "object",
		"/now":         "string",
		"/other/stamp": "string",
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
	for _, path := range []string{"/now", "/other/stamp"} {
		if s := firstResponseSchemaAtStatus(t, out, path, "200"); s != nil && s.Format != "date-time" {
			t.Errorf("%s: format %q, want date-time", path, s.Format)
		}
	}
}
