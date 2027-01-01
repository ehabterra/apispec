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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// A generic literal written straight into a call keeps a pointer type argument
// and is documented as the same component the variable form gets (#1223).
func TestTestdata_GenericPointerTypeArgs(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_pointer_type_args", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	const prefix = "github_com_ehabterra_apispec_testdata_generic_pointer_type_args_"
	ref := func(name string) string { return `{"$ref":"#/components/schemas/` + prefix + name + `"}` }
	list := func(name string) string { return `{"type":"array","items":` + ref(name) + `}` }

	for _, tc := range []struct{ path, component, field, want string }{
		{"/pointer", "Env_ptr--User", "data", ref("User")},
		{"/address", "Env_ptr--User", "data", ref("User")},
		{"/helper", "Env_ptr--User", "data", ref("User")},
		{"/generic-helper", "Env_ptr--User", "data", ref("User")},
		{"/slice-of-pointers", "Env__ptr--User", "data", list("User")},
		{"/builtin", "Env_ptr--string", "data", `{"type":"string"}`},
		{"/other-package", "Env_ptr--Item", "data", ref("models_Item")},
		{"/pair", "Pair_string-ptr--User", "value", ref("User")},
		{"/nested", "Env_ptr--Env_User", "data", ref("Env_User")},
		{"/slice-of-nested", "Env__Env_User", "data", list("Env_User")},
		{"/gap-under-pointer", "Env_ptr--Pair_any-User", "data", ref("Pair_any-User")},
		{"/value", "Env_User", "data", ref("User")},
		{"/variable", "Env_ptr--User", "data", ref("User")},
	} {
		assertBodies(t, out, "GET", tc.path, "", "200", ref(tc.component))
		component := out.Components.Schemas[prefix+tc.component]
		if component == nil {
			t.Errorf("%s: component %s missing", tc.path, tc.component)
			continue
		}
		got, err := json.Marshal(component.Properties[tc.field])
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tc.want {
			t.Errorf("%s: %s.%s = %s, want %s", tc.path, tc.component, tc.field, got, tc.want)
		}
	}
	// The anonymous struct has no rendering; User must stay in second place.
	if pair := out.Components.Schemas[prefix+"Pair_any-User"]; pair != nil {
		if got, _ := json.Marshal(pair.Properties["value"]); string(got) != ref("User") {
			t.Errorf("Pair_any-User.value = %s, want %s", got, ref("User"))
		}
	}
	assertBodies(t, out, "POST", "/request", ref("Env_ptr--User"), "204", "")
}
