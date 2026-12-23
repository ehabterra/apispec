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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

const (
	clashComponent = "github_com_ehabterra_apispec_testdata_registry_name_clash_Clash"
	clashOwnUUID   = "github_com_ehabterra_apispec_testdata_registry_name_clash_uuid_UUID"
	clashUUID      = "example_org_other_uuid_UUID"
)

// TestTestdata_RegistryNameClash guards issue #983: types called uuid.UUID,
// decimal.Decimal and json.RawMessage that are not the well-known ones were
// documented as a UUID string, a decimal string and arbitrary JSON.
func TestTestdata_RegistryNameClash(t *testing.T) {
	out := loadTestdata(t, "registry_name_clash", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	clash := clashSchema(t, out)
	for field, want := range map[string]string{
		"id": clashUUID, "ids": clashUUID, "own": clashOwnUUID,
		"price": "example_org_other_decimal_Decimal", "raw": "example_org_other_json_RawMessage",
	} {
		sch := clash.Properties[field]
		if sch == nil || versionedRefName(sch) != want {
			t.Errorf("Clash.%s = %+v, want a reference to %s", field, sch, want)
		}
	}
	// Another module's struct has no fields here, but it is an object.
	for _, name := range []string{clashUUID, "example_org_other_decimal_Decimal", "example_org_other_json_RawMessage"} {
		if sch := out.Components.Schemas[name]; sch == nil || sch.Type != "object" || sch.Format != "" {
			t.Errorf("%s = %+v, want an object", name, sch)
		}
	}
	if own := out.Components.Schemas[clashOwnUUID]; own == nil || own.Properties["node"] == nil {
		t.Errorf("%s = %+v, want its own field", clashOwnUUID, own)
	}
	if known := clash.Properties["any"]; known == nil || known.Type != "" || known.Ref != "" {
		t.Errorf("Clash.any = %+v, want encoding/json's RawMessage as any JSON", known)
	}

	// Written in place or held in a variable, the body is the same type.
	for _, path := range []string{"/inline", "/variable"} {
		item, ok := out.Paths[path]
		if !ok || item.Get == nil {
			t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
		sch := item.Get.Responses["200"].Content["application/json"].Schema
		if sch == nil || versionedRefName(sch) != clashUUID {
			t.Errorf("GET %s = %+v, want a reference to %s", path, sch, clashUUID)
		}
	}
}

// TestTestdata_RegistryNameClashConfig: a name written in the user's typeMapping
// keeps matching by its short form.
func TestTestdata_RegistryNameClashConfig(t *testing.T) {
	cfg := spec.DefaultHTTPConfig()
	cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{
		GoType: "uuid.UUID", OpenAPIType: &intspec.Schema{Type: "string", Format: "from-config"},
	})
	clash := clashSchema(t, loadTestdata(t, "registry_name_clash", cfg))
	for _, field := range []string{"id", "own"} {
		if sch := clash.Properties[field]; sch == nil || sch.Format != "from-config" {
			t.Errorf("Clash.%s = %+v, want the typeMapping entry", field, sch)
		}
	}
}

func clashSchema(t *testing.T, out *spec.OpenAPISpec) *spec.Schema {
	t.Helper()
	sch, ok := out.Components.Schemas[clashComponent]
	if !ok {
		t.Fatalf("component %q missing; have %v", clashComponent, slices.Collect(maps.Keys(out.Components.Schemas)))
	}
	return sch
}
