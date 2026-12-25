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

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_EchoV5 covers echo v5, where the handler's context is the
// struct `*echo.Context` rather than v4's `echo.Context` interface. Before the
// pointer was accepted every route was found and every operation was empty.
func TestTestdata_EchoV5(t *testing.T) {
	out := loadTestdata(t, "echo_v5", intspec.DefaultEchoConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	type want struct {
		path, method string
		statuses     []string
		body         bool
		params       []string // "in:name"
		secured      bool
	}
	for _, w := range []want{
		// The context's own methods: Bind, JSON.
		{path: "/api/items", method: "POST", statuses: []string{"201", "400"}, body: true},
		// The context's Response(), an http.ResponseWriter in v5.
		{path: "/raw", method: "GET", statuses: []string{"202"}},
		{path: "/download", method: "GET", statuses: []string{"200"}},
		// Generic helpers and returned errors, sentinel included.
		{path: "/api/items/{id}", method: "GET", statuses: []string{"200", "400", "404"}, params: []string{"path:id", "query:page"}},
		// A package function binding the query string whole.
		{path: "/api/items", method: "GET", statuses: []string{"200"}, params: []string{"query:q", "query:limit"}},
		// A body read in a helper of another package; group middleware.
		{path: "/api/admin/items/{id}", method: "PUT", statuses: []string{"200", "400"}, body: true, params: []string{"path:id"}, secured: true},
		{path: "/api/admin/items/{id}", method: "DELETE", statuses: []string{"204", "403"}, secured: true},
		// BindBody, a v5 package function.
		{path: "/api/admin/import", method: "POST", statuses: []string{"202"}, body: true, secured: true},
		// Context methods with a default; form values.
		{path: "/defaults/{id}", method: "GET", statuses: []string{"204"}, params: []string{"path:id", "query:page"}},
		{path: "/upload", method: "POST", statuses: []string{"201"}, body: true},
		// Handler factory and a response written by a helper.
		{path: "/health", method: "GET", statuses: []string{"200"}},
		{path: "/fail", method: "GET", statuses: []string{"409"}},
	} {
		op := opFor(out.Paths[w.path], w.method)
		if op == nil {
			t.Errorf("%s %s missing; have %v", w.method, w.path, mapPathKeys(out.Paths))
			continue
		}
		for _, s := range w.statuses {
			if _, ok := op.Responses[s]; !ok {
				t.Errorf("%s %s has no %s; have %v", w.method, w.path, s, statusKeys(op))
			}
		}
		if _, ok := op.Responses["default"]; ok {
			t.Errorf("%s %s still answers only `default`: the handler was not read", w.method, w.path)
		}
		if got := op.RequestBody != nil; got != w.body {
			t.Errorf("%s %s request body = %v, want %v", w.method, w.path, got, w.body)
		}
		for _, p := range w.params {
			in, name, _ := strings.Cut(p, ":")
			if got := findParam(op, name); got == nil || got.In != in {
				t.Errorf("%s %s lacks %s parameter %q", w.method, w.path, in, name)
			}
		}
		if secured := op.Security != nil && len(*op.Security) > 0; secured != w.secured {
			t.Errorf("%s %s secured = %v, want %v", w.method, w.path, secured, w.secured)
		}
	}

	// `c.QueryParamOr("page", "1")` names page and defaults to 1. The package
	// function of the same name takes the context first, and reading the method
	// that way documents a parameter called "1".
	if op := opFor(out.Paths["/defaults/{id}"], "GET"); len(op.Parameters) != 2 {
		t.Errorf("GET /defaults/{id} parameters = %+v, want id and page only", op.Parameters)
	} else if page := findParam(op, "page"); page == nil || page.Schema == nil || page.Schema.Default != "1" {
		t.Errorf("page = %+v, want the default 1", page)
	}
	form := opFor(out.Paths["/upload"], "POST").RequestBody.Content["application/x-www-form-urlencoded"].Schema
	if form == nil || len(form.Properties) != 2 || form.Properties["title"] == nil || form.Properties["lang"] == nil {
		t.Errorf("POST /upload form = %+v, want title and lang", form)
	}

	// A returned v5 sentinel answers `{"message": string}`.
	resp := opFor(out.Paths["/api/items/{id}"], "GET").Responses["404"]
	mt, ok := resp.Content["application/json"]
	if !ok || mt.Schema == nil {
		t.Fatalf("404 body = %+v, want the HTTPError JSON", resp.Content)
	}
	ref := strings.TrimPrefix(mt.Schema.Ref, "#/components/schemas/")
	if msg := out.Components.Schemas[ref].Properties["message"]; msg == nil || msg.Type != "string" {
		t.Errorf("404 schema %q message = %+v, want a string (v5's HTTPError.Message)", ref, msg)
	}

	// Negative: the routes outside the secured group stay open, and a route
	// with no request body reads none.
	if op := opFor(out.Paths["/api/items"], "GET"); op.RequestBody != nil {
		t.Errorf("GET /api/items invented a request body")
	}
	if op := opFor(out.Paths["/health"], "GET"); op.Security != nil && len(*op.Security) > 0 {
		t.Errorf("GET /health picked up the admin group's security")
	}
}
