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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_NamedContainerLimits guards issue #974: a validate limit on a
// field of a named slice or map type sits beside the reference, and the
// component the other fields share carries none of them.
func TestTestdata_NamedContainerLimits(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "named_container_limits", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	for _, path := range []string{"/req", "/tree"} {
		if opFor(pathItem(t, out, path), "POST") == nil {
			t.Errorf("POST %s missing; have %v", path, mapPathKeys(out.Paths))
		}
	}

	// Each schema as JSON, with the fixture's package left out of the names.
	render := func(schema *spec.Schema) any {
		t.Helper()
		raw, err := json.Marshal(schema)
		if err != nil {
			t.Fatal(err)
		}
		return decode(t, strings.ReplaceAll(string(raw), "example_com_named_container_limits_", ""))
	}

	for component, want := range map[string]string{
		"_Trees":  `{"type":"array","items":{"$ref":"#/components/schemas/Tree"}}`,
		"_Names":  `{"type":"array","items":{"type":"string"}}`,
		"_Labels": `{"type":"object","additionalProperties":{"type":"string"}}`,
		"_Items":  `{"type":"array","items":{"$ref":"#/components/schemas/Item"}}`,
	} {
		if got := render(schemaBySuffix(out.Components.Schemas, component)); !reflect.DeepEqual(got, decode(t, want)) {
			t.Errorf("component %s = %v, want %s", component, got, want)
		}
	}

	const (
		names  = `"allOf":[{"$ref":"#/components/schemas/Names"}]`
		labels = `"allOf":[{"$ref":"#/components/schemas/Labels"}]`
		items  = `"allOf":[{"$ref":"#/components/schemas/Items"}]`
	)
	for component, fields := range map[string]map[string]string{
		"_Req": {
			"plain":      `{"type":"array","items":{"type":"string"},"maxItems":5}`,
			"named":      `{` + names + `,"maxItems":5}`,
			"bounded":    `{` + names + `,"minItems":1,"maxItems":3}`,
			"pointer":    `{` + names + `,"maxItems":4}`,
			"diving":     `{` + names + `,"maxItems":6,"items":{"type":"string","minLength":2}}`,
			"documented": `{"description":"Documented has a comment of its own.",` + names + `,"minItems":2,"maxItems":2}`,
			"labels":     `{` + labels + `,"maxProperties":7}`,
			"items":      `{` + items + `,"minItems":1}`,
			// No element limit: a plain reference, or the value itself.
			"free":     `{"$ref":"#/components/schemas/Names"}`,
			"required": `{"$ref":"#/components/schemas/Names"}`,
			"single":   `{"$ref":"#/components/schemas/Item"}`,
			"code":     `{"type":"string","maxLength":8}`,
		},
		"_Tree": {
			"children": `{"allOf":[{"$ref":"#/components/schemas/Trees"}],"maxItems":5}`,
			"again":    `{` + names + `,"maxItems":9}`,
			"two":      `{` + names + `,"maxItems":1}`,
		},
	} {
		schema := schemaBySuffix(out.Components.Schemas, component)
		if schema == nil {
			t.Fatalf("%s component missing; have %v", component, mapSchemaKeys(out.Components.Schemas))
		}
		for name, want := range fields {
			if got := render(schema.Properties[name]); !reflect.DeepEqual(got, decode(t, want)) {
				t.Errorf("%s.%s = %v, want %s", component, name, got, want)
			}
		}
	}
}

// decode reads JSON into plain values, so two schemas compare by content.
func decode(t *testing.T, raw string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return value
}
