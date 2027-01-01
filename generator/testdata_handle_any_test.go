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

// assertRouteAuth pins per-route middleware on a verb-argument or every-verb
// registration: the guarded operations carry basicAuth, and the open ones none
// (a registration's path or handler must never be read as its middleware).
func assertRouteAuth(t *testing.T, out *spec.OpenAPISpec, guarded, open [][2]string) {
	t.Helper()
	for _, g := range guarded {
		op := opFor(out.Paths[g[1]], g[0])
		if op == nil {
			t.Errorf("%s %s: missing", g[0], g[1])
			continue
		}
		if !hasSecurityScheme(op.Security, "basicAuth") {
			t.Errorf("%s %s: want basicAuth from the per-route middleware, got %v", g[0], g[1], op.Security)
		}
	}
	for _, o := range open {
		if op := opFor(out.Paths[o[1]], o[0]); op != nil && op.Security != nil && len(*op.Security) > 0 {
			t.Errorf("%s %s: want no security requirement, got %v", o[0], o[1], *op.Security)
		}
	}
}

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
		"/vault":          {"POST"},
		"/private":        {"GET"},
		"/health":         {"GET"},
		// Match reads its verbs from the slice literal, in list order.
		"/both":   {"GET", "POST"},
		"/mixed":  {"GET"},
		"/dupes":  {"GET"},
		"/consts": {"PUT", "DELETE"},
		// Only PROPFIND: no /dav-only operation (asserted absent by the exact map).
		// Verbs not statically known document nothing, never a guessed POST;
		// a variable with one literal assignment is read.
		"/held":    {"POST", "PUT"},
		"/pkgheld": {"POST", "PUT"}, // a package variable that nothing writes
		"/guarded": {"GET", "PUT"},
		// Parentheses are looked through; keyed elements read in index order.
		"/paren":     {"GET"},
		"/keyed":     {"GET", "PUT"},
		"/hexkeys":   {"GET", "PUT"},
		"/mixedkeys": {"POST", "PUT"},
		// The router model reads a constant key and a written element.
		"/constkey": {"GET"},
		"/written":  {"PUT"},
		// An unreadable list has no operation: "/dynamic", "/loaded", "/moving"
		// and "/namedloaded" are absent by the exact map, and reported.
		"/helped": {"PATCH", "DELETE"},
		"/named":  {"PUT"},
	})

	// echo route middleware follows the handler: argument 3 on Add, 2 on Any.
	assertRouteAuth(t, out,
		[][2]string{{"POST", "/vault"}, {"GET", "/private"}, {"GET", "/guarded"}, {"PUT", "/guarded"}},
		[][2]string{{"GET", "/ping"}, {"GET", "/dav/{wildcard}"}, {"GET", "/health"}, {"GET", "/both"}})

	// Every verb of a Match shares the one handler's response.
	for _, m := range []string{"GET", "POST"} {
		op := opFor(out.Paths["/both"], m)
		if op == nil {
			t.Errorf("%s /both: missing", m)
			continue
		}
		if _, ok := op.Responses["200"]; !ok {
			t.Errorf("%s /both: want the handler's 200, got %v", m, keysOf(op.Responses))
		}
	}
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
		"/vault":     {"POST"},
		"/private":   {"GET"},
		"/health":    {"GET"},
	})

	// fiber route middleware sits between the path and the final handler.
	assertRouteAuth(t, out,
		[][2]string{{"POST", "/vault"}, {"GET", "/private"}},
		[][2]string{{"GET", "/ping"}, {"DELETE", "/dav/{wildcard}"}, {"GET", "/health"}})

	if del := opFor(out.Paths["/dav/{wildcard}"], "DELETE"); del != nil {
		if _, ok := del.Responses["204"]; !ok {
			t.Errorf("DELETE /dav/{wildcard}: want the handler's 204 (handler read from the end), got %v", keysOf(del.Responses))
		}
	}
}
