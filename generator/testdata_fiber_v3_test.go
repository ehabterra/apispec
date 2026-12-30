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
	"sort"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_FiberV3 covers fiber v3, where the handler's context is the
// interface `fiber.Ctx` rather than v2's `*fiber.Ctx`. Before the interface was
// accepted every route was found and each operation answered only `default`.
//
// The parameter lists and statuses are exact: a method and a package function
// share names (`c.Query("page", "1")`, `fiber.Query[bool](c, "all")`), and the
// wrong scope documents the default value as the parameter's name.
//
// RouteChain keeps the path and returns a Register whose verb methods take
// only the handler. Each verb on that chain is its own route.
func TestTestdata_FiberV3(t *testing.T) {
	out := loadTestdata(t, "fiber_v3", intspec.DefaultFiberConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	type want struct {
		path, method string
		statuses     []string // exact
		params       []string // exact, "in:name"
		body         string   // media type of the request body, "" for none
		secured      bool
	}
	for _, w := range []want{
		{path: "/health", method: "GET", statuses: []string{"200"}},
		// A type of our own with fiber's accessor names reads nothing.
		{path: "/lookalike", method: "GET", statuses: []string{"200"}},
		// Bind().Query: tagged fields, and an untagged one under its Go name.
		{path: "/api/items", method: "GET", statuses: []string{"200"}, params: []string{"query:q", "query:limit", "query:Tag"}},
		{path: "/api/items", method: "POST", statuses: []string{"201", "400"}, body: "application/json"},
		// Package functions and methods with a default, side by side; a sentinel.
		{path: "/api/items/{id}", method: "GET", statuses: []string{"200", "404"},
			params: []string{"path:id", "query:all", "query:page", "header:X-Tenant", "header:X-Request-Id"}},
		// The single-source binders.
		{path: "/api/items/{id}", method: "PUT", statuses: []string{"200", "422"},
			params: []string{"path:id", "header:X-Tenant", "cookie:sid"}, body: "application/json"},
		// Bind().All: only the fields tagged for a source name a parameter there.
		{path: "/api/search/{id}", method: "GET", statuses: []string{"200"},
			params: []string{"path:id", "query:search", "header:X-Trace"}, body: "application/json"},
		// The Req and Res halves of the context.
		{path: "/api/via-req/{id}", method: "GET", statuses: []string{"202"},
			params: []string{"query:dry", "path:id", "header:X-Req", "cookie:theme", "header:X-Multi", "header:X-Flag", "header:X-Mode"}},
		{path: "/api/via-res", method: "DELETE", statuses: []string{"204"}},
		{path: "/api/upload", method: "POST", statuses: []string{"201"}, body: "multipart/form-data"},
		{path: "/api/form", method: "POST", statuses: []string{"202"}, body: "application/x-www-form-urlencoded"},
		{path: "/api/old", method: "GET", statuses: []string{"302"}},
		// Redirect().Status(301).To(...) documents both codes: the two calls are
		// not paired (see LIMITATIONS.md).
		{path: "/api/moved", method: "GET", statuses: []string{"301", "302"}},
		{path: "/api/conflict", method: "POST", statuses: []string{"409"}},
		{path: "/api/teapot", method: "GET", statuses: []string{"418"}},
		{path: "/api/status", method: "GET", statuses: []string{"200"}},
		{path: "/api/packed", method: "GET", statuses: []string{"200"}, params: []string{"query:format"}},
		// Group middleware, NoContent.
		{path: "/admin/items/{id}", method: "DELETE", statuses: []string{"204", "409"},
			params: []string{"path:id", "query:force"}, secured: true},
		// Route, Add with a verb list, All.
		{path: "/basic/me", method: "GET", statuses: []string{"200"}, secured: true},
		{path: "/v1/ping", method: "GET", statuses: []string{"200"}},
		{path: "/multi", method: "GET", statuses: []string{"200"}},
		{path: "/any", method: "GET", statuses: []string{"200"}},
		// Use(prefix, subApp) mounts, one inside the other; Use(prefix, handler)
		// is middleware.
		{path: "/shop/open", method: "GET", statuses: []string{"200"}},
		{path: "/shop/orders/latest", method: "GET", statuses: []string{"200"}},
		{path: "/guarded/ping", method: "GET", statuses: []string{"200"}},
		// The websocket contrib's upgrade.
		{path: "/ws", method: "GET", statuses: []string{"101"}},
		// RouteChain stores the path; Get and Post take only the handler.
		{path: "/chain", method: "GET", statuses: []string{"200"}},
		{path: "/chain", method: "POST", statuses: []string{"201", "400"}, body: "application/json"},
		{path: "/chain/{id}", method: "GET", statuses: []string{"200", "404"},
			params: []string{"path:id", "query:all", "query:page", "header:X-Tenant", "header:X-Request-Id"}},
		{path: "/assigned", method: "GET", statuses: []string{"200"}},
		{path: "/assigned", method: "POST", statuses: []string{"201", "400"}, body: "application/json"},
		{path: "/api/grouped", method: "GET", statuses: []string{"200"}},
		// A RouteChain written after a verb keeps the outer path.
		{path: "/nest", method: "GET", statuses: []string{"200"}},
		{path: "/nest/inner", method: "GET", statuses: []string{"200"}},
		{path: "/nestvar/inner", method: "POST", statuses: []string{"201", "400"}, body: "application/json"},
		{path: "/added", method: "PUT", statuses: []string{"200"}},
		{path: "/alled", method: "GET", statuses: []string{"200"}},
	} {
		op := opFor(out.Paths[w.path], w.method)
		if op == nil {
			t.Errorf("%s %s missing; have %v", w.method, w.path, mapPathKeys(out.Paths))
			continue
		}
		got := statusKeys(op)
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(w.statuses, ",") {
			t.Errorf("%s %s statuses = %v, want %v", w.method, w.path, got, w.statuses)
		}
		var params []string
		for _, p := range op.Parameters {
			params = append(params, p.In+":"+p.Name)
		}
		sort.Strings(params)
		wantParams := append([]string(nil), w.params...)
		sort.Strings(wantParams)
		if strings.Join(params, ",") != strings.Join(wantParams, ",") {
			t.Errorf("%s %s parameters = %v, want %v", w.method, w.path, params, wantParams)
		}
		switch {
		case w.body == "" && op.RequestBody != nil:
			t.Errorf("%s %s invented a request body", w.method, w.path)
		case w.body != "" && op.RequestBody == nil:
			t.Errorf("%s %s has no request body", w.method, w.path)
		case w.body != "":
			if _, ok := op.RequestBody.Content[w.body]; !ok {
				t.Errorf("%s %s request body media types = %v, want %s", w.method, w.path, op.RequestBody.Content, w.body)
			}
		}
		if secured := op.Security != nil && len(*op.Security) > 0; secured != w.secured {
			t.Errorf("%s %s secured = %v, want %v", w.method, w.path, secured, w.secured)
		}
	}

	// The method reads its default from argument 1, the package function does
	// not take one there: reading either the other's way names a parameter "1".
	get := opFor(out.Paths["/api/items/{id}"], "GET")
	for name, def := range map[string]string{"page": "1", "X-Tenant": "none"} {
		if p := findParam(get, name); p == nil || p.Schema == nil || p.Schema.Default != def {
			t.Errorf("parameter %s = %+v, want default %q", name, p, def)
		}
	}
	if p := findParam(get, "all"); p == nil || p.Schema == nil || p.Schema.Default != nil {
		t.Errorf("parameter all = %+v, want no default", p)
	}
	if p := findParam(opFor(out.Paths["/api/via-req/{id}"], "GET"), "theme"); p == nil || p.Schema == nil || p.Schema.Default != "light" {
		t.Errorf("parameter theme = %+v, want default light", p)
	}

	// The 404 sentinel answers plain text.
	if _, ok := get.Responses["404"].Content["text/plain; charset=utf-8"]; !ok {
		t.Errorf("404 = %+v, want the sentinel's text/plain body", get.Responses["404"].Content)
	}

	// Negative: nothing answers `default`, only the groups with auth middleware are secured, and
	// the static middleware registers no route.
	for path, item := range out.Paths {
		for _, m := range []string{"GET", "POST", "PUT", "DELETE", "HEAD"} {
			if op := opFor(item, m); op != nil {
				if _, ok := op.Responses["default"]; ok {
					t.Errorf("%s %s still answers only `default`", m, path)
				}
				if secured := op.Security != nil && len(*op.Security) > 0; secured != (strings.HasPrefix(path, "/admin") || strings.HasPrefix(path, "/basic")) {
					t.Errorf("%s %s secured = %v", m, path, secured)
				}
			}
		}
	}
	for _, path := range []string{"/", "/files", "/guarded", "/open", "/latest", "/orders/latest", "/shop/latest", "/inner", "/nestvar"} {
		if _, ok := out.Paths[path]; ok {
			t.Errorf("%s is documented, and nothing serves it", path)
		}
	}

}
