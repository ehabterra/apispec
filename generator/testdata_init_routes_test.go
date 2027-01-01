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

// TestTestdata_InitRoutesNetHTTP locks in issue #580: routes registered from a
// package init function are documented. Nothing calls init, so the tree, rooted
// only at main, never reached them — including the plugin shape, an init in a
// package main only blank-imports.
//
// Two inits in one package are asserted so that a fix keying on one
// declaration cannot quietly drop the other.
func TestTestdata_InitRoutesNetHTTP(t *testing.T) {
	out := loadTestdata(t, "init_routes_nethttp", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	for path, ref := range map[string]string{
		"/from-main":        "_A",
		"/from-init":        "_B",
		"/from-second-init": "_C",
		"/plugins":          "_Plugin",
	} {
		// A verbless HandleFunc takes the POST default (golden rule #8), the
		// same wherever it is registered from.
		op := opFor(out.Paths[path], "POST")
		if op == nil {
			t.Errorf("POST %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if !strings.Contains(responseSchemaRef(op, "200"), ref) {
			t.Errorf("POST %s 200 = %q, want a $ref ending %s", path, responseSchemaRef(op, "200"), ref)
		}
	}

	// A call in a package-level var initializer has no call-graph edge (#581).
	// The router model knows the route it makes; what its handler answers is not
	// read. Flip this when it is.
	op := opFor(out.Paths["/from-var"], "POST")
	if op == nil {
		t.Fatalf("POST /from-var missing; have %v", mapPathKeys(out.Paths))
	}
	if got := responseSchemaRef(op, "200"); strings.HasSuffix(got, "_D") {
		t.Errorf("POST /from-var 200 = %q: #581 may be fixed, assert it above instead", got)
	}
}

// TestTestdata_InitRoutesGin covers init-registered routes on a router held in
// a package-level var (issue #580). The group created inside init must keep its
// prefix: main is never anyone's callee, so its own assignments were recorded
// specially, and init — never called either — needed the same, or
// `v1 := r.Group("/v1")` documented /health.
func TestTestdata_InitRoutesGin(t *testing.T) {
	out := loadTestdata(t, "init_routes_gin", spec.DefaultGinConfig())
	noDanglingRefs(t, out)

	for _, path := range []string{"/from-main", "/items/{id}", "/v1/health"} {
		if opFor(out.Paths[path], "GET") == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
	}
	if _, ok := out.Paths["/health"]; ok {
		t.Errorf("/health documented without its /v1 group prefix")
	}

	// Three inits — two in one file, one in another — each with a local `g`
	// holding a different group. They used to be recorded as ONE function, so
	// their assignments shared a key and every route took the last group's
	// prefix: /gamma/a, /gamma/b (review of #583).
	for _, path := range []string{"/alpha/a", "/beta/b", "/gamma/c"} {
		if opFor(out.Paths[path], "GET") == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
	}
	for _, path := range []string{"/gamma/a", "/gamma/b"} {
		if _, ok := out.Paths[path]; ok {
			t.Errorf("%s documented: one init's group prefix leaked onto another's routes", path)
		}
	}

	// A group stored in a package-level var by server's init keeps its prefix
	// where routes' init registers on it (issue #582).
	if opFor(out.Paths["/api/plugins"], "GET") == nil {
		t.Errorf("GET /api/plugins missing; have %v", mapPathKeys(out.Paths))
	}
	if _, ok := out.Paths["/plugins"]; ok {
		t.Errorf("/plugins documented without server.API's /api prefix")
	}
}
