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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// When a generic wrapper and the handler factory it wraps both declare a type
// parameter T, the route must document the factory's type (issue #1224).
func TestTestdata_GenericWrapperShadow(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_wrapper_shadow", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	const schemaPrefix = "github_com_ehabterra_apispec_testdata_generic_wrapper_shadow_"
	if _, leaked := out.Components.Schemas[schemaPrefix+"User"]; leaked {
		t.Errorf("wrapper type parameter User leaked into components: %v", out.Components.Schemas[schemaPrefix+"User"])
	}

	const prefix = `{"$ref":"#/components/schemas/` + schemaPrefix
	item, envItem := prefix+`Item"}`, prefix+`Env_Item"}`
	for _, tc := range []struct{ path, request, response string }{
		{"/inferred", item, item},
		{"/written", item, item},
		{"/other-name", item, item},
		{"/bare", item, item},
		{"/double", item, item},
		{"/env", envItem, envItem},
	} {
		t.Run("POST "+tc.path, func(t *testing.T) {
			assertBodies(t, out, "POST", tc.path, tc.request, "200", tc.response)
		})
	}
}
