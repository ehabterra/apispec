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
	"regexp"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// A component name may hold only letters, digits, '.', '_' and '-'. A type
// argument such as *User put other characters in it, which makes the whole
// document invalid.
func TestTestdata_GenericComponentNames(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_component_names", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	valid := regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	for name := range out.Components.Schemas {
		if !valid.MatchString(name) {
			t.Errorf("component %q: not a valid component name", name)
		}
	}

	const prefix = "github_com_ehabterra_apispec_testdata_generic_component_names_"
	ref := func(name string) string { return `{"$ref":"#/components/schemas/` + prefix + name + `"}` }

	// Env[User] and Env[*User] are two Go types, so two components.
	assertBodies(t, out, "GET", "/value", "", "200", ref("Env_User"))
	assertBodies(t, out, "GET", "/pointer", "", "200", ref("Env_ptr--User"))
	assertBodies(t, out, "GET", "/slice-of-pointers", "", "200", ref("Env__ptr--User"))
	assertBodies(t, out, "GET", "/nested", "", "200", ref("Env_Page_ptr--User"))
	assertBodies(t, out, "GET", "/written-nested", "", "200", ref("Env_Page_ptr--User"))
	assertBodies(t, out, "POST", "/written-request", ref("Env_ptr--User"), "204", "")
	// Two types that would share a name if a pointer were written `ptr-`.
	assertBodies(t, out, "POST", "/pointer-first", ref("Triple_Env_ptr--User-ptr-X"), "204", "")
	assertBodies(t, out, "POST", "/pointer-last", ref("Triple_Env_ptr-User-ptr--X"), "204", "")
	// An anonymous struct has no name to give the envelope, which is kept.
	assertBodies(t, out, "GET", "/anonymous", "", "200", ref("Env_any"))

	const functionType = prefix + "func-028-int-029-"
	function := out.Components.Schemas[functionType]
	const description = "External or unresolved type: github.com/ehabterra/apispec/testdata/generic_component_names.func(int)"
	if function == nil || function.Description != description {
		t.Fatalf("function argument schema = %+v, want description %q", function, description)
	}
}
