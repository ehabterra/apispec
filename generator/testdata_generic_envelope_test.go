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
		"Env_Order", "Env_Page_User", "Env_User", "Env__Order", "Env__User",
		"Env_any", "Env_string", "Order", "Page_User", "Pair_Order-User", "User",
	}
	var got []string
	for _, name := range slices.Sorted(maps.Keys(out.Components.Schemas)) {
		got = append(got, strings.TrimPrefix(name, prefix))
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("components = %v, want %v", got, want)
	}

	ref := func(name string) string { return `{"$ref":"#/components/schemas/` + prefix + name + `"}` }
	array := func(items string) string { return `{"type":"array","items":` + items + `}` }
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
