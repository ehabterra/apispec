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

// A generic handler factory documents the same operation whether its type
// arguments are inferred or written, in full or in part (#1176).
func TestTestdata_GenericWrittenTypeArgs(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_written_type_args", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	const prefix = `{"$ref":"#/components/schemas/github_com_ehabterra_apispec_testdata_generic_written_type_args_`
	item, user := prefix+`Item"}`, prefix+`User"}`
	for _, tc := range []struct{ path, request, response string }{
		{"/inferred", item, user},
		{"/written", item, user},
		{"/partial", item, user},
		{"/items", item, item},
		{"/users", user, user},
	} {
		assertBodies(t, out, "POST", tc.path, tc.request, "200", tc.response)
	}
}
