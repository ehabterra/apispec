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

// assertExactOperations is assertExactVerbs plus no path outside want. Exact
// on purpose: the negative half of a verb-as-argument registration is an
// operation that must NOT appear (the POST default for a verb OpenAPI cannot
// hold), on a path that may exist for no other reason.
func assertExactOperations(t *testing.T, out *spec.OpenAPISpec, want map[string][]string) {
	t.Helper()
	assertExactVerbs(t, out, want)
	for path, item := range out.Paths {
		if _, ok := want[path]; !ok {
			t.Errorf("unexpected path %q (%v)", path, documentedVerbs(item))
		}
	}
}

// TestTestdata_GinHandleAny pins gin's Handle(method, path, h...) and
// Any(path, h...) registrations (issue #766), which documented nothing before.
//
// Handle reads its verb from the first argument: a stdlib constant, a project
// constant, and a helper parameter each document the caller's verb under the
// group prefix. A verb no OpenAPI path item can hold (PROPFIND) is omitted
// rather than documented as the POST default — directly and through the helper.
// Any serves every verb and follows the chi/net/http Handle convention: the
// default verb, not marked explicit, so a handler switching on
// c.Request.Method splits per verb.
func TestTestdata_GinHandleAny(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "gin_handle_any", spec.DefaultGinConfig())
	noDanglingRefs(t, out)

	assertExactOperations(t, out, map[string][]string{
		// http.MethodGet and the project constant MethodRemove; the PROPFIND
		// registration on the same path adds nothing (no POST).
		"/dav/{path}": {"GET", "DELETE"},
		// Verb forwarded through register(): the caller's PUT, and no POST for
		// the PROPFIND invocation of the same helper.
		"/files/{name}": {"PUT"},
		// Any on the engine and on a group: the default verb.
		"/ping":       {"GET"},
		"/api/status": {"GET"},
		// Any whose handler switches on c.Request.Method: one per arm.
		"/api/items": {"GET", "PUT"},
		// A verb-named handler on Any still splits: Any sends it every verb,
		// so the name is only the fallback when nothing dispatches.
		"/api/orders": {"GET", "PUT"},
		// Per-route auth on Handle and Any.
		"/vault":   {"POST"},
		"/private": {"GET"},
		// Match reads its verbs from the slice literal (issue #772).
		"/both":    {"GET", "POST"},
		"/mixed":   {"GET"},
		"/dupes":   {"GET"},
		"/held":    {"POST", "PUT"},
		"/pkgheld": {"POST", "PUT"}, // a package variable that nothing writes
		"/guarded": {"GET", "PUT"},
		// The verb helper is unchanged.
		"/health": {"GET"},
	})

	// gin route middleware sits between the path and the final handler: after
	// the verb on Handle, from argument 1 on Any. authMW on DELETE /dav is not
	// an auth library, so it adds no requirement.
	assertRouteAuth(t, out,
		[][2]string{{"POST", "/vault"}, {"GET", "/private"}, {"GET", "/guarded"}, {"PUT", "/guarded"}},
		[][2]string{{"GET", "/ping"}, {"DELETE", "/dav/{path}"}, {"GET", "/health"}})

	// The split attributes each arm's body to its own verb.
	orders := out.Paths["/api/orders"]
	if put := opFor(orders, "PUT"); put != nil {
		if _, ok := put.Responses["202"]; !ok {
			t.Errorf("PUT /api/orders: want the PUT arm's 202, got %v", keysOf(put.Responses))
		}
	}
	if get := opFor(orders, "GET"); get != nil {
		if _, ok := get.Responses["202"]; ok {
			t.Errorf("GET /api/orders must not carry the PUT arm's 202")
		}
	}

	dav := out.Paths["/dav/{path}"]
	if del := opFor(dav, "DELETE"); del != nil {
		// Per-route middleware precedes the handler, which is read from the end.
		if _, ok := del.Responses["204"]; !ok {
			t.Errorf("DELETE /dav/{path}: want the handler's 204, got %v", keysOf(del.Responses))
		}
	}
	if get := opFor(dav, "GET"); get != nil {
		if _, ok := get.Responses["207"]; ok {
			t.Errorf("GET /dav/{path} must not carry the PROPFIND handler's 207")
		}
	}
	if put := opFor(out.Paths["/files/{name}"], "PUT"); put != nil {
		if _, ok := put.Responses["201"]; !ok {
			t.Errorf("PUT /files/{name}: want upload's 201, got %v", keysOf(put.Responses))
		}
	}
}
