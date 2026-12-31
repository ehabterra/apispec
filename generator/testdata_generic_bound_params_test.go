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

// TestTestdata_GenericBoundParams: a request struct with type arguments gives its
// parameters their types, and so does a generic type that is not a struct (#1269).
func TestTestdata_GenericBoundParams(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_bound_params", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	const prefix = "github_com_ehabterra_apispec_testdata_generic_bound_params_"
	if out.Components.Schemas[prefix+"T"] != nil {
		t.Error("the type parameter T is documented as a type")
	}

	for path, want := range map[string]map[string]string{
		"/search":     {"after": "integer", "limit": "integer", "value": "integer", "in": "array of integer"},
		"/items/{id}": {"id": "integer"},
	} {
		op := opFor(pathItem(t, out, path), "GET")
		if op == nil {
			t.Fatalf("GET %s is missing", path)
		}
		got := map[string]string{}
		for _, p := range op.Parameters {
			got[p.Name] = p.Schema.Type
			if p.Schema.Items != nil {
				got[p.Name] += " of " + p.Schema.Items.Type
			}
		}
		for name, typ := range want {
			if got[name] != typ {
				t.Errorf("GET %s: parameter %s is %q, want %q", path, name, got[name], typ)
			}
		}
	}

	deref := func(s *spec.Schema) *spec.Schema {
		if s != nil && s.Ref != "" {
			return out.Components.Schemas[strings.TrimPrefix(s.Ref, "#/components/schemas/")]
		}
		return s
	}
	report := func(path string) (second, at, tagged *spec.Schema) {
		op := opFor(pathItem(t, out, path), "GET")
		if op == nil {
			t.Fatalf("GET %s is missing", path)
		}
		props := deref(jsonResponseSchema(t, op)).Properties
		return deref(deref(deref(props["rows"]).Items).Properties["second"]), deref(props["at"].AdditionalProperties), deref(deref(props["tagged"]).Items)
	}
	second, at, tagged := report("/orders")
	for name, s := range map[string]*spec.Schema{"rows[].second": second, "at": at, "tagged[]": tagged} {
		if s == nil || s.Properties["total"] == nil {
			t.Errorf("GET /orders: %s = %+v, want an Order", name, s)
		}
	}
	second, at, _ = report("/times")
	for name, s := range map[string]*spec.Schema{"rows[].second": second, "at": at} {
		if s == nil || s.Format != "date-time" {
			t.Errorf("GET /times: %s = %+v, want a date-time", name, s)
		}
	}
}
