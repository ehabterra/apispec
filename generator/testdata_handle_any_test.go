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

// TestTestdata_EchoHandleAny is gin's #766 shape on echo: Add(method, path, h)
// reads its verb from the first argument and omits a verb OpenAPI cannot hold;
// Any documents the default verb, split by a handler that switches on the
// request method.
func TestTestdata_EchoHandleAny(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "echo_handle_any", spec.DefaultEchoConfig())
	noDanglingRefs(t, out)

	assertExactOperations(t, out, map[string][]string{
		// http.MethodGet and the project constant; PROPFIND adds no POST.
		"/dav/{wildcard}": {"GET", "DELETE"},
		"/ping":           {"GET"},
		"/api/items":      {"GET", "PUT"},
		"/health":         {"GET"},
		// Change-detector: Match([]string{...}, "/both", h) names its verbs in a
		// slice literal, which the verb read does not resolve, so /both is not
		// documented yet. When it is, add "/both": {"GET", "POST"} here.
	})
}

// TestTestdata_FiberHandleAny is gin's #766 shape on fiber: Add(method, path,
// handlers...) reads its verb from the first argument with the handler last;
// All documents the default verb.
func TestTestdata_FiberHandleAny(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "fiber_handle_any", spec.DefaultFiberConfig())
	noDanglingRefs(t, out)

	assertExactOperations(t, out, map[string][]string{
		// http.MethodGet and the project constant behind middleware; PROPFIND
		// adds no POST.
		"/dav/{wildcard}": {"GET", "DELETE"},
		"/ping":           {"GET"},
		// Change-detector: fiber's c.Method() is not recognised as a request
		// method dispatch (only *http.Request.Method is), so the switching
		// handler keeps the single default verb. When dispatch on c.Method()
		// is recognised this becomes {"GET", "PUT"}.
		"/api/items": {"GET"},
		"/health":    {"GET"},
	})

	if del := opFor(out.Paths["/dav/{wildcard}"], "DELETE"); del != nil {
		if _, ok := del.Responses["204"]; !ok {
			t.Errorf("DELETE /dav/{wildcard}: want the handler's 204 (handler read from the end), got %v", keysOf(del.Responses))
		}
	}
}
