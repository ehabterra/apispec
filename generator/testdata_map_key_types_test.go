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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_MapKeyTypes guards issue #978: a map documents its values'
// type under every key encoding/json can write, and nothing under the others.
func TestTestdata_MapKeyTypes(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "map_key_types", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	check := func(name string, schema *spec.Schema, want string) {
		t.Helper()
		raw, err := json.Marshal(schema)
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		if got := strings.ReplaceAll(string(raw), "example_com_map_key_types_", ""); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}

	const (
		text  = `{"type":"object","additionalProperties":{"type":"string"}}`
		items = `{"type":"object","additionalProperties":{"$ref":"#/components/schemas/Item"}}`
	)
	for component, fields := range map[string]map[string]string{
		"_Maps": {
			"byString": text,
			"byInt":    text,
			"byUint":   `{"type":"object","additionalProperties":{"type":"integer","format":"int64"}}`,
			"byName":   text,
			"byNumber": items,
			"bySerial": text,
			"byPoint":  text,
			"byMark":   text,
			"byRegion": items,
			"bySlot":   text,
			"byAddr":   text,
			"lists":    `{"type":"object","additionalProperties":{"type":"array","items":{"$ref":"#/components/schemas/Item"}}}`,
			"nested":   `{"type":"object","additionalProperties":{"type":"object","additionalProperties":{"type":"array","items":{"type":"string"}}}}`,
		},
		"_Refused": {
			"byFloat": `{"type":"object"}`,
			"byItem":  `{"type":"object"}`,
			"bySpot":  `{"type":"object"}`,
		},
	} {
		schema := schemaBySuffix(out.Components.Schemas, component)
		if schema == nil {
			t.Fatalf("%s component missing; have %v", component, mapSchemaKeys(out.Components.Schemas))
		}
		for name, want := range fields {
			check(component+"."+name, schema.Properties[name], want)
		}
	}

	// A map that is the whole body, not a field.
	get := opFor(pathItem(t, out, "/counts"), "GET")
	if get == nil {
		t.Fatalf("GET /counts missing; have %v", mapPathKeys(out.Paths))
	}
	check("/counts body", get.Responses["200"].Content["application/json"].Schema, items)
}
