// Copyright 2026 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

func concreteTypesResolved(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	found := false
	for name, schema := range out.Components.Schemas {
		if !strings.HasSuffix(name, "_User") && !strings.HasSuffix(name, "_Order") && !strings.HasSuffix(name, "_api_Response") {
			continue
		}
		found = true
		if schema == nil || len(schema.Properties) == 0 {
			t.Errorf("component %s: no properties, got %+v", name, schema)
		}
	}
	if !found {
		t.Error("no User or Order component")
	}
}

func TestTestdata_GenericReceiverBodies(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_receiver_bodies", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	concreteTypesResolved(t, out)

	const (
		qualified = "github_com_ehabterra_apispec_testdata_generic_receiver_bodies_"

		user   = `{"$ref":"#/components/schemas/github_com_ehabterra_apispec_testdata_generic_receiver_bodies_User"}`
		order  = `{"$ref":"#/components/schemas/github_com_ehabterra_apispec_testdata_generic_receiver_bodies_Order"}`
		users  = `{"type":"array","items":` + user + `}`
		orders = `{"type":"array","items":` + order + `}`
		prefix = `{"$ref":"#/components/schemas/github_com_ehabterra_apispec_testdata_generic_receiver_bodies_`

		local    = prefix + `Response"}`
		request  = prefix + `api_Request"}`
		response = prefix + `api_Response"}`
		list     = prefix + `api_List_Response"}`
		many     = `{"type":"array","items":` + response + `}`
		keyed    = `{"type":"object","additionalProperties":` + response + `}`

		result  = prefix + `api_Result_` + qualified + `User-` + qualified + `api_Response"}`
		mixed   = prefix + `api_Result_` + qualified + `User-` + qualified + `Response"}`
		swapped = prefix + `api_Result_Response-User"}`
		results = `{"type":"array","items":` + result + `}`
		nest    = prefix + `api_List_Result_User-Response"}`

		keptT = prefix + `T"}`
		keptE = `{"type":"array","items":` + prefix + `E"}}`
		keptU = prefix + `U"}`
	)
	cases := []struct {
		verb, path, request, status, response string
	}{
		{"POST", "/users", user, "201", user},
		{"POST", "/orders", order, "201", order},
		{"GET", "/users/list", "", "200", users},
		{"GET", "/orders/list", "", "200", orders},
		{"POST", "/slice", orders, "201", orders},
		{"POST", "/registered", keptT, "201", keptT},
		{"GET", "/users/factory", "", "200", keptT},
		{"GET", "/orders/factory", "", "200", keptT},
		{"GET", "/users/show", "", "200", user},
		{"GET", "/orders/show", "", "200", order},
		{"GET", "/users/delegate", "", "200", keptE},
		{"GET", "/orders/delegate", "", "200", keptE},
		{"GET", "/users/reuse", "", "200", user},
		{"GET", "/users/emit", "", "200", users},
		{"GET", "/users/deferred", "", "200", user},
		{"GET", "/users/other", "", "200", keptU},
		{"POST", "/pair", user, "200", order},
		{"POST", "/pair/swapped", order, "200", user},
		{"POST", "/embedded", keptT, "201", keptT},
		{"POST", "/wrapped", keptT, "201", keptT},
		{"POST", "/wired", user, "201", user},
		{"GET", "/made/feed", "", "200", users},
		{"GET", "/made/wrapped", "", "200", `{"type":"array","items":` + keptT + `}`},
		{"POST", "/made/inferred", order, "200", user},
		{"POST", "/made/explicit", order, "200", user},
		{"POST", "/hidden", prefix + `Request"}`, "201", `{"anyOf":[` + keptT + `,` + local + `]}`},
		{"POST", "/handler/create", order, "201", user},
		{"POST", "/handler/create", order, "400", response},
		{"POST", "/handler/status", request, "200", response},
		{"GET", "/handler/many", "", "200", many},
		{"GET", "/handler/keyed", "", "200", keyed},
		{"GET", "/handler/wrapped", "", "200", list},
		{"GET", "/handler/health", "", "200", local},
		{"GET", "/handler/health-boxed", "", "200", `{}`},
		{"GET", "/handler/closure", "", "200", response},
		{"GET", "/handler/probe", "", "200", local},
		{"GET", "/handler/built", "", "200", local},
		{"GET", "/handler/relay", "", "200", user},
		{"GET", "/handler/relay-concrete", "", "200", response},
		{"GET", "/handler/boxed", "", "200", `{}`},
		{"GET", "/plain/health", "", "200", local},
		{"GET", "/handler/literal", "", "200", result},
		{"GET", "/handler/literal-pointer", "", "200", result},
		{"GET", "/handler/literal-swapped", "", "200", swapped},
		{"GET", "/handler/literal-slice", "", "200", results},
		{"GET", "/handler/literal-nested", "", "200", nest},
		{"GET", "/handler/literal-relay", "", "200", result},
		{"GET", "/handler/declared", "", "200", result},
		{"GET", "/handler/assigned", "", "200", result},
		{"GET", "/handler/returned", "", "200", result},
		{"GET", "/handler/mixed", "", "200", mixed},
		{"GET", "/users/report", "", "200", `{"$ref":"#/components/schemas/github_com_gin-gonic_gin_H"}`},
		{"GET", "/handler/error-map", "", "200", `{"$ref":"#/components/schemas/github_com_gin-gonic_gin_H"}`},
		{"GET", "/handler/generic", "", "default", `{"type":"object"}`},
		{"POST", "/handler/literal-bound", result, "default", `{"type":"object"}`},
	}
	schemaJSON := func(content map[string]intspec.MediaType) string {
		media, ok := content["application/json"]
		if !ok {
			return ""
		}
		b, err := json.Marshal(media.Schema)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, tc := range cases {
		op := opFor(pathItem(t, out, tc.path), tc.verb)
		if op == nil {
			t.Errorf("%s %s: not documented", tc.verb, tc.path)
			continue
		}
		request := ""
		if op.RequestBody != nil {
			request = schemaJSON(op.RequestBody.Content)
		}
		if request != tc.request {
			t.Errorf("%s %s request: %s, want %s", tc.verb, tc.path, request, tc.request)
		}
		if got := schemaJSON(op.Responses[tc.status].Content); got != tc.response {
			t.Errorf("%s %s response %s: %s, want %s", tc.verb, tc.path, tc.status, got, tc.response)
		}
	}

	for name, field := range map[string]string{
		"api_Result_" + qualified + "User-" + qualified + "api_Response": "err",
		"api_Result_Response-User":                                       "value",
	} {
		schema := out.Components.Schemas[qualified+name]
		if schema == nil {
			t.Fatalf("component %s: missing", name)
		}
		want := "#/components/schemas/github_com_ehabterra_apispec_testdata_generic_receiver_bodies_api_Response"
		if got := schema.Properties[field]; got == nil || got.Ref != want {
			t.Errorf("component %s.%s: %+v, want %s", name, field, got, want)
		}
	}

	component := func(verb, path, status string) *spec.Schema {
		media := opFor(pathItem(t, out, path), verb).Responses[status].Content["application/json"]
		if media.Schema == nil {
			t.Fatalf("%s %s: no response schema", verb, path)
		}
		schema := out.Components.Schemas[strings.TrimPrefix(media.Schema.Ref, "#/components/schemas/")]
		if schema == nil || schema.Properties["items"] == nil {
			t.Fatalf("%s %s: no page component for %q", verb, path, media.Schema.Ref)
		}
		return schema
	}
	for _, tc := range []struct{ verb, path, status, item string }{
		{"GET", "/users/page", "200", user},
		{"GET", "/orders/page", "200", order},
		{"POST", "/nested", "201", user},
	} {
		b, _ := json.Marshal(component(tc.verb, tc.path, tc.status).Properties["items"].Items)
		if string(b) != tc.item {
			t.Errorf("%s %s items: %s, want %s", tc.verb, tc.path, b, tc.item)
		}
	}
}

func TestTestdata_GenericReceiverConstructors(t *testing.T) {
	for dir, cfg := range map[string]*spec.APISpecConfig{
		"generic_receiver_constructors":     spec.DefaultHTTPConfig(),
		"generic_receiver_constructors_chi": spec.DefaultChiConfig(),
	} {
		t.Run(dir, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, dir, cfg)
			noDanglingRefs(t, out)
			concreteTypesResolved(t, out)

			prefix := `{"$ref":"#/components/schemas/github_com_ehabterra_apispec_testdata_` + dir + `_`
			user, order := prefix+`User"}`, prefix+`Order"}`
			keptT := prefix + `T"}`
			keptReq := prefix + `Req"}`
			kept := `{"type":"array","items":` + keptT + `}`
			users := `{"type":"array","items":` + user + `}`
			orders := `{"type":"array","items":` + order + `}`

			for _, tc := range []struct{ verb, path, request, status, response string }{
				{"GET", "/list", "", "200", users},
				{"GET", "/orders", "", "200", orders},
				{"POST", "/inferred", order, "200", user},
				{"POST", "/explicit", order, "200", user},
				{"GET", "/static", "", "default", `{"type":"object"}`},
				{"GET", "/wrapped", "", "200", users},
				{"GET", "/twice", "", "200", users},
				{"GET", "/helper", "", "200", users},
				{"GET", "/method", "", "200", users},
				{"POST", "/crud", user, "200", user},
				{"POST", "/other", order, "200", order},
				{"POST", "/registered", keptT, "200", keptT},
				{"GET", "/local", "", "200", kept},
				{"GET", "/literal", "", "200", kept},
				{"POST", "/hidden", keptT, "200", keptT},
				{"POST", "/op", keptReq, "200", `{}`},
				{"POST", "/inline", keptReq, "200", user},
				{"POST", "/inline-explicit", keptReq, "200", user},
				{"POST", "/forwarded", keptReq, "200", `{"$ref":"#/components/schemas/Res"}`},
			} {
				assertBodies(t, out, tc.verb, tc.path, tc.request, tc.status, tc.response)
			}
			if dir != "generic_receiver_constructors_chi" {
				return
			}
			for path, body := range map[string]string{
				"/mounted-orders/":      keptT,
				"/mounted-users/":       keptT,
				"/routes-chosen/":       user,
				"/routes-block-users/":  user,
				"/routes-block-orders/": user,
			} {
				assertBodies(t, out, "POST", path, body, "200", body)
			}
		})
	}
}

func TestTestdata_GenericReceiverStaticHandler(t *testing.T) {
	for dir, cfg := range map[string]*spec.APISpecConfig{
		"generic_receiver_static_handler":     spec.DefaultHTTPConfig(),
		"generic_receiver_static_handler_chi": spec.DefaultChiConfig(),
	} {
		t.Run(dir, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, dir, cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			users := `{"type":"array","items":{"$ref":"#/components/schemas/github_com_ehabterra_apispec_testdata_` + dir + `_User"}}`
			assertBodies(t, out, "GET", "/list", "", "200", users)
		})
	}
}

func TestTestdata_GenericReceiverAliases(t *testing.T) {
	const pkg = "github.com/ehabterra/apispec/testdata/generic_receiver_aliases"
	cfg := spec.DefaultHTTPConfig()
	for _, name := range []string{pkg + ".Mapped", pkg + "/names.Mapped"} {
		cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{
			GoType:      name,
			OpenAPIType: &spec.Schema{Type: "string", Format: "mapped"},
		})
	}
	out := loadTestdataWithFixtureConfig(t, "generic_receiver_aliases", cfg)
	noDanglingRefs(t, out)
	concreteTypesResolved(t, out)

	const (
		prefix = "github_com_ehabterra_apispec_testdata_generic_receiver_aliases_"
		ref    = `{"$ref":"#/components/schemas/` + prefix
		mapped = `{"type":"string","format":"mapped"}`
		raw    = `{"description":"Arbitrary JSON, copied verbatim (encoding/json.RawMessage)."}`
	)
	if m := out.Components.Schemas[prefix+"Field"].Properties["m"]; m == nil || m.Format != "mapped" {
		t.Errorf("Field.m = %+v, want the mapped format", m)
	}
	for path, want := range map[string]string{
		"/mapped":          mapped,
		"/mapped/imported": mapped,
		"/raw":             raw,
		"/raw/direct":      raw,
		"/account":         ref + `Account"}`,
		"/account/direct":  ref + `Account"}`,
		"/accounts":        ref + `Accounts"}`,
		"/accounts/direct": ref + `Accounts"}`,
		"/pointer":         ref + `AccountPointer"}`,
		"/pointer/direct":  ref + `AccountPointer"}`,
		"/local":           ref + `User"}`,
		"/generic":         `{"type":"array","items":` + ref + `User"}}`,
	} {
		assertBodies(t, out, "POST", path, want, "200", want)
	}
	assertBodies(t, out, "GET", "/mapped/page", "", "200", ref+`Page_Mapped"}`)
}

func assertBodies(t *testing.T, out *spec.OpenAPISpec, verb, path, wantRequest, status, wantResponse string) {
	t.Helper()
	op := opFor(pathItem(t, out, path), verb)
	if op == nil {
		t.Errorf("%s %s: not documented", verb, path)
		return
	}
	schemaJSON := func(content map[string]intspec.MediaType) string {
		media, ok := content["application/json"]
		if !ok {
			return ""
		}
		b, err := json.Marshal(media.Schema)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	request := ""
	if op.RequestBody != nil {
		request = schemaJSON(op.RequestBody.Content)
	}
	if request != wantRequest {
		t.Errorf("%s %s request: %s, want %s", verb, path, request, wantRequest)
	}
	if got := schemaJSON(op.Responses[status].Content); got != wantResponse {
		t.Errorf("%s %s response %s: %s, want %s", verb, path, status, got, wantResponse)
	}
}
