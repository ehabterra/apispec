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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_MultiStatusBody locks in issues #1041 and #1010: a status write
// that can send several statuses gives each the body written after it, not only
// the last one.
func TestTestdata_MultiStatusBody(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "multi_status_body", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noNullSchemas(t, out)
	noUnresolvedPlaceholders(t, out)

	for _, want := range []struct{ path, status, schema string }{
		{"/split", "401", "AuthError"},
		{"/split", "403", "AuthError"},
		{"/bare", "200", "Item"},
		{"/cases", "401", "AuthError"},
		{"/cases", "404", "Conflict"},
		{"/cases", "409", "Conflict"},
		{"/branched", "401", "AuthError"},
		{"/branched", "403", "AuthError"},
		{"/empty", "200", "Item"},
		// Two writes of a dispatched method keep their own bodies.
		{"/dispatched", "201", "Item"},
		{"/dispatched", "401", "Error"},
		{"/bare-dispatched", "202", "Item"},
		// One write of a dispatched method sends both.
		{"/guarded", "401", "Error"},
		{"/guarded", "403", "Error"},
	} {
		if s := responseSchemaOf(t, out, want.path, "GET", want.status); !strings.HasSuffix(s.Ref, "_"+want.schema) {
			t.Errorf("GET %s %s: schema = %+v, want a $ref to %s", want.path, want.status, s, want.schema)
		}
	}

	// Statuses that are sent without a body are documented without one.
	for _, want := range []struct{ path, status string }{
		{"/split", "500"},
		{"/bare", "401"},
		{"/bare", "403"},
		{"/empty", "204"},
		{"/bare-dispatched", "403"},
	} {
		item := out.Paths[want.path]
		op := opFor(item, "GET")
		if op == nil {
			t.Fatalf("GET %s: operation missing", want.path)
		}
		resp, ok := op.Responses[want.status]
		if !ok {
			t.Errorf("GET %s: response %s missing; have %v", want.path, want.status, responseCodesOf(op.Responses))
		} else if len(resp.Content) != 0 {
			t.Errorf("GET %s %s: content = %+v, want none", want.path, want.status, resp.Content)
		}
	}
}
