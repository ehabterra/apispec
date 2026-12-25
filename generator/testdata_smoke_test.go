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
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// testdata fixtures live two levels up from this test file (under
// repo-root/testdata/<name>), so every load goes through this helper.
func loadTestdata(t *testing.T, name string, cfg *spec.APISpecConfig) *spec.OpenAPISpec {
	t.Helper()
	dir := filepath.Join("..", "testdata", name)
	out, err := NewGenerator(cfg).GenerateFromDirectory(dir)
	if err != nil {
		t.Fatalf("GenerateFromDirectory(%s) failed: %v", dir, err)
	}
	if out == nil || out.Paths == nil {
		t.Fatalf("nil spec or paths for %s", name)
	}
	return out
}

// firstRequestSchema returns the request body schema attached to the
// first operation of the given path, or nil if no request body is
// declared.
func firstRequestSchema(t *testing.T, out *spec.OpenAPISpec, path string) *intspec.Schema {
	t.Helper()
	item, ok := out.Paths[path]
	if !ok {
		t.Fatalf("path %q missing; have %v", path, mapPathKeys(out.Paths))
	}
	op := firstOperation(&item)
	if op == nil || op.RequestBody == nil {
		return nil
	}
	for _, media := range op.RequestBody.Content {
		if media.Schema != nil {
			return media.Schema
		}
	}
	return nil
}

func hasPath(out *spec.OpenAPISpec, path string) bool {
	_, ok := out.Paths[path]
	return ok
}

// componentByName returns the first component schema whose key ends
// with suffix. This avoids hard-coding the full sanitised key, which
// depends on the module path.
func componentByName(out *spec.OpenAPISpec, suffix string) *intspec.Schema {
	if out.Components == nil {
		return nil
	}
	for k, v := range out.Components.Schemas {
		if strings.HasSuffix(k, suffix) {
			return v
		}
	}
	return nil
}

// noUnresolvedPlaceholders asserts that no component schema carries
// the "External or unresolved type" description — a strong sign that
// a body type leaked through as an opaque string instead of being
// resolved.
func noUnresolvedPlaceholders(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	if out.Components == nil {
		return
	}
	for k, v := range out.Components.Schemas {
		if v == nil {
			continue
		}
		if strings.Contains(v.Description, "External or unresolved type") {
			t.Errorf("unresolved-type placeholder leaked into components: %s -> %q", k, v.Description)
		}
	}
}

// noDanglingRefs asserts that every "#/components/schemas/<name>" $ref
// reachable from the spec's component schemas resolves to a defined
// component. A dangling $ref (e.g. a specialised `data` ref whose
// payload type was never registered) is the exact failure Redoc reports
// as "Invalid reference token".
// noNullSchemas fails when any schema slot in the document is null.
//
// A null is not a vaguer description than the empty schema — it is an invalid
// document, and a reader that walks properties dereferences it and dies (issue
// #395). noDanglingRefs cannot catch this: its walker returns early on nil, so
// a null property looks like the end of a branch rather than a defect.
func noNullSchemas(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	if out.Components == nil {
		return
	}
	var walk func(s *intspec.Schema, path string)
	walk = func(s *intspec.Schema, path string) {
		if s == nil {
			t.Errorf("null schema at %s", path)
			return
		}
		for name, c := range s.Properties {
			walk(c, path+".properties."+name)
		}
		if s.Items != nil {
			walk(s.Items, path+".items")
		}
		if s.AdditionalProperties != nil {
			walk(s.AdditionalProperties, path+".additionalProperties")
		}
		for i, c := range s.AllOf {
			walk(c, fmt.Sprintf("%s.allOf[%d]", path, i))
		}
		for i, c := range s.OneOf {
			walk(c, fmt.Sprintf("%s.oneOf[%d]", path, i))
		}
		for i, c := range s.AnyOf {
			walk(c, fmt.Sprintf("%s.anyOf[%d]", path, i))
		}
	}
	for name, s := range out.Components.Schemas {
		walk(s, "components.schemas."+name)
	}
}

// propertyNames lists a schema's property names for failure messages.
func propertyNames(s *intspec.Schema) []string {
	names := make([]string, 0, len(s.Properties))
	for name := range s.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// noDanglingRefs fails for every $ref in the document that points at nothing,
// whether it sits in a component or in an operation under paths.
func noDanglingRefs(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	for _, ref := range danglingRefs(t, out) {
		t.Errorf("dangling $ref: %s", ref)
	}
}

// danglingRefs lists the $refs in out that do not resolve, as "location ->
// target". It walks the marshalled document rather than the Go types, so
// parameters, headers and callbacks are covered along with schemas.
func danglingRefs(t *testing.T, out *spec.OpenAPISpec) []string {
	t.Helper()
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal spec: %v", err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal spec: %v", err)
	}
	unescape := strings.NewReplacer("~1", "/", "~0", "~")
	resolves := func(ref string) bool {
		pointer, local := strings.CutPrefix(ref, "#/")
		if !local {
			return false
		}
		cur := doc
		for _, token := range strings.Split(pointer, "/") {
			switch n := cur.(type) {
			case map[string]any:
				cur = n[unescape.Replace(token)]
			case []any:
				i, err := strconv.Atoi(token)
				if err != nil || i < 0 || i >= len(n) {
					return false
				}
				cur = n[i]
			default:
				return false
			}
		}
		// A missing key and a null component are both nothing to point at.
		return cur != nil
	}

	// Under these keys the children are names, so a child called "default" or
	// "example" is a property or a response and not a payload.
	namesUnder := []string{".properties", ".responses", ".schemas", ".parameters", ".headers", ".requestBodies"}
	isNameMap := func(at string) bool {
		return slices.ContainsFunc(namesUnder, func(suffix string) bool { return strings.HasSuffix(at, suffix) })
	}
	isPayload := func(key, at string) bool {
		return (key == "example" || key == "default" || key == "enum") && !isNameMap(at)
	}

	var dangling []string
	var walk func(node any, at string)
	walk = func(node any, at string) {
		switch n := node.(type) {
		case map[string]any:
			if ref, ok := n["$ref"].(string); ok && !resolves(ref) {
				dangling = append(dangling, fmt.Sprintf("%s -> %q", at, ref))
			}
			for key, child := range n {
				if isPayload(key, at) {
					continue
				}
				// An entry of `examples` is an Example object: it may be a
				// $ref, but its `value` is payload.
				if examples, ok := child.(map[string]any); ok && key == "examples" && !isNameMap(at) {
					for name, entry := range examples {
						if example, ok := entry.(map[string]any); ok {
							delete(example, "value")
							walk(example, at+".examples."+name)
						}
					}
					continue
				}
				walk(child, at+"."+key)
			}
		case []any:
			for i, child := range n {
				walk(child, fmt.Sprintf("%s[%d]", at, i))
			}
		}
	}
	walk(doc, "spec")
	sort.Strings(dangling)
	return dangling
}

// TestDanglingRefs pins issue #795: the helper used to look at
// components.schemas only, so a missing component referenced from an operation
// passed every fixture test.
func TestDanglingRefs(t *testing.T) {
	missing := &intspec.Schema{Ref: "#/components/schemas/Missing"}
	present := &intspec.Schema{Ref: "#/components/schemas/Present"}
	body := func(s *intspec.Schema) map[string]intspec.MediaType {
		return map[string]intspec.MediaType{"application/json": {Schema: s}}
	}
	doc := func(op *intspec.Operation, schemas map[string]*intspec.Schema) *spec.OpenAPISpec {
		return &spec.OpenAPISpec{
			Paths:      map[string]intspec.PathItem{"/x": {Get: op}},
			Components: &spec.Components{Schemas: schemas},
		}
	}
	schemas := map[string]*intspec.Schema{"Present": {Type: "object"}}

	tests := []struct {
		name string
		out  *spec.OpenAPISpec
		want string // location of the one dangling $ref, "" for none
	}{
		{"resolved", doc(&intspec.Operation{Responses: map[string]intspec.Response{"200": {Content: body(present)}}}, schemas), ""},
		{"response", doc(&intspec.Operation{Responses: map[string]intspec.Response{"200": {Content: body(missing)}}}, schemas),
			"spec.paths./x.get.responses.200.content.application/json.schema"},
		{"nested in a response", doc(&intspec.Operation{Responses: map[string]intspec.Response{"200": {Content: body(&intspec.Schema{Type: "array", Items: missing})}}}, schemas),
			"spec.paths./x.get.responses.200.content.application/json.schema.items"},
		{"request body", doc(&intspec.Operation{RequestBody: &intspec.RequestBody{Content: body(missing)}}, schemas),
			"spec.paths./x.get.requestBody.content.application/json.schema"},
		{"parameter", doc(&intspec.Operation{Parameters: []intspec.Parameter{{Name: "q", In: "query", Schema: missing}}}, schemas),
			"spec.paths./x.get.parameters[0].schema"},
		{"component", doc(&intspec.Operation{}, map[string]*intspec.Schema{"A": {Type: "object", Properties: map[string]*intspec.Schema{"b": missing}}}),
			"spec.components.schemas.A.properties.b"},
		{"no components at all", &spec.OpenAPISpec{Paths: map[string]intspec.PathItem{"/x": {Get: &intspec.Operation{Responses: map[string]intspec.Response{"200": {Content: body(missing)}}}}}},
			"spec.paths./x.get.responses.200.content.application/json.schema"},
		{"array member", doc(&intspec.Operation{Responses: map[string]intspec.Response{"200": {Content: body(&intspec.Schema{Ref: "#/components/schemas/Present/allOf/0"})}}},
			map[string]*intspec.Schema{"Present": {AllOf: []*intspec.Schema{{Type: "object"}}}}), ""},
		{"example data", doc(&intspec.Operation{}, map[string]*intspec.Schema{"A": {Type: "object", Example: map[string]any{"$ref": "customer-value"}}}), ""},
		{"example value", doc(&intspec.Operation{Responses: map[string]intspec.Response{"200": {Content: map[string]intspec.MediaType{"application/json": {
			Examples: map[string]intspec.Example{"one": {Value: map[string]any{"$ref": "customer-value"}}},
		}}}}}, schemas), ""},
		{"property called default", doc(&intspec.Operation{}, map[string]*intspec.Schema{"A": {Type: "object", Properties: map[string]*intspec.Schema{"default": missing}}}),
			"spec.components.schemas.A.properties.default"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var want []string
			if tt.want != "" {
				want = []string{fmt.Sprintf("%s -> %q", tt.want, missing.Ref)}
			}
			if got := danglingRefs(t, tt.out); !slices.Equal(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}

	t.Run("null component", func(t *testing.T) {
		out := doc(&intspec.Operation{Responses: map[string]intspec.Response{"200": {Content: body(present)}}},
			map[string]*intspec.Schema{"Present": nil})
		if got := danglingRefs(t, out); len(got) != 1 {
			t.Errorf("got %q, want the ref to the null component", got)
		}
	})
}

// ---------------------------------------------------------------------
// anonymous_struct
// ---------------------------------------------------------------------

// Locks in the metadata-side fix for inline `var req struct{...}`
// bodies: each request body is an inline `object` with real properties,
// and named field types are promoted to components.
func TestTestdata_AnonymousStruct(t *testing.T) {
	out := loadTestdata(t, "anonymous_struct", spec.DefaultChiConfig())
	noDanglingRefs(t, out)

	for _, p := range []string{"/orders", "/bulk-update", "/tags", "/summary"} {
		if !hasPath(out, p) {
			t.Errorf("missing path %q; have %v", p, mapPathKeys(out.Paths))
		}
	}

	// /orders requestBody is an inline object whose `items` is an
	// array of $ref(itemReq).
	rb := firstRequestSchema(t, out, "/orders")
	if rb == nil || rb.Type != "object" || rb.Ref != "" {
		t.Fatalf("/orders requestBody should be inline object, got %+v", rb)
	}
	items := rb.Properties["items"]
	if items == nil || items.Type != "array" || items.Items == nil || items.Items.Ref == "" {
		t.Fatalf("/orders items should be array of $ref, got %+v", items)
	}

	// /bulk-update has a nested anonymous struct (`meta`) that must
	// stay inline.
	rb = firstRequestSchema(t, out, "/bulk-update")
	if rb == nil || rb.Type != "object" {
		t.Fatalf("/bulk-update requestBody should be object, got %+v", rb)
	}
	meta := rb.Properties["meta"]
	if meta == nil || meta.Type != "object" || meta.Ref != "" {
		t.Fatalf("nested anonymous struct must inline, got %+v", meta)
	}

	for _, name := range []string{"itemReq", "summaryStat", "updateOp"} {
		if componentByName(out, name) == nil {
			t.Errorf("expected component ending in %q; have %v",
				name, mapSchemaKeys(out.Components.Schemas))
		}
	}
	noUnresolvedPlaceholders(t, out)

	// An inline struct has no doc comment, so it must carry no description.
	// It used to carry pool entry 0 — whichever string the run pooled first,
	// so "literal", "func_type" or the type's own synthetic key — on the body
	// and on every property of it (#448). A real project published 211
	// of them, and the word changed between versions as pooling order moved.
	//
	// A missing schema FAILS rather than skipping: a guard that quietly
	// verifies nothing when the body it inspects disappears is the shape that
	// let this bug live in the first place.
	assertUndescribed := func(what string, s *intspec.Schema) {
		if s == nil {
			t.Errorf("%s: no inline schema, so the description guard checked nothing", what)
			return
		}
		if s.Description != "" {
			t.Errorf("%s has description %q, want none", what, s.Description)
		}
		for name, prop := range s.Properties {
			if prop != nil && prop.Description != "" {
				t.Errorf("%s property %q has description %q, want none", what, name, prop.Description)
			}
		}
	}
	for _, p := range []string{"/orders", "/bulk-update", "/tags"} {
		assertUndescribed(p+" inline requestBody", firstRequestSchema(t, out, p))
	}
	// And on a RESPONSE body, which is where gitea's five were — the bug was
	// never request-only.
	assertUndescribed("/summary inline 200 response",
		firstResponseSchemaAtStatus(t, out, "/summary", "200"))
}

// ---------------------------------------------------------------------
// body_source
// ---------------------------------------------------------------------

// Locks in the body-source resolver: /create reads r.Body and MUST have
// a requestBody; /sync and /refresh decode from non-request sources
// (an outbound http.Get response and a local file) and MUST NOT.
func TestTestdata_BodySource(t *testing.T) {
	out := loadTestdata(t, "body_source", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	if !hasPath(out, "/create") {
		t.Fatalf("/create missing; have %v", mapPathKeys(out.Paths))
	}
	if firstRequestSchema(t, out, "/create") == nil {
		t.Error("/create should have a requestBody (json.Decode on r.Body)")
	}

	for _, p := range []string{"/sync", "/refresh"} {
		if hasPath(out, p) {
			if firstRequestSchema(t, out, p) != nil {
				t.Errorf("%s should NOT have a requestBody (source is not r.Body)", p)
			}
		}
	}
}

// ---------------------------------------------------------------------
// enum_validation
// ---------------------------------------------------------------------

// Asserts enum/validator-tag features survive into the generated spec:
// at least one component schema must surface an Enum slice somewhere
// in its property tree.
func TestTestdata_EnumValidation(t *testing.T) {
	out := loadTestdata(t, "enum_validation", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	if out.Components == nil || len(out.Components.Schemas) == 0 {
		t.Fatal("expected at least one component schema")
	}

	if !anySchemaHasEnum(out) {
		t.Error("expected at least one property to expose an enum, found none")
	}
	noUnresolvedPlaceholders(t, out)
}

func anySchemaHasEnum(out *spec.OpenAPISpec) bool {
	var walk func(s *intspec.Schema) bool
	walk = func(s *intspec.Schema) bool {
		if s == nil {
			return false
		}
		if len(s.Enum) > 0 {
			return true
		}
		for _, p := range s.Properties {
			if walk(p) {
				return true
			}
		}
		if s.Items != nil && walk(s.Items) {
			return true
		}
		if s.AdditionalProperties != nil && walk(s.AdditionalProperties) {
			return true
		}
		return false
	}
	for _, s := range out.Components.Schemas {
		if walk(s) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------
// nested_selector
// ---------------------------------------------------------------------

// The fixture wires three handlers through a nested selector
// (`handler.GetServiceHandler`, …). The bug shape this guards against:
// the selector chain failing to resolve and the routes never landing
// in the spec.
func TestTestdata_NestedSelector(t *testing.T) {
	out := loadTestdata(t, "nested_selector", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	for _, p := range []string{"/service", "/handler", "/config"} {
		if !hasPath(out, p) {
			t.Errorf("path %q missing; have %v", p, mapPathKeys(out.Paths))
		}
	}
}

// ---------------------------------------------------------------------
// schema
// ---------------------------------------------------------------------

func TestTestdata_Schema(t *testing.T) {
	out := loadTestdata(t, "schema", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	for _, p := range []string{"/user", "/product"} {
		if !hasPath(out, p) {
			t.Errorf("path %q missing; have %v", p, mapPathKeys(out.Paths))
		}
	}
	if out.Components == nil || len(out.Components.Schemas) == 0 {
		t.Error("expected at least one component schema")
	}
	noUnresolvedPlaceholders(t, out)
}

// ---------------------------------------------------------------------
// functional_options (Gorilla Mux + .Methods("GET") fluent chain)
// ---------------------------------------------------------------------

// At least one of the GET-side routes must come through with the right
// method — pins the .Methods("GET") chain resolution.
func TestTestdata_FunctionalOptions(t *testing.T) {
	out := loadTestdata(t, "functional_options", spec.DefaultMuxConfig())
	noDanglingRefs(t, out)

	if !hasPath(out, "/products") {
		t.Fatalf("expected /products; have %v", mapPathKeys(out.Paths))
	}
	if item := out.Paths["/products"]; item.Get == nil {
		t.Errorf("/products should be GET (set via .Methods(\"GET\"))")
	}
}

// ---------------------------------------------------------------------
// dynamic_mount_prefix (chi r.Mount with a computed prefix)
// ---------------------------------------------------------------------

// The fixture mounts the same subrouter under a hard-coded "/v2/api"
// AND under a prefix computed at runtime — that runtime computation is
// the edge case. /v2/api/{id} must always show up; the dynamic mount
// is best-effort.
func TestTestdata_DynamicMountPrefix(t *testing.T) {
	out := loadTestdata(t, "dynamic_mount_prefix", spec.DefaultChiConfig())
	noDanglingRefs(t, out)

	if !hasPath(out, "/v2/api/{id}") {
		t.Errorf("hard-coded mount /v2/api/{id} missing; have %v", mapPathKeys(out.Paths))
	}
}

// ---------------------------------------------------------------------
// router_mount_options
// ---------------------------------------------------------------------

func TestTestdata_RouterMountOptions(t *testing.T) {
	out := loadTestdata(t, "router_mount_options", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	if len(out.Paths) == 0 {
		t.Fatal("expected at least one path")
	}
	noUnresolvedPlaceholders(t, out)
}

// ---------------------------------------------------------------------
// wrapped_response (wrapper specialisation via assignments + ParamArgMap)
// ---------------------------------------------------------------------

// TestTestdata_WrappedResponse pins the wrapper-field specialisation
// feature: every handler routes its response through
// common.RespondWithSuccess, which internally calls
// common.NewEnvelope. NewEnvelope binds its `data` parameter to the
// Envelope.Data field (declared `interface{}`). The spec layer walks
// helper.AssignmentMap["response"] → NewEnvelope's ReturnVars → the
// composite literal's KindKeyValue children → the helper-call's
// ParamArgMap to recover the caller-site payload type. The output
// must be an `allOf` of the base Envelope $ref plus a per-route
// `data` property override.
func TestTestdata_WrappedResponse(t *testing.T) {
	out := loadTestdata(t, "wrapped_response", spec.DefaultHTTPConfig())

	if componentByName(out, "Envelope") == nil {
		t.Fatalf("Envelope component missing; have %v", mapSchemaKeys(out.Components.Schemas))
	}

	expectSpecialisedDataRef := func(t *testing.T, path, payloadSuffix string) {
		t.Helper()
		s := firstResponseSchemaAtStatus(t, out, path, "200")
		if s == nil {
			t.Fatalf("%s 200 response missing schema", path)
		}
		if len(s.AllOf) != 2 {
			t.Fatalf("%s should be allOf[base, override], got %+v", path, s)
		}
		base := s.AllOf[0]
		if base.Ref == "" || !strings.Contains(base.Ref, "Envelope") {
			t.Errorf("%s allOf[0] should $ref Envelope, got %q", path, base.Ref)
		}
		override := s.AllOf[1]
		if override.Type != "object" || override.Properties == nil {
			t.Fatalf("%s allOf[1] should be object with properties, got %+v", path, override)
		}
		data := override.Properties["data"]
		if data == nil || data.Ref == "" {
			t.Fatalf("%s override should set data: $ref, got %+v", path, data)
		}
		if !strings.HasSuffix(data.Ref, payloadSuffix) {
			t.Errorf("%s data $ref should end in %q, got %q", path, payloadSuffix, data.Ref)
		}

		// The wrapper's concrete-typed fields (message, code) must
		// NOT appear in the override — only the generic `data`.
		if _, has := override.Properties["message"]; has {
			t.Errorf("%s override leaked message into the per-route schema", path)
		}
		if _, has := override.Properties["code"]; has {
			t.Errorf("%s override leaked code into the per-route schema", path)
		}
	}

	t.Run("orders", func(t *testing.T) { expectSpecialisedDataRef(t, "/orders", "Order") })
	t.Run("customers", func(t *testing.T) { expectSpecialisedDataRef(t, "/customers", "Customer") })

	// Regression for the dangling-$ref bug (lmd-core
	// ListTransactionResponse): the payload is a `var`-declared DTO
	// with a `[]any` field, populated by appending and passed by
	// value — not a composite literal. The specialiser must recover
	// the type for `data` AND the referenced component must be
	// emitted, not left dangling.
	t.Run("transactions", func(t *testing.T) {
		expectSpecialisedDataRef(t, "/transactions", "ListTransactionResponse")
		if componentByName(out, "ListTransactionResponse") == nil {
			t.Errorf("ListTransactionResponse component missing (dangling data $ref); have %v",
				mapSchemaKeys(out.Components.Schemas))
		}
	})

	// Every $ref produced for this fixture — including the specialised
	// `data` refs — must resolve to a defined component.
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
}

// ---------------------------------------------------------------------
// helper_response_body
// ---------------------------------------------------------------------

// TestTestdata_HelperResponseBody pins the expected behaviour of
// per-route parameter tracing through an indirection helper
// (writeJSON(w, status, v any)). All three handlers feed the helper
// a []items.Item, so all three response schemas MUST resolve to
// `array of $ref(Item)` — the helper's own `v any` parameter must be
// traced back to the caller-site argument for every route, not just
// some.
//
// This test currently asserts the working subset (/a, /b) and
// documents the known regression at /c via a sub-test that runs the
// same assertion. When the underlying bug is fixed — see comment in
// testdata/helper_response_body/main.go — the sub-test will pass on
// its own without changes here, surfacing the fix as a green run.
func TestTestdata_HelperResponseBody(t *testing.T) {
	out := loadTestdata(t, "helper_response_body", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	expectArrayOfItem := func(t *testing.T, path string) {
		t.Helper()
		if !hasPath(out, path) {
			t.Fatalf("path %q missing; have %v", path, mapPathKeys(out.Paths))
		}
		s := firstResponseSchemaAtStatus(t, out, path, "200")
		if s == nil {
			t.Fatalf("%s 200 response missing schema", path)
		}
		if s.Type != "array" {
			t.Errorf("%s 200 schema should be array, got type=%q "+
				"(the helper's `v any` was not traced back to the caller's typed argument)",
				path, s.Type)
			return
		}
		if s.Items == nil || s.Items.Ref == "" || !strings.HasSuffix(s.Items.Ref, "Item") {
			t.Errorf("%s 200 schema should be array of $ref(Item), got items=%+v", path, s.Items)
		}
	}

	// All three call sites of the shared writeJSON helper must
	// independently resolve to array<$ref(Item)> — i.e. the per-route
	// trace from `v any` back to the caller's typed `out` survives the
	// fact that the underlying Encode call is shared across handlers.
	t.Run("a", func(t *testing.T) { expectArrayOfItem(t, "/a") })
	t.Run("b", func(t *testing.T) { expectArrayOfItem(t, "/b") })
	t.Run("c", func(t *testing.T) { expectArrayOfItem(t, "/c") })

	for path, wantID := range map[string]string{
		"/a": "testdata/helper_response_body.handlerA.list",
		"/b": "testdata/helper_response_body.handlerB.list",
		"/c": "testdata/helper_response_body.handlerC.list",
	} {
		item := out.Paths[path]
		op := firstOperation(&item)
		if op == nil || op.OperationID != wantID {
			got := ""
			if op != nil {
				got = op.OperationID
			}
			t.Errorf("%s operationId = %q, want %q", path, got, wantID)
		}
	}

	if componentByName(out, "Item") == nil {
		t.Errorf("Item component missing; have %v", mapSchemaKeys(out.Components.Schemas))
	}
}

// firstResponseSchemaAtStatus returns the response schema attached to a
// specific status code on the path's first operation. Used by the
// helper_response_body test and by anonymous_struct's description guard;
// every other test inspects either request bodies or the *first* response.
func firstResponseSchemaAtStatus(t *testing.T, out *spec.OpenAPISpec, path, status string) *intspec.Schema {
	t.Helper()
	item, ok := out.Paths[path]
	if !ok {
		t.Fatalf("path %q missing; have %v", path, mapPathKeys(out.Paths))
	}
	op := firstOperation(&item)
	if op == nil {
		t.Fatalf("no operation on %q", path)
	}
	resp, ok := op.Responses[status]
	if !ok {
		return nil
	}
	for _, media := range resp.Content {
		if media.Schema != nil {
			return media.Schema
		}
	}
	return nil
}

// ---------------------------------------------------------------------
// complex_chi_router  /  another_chi_router
// ---------------------------------------------------------------------

// Broad smoke test: both fixtures exercise many chi features
// (subrouters, render package, middleware, validator tags). Just
// confirm we get paths AND components without leaking placeholders.

func TestTestdata_ComplexChiRouter(t *testing.T) {
	out := loadTestdata(t, "complex_chi_router", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	if len(out.Paths) < 5 {
		t.Errorf("expected several paths, got %d: %v", len(out.Paths), mapPathKeys(out.Paths))
	}
	if out.Components == nil || len(out.Components.Schemas) == 0 {
		t.Error("expected component schemas")
	}
	noUnresolvedPlaceholders(t, out)
}

func TestTestdata_AnotherChiRouter(t *testing.T) {
	out := loadTestdata(t, "another_chi_router", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	if len(out.Paths) == 0 {
		t.Fatal("expected at least one path")
	}
	noUnresolvedPlaceholders(t, out)

	// A chi method handler that upgrades with gorilla/websocket after an
	// IsWebSocketUpgrade guard: the 101 joins the 400/500 it renders, and the
	// operation is marked (issue #371).
	op := opFor(out.Paths["/ws/websocket/"], "GET")
	if op == nil {
		t.Fatalf("GET /ws/websocket/ missing; have %v", mapPathKeys(out.Paths))
	}
	for _, status := range []string{"101", "400", "500"} {
		if _, ok := op.Responses[status]; !ok {
			t.Errorf("GET /ws/websocket/ lacks %s; have %v", status, op.Responses)
		}
	}
	if op.Extensions["x-websocket"] != true {
		t.Errorf("GET /ws/websocket/ x-websocket = %v, want true", op.Extensions["x-websocket"])
	}
}
