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

// TestTestdata_MapDiveRules guards issue #979: rules after `dive` constrain a
// map's values as they do a list's items, and the rules of its keys stay off
// them.
func TestTestdata_MapDiveRules(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "map_dive_rules", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	rules := schemaBySuffix(out.Components.Schemas, "_Rules")
	if rules == nil {
		t.Fatalf("Rules component missing; have %v", mapSchemaKeys(out.Components.Schemas))
	}

	const (
		plain = `{"type":"object","additionalProperties":{"type":"string"}}`
		ref   = `{"$ref":"#/components/schemas/example_com_map_dive_rules_`
	)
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
	for name, want := range map[string]string{
		"list":     `{"type":"array","items":{"type":"string","maxLength":5}}`,
		"map":      `{"type":"object","additionalProperties":{"type":"string","maxLength":5}}`,
		"both":     `{"type":"object","maxProperties":3,"additionalProperties":{"type":"string","format":"email"}}`,
		"keys":     `{"type":"object","additionalProperties":{"type":"string","maxLength":5}}`,
		"onlyKeys": `{"type":"object","minProperties":1,"additionalProperties":{"type":"string"}}`,
		"lists": `{"type":"object","maxProperties":4,"additionalProperties":` +
			`{"type":"array","minItems":1,"maxItems":2,"items":{"type":"string","minLength":3}}}`,
		"deep": `{"type":"object","additionalProperties":` +
			`{"type":"object","maxProperties":2,"additionalProperties":{"type":"string","maxLength":4}}}`,
		"scores": `{"type":"object","additionalProperties":{"type":"integer","format":"int64","minimum":0,"maximum":10}}`,
		"choice": `{"type":"object","additionalProperties":{"type":"string","enum":["on","off"]}}`,
		"named": `{"allOf":[` + ref + `Labels"}],"maxProperties":6,` +
			`"additionalProperties":{"type":"string","maxLength":7}}`,
		"items":     `{"type":"object","additionalProperties":` + ref + `Item"}}`,
		"free":      plain,
		"freeNamed": ref + `Labels"}`,
	} {
		check(name, rules.Properties[name], want)
	}
	// The named type's component is shared, so it keeps no rule of one field.
	check("Labels", schemaBySuffix(out.Components.Schemas, "_Labels"), plain)
}
