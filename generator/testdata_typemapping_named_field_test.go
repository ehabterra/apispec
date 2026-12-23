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
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// A typeMapping for a named type with a basic underlying kind (money.Cents)
// applies to a struct field of that type, and to every field that uses it.
// The field's type used to be flattened to its underlying kind (int64) before
// the mapping was consulted, so the config entry had no effect (issue #930).
func TestTestdata_TypeMappingNamedField(t *testing.T) {
	order := func(t *testing.T, out *spec.OpenAPISpec) *spec.Schema {
		t.Helper()
		if path, ok := out.Paths["/orders"]; !ok || path.Post == nil {
			t.Fatal("POST /orders missing")
		}
		if out.Components == nil {
			t.Fatal("no components")
		}
		s := out.Components.Schemas["example_com_tm_Order"]
		if s == nil {
			t.Fatalf("Order component missing: %v", mapSchemaKeys(out.Components.Schemas))
		}
		return s
	}

	t.Run("full import path mapping", func(t *testing.T) {
		cfg := spec.DefaultHTTPConfig()
		cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{
			GoType:      "example.com/tm/money.Cents",
			OpenAPIType: &spec.Schema{Type: "string"},
		})
		out := loadTestdataWithFixtureConfig(t, "typemapping_named_field", cfg)
		noDanglingRefs(t, out)

		o := order(t, out)
		for _, prop := range []string{"price", "local", "ptr"} {
			p := o.Properties[prop]
			if p == nil {
				t.Errorf("Order.%s missing", prop)
				continue
			}
			if p.Ref != "" || p.Type != "string" {
				t.Errorf("Order.%s = {ref:%q type:%q}, want the mapped inline string", prop, p.Ref, p.Type)
			}
		}
		if p := o.Properties["price"]; p != nil && boundInt(p.MinLength) != 5 {
			t.Errorf("Order.price minLength = %d, want 5 from its validation tag", boundInt(p.MinLength))
		}
		if p := o.Properties["local"]; p != nil && p.MinLength != nil {
			t.Errorf("Order.local minLength = %d, want no constraint from another field", *p.MinLength)
		}
		for _, prop := range []string{"price", "local", "ptr"} {
			if p := o.Properties[prop]; p != nil && len(p.Enum) != 0 {
				t.Errorf("Order.%s = string with enum %v, want no inferred numeric enum", prop, p.Enum)
			}
		}
		// Negative: an unmapped named numeric type still documents as its
		// underlying kind.
		if p := o.Properties["plain"]; p == nil || p.Type != "integer" || p.Format != "uint64" {
			t.Errorf("Order.plain = %+v, want integer/uint64", p)
		}
		// The mapped type is inline, so no component is named after it.
		for name := range out.Components.Schemas {
			if name != "example_com_tm_Order" {
				t.Errorf("unexpected component %q", name)
			}
		}
	})

	t.Run("short pkg-qualified mapping", func(t *testing.T) {
		cfg := spec.DefaultHTTPConfig()
		cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{
			GoType:      "money.Cents",
			OpenAPIType: &spec.Schema{Type: "string", Enum: []any{"zero", "one"}},
		})
		out := loadTestdataWithFixtureConfig(t, "typemapping_named_field", cfg)
		noDanglingRefs(t, out)

		o := order(t, out)
		if p := o.Properties["price"]; p == nil || p.Ref != "" || p.Type != "string" {
			t.Errorf("Order.price = %+v, want the mapped inline string", p)
		} else if len(p.Enum) != 2 || p.Enum[0] != "zero" || p.Enum[1] != "one" {
			t.Errorf("Order.price enum = %v, want explicit mapped values [zero one]", p.Enum)
		}
	})

	t.Run("array mapping keeps item validation local", func(t *testing.T) {
		cfg := spec.DefaultHTTPConfig()
		cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{
			GoType: "money.Cents",
			OpenAPIType: &spec.Schema{
				Type:  "array",
				Items: &spec.Schema{Type: "string"},
			},
		})
		out := loadTestdataWithFixtureConfig(t, "typemapping_named_field", cfg)
		noDanglingRefs(t, out)

		o := order(t, out)
		if p := o.Properties["choice"]; p == nil || p.Items == nil || len(p.Items.Enum) != 2 {
			t.Errorf("Order.choice = %+v, want the two explicitly validated item values", p)
		}
		if p := o.Properties["local"]; p == nil || p.Items == nil || len(p.Items.Enum) != 0 {
			t.Errorf("Order.local = %+v, want no item enum from another field", p)
		}
	})

	t.Run("pointer-only mapping preserves the field fallback", func(t *testing.T) {
		cfg := spec.DefaultHTTPConfig()
		cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{
			GoType:      "*example.com/tm/money.Cents",
			OpenAPIType: &spec.Schema{Type: "string"},
		})
		out := loadTestdataWithFixtureConfig(t, "typemapping_named_field", cfg)
		noDanglingRefs(t, out)

		p := order(t, out).Properties["ptr"]
		if p == nil || p.Ref != "" || p.Type != "integer" || p.Format != "int64" || len(p.Enum) != 2 {
			t.Errorf("Order.ptr = %+v, want the prior inline int64 with numeric enum values", p)
		}
	})

	t.Run("value mapping wins for a pointer field when both keys are configured", func(t *testing.T) {
		cfg := spec.DefaultHTTPConfig()
		cfg.TypeMapping = append(cfg.TypeMapping,
			intspec.TypeMapping{GoType: "*example.com/tm/money.Cents", OpenAPIType: &spec.Schema{Type: "boolean"}},
			intspec.TypeMapping{GoType: "example.com/tm/money.Cents", OpenAPIType: &spec.Schema{Type: "string"}},
		)
		out := loadTestdataWithFixtureConfig(t, "typemapping_named_field", cfg)
		p := order(t, out).Properties["ptr"]
		if p == nil || p.Ref != "" || p.Type != "string" || len(p.Enum) != 0 {
			t.Errorf("Order.ptr = %+v, want the selected string mapping without Go enum values", p)
		}
	})

	t.Run("no mapping falls back to the underlying kind", func(t *testing.T) {
		out := loadTestdataWithFixtureConfig(t, "typemapping_named_field", spec.DefaultHTTPConfig())
		noDanglingRefs(t, out)

		o := order(t, out)
		for _, prop := range []string{"price", "local"} {
			if p := o.Properties[prop]; p == nil || p.Type != "integer" || p.Format != "int64" {
				t.Errorf("Order.%s = %+v, want integer/int64", prop, p)
			} else if len(p.Enum) != 2 {
				t.Errorf("Order.%s enum = %v, want the two inferred numeric constants", prop, p.Enum)
			}
		}
	})
}

// A short-named document must not rewrite a nested reference in the caller's
// mapping. A later generation with full names still needs the original target.
func TestTestdata_TypeMappingSchemaNamesDoNotModifyConfig(t *testing.T) {
	const fullName = "example_com_tm_Order"
	const refPrefix = "#/components/schemas/"
	cfg := spec.DefaultHTTPConfig()
	cfg.Naming.SchemaNames = intspec.NamingShort
	mapped := &spec.Schema{Type: "array", Items: &spec.Schema{Ref: refPrefix + fullName}}
	cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{GoType: "money.Cents", OpenAPIType: mapped})

	check := func(out *spec.OpenAPISpec, name string) {
		t.Helper()
		if out.Components == nil || out.Components.Schemas[name] == nil {
			t.Fatalf("missing %q component", name)
		}
		p := out.Components.Schemas[name].Properties["local"]
		if p == nil || p.Items == nil || p.Items.Ref != refPrefix+name {
			t.Errorf("%s.local = %+v, want array items referencing %s", name, p, name)
		}
	}
	check(loadTestdataWithFixtureConfig(t, "typemapping_named_field", cfg), "Order")
	if mapped.Items.Ref != refPrefix+fullName {
		t.Errorf("configured reference mutated to %q", mapped.Items.Ref)
	}
	cfg.Naming.SchemaNames = intspec.NamingFull
	check(loadTestdataWithFixtureConfig(t, "typemapping_named_field", cfg), fullName)
}
