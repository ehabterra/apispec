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
			if suffix == "" { // shape only
				if !plainObject(mt.Schema) {
					t.Errorf("%s %s [%s]: want a plain object, got %+v", method, path, ct, mt.Schema)
				}
			} else if !strings.HasSuffix(mt.Schema.Ref, suffix) {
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

	if !plainObject(body.Content["application/xml"].Schema) {
		t.Errorf("XML lists names: %+v", body.Content["application/xml"].Schema)
	}

	assertBody("/saved", "POST", map[string]string{"application/xml": ""})
	assertBody("/normalized", "POST", map[string]string{"application/json": "_Item"})
	shadow := out.Paths["/shadowed"].Post
	if shadow == nil || shadow.RequestBody == nil {
		t.Fatal("missing XML bind after inner scope")
	}
	if count := shadow.RequestBody.Content["application/xml"].Schema; !plainObject(count) {
		t.Errorf("shadowed XML body = %+v", count)
	}
	// Issue #1080 reproduction: helper switching between binding.JSON and binding.Form.
	assertBody("/items", "POST", map[string]string{
		"application/json":                  "_Item",
		"application/x-www-form-urlencoded": "_Item",
	})

	assertBody("/xml", "POST", map[string]string{"application/xml": ""})
	assertBody("/yaml", "POST", map[string]string{"application/yaml": ""})
	assertBody("/toml", "POST", map[string]string{"application/toml": "_Item"})
	assertBody("/multipart", "POST", map[string]string{"multipart/form-data": "_UploadForm"})
	assertBody("/form-post", "POST", map[string]string{"application/x-www-form-urlencoded": "_Item"})
	assertBody("/legacy-bind-with", "POST", map[string]string{"application/json": "_Item"})

	assertBody("/body-with", "POST", map[string]string{"application/json": "_Item"})
	assertBody("/body-with-json", "POST", map[string]string{"application/json": "_Item"})
	assertBody("/body-with-xml", "POST", map[string]string{"application/xml": ""})
	assertBody("/body-with-yaml", "POST", map[string]string{"application/yaml": ""})
	assertBody("/body-with-toml", "POST", map[string]string{"application/toml": "_Item"})
	assertBody("/short-xml", "POST", map[string]string{"application/xml": ""})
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
	assertBody("/wrapped-xml", "POST", map[string]string{"application/xml": ""})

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
	assertBody("/method-xml", "POST", map[string]string{"application/xml": ""})

	assertBoundParams(t, out, "/method-dynamic-query", "GET", []boundParam{
		{name: "q", in: "query", typ: "string", required: true},
		{name: "limit", in: "query", typ: "integer"},
	})
	if rb := out.Paths["/method-dynamic-query"].Get.RequestBody; rb != nil {
		t.Errorf("GET /method-dynamic-query binds binding.Query via dynamic method wrapper, yet documents a requestBody: %+v", rb)
	}
	assertBody("/method-dynamic-xml", "POST", map[string]string{"application/xml": ""})
	assertBody("/method-either", "POST", map[string]string{
		"application/json":                  "_Item",
		"application/x-www-form-urlencoded": "_Item",
	})
	assertBody("/local-var-binder", "POST", map[string]string{"application/xml": ""})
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
	form := check("/scalar-form", "application/x-www-form-urlencoded")
	if form.Properties["Code"] == nil || form.Properties["name"] == nil {
		t.Errorf("/scalar-form: want Code and name, got %v", form.Properties)
	}
	if !plainObject(check("/scalar-xml", "application/xml")) {
		t.Error("/scalar-xml lists names")
	}
	if !check("/old-input", "application/xml").Deprecated {
		t.Error("deprecated flag lost on XML input")
	}
}

// TestGinBindWithNoBodyPerVerb: a call that takes no body on GET takes none
// from the GET operation alone, whichever verb the registration names first;
// the other verbs of the registration keep it. gin's Any is documented as one
// operation that stands for every verb, so it keeps the body.
func TestGinBindWithNoBodyPerVerb(t *testing.T) {
	out := loadTestdata(t, "gin_bind_with", spec.DefaultGinConfig())
	for path, verb := range map[string]string{
		"/match-get-post":  "POST",
		"/match-get-patch": "PATCH",
		"/match-patch-get": "PATCH",
		"/wrapped-match":   "PUT",
	} {
		item := out.Paths[path]
		if item.Get == nil || item.Get.RequestBody != nil {
			t.Errorf("GET %s: want an operation with no body, got %+v", path, item.Get)
		}
		if op := operationFor(&item, verb); op == nil || op.RequestBody == nil {
			t.Errorf("%s %s: lost the request body", verb, path)
		}
	}
	item := out.Paths["/any-body"]
	if item.Get == nil && item.Post == nil {
		t.Fatal("no /any-body")
	}
	for _, op := range []*spec.Operation{item.Get, item.Post} {
		if op != nil && op.RequestBody == nil {
			t.Error("/any-body: lost the request body")
		}
	}
	if op := out.Paths["/wrapped-get"].Get; op == nil || op.RequestBody != nil {
		t.Errorf("GET /wrapped-get: want no body, got %+v", op)
	}
	// gin reads no FormPost body on GET either.
	if op := out.Paths["/form-post-get"].Get; op == nil || op.RequestBody != nil {
		t.Errorf("GET /form-post-get: want no body, got %+v", op)
	}
}

// plainObject reports a schema that says "an object" and names nothing.
func plainObject(s *spec.Schema) bool {
	return s != nil && s.Type == "object" && s.Ref == "" && len(s.Properties) == 0
}

// TestGinBindWithUnprovedNames: a body no earlier release documented lists no
// XML or YAML field names, and form names only where the layout is JSON's;
// BindXML and BindYAML keep the schema they had.
func TestGinBindWithUnprovedNames(t *testing.T) {
	out := loadTestdata(t, "gin_bind_with", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	body := func(path, media string) *spec.Schema {
		t.Helper()
		op := out.Paths[path].Post
		if op == nil || op.RequestBody == nil || op.RequestBody.Content[media].Schema == nil {
			t.Fatalf("%s: no %s body", path, media)
		}
		return op.RequestBody.Content[media].Schema
	}
	for path, media := range map[string]string{
		"/nested-xml":  "application/xml",
		"/nested-form": "application/x-www-form-urlencoded",
		"/nested-yaml": "application/yaml",
		"/map-yaml":    "application/yaml",
	} {
		if s := body(path, media); !plainObject(s) {
			t.Errorf("%s: want a plain object, got %+v", path, s)
		}
	}
	if s := body("/list-yaml", "application/yaml"); s.Type != "array" || !plainObject(s.Items) {
		t.Errorf("/list-yaml: want a list of plain objects, got %+v", s)
	}
	// Neither is certainly an object.
	for _, path := range []string{"/named-list-yaml", "/custom-yaml"} {
		if s := body(path, "application/yaml"); s.Type != "" || s.Ref != "" {
			t.Errorf("%s: want an unconstrained schema, got %+v", path, s)
		}
	}
	for path, media := range map[string]string{"/old-yaml": "application/yaml", "/old-xml": "application/xml"} {
		if ref := body(path, media).Ref; !strings.HasSuffix(ref, "_Nested") {
			t.Errorf("%s: ref = %q, want _Nested", path, ref)
		}
	}
}

// TestGinBindQueryOnGet: Bind, ShouldBind and binding.Form read the query string
// on GET, binding.FormPost reads nothing there, and a registration for several
// verbs gives the parameters to its GET alone. Any stands for every verb and is
// documented with the body.
func TestGinBindQueryOnGet(t *testing.T) {
	out := loadTestdata(t, "gin_bind_with", spec.DefaultGinConfig())
	query := func(op *spec.Operation) (names []string) {
		for _, p := range op.Parameters {
			if p.In == "query" {
				names = append(names, p.Name)
			}
		}
		slices.Sort(names)
		return names
	}
	search := []string{"limit", "q"}
	for path, want := range map[string][]string{
		"/auto-get": search, "/should-get": search, "/form-get": search, "/form-post-get": nil,
		"/match-get-post": {"label"}, "/match-get-patch": {"label"}, "/match-patch-get": {"label"},
		"/wrapped-match": {"label"}, "/wrapped-get": {"label"}, "/maybe-post": {"label"},
	} {
		item := out.Paths[path]
		if item.Get == nil {
			t.Fatalf("no GET %s", path)
		}
		if got := query(item.Get); !slices.Equal(got, want) {
			t.Errorf("GET %s: query parameters %v, want %v", path, got, want)
		}
		for _, op := range []*spec.Operation{item.Post, item.Put, item.Patch} {
			if op != nil && len(query(op)) > 0 {
				t.Errorf("%s: another verb has the query parameters of GET: %v", path, query(op))
			}
		}
	}
	item := out.Paths["/any-body"]
	for _, op := range []*spec.Operation{item.Get, item.Post} {
		if op != nil && len(query(op)) > 0 {
			t.Errorf("/any-body: body and query parameters %v", query(op))
		}
	}
}

// TestGinBindBodySchemas: a body is described the way its own decoder reads it.
func TestGinBindBodySchemas(t *testing.T) {
	out := loadTestdata(t, "gin_bind_with", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	body := func(path, media string) *spec.Schema {
		t.Helper()
		op := out.Paths[path].Post
		if op == nil || op.RequestBody == nil || op.RequestBody.Content[media].Schema == nil {
			t.Fatalf("%s: no %s body", path, media)
		}
		return op.RequestBody.Content[media].Schema
	}
	check := func(path, media string, want map[string]string) {
		t.Helper()
		got := map[string]string{}
		for name, s := range body(path, media).Properties {
			got[name] = s.Type
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
	check("/tagged-toml", "application/toml", map[string]string{"ID": "string", "total": "integer", "Plain": "string"})
	check("/quoted-form", "application/x-www-form-urlencoded", map[string]string{"base_id": "string", "count": "integer", "Plain": "string"})
	for _, path := range []string{"/nested-toml", "/list-toml"} {
		if s := body(path, "application/toml"); !plainObject(s) {
			t.Errorf("%s: want a plain object, got %+v", path, s)
		}
	}
	if s := body("/payload-yaml", "application/yaml"); s.Type != "" || s.Ref != "" {
		t.Errorf("/payload-yaml: want any value, got %+v", s)
	}
}

// TestTestdata_GinBindPlain: a plain text body is a string, whatever it is read
// into. The base64 format of a []byte is JSON's.
func TestTestdata_GinBindPlain(t *testing.T) {
	out := loadTestdata(t, "gin_bind_plain", spec.DefaultGinConfig())
	for _, path := range []string{"/bytes", "/bytes-with", "/string"} {
		op := out.Paths[path].Post
		if op == nil || op.RequestBody == nil || op.RequestBody.Content["text/plain"].Schema == nil {
			t.Fatalf("%s: no text/plain body", path)
		}
		if s := op.RequestBody.Content["text/plain"].Schema; s.Type != "string" || s.Format != "" {
			t.Errorf("%s: want a plain string, got %+v", path, s)
		}
	}
}

// TestGinBindTypeMapping: a schema configured for a type stands in every body,
// text included.
func TestGinBindTypeMapping(t *testing.T) {
	cfg := spec.DefaultGinConfig()
	cfg.TypeMapping = append(cfg.TypeMapping,
		spec.TypeMapping{GoType: "github.com/ehabterra/apispec/testdata/gin_bind_with.Child", OpenAPIType: &spec.Schema{Type: "string", Format: "leaf"}})
	op := loadTestdata(t, "gin_bind_with", cfg).Paths["/one-toml"].Post
	if op == nil || op.RequestBody == nil {
		t.Fatal("/one-toml: no body")
	}
	if s := op.RequestBody.Content["application/toml"].Schema; s == nil || s.Properties["kid"] == nil || s.Properties["kid"].Format != "leaf" {
		t.Errorf("/one-toml: want the configured child, got %+v", s)
	}

	cfg = spec.DefaultGinConfig()
	cfg.TypeMapping = append(cfg.TypeMapping, spec.TypeMapping{GoType: "[]byte", OpenAPIType: &spec.Schema{Type: "string", Format: "byte", Description: "a key"}})
	op = loadTestdata(t, "gin_bind_plain", cfg).Paths["/bytes"].Post
	if s := op.RequestBody.Content["text/plain"].Schema; s.Format != "byte" || s.Description != "a key" {
		t.Errorf("/bytes: want the configured schema, got %+v", s)
	}
}
