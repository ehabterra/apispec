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
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// A generic handler factory that wraps its value documented a component named
// after its type parameter (issue #1192).
func TestTestdata_GenericEnvelope(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_envelope", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	const prefix = "github_com_ehabterra_apispec_testdata_generic_envelope_dto_"

	// Every component, so that one named after a parameter (T, A, B, lib.T)
	// cannot appear unnoticed.
	want := []string{
		"Account", "Env_Account", "Env_Order", "Env_Page_User", "Env_User", "Env__Order",
		"Env__User", "Env_any", "Env_map_stringUser", "Env_string", "Order",
		"Page_User", "Pair_Order-User", "User",
	}
	// Account is declared beside the routes, not in dto.
	const account = "github_com_ehabterra_apispec_testdata_generic_envelope_Account"
	var got []string
	for _, name := range slices.Sorted(maps.Keys(out.Components.Schemas)) {
		if name == account {
			name = "Account"
		}
		got = append(got, strings.TrimPrefix(name, prefix))
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("components = %v, want %v", got, want)
	}

	ref := func(name string) string { return `{"$ref":"#/components/schemas/` + prefix + name + `"}` }
	array := func(items string) string { return `{"type":"array","items":` + items + `}` }

	// The names alone would not show two payloads that had changed places.
	property := func(component, name, want string) {
		t.Helper()
		schema := out.Components.Schemas[prefix+component]
		if schema == nil || schema.Properties[name] == nil {
			t.Errorf("component %s: no property %s", component, name)
			return
		}
		got, err := json.Marshal(schema.Properties[name])
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("component %s.%s = %s, want %s", component, name, got, want)
		}
	}
	property("Env_Account", "data", `{"$ref":"#/components/schemas/`+account+`"}`)
	property("Env_User", "data", ref("User"))
	property("Env_Order", "data", ref("Order"))
	property("Env_Page_User", "data", ref("Page_User"))
	property("Page_User", "items", array(ref("User")))
	property("Env__Order", "data", array(ref("Order")))
	property("Env_map_stringUser", "data", `{"type":"object","additionalProperties":`+ref("User")+`}`)
	property("Env_any", "data", `{}`)
	property("Env_string", "data", `{"type":"string"}`)
	property("Pair_Order-User", "a", ref("Order"))
	property("Pair_Order-User", "b", ref("User"))

	var (
		user  = ref("Env_User")
		order = ref("Env_Order")
		// What is not known stays general.
		unknown = ref("Env_any")
	)
	cases := []struct {
		verb, path, request, status, response string
	}{
		{"GET", "/env/user", "", "200", user},
		{"GET", "/env/order", "", "200", order},
		{"GET", "/env/users", "", "200", ref("Env__User")},
		{"GET", "/pointer", "", "200", user},
		{"GET", "/local", "", "200", user},
		{"GET", "/nested", "", "200", ref("Env_Page_User")},
		{"GET", "/slice", "", "200", array(user)},
		{"GET", "/slicearg", "", "200", ref("Env__Order")},
		{"GET", "/swap", "", "200", ref("Pair_Order-User")},
		{"GET", "/fixed", "", "200", order},
		{"POST", "/request", user, "204", ""},
		{"GET", "/helper", "", "200", user},
		{"GET", "/shadow", "", "200", user},
		{"GET", "/between", "", "200", user},
		// A map argument is written in place, as for a written Env[map[K]V].
		{"GET", "/keyed", "", "200", `{"type":"object","properties":{"data":{"type":"object","additionalProperties":` + ref("User") + `}}}`},
		{"GET", "/returned", "", "200", ref("Env_Account")},
		{"GET", "/stored", "", "200", unknown},
		{"GET", "/lib/user", "", "200", user},
		{"GET", "/lib/order", "", "200", order},
		{"GET", "/lib/string", "", "200", ref("Env_string")},
		{"GET", "/lib/any", "", "200", unknown},
		{"POST", "/lib/local", user, "200", user},
		{"GET", "/lib/real", "", "200", user},
		{"GET", "/lib/own", "", "200", order},
		{"GET", "/lib/method", "", "200", order},
		{"GET", "/lib/deep", "", "200", user},
		{"GET", "/lib/literal", "", "200", user},
	}
	for _, c := range cases {
		t.Run(c.verb+" "+c.path, func(t *testing.T) {
			assertBodies(t, out, c.verb, c.path, c.request, c.status, c.response)
		})
	}
}
