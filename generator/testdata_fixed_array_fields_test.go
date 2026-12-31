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

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_FixedArrayFields: a [2]T field is an array of two T wherever it
// stands, and however often the struct uses the same array type.
func TestTestdata_FixedArrayFields(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "fixed_array_fields", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	for _, p := range []string{"/scalars", "/structs"} {
		if opFor(pathItem(t, out, p), "GET") == nil {
			t.Fatalf("GET %s is missing", p)
		}
	}

	const prefix = "github_com_ehabterra_apispec_testdata_fixed_array_fields_"
	for name := range out.Components.Schemas {
		if strings.Contains(name, "_2") {
			t.Errorf("component %q: a fixed-size array has no name", name)
		}
	}

	scalars := out.Components.Schemas[prefix+"Scalars"].Properties
	for field, inner := range map[string]*spec.Schema{"grid": scalars["grid"].Items, "groups": scalars["groups"].AdditionalProperties} {
		if inner == nil || inner.Type != "array" || len(inner.Enum) != 0 || inner.Items == nil || len(inner.Items.Enum) != 2 {
			t.Errorf("Scalars.%s holds %+v, want arrays whose items have the two values", field, inner)
		}
	}

	// []Octet is a base64 string on the wire, so the constant does not describe it.
	if raw := scalars["raw"]; raw.Type != "array" || raw.Items.Format != "byte" || len(raw.Items.Enum) != 0 {
		t.Errorf("Scalars.raw = %+v, want an array of byte strings without an enum", raw)
	}

	deref := func(p *spec.Schema) *spec.Schema {
		if p.Ref != "" {
			p = out.Components.Schemas[strings.TrimPrefix(p.Ref, "#/components/schemas/")]
		}
		return p
	}
	for name, size := range map[string]int{"sum": 3, "hash": 32, "bare": 32} {
		p := deref(scalars[name])
		if p.Type != "array" || p.Items == nil || p.Items.Type != "integer" || p.MaxItems == nil || *p.MaxItems != size ||
			p.Items.Maximum == nil || *p.Items.Maximum != 255 {
			t.Errorf("Scalars.%s = %+v, want an array of %d integers", name, p, size)
		}
	}
	for name, p := range map[string]*spec.Schema{
		"hex": scalars["hex"], "digest": scalars["digest"], "digests[]": scalars["digests"].Items, "code": scalars["code"],
	} {
		if p := deref(p); p.Type != "string" {
			t.Errorf("Scalars.%s = %+v, want a string: it has a marshaler", name, p)
		}
	}
	if d := deref(scalars["code"]).Description; !strings.Contains(d, "Code is written by") || !strings.Contains(d, "assumed string") {
		t.Errorf("Scalars.code has the description %q, want its comment and that the string is a guess", d)
	}

	for _, tc := range []struct {
		schema string
		isItem func(*spec.Schema) bool
	}{
		{"Scalars", func(s *spec.Schema) bool { return s.Type == "string" && len(s.Enum) == 2 }},
		{"Structs", func(s *spec.Schema) bool { return s.Ref == "#/components/schemas/"+prefix+"User" }},
	} {
		s := out.Components.Schemas[prefix+tc.schema]
		if s == nil {
			t.Fatalf("no component %s", tc.schema)
		}
		pair := func(field string, a *spec.Schema) {
			if a == nil || a.Type != "array" || a.Items == nil || a.MinItems == nil || a.MaxItems == nil ||
				*a.MinItems != 2 || *a.MaxItems != 2 || !tc.isItem(a.Items) {
				t.Errorf("%s.%s = %+v, want an array of two", tc.schema, field, a)
			}
		}
		for _, f := range []string{"direct", "pointer", "by_name", "rows"} {
			p := s.Properties[f]
			if p == nil {
				t.Fatalf("%s.%s is missing", tc.schema, f)
			}
			switch f {
			case "by_name":
				p = p.AdditionalProperties
			case "rows":
				p = p.Items
			}
			pair(f, p)
		}
	}
}
