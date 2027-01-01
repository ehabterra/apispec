// Copyright 2027 Ehab Terra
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

	"github.com/ehabterra/apispec/internal/spec"
)

// What a generic helper is given goes through every generic function it hands it
// to, for the responses as well as the request bodies (issue #1150). Each binding
// is read in the function that wrote it: most helpers here call their parameter
// T, and a map of names alone gives one the type of another.
func TestTestdata_GenericForwardWrites(t *testing.T) {
	out := loadTestdata(t, "generic_forward_writes", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	ref := func(name string) string {
		return `{"$ref":"#/components/schemas/github_com_ehabterra_apispec_testdata_generic_forward_writes_` + name + `"}`
	}
	list := func(of string) string { return `{"type":"array","items":` + of + `}` }
	item, user, problem := ref("Item"), ref("User"), ref("lib_Problem")

	for _, tc := range []struct{ verb, path, request, status, response string }{
		{"GET", "/plain", "", "200", item},
		{"GET", "/plainuser", "", "200", user},
		{"GET", "/list", "", "200", list(item)},
		{"GET", "/env", "", "200", ref("Env_Item")},
		{"GET", "/written", "", "200", ref("Env_Item")},
		{"GET", "/local", "", "200", ref("Env_Item")},
		{"GET", "/other", "", "200", ref("Env_Item")},
		{"GET", "/deep", "", "200", ref("Env_Env_Item")}, // not one Env more
		{"GET", "/swap", "", "200", ref("Pair_User-Item")},
		{"GET", "/hides", "", "200", item}, // the declared Item, below a parameter of that name
		{"GET", "/inline", "", "200", user},

		// One type argument is written and the other inferred.
		{"POST", "/conv", item, "200", user},
		{"POST", "/outer", item, "200", user},

		{"GET", "/bykey", "", "200", `{"type":"object","properties":{"a":` + item + `}}`},

		{"POST", "/body", item, "204", ""},
		{"POST", "/bodyuser", user, "204", ""},
		{"POST", "/bodies", list(item), "204", ""},
		{"POST", "/wrap", item, "204", ""},
		{"POST", "/wrap2", list(user), "204", ""},

		// Helpers of another package, which has an Item of its own.
		{"POST", "/decode", item, "200", item},
		{"POST", "/decodelib", ref("lib_Item"), "200", ref("lib_Item")},
		{"POST", "/read", user, "200", user},
		{"POST", "/handle", item, "201", user},
		{"POST", "/handle", item, "400", problem},
		{"POST", "/handlemany", list(item), "201", `{"type":"object","additionalProperties":` + user + `}`},
		{"POST", "/libouter", item, "201", user},
		{"POST", "/crossed", item, "201", user},
		{"GET", "/twice", "", "404", problem},
		{"GET", "/twice", "", "200", ref("lib_Page_github_com_ehabterra_apispec_testdata_generic_forward_writes_User")},
		{"GET", "/paged", "", "200", ref("lib_Page_github_com_ehabterra_apispec_testdata_generic_forward_writes_Item")},
		{"GET", "/pagedlib", "", "200", ref("lib_Page_Item")},
		{"GET", "/pagedpage", "", "200", ref("lib_Page_Page_User")},

		// A method of a generic type: what the receiver holds is not followed, and
		// its T must not become a component.
		{"GET", "/method", "", "200", `{}`},
		{"GET", "/methodpage", "", "200", ref("lib_Page_any")},

		// Every helper doubles the type: the first parts of it are known.
		{"GET", "/ladder", "", "200", ref("Pair_Pair_any-any-Pair_any-any")},
	} {
		assertBodies(t, out, tc.verb, tc.path, tc.request, tc.status, tc.response)
	}

	// Every helper of the ladder doubles the type, and it ends in `any` instead of
	// growing without end.
	for name := range out.Components.Schemas {
		if len(name) > 200 {
			t.Errorf("a type of /ladder grew to a name of %d characters", len(name))
		}
	}
	for _, name := range []string{"T", "In", "Out", "V", "lib_T"} {
		if _, ok := out.Components.Schemas["github_com_ehabterra_apispec_testdata_generic_forward_writes_"+name]; ok {
			t.Errorf("a component is named after the type parameter %s", name)
		}
	}
}
