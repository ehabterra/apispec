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
	"encoding/json"
	"reflect"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_NamedElementLimits: rules after `dive` on elements of a named list
// or map sit beside the element's $ref (issue #992).
func TestTestdata_NamedElementLimits(t *testing.T) {
	out := loadTestdata(t, "named_element_limits", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	req := schemaBySuffix(out.Components.Schemas, "_Req")
	if req == nil {
		t.Fatalf("Req component missing; have %v", mapSchemaKeys(out.Components.Schemas))
	}
	check := func(name string, schema *spec.Schema, want string) {
		t.Helper()
		raw, err := json.Marshal(schema)
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		if !reflect.DeepEqual(decode(t, string(raw)), decode(t, want)) {
			t.Errorf("%s = %s, want %s", name, raw, want)
		}
	}

	const (
		ref    = `{"$ref":"#/components/schemas/example_com_named_element_limits_`
		row    = ref + `Row"}`
		counts = ref + `Counts"}`
	)
	for name, want := range map[string]string{
		"plain":    `{"type":"array","items":{"type":"array","maxItems":3,"items":{"type":"string"}}}`,
		"rows":     `{"type":"array","items":{"allOf":[` + row + `],"maxItems":3}}`,
		"maps":     `{"type":"array","items":{"allOf":[` + counts + `],"maxProperties":3}}`,
		"pointers": `{"type":"array","items":{"allOf":[` + row + `],"minItems":1}}`,
		"values": `{"type":"object","maxProperties":9,"additionalProperties":` +
			`{"allOf":[` + row + `],"minItems":2,"maxItems":2}}`,
		"counted": `{"type":"object","additionalProperties":{"allOf":[` + counts + `],"minProperties":1,"maxProperties":4}}`,
		"deep": `{"type":"array","maxItems":8,"items":` +
			`{"allOf":[` + row + `],"maxItems":3,"items":{"type":"string","minLength":2}}}`,
		"nested": `{"type":"array","items":{"type":"array","maxItems":5,"items":{"allOf":[` + row + `],"maxItems":6}}}`,
		"named":  `{"allOf":[` + ref + `Grid"}],"maxItems":7,"items":{"allOf":[` + row + `],"maxItems":4}}`,

		"free":     `{"type":"array","items":` + row + `}`,
		"required": `{"type":"array","items":` + row + `}`,
		"items":    `{"type":"array","items":` + ref + `Item"}}`,
	} {
		check(name, req.Properties[name], want)
	}

	// The components are shared, so they keep no limit of one field.
	for name, want := range map[string]string{
		"_Row":    `{"type":"array","items":{"type":"string"}}`,
		"_Counts": `{"type":"object","additionalProperties":{"type":"integer","format":"int64"}}`,
		"_Grid":   `{"type":"array","items":` + row + `}`,
	} {
		check(name, schemaBySuffix(out.Components.Schemas, name), want)
	}
}
