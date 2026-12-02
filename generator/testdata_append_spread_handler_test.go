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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_AppendSpreadHandler locks in issue #612: a builder that merges
// its stored middlewares with the handler before spreading the chain into a
// variadic registrar documents the handler, not an empty operation.
//
//	func (c *Combo) Get(h ...any) *Combo {
//		c.r.Get(c.pattern, append(c.h, h...)...)
//	}
//
// The registrar's handler is the spread slice's LAST element. The route used to
// be found with nothing under it: the append call has no handler-shaped
// argument and no body, and the parameter `h` binds only to its FIRST variadic
// argument — so the untouched-forward control with a middleware in front
// (/nomw2) documented the middleware.
//
// The negative cases stay unresolved rather than guessed (golden rule #7):
//   - /nospread appends the variadic WITHOUT a spread, so the slice itself is
//     one element and nothing inside it is the last element;
//   - /empty passes no handler at all: the chain is only the stored
//     middleware, which a field holds, and the middleware is never named.
func TestTestdata_AppendSpreadHandler(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "append_spread_handler", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	noNullSchemas(t, out)

	resolved := map[string]struct{ handler, response string }{
		"/direct": {"direct", "User"},
		"/combo":  {"viaCombo", "Repo"},
		"/nomw":   {"viaNoMW", "Repo"},
		"/chain":  {"viaChain", "Key"},
		"/nomw2":  {"viaTwo", "Email"},
		"/one":    {"viaOne", "Org"},
		// The wrapper's parameter shares the handler's name and binds to
		// another handler; the element is already the caller's value, so
		// rebinding it would document direct's User body.
		"/shadow": {"viaShadow", "Star"},
		"/hook":   {"FuncLit:main.go:103:", "Hook"},
	}
	for path, w := range resolved {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		op := opFor(item, "GET")
		if op == nil {
			t.Errorf("GET %s: operation missing", path)
			continue
		}
		if !strings.Contains(op.OperationID, "."+w.handler) {
			t.Errorf("GET %s: operationId %q does not name %s", path, op.OperationID, w.handler)
		}
		if strings.HasSuffix(op.OperationID, ".mw") {
			t.Errorf("GET %s: operationId %q names the middleware", path, op.OperationID)
		}
		if !strings.HasSuffix(schemaRefAt(op, "200"), "_"+w.response) {
			t.Errorf("GET %s: 200 body is %q, want %s", path, schemaRefAt(op, "200"), w.response)
		}
	}

	// The registrar that forwards its own chain (`r.Methods("POST", pattern,
	// h...)`) is the route: its handler is its own last argument, and the
	// forwarding call below it is not where the body comes from (issue #722).
	// Regression coverage only: the route resolves the same with the second
	// walk; the flip test is TestLazyTreeSpreadInsideRouteScopeIsNotReexpanded.
	if item, ok := out.Paths["/post"]; !ok {
		t.Errorf("path /post missing; have %v", mapPathKeys(out.Paths))
	} else if op := opFor(item, "POST"); op == nil {
		t.Errorf("POST /post: operation missing")
	} else {
		if !strings.Contains(op.OperationID, ".viaPost") {
			t.Errorf("POST /post: operationId %q does not name viaPost", op.OperationID)
		}
		if !strings.HasSuffix(schemaRefAt(op, "200"), "_Note") {
			t.Errorf("POST /post: 200 body is %q, want Note", schemaRefAt(op, "200"))
		}
	}

	for _, path := range []string{"/nospread", "/empty"} {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		op := opFor(item, "GET")
		if op == nil {
			t.Errorf("GET %s: operation missing", path)
			continue
		}
		if strings.Contains(op.OperationID, "append_spread_handler.") {
			t.Errorf("GET %s: operationId %q names a handler; the chain's last element is not known", path, op.OperationID)
		}
		if _, ok := op.Responses["200"]; ok {
			t.Errorf("GET %s: has a 200 response %q; no handler body should reach it", path, schemaRefAt(op, "200"))
		}
	}
}
