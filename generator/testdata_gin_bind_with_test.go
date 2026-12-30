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
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

func TestGinBindWithExternalOverride(t *testing.T) {
	cfg := spec.DefaultGinConfig()
	cfg.ExternalTypes = append(cfg.ExternalTypes, spec.ExternalType{Name: "github.com/ehabterra/apispec/testdata/gin_bind_with.Count", OpenAPIType: &spec.Schema{Type: "string", Format: "custom-count"}})
	out := loadTestdata(t, "gin_bind_with", cfg)
	op := out.Paths["/shadowed"].Post
	if op == nil || op.RequestBody == nil {
		t.Fatal("missing XML body")
	}
	schema := op.RequestBody.Content["application/xml"].Schema
	if schema != nil && schema.Ref != "" {
		schema = out.Components.Schemas[strings.TrimPrefix(schema.Ref, "#/components/schemas/")]
	}
	if schema == nil || schema.Format != "custom-count" {
		t.Errorf("lost external override: %+v", schema)
	}
}

// TestGinBindWithNoBodyForGetSetting: a pattern written in a user's own config
// decides with its setting, not with its text or framework, whether the call
// reads a body on a GET.
func TestGinBindWithNoBodyForGetSetting(t *testing.T) {
	for _, noBody := range []bool{true, false} {
		cfg := spec.DefaultGinConfig()
		cfg.Framework.RequestBodyPatterns = []spec.RequestBodyPattern{{
			CallRegex: "^(ShouldBind|Bind)$", TypeFromArg: true, Deref: true,
			RecvTypeRegex: `gin\.\*?Context$`, NoBodyForGetMethods: noBody,
		}}
		out := loadTestdata(t, "gin_bind_with", cfg)
		for _, path := range []string{"/auto-get", "/should-get"} {
			op := out.Paths[path].Get
			if op == nil {
				t.Fatalf("no GET %s", path)
			}
			if got := op.RequestBody == nil; got != noBody {
				t.Errorf("noBodyForGetMethods %v: GET %s has no body = %v", noBody, path, got)
			}
		}
	}
}

// TestTestdata_GinBindWith pins issue #1080: gin's MustBindWith,
// ShouldBindWith, BindWith, ShouldBindBodyWith and their short forms document
// the request body under the media type named by the binder (or query/header
// parameters when binding.Query / binding.Header is passed).
func TestTestdata_GinBindWith(t *testing.T) {
	out := loadTestdata(t, "gin_bind_with", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertBody := func(path, method string, want map[string]string) {
		t.Helper()
		item, ok := out.Paths[path]
		if !ok {
			t.Fatalf("no path %s", path)
		}
		op := operationFor(&item, method)
		if op == nil {
			t.Fatalf("%s has no %s operation", path, method)
		}
		if op.RequestBody == nil {
			t.Fatalf("%s %s: missing requestBody, want media types %v", method, path, want)
		}
		gotKeys := make([]string, 0, len(op.RequestBody.Content))
		for ct := range op.RequestBody.Content {
			gotKeys = append(gotKeys, ct)
		}
		slices.Sort(gotKeys)
		wantKeys := make([]string, 0, len(want))
		for ct := range want {
			wantKeys = append(wantKeys, ct)
		}
		slices.Sort(wantKeys)
		if !slices.Equal(gotKeys, wantKeys) {
			t.Errorf("%s %s: requestBody media types = %v, want %v", method, path, gotKeys, wantKeys)
		}
		for ct, suffix := range want {
			mt, ok := op.RequestBody.Content[ct]
			if !ok || mt.Schema == nil {
				t.Errorf("%s %s: missing schema for %q", method, path, ct)
				continue
			}
			if !strings.HasSuffix(mt.Schema.Ref, suffix) {
				t.Errorf("%s %s [%s]: schema ref = %q, want suffix %q", method, path, ct, mt.Schema.Ref, suffix)
			}
		}
	}

	op := out.Paths["/tagged"].Post
	if op == nil || op.RequestBody == nil {
		t.Fatal("missing /tagged POST body")
	}
	body := op.RequestBody
	for ct, key := range map[string]string{
		"application/json":                  "title",
		"application/xml":                   "entry",
		"multipart/form-data":               "item",
		"application/x-www-form-urlencoded": "item",
	} {
		schema := body.Content[ct].Schema
		if schema != nil && schema.Ref != "" {
			schema = out.Components.Schemas[strings.TrimPrefix(schema.Ref, "#/components/schemas/")]
		}
		if schema == nil || schema.Properties[key] == nil || !slices.Contains(schema.Required, key) {
			t.Errorf("%s: expected required property %q, got %+v", ct, key, schema)
		} else if (schema.Properties["hidden"] != nil) != (ct == "application/json") {
			t.Errorf("%s: unexpected hidden field visibility", ct)
		} else if ct != "application/json" && (schema.Properties["base_id"] == nil || schema.Properties["id"] != nil) {
			t.Errorf("%s: missing promoted base_id", ct)
		}
	}

	assertBody("/saved", "POST", map[string]string{"application/xml": "_Item"})
	assertBody("/normalized", "POST", map[string]string{"application/json": "_Item"})
	shadow := out.Paths["/shadowed"].Post
	if shadow == nil || shadow.RequestBody == nil {
		t.Fatal("missing XML bind after inner scope")
	}
	count := shadow.RequestBody.Content["application/xml"].Schema
	if count == nil || count.Properties["value"] == nil || count.Properties["value"].Type != "integer" {
		t.Errorf("XML count should remain numeric: %+v", count)
	}
	// Issue #1080 reproduction: helper switching between binding.JSON and binding.Form.
	assertBody("/items", "POST", map[string]string{
		"application/json":                  "_Item",
		"application/x-www-form-urlencoded": "_Item",
	})

	assertBody("/xml", "POST", map[string]string{"application/xml": "_Item"})
	assertBody("/yaml", "POST", map[string]string{"application/yaml": "_Item"})
	assertBody("/toml", "POST", map[string]string{"application/toml": "_Item"})
	assertBody("/multipart", "POST", map[string]string{"multipart/form-data": "_UploadForm"})
	assertBody("/form-post", "POST", map[string]string{"application/x-www-form-urlencoded": "_Item"})
	assertBody("/legacy-bind-with", "POST", map[string]string{"application/json": "_Item"})

	assertBody("/body-with", "POST", map[string]string{"application/json": "_Item"})
	assertBody("/body-with-json", "POST", map[string]string{"application/json": "_Item"})
	assertBody("/body-with-xml", "POST", map[string]string{"application/xml": "_Item"})
	assertBody("/body-with-yaml", "POST", map[string]string{"application/yaml": "_Item"})
	assertBody("/body-with-toml", "POST", map[string]string{"application/toml": "_Item"})
	assertBody("/short-xml", "POST", map[string]string{"application/xml": "_Item"})
	assertBody("/bind", "POST", map[string]string{"application/json": "_Item"})

	// binding.Query and binding.Header bind parameters, never a requestBody.
	assertBoundParams(t, out, "/search", "GET", []boundParam{
		{name: "q", in: "query", typ: "string", required: true},
		{name: "limit", in: "query", typ: "integer"},
	})
	if rb := out.Paths["/search"].Get.RequestBody; rb != nil {
		t.Errorf("GET /search binds binding.Query, yet documents a requestBody: %+v", rb)
	}

	assertBoundParams(t, out, "/headers", "GET", []boundParam{
		{name: "X-Tenant", in: "header", typ: "string", required: true},
	})
	if rb := out.Paths["/headers"].Get.RequestBody; rb != nil {
		t.Errorf("GET /headers binds binding.Header, yet documents a requestBody: %+v", rb)
	}

	// Binder forwarded through a helper parameter.
	assertBoundParams(t, out, "/wrapped-query", "GET", []boundParam{
		{name: "q", in: "query", typ: "string", required: true},
		{name: "limit", in: "query", typ: "integer"},
	})
	if rb := out.Paths["/wrapped-query"].Get.RequestBody; rb != nil {
		t.Errorf("GET /wrapped-query forwards binding.Query, yet documents a requestBody: %+v", rb)
	}
	assertBody("/wrapped-xml", "POST", map[string]string{"application/xml": "_Item"})

	// Custom binder falls back honestly to the configured default media type.
	assertBody("/custom", "POST", map[string]string{"application/json": "_Item"})

	// Method-receiver wrappers must respect NonBody and resolved media types.
	assertBoundParams(t, out, "/method-query", "GET", []boundParam{
		{name: "q", in: "query", typ: "string", required: true},
		{name: "limit", in: "query", typ: "integer"},
	})
	if rb := out.Paths["/method-query"].Get.RequestBody; rb != nil {
		t.Errorf("GET /method-query binds binding.Query via method wrapper, yet documents a requestBody: %+v", rb)
	}
	assertBody("/method-xml", "POST", map[string]string{"application/xml": "_Item"})

	assertBoundParams(t, out, "/method-dynamic-query", "GET", []boundParam{
		{name: "q", in: "query", typ: "string", required: true},
		{name: "limit", in: "query", typ: "integer"},
	})
	if rb := out.Paths["/method-dynamic-query"].Get.RequestBody; rb != nil {
		t.Errorf("GET /method-dynamic-query binds binding.Query via dynamic method wrapper, yet documents a requestBody: %+v", rb)
	}
	assertBody("/method-dynamic-xml", "POST", map[string]string{"application/xml": "_Item"})
	assertBody("/method-either", "POST", map[string]string{
		"application/json":                  "_Item",
		"application/x-www-form-urlencoded": "_Item",
	})
	assertBody("/local-var-binder", "POST", map[string]string{"application/xml": "_Item"})
	assertBody("/distinct-multi", "POST", map[string]string{
		"application/json":                  "_JSONPayload",
		"application/x-www-form-urlencoded": "_FormPayload",
	})
}

func TestGinBinderSelection(t *testing.T) {
	cfg := spec.DefaultGinConfig()
	const jsonType = "application/vnd.api+json"
	cfg.Defaults.RequestContentType = jsonType
	out := loadTestdata(t, "gin_bind_with", cfg)
	for _, path := range []string{"/auto-get", "/should-get", "/form-get"} {
		if op := out.Paths[path].Get; op == nil || op.RequestBody != nil {
			t.Errorf("%s: expected GET without a body", path)
		}
	}
	check := func(path, media string) *spec.Schema {
		t.Helper()
		op := out.Paths[path].Post
		if op == nil || op.RequestBody == nil || op.RequestBody.Content[media].Schema == nil {
			t.Errorf("%s: missing %s", path, media)
			return &spec.Schema{}
		}
		return op.RequestBody.Content[media].Schema
	}
	for _, path := range []string{"/dynamic-binder", "/conditional-binder", "/body-with-json", "/legacy-bind-with", "/map-or-struct"} {
		check(path, jsonType)
	}
	check("/map-or-struct", "application/xml")
	for path, ct := range map[string]string{"/scalar-xml": "application/xml", "/scalar-form": "application/x-www-form-urlencoded"} {
		schema := check(path, ct)
		if schema.Properties["Code"] == nil || schema.Properties["name"] == nil {
			t.Errorf("%s: want Code and name, got %v", path, schema.Properties)
		}
	}
	if !check("/old-input", "application/xml").Deprecated {
		t.Error("deprecated flag lost on XML input")
	}
}
