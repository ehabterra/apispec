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
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_JSONStringTag pins that a field carrying the json ",string"
// option is documented as a string when encoding/json quotes it, and keeps its
// own type when the option has no effect (issue #912).
func TestTestdata_JSONStringTag(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "json_string_tag", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	noNullSchemas(t, out)

	// Every route must be present: Big is also reached through Outer and
	// POST /decode, so the component checks alone would not notice a missing
	// GET /big.
	for _, route := range []struct {
		method, path string
		op           *intspec.Operation
	}{
		{"GET", "/big", out.Paths["/big"].Get},
		{"GET", "/outer", out.Paths["/outer"].Get},
		{"GET", "/anon", out.Paths["/anon"].Get},
		{"POST", "/decode", out.Paths["/decode"].Post},
	} {
		if route.op == nil {
			t.Errorf("%s %s missing", route.method, route.path)
		}
	}

	for _, name := range []string{"Big", "Outer"} {
		s := componentByName(out, name)
		if s == nil {
			t.Fatalf("%s schema missing; have %v", name, mapSchemaKeys(out.Components.Schemas))
		}
		checkPropTypes(t, name, out.Components.Schemas, s.Properties, map[string]string{
			"id":                 "integer",
			"str":                "string",
			"float":              "string",
			"bool":               "string",
			"ptr":                "string",
			"ptrptr":             "integer",
			"named":              "string",
			"count":              "string",
			"count_over_marshal": "string",
			"count_with_marshal": "integer",
			"alias":              "string",
			"ptralias":           "string",
			"ptrptralias":        "integer",
			"marshal":            "integer",
			"marshal_uint8":      "integer",
			"text":               "integer",
			"ptrtext":            "integer",
			"slice":              "array",
			"NoName":             "string",
			"omit":               "string",
		})
		if inner := s.Properties["inner"]; inner == nil {
			t.Errorf("%s: inner property missing", name)
		} else {
			checkPropTypes(t, name+".inner", out.Components.Schemas, inner.Properties, map[string]string{"n": "string"})
		}
	}

	an := out.Paths["/anon"].Get
	if an == nil {
		t.Fatal("GET /anon missing")
	}
	var anonSchema *intspec.Schema
	for _, media := range an.Responses["200"].Content {
		anonSchema = media.Schema
	}
	if anonSchema == nil {
		t.Fatal("GET /anon: 200 response schema missing")
	}
	checkPropTypes(t, "anon", out.Components.Schemas, anonSchema.Properties, map[string]string{
		"n":     "string",
		"named": "string",
		"plain": "integer",
	})

	// The request body shares the Big component, so the decoder side is
	// covered by the same schema.
	dec := out.Paths["/decode"].Post
	if dec == nil || dec.RequestBody == nil {
		t.Fatal("POST /decode: request body missing")
	}
	if len(dec.RequestBody.Content) == 0 {
		t.Fatal("POST /decode: request body has no content")
	}
	for _, media := range dec.RequestBody.Content {
		if media.Schema == nil || !strings.HasSuffix(media.Schema.Ref, "_Big") {
			t.Errorf("POST /decode: request schema %+v, want $ref to Big", media.Schema)
		}
	}
}

func checkPropTypes(t *testing.T, where string, schemas, props map[string]*intspec.Schema, want map[string]string) {
	t.Helper()
	for name := range want {
		p := props[name]
		if p == nil {
			t.Errorf("%s: property %q missing", where, name)
			continue
		}
		// An unquoted named type is emitted as a $ref; compare what it resolves to.
		got := p
		for got != nil && got.Ref != "" {
			got = schemas[got.Ref[strings.LastIndex(got.Ref, "/")+1:]]
		}
		if got == nil || got.Type != want[name] {
			gotType := "<unresolved ref>"
			if got != nil {
				gotType = got.Type
			}
			t.Errorf("%s: property %q: got type %q, want %q", where, name, gotType, want[name])
		}
	}
}
