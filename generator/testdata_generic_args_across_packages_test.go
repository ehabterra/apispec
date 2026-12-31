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

// TestTestdata_GenericArgsAcrossPackages: a type argument is read in the package
// that writes it, not in the package of the generic type (#1269).
func TestTestdata_GenericArgsAcrossPackages(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_args_across_packages", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	deref := func(s *spec.Schema) *spec.Schema {
		if s != nil && s.Ref != "" {
			return out.Components.Schemas[strings.TrimPrefix(s.Ref, "#/components/schemas/")]
		}
		return s
	}
	op := opFor(pathItem(t, out, "/out"), "GET")
	if op == nil {
		t.Fatal("GET /out is missing")
	}
	body := deref(jsonResponseSchema(t, op))
	// at follows a path of field names; "[]" is the element of an array and "{}"
	// the value of a map.
	at := func(path string) *spec.Schema {
		s := body
		for step := range strings.SplitSeq(path, ".") {
			if s == nil {
				t.Fatalf("%s: nothing before %q", path, step)
			}
			switch step {
			case "[]":
				s = deref(s.Items)
			case "{}":
				s = deref(s.AdditionalProperties)
			default:
				s = deref(s.Properties[step])
			}
		}
		return s
	}
	for path, field := range map[string]string{
		"page.rows.[]":        "name",
		"page.byId.{}":        "name",
		"list.[]":             "name",
		"nested.[].[]":        "name",
		"theirs.[]":           "wrong",
		"report.own.rows.[]":  "total",
		"report.own.byId.{}":  "total",
		"report.page.rows.[]": "name",
		"report.page.byId.{}": "name",
	} {
		if s := at(path); s == nil || s.Properties[field] == nil || len(s.Properties) != 1 {
			t.Errorf("%s = %+v, want the Item with the field %q", path, s, field)
		}
	}
}
