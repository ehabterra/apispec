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
	"maps"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ExternalTypeNameClash guards issue #976: example.org/a/v1 and
// example.net/b/v1 are both package v1 and both declare Items and ID, so the
// short name "v1.Items" stands for either of them. Facts learned about one must
// never describe the other.
func TestTestdata_ExternalTypeNameClash(t *testing.T) {
	out := loadTestdata(t, "external_type_name_clash", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	body := func(path string) *spec.Schema {
		t.Helper()
		item, ok := out.Paths[path]
		op := firstOperation(&item)
		if !ok || op == nil {
			t.Fatalf("%s missing; have %v", path, mapPathKeys(out.Paths))
		}
		media, ok := op.Responses["200"].Content["application/json"]
		if !ok || media.Schema == nil {
			t.Fatalf("%s: no JSON schema on 200", path)
		}
		return media.Schema
	}
	component := func(name string) *spec.Schema {
		t.Helper()
		s, ok := out.Components.Schemas[name]
		if !ok {
			t.Fatalf("component %q missing; have %v", name, slices.Collect(maps.Keys(out.Components.Schemas)))
		}
		return s
	}

	// a's Items is only a response body, so there is no fact about it and b's
	// (an array of integers) must not stand in.
	const aItems = "#/components/schemas/example_org_a_v1_Items"
	if got := body("/a"); got.Ref != aItems {
		t.Errorf("/a = {ref:%q type:%q}, want $ref %s", got.Ref, got.Type, aItems)
	}
	component("example_org_a_v1_Items") // noDanglingRefs does not walk response schemas

	usesB := component("github_com_ehabterra_apispec_testdata_external_type_name_clash_UsesB")
	if x := usesB.Properties["x"]; x == nil || x.Type != "array" || x.Items == nil || x.Items.Type != "integer" {
		t.Errorf("UsesB.x = %+v, want an array of integers", x)
	}

	// Both IDs are fields, so each has its own fact.
	ids := component("github_com_ehabterra_apispec_testdata_external_type_name_clash_UsesBothIDs")
	for field, want := range map[string]string{"a": "string", "b": "integer"} {
		if got := ids.Properties[field]; got == nil || got.Type != want {
			t.Errorf("UsesBothIDs.%s = %+v, want type %s", field, got, want)
		}
	}
}
