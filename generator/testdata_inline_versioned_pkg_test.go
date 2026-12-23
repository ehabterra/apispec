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
	"path/filepath"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_InlineVersionedPackage locks in #982: a type written in place
// (`lib.T{}`, `lib.Num(1)`) was rendered through a path that drops the /vN
// segment, so one in a /v2 module was named `..._lib_T`, apart from the same
// type through a variable, `..._lib_v2_T`. A path whose last element is not the
// package name (`foo.v4`) came out as yet another name, `..._foo_v4_foo_Doc`.
func TestTestdata_InlineVersionedPackage(t *testing.T) {
	g := NewGenerator(spec.DefaultHTTPConfig())
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "inline_versioned_pkg", "app"))
	if err != nil || out == nil {
		t.Fatalf("generate: %v", err)
	}
	noDanglingRefs(t, out)

	const (
		libT  = "example_org_ext_lib_v2_T"
		libN  = "example_org_ext_lib_v2_Num"
		fooD  = "example_org_ext_foo_v4_Doc"
		short = "example_org_ext_lib_T"
	)
	ref := func(path string) string {
		t.Helper()
		item, ok := out.Paths[path]
		if !ok {
			t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
		resp, ok := item.Get.Responses["200"]
		if !ok {
			t.Fatalf("GET %s: no 200", path)
		}
		sch := resp.Content["application/json"].Schema
		if sch == nil {
			t.Fatalf("GET %s: no schema", path)
		}
		return versionedRefName(sch)
	}

	for path, want := range map[string]string{
		"/value": libT, "/pointer": libT, "/slice": libT, "/map": libT,
		"/helper": libT, "/variable": libT, "/default": libT,
		"/convert": libN, "/dotted": fooD, "/dotted-var": fooD,
	} {
		if got := ref(path); got != want {
			t.Errorf("GET %s: component %q, want %q", path, got, want)
		}
	}

	// One component per type, not one per spelling.
	for name := range out.Components.Schemas {
		if name == short || strings.HasPrefix(name, "example_org_ext_foo_v4_foo_") {
			t.Errorf("component %q names the package by its last path element", name)
		}
	}

	// A well-known type in a /v5 module keeps its format, inline or not.
	for _, path := range []string{"/uuid", "/uuid-var"} {
		sch := out.Paths[path].Get.Responses["200"].Content["application/json"].Schema
		if sch == nil || sch.Type != "string" || sch.Format != "uuid" {
			t.Errorf("GET %s: want string/uuid, got %+v", path, sch)
		}
	}
	if sch := out.Paths["/uuid-list"].Get.Responses["200"].Content["application/json"].Schema; sch == nil || sch.Items == nil || sch.Items.Format != "uuid" {
		t.Errorf("GET /uuid-list: want an array of uuid, got %+v", sch)
	}

	// Functions, constants and variables selected from a /v2 package are not
	// types and render as before.
	for _, path := range []string{"/label", "/version"} {
		item := out.Paths[path]
		sch := item.Get.Responses["200"].Content["application/json"].Schema
		if sch == nil || sch.Type != "string" {
			t.Errorf("GET %s: want an inline string, got %+v", path, sch)
		}
	}
}

func versionedRefName(s *intspec.Schema) string {
	for _, sub := range []*intspec.Schema{s, s.Items, s.AdditionalProperties} {
		if sub != nil && sub.Ref != "" {
			return sub.Ref[strings.LastIndexByte(sub.Ref, '/')+1:]
		}
	}
	return ""
}

// TestTestdata_InlineVersionedPackageConfig: configuration written without the
// version keeps applying to a type of a /vN package, written in place or held in
// a variable. Both lists are keyed the way the docs show them.
func TestTestdata_InlineVersionedPackageConfig(t *testing.T) {
	num := &intspec.Schema{Type: "integer", Format: "int-from-config"}
	for _, goType := range []string{"lib.Num", "example.org/ext/lib.Num", "example.org/ext/lib/v2.Num"} {
		t.Run("typeMapping "+goType, func(t *testing.T) {
			cfg := spec.DefaultHTTPConfig()
			cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{GoType: goType, OpenAPIType: num})
			out := generateInlineVersioned(t, cfg)
			for _, path := range []string{"/convert", "/num-var"} {
				sch := out.Paths[path].Get.Responses["200"].Content["application/json"].Schema
				if sch == nil || sch.Format != "int-from-config" {
					t.Errorf("GET %s: want the configured schema, got %+v", path, sch)
				}
			}
		})
	}

	for _, name := range []string{"example.org/ext/lib.T", "example.org/ext/lib/v2.T"} {
		t.Run("externalTypes "+name, func(t *testing.T) {
			cfg := spec.DefaultHTTPConfig()
			cfg.ExternalTypes = append(cfg.ExternalTypes, intspec.ExternalType{
				Name: name, OpenAPIType: &intspec.Schema{Type: "object", Description: "from config"},
			})
			out := generateInlineVersioned(t, cfg)
			noDanglingRefs(t, out)
			for _, path := range []string{"/value", "/variable"} {
				item := out.Paths[path]
				if got := versionedRefName(item.Get.Responses["200"].Content["application/json"].Schema); got != "example_org_ext_lib_v2_T" {
					t.Errorf("GET %s: component %q", path, got)
				}
			}
			if c := out.Components.Schemas["example_org_ext_lib_v2_T"]; c == nil || c.Description != "from config" {
				t.Errorf("component is not the configured one: %+v", c)
			}
		})
	}
}

// A typeMapping written with a full versioned path is that package's alone, and
// an externalTypes entry for another uuid leaves gofrs v5 its format, inline and
// through a variable.
func TestTestdata_InlineVersionedPackageNoCrossModule(t *testing.T) {
	cfg := spec.DefaultHTTPConfig()
	cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{
		GoType: "example.org/ext/lib/v2.T", OpenAPIType: &intspec.Schema{Type: "string", Format: "from-config"},
	})
	cfg.ExternalTypes = append(cfg.ExternalTypes, intspec.ExternalType{
		Name: "github.com/google/uuid.UUID", OpenAPIType: &intspec.Schema{Type: "object"},
	})
	out := generateInlineVersioned(t, cfg)
	noDanglingRefs(t, out)
	schemaOf := func(path string) *intspec.Schema {
		return out.Paths[path].Get.Responses["200"].Content["application/json"].Schema
	}
	for _, path := range []string{"/value", "/variable"} {
		if s := schemaOf(path); s == nil || s.Format != "from-config" {
			t.Errorf("GET %s: want the configured schema for lib/v2.T, got %+v", path, s)
		}
	}
	for _, path := range []string{"/other", "/other-var"} {
		if got := versionedRefName(schemaOf(path)); got != "other_net_bbb_v2_T" {
			t.Errorf("GET %s: component %q, want bbb's own other_net_bbb_v2_T", path, got)
		}
	}
	for _, path := range []string{"/uuid", "/uuid-var"} {
		if s := schemaOf(path); s == nil || s.Type != "string" || s.Format != "uuid" {
			t.Errorf("GET %s: want string/uuid, got %+v", path, s)
		}
	}
}

func generateInlineVersioned(t *testing.T, cfg *spec.APISpecConfig) *spec.OpenAPISpec {
	t.Helper()
	out, err := NewGenerator(cfg).GenerateFromDirectory(filepath.Join("..", "testdata", "inline_versioned_pkg", "app"))
	if err != nil || out == nil {
		t.Fatalf("generate: %v", err)
	}
	return out
}
