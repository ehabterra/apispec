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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ContainerLimits guards issue #973: `gte`/`lte` on a list limit
// its items as `min`/`max` do, and the limits of a map are emitted as
// minProperties/maxProperties, zero included.
func TestTestdata_ContainerLimits(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "container_limits", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	if post := opFor(pathItem(t, out, "/limits"), "POST"); post == nil {
		t.Fatalf("POST /limits missing; have %v", mapPathKeys(out.Paths))
	}
	limits := schemaBySuffix(out.Components.Schemas, "_Limits")
	if limits == nil {
		t.Fatalf("Limits component missing; have %v", mapSchemaKeys(out.Components.Schemas))
	}

	keywords := []string{
		"minItems", "maxItems", "minProperties", "maxProperties",
		"minimum", "maximum", "minLength", "maxLength",
	}
	check := func(name string, schema *spec.Schema, want map[string]float64) {
		t.Helper()
		if schema == nil {
			t.Errorf("%s has no schema", name)
			return
		}
		raw, err := json.Marshal(schema)
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("unmarshal %s: %v", name, err)
		}
		for _, keyword := range keywords {
			value, declared := want[keyword]
			if gotValue, ok := got[keyword]; ok != declared || (ok && gotValue != value) {
				t.Errorf("%s %s = %v (present %v), want %v (present %v)", name, keyword, gotValue, ok, value, declared)
			}
		}
	}

	for name, want := range map[string]map[string]float64{
		"tags":   {"minItems": 1, "maxItems": 5},
		"empty":  {"minItems": 0, "maxItems": 0},
		"nested": {},
		"labels": {"minProperties": 1, "maxProperties": 5},
		"fixed":  {"minProperties": 3, "maxProperties": 3},
		"groups": {"minProperties": 0, "maxProperties": 4},
		"any":    {"maxProperties": 0},
		// The array's own size is the tighter limit; a negative count is none.
		"pair":     {"minItems": 2, "maxItems": 2},
		"negative": {"maxItems": 5},
		"freeList": {},
		"freeMap":  {},
		// Not mapped on numbers and strings (docs/LIMITATIONS.md).
		"age":  {},
		"name": {},
	} {
		check(name, limits.Properties[name], want)
	}

	// Rules after `dive` limit the inner lists; a map's limits stay off its values.
	if nested := limits.Properties["nested"]; nested != nil {
		check("nested items", nested.Items, map[string]float64{"minItems": 1, "maxItems": 2})
	}
	if groups := limits.Properties["groups"]; groups != nil {
		check("groups values", groups.AdditionalProperties, nil)
	}
}
