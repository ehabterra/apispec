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

	"github.com/ehabterra/apispec/internal/spec"
)

// assertBindBody checks the body one operation documents: a component whose name
// ends in body, or none when body is empty.
func assertBindBody(t *testing.T, out *spec.OpenAPISpec, path, method, body string) {
	t.Helper()
	item, ok := out.Paths[path]
	if !ok {
		t.Fatalf("no path %s", path)
	}
	op := operationFor(&item, method)
	if op == nil {
		t.Fatalf("%s has no %s operation", path, method)
	}
	if body == "" {
		if op.RequestBody != nil {
			t.Errorf("%s %s documents a request body, but reads none: %+v", method, path, op.RequestBody)
		}
		return
	}
	if op.RequestBody == nil {
		t.Errorf("%s %s lost its %s body", method, path, body)
		return
	}
	if s := op.RequestBody.Content["application/json"].Schema; s == nil || !strings.HasSuffix(s.Ref, body) {
		t.Errorf("%s %s body = %+v, want a reference to %s", method, path, s, body)
	}
}

// A general binder reads the query string on a GET, so the operation has
// parameters and no body, whichever way the verb was found (issue #1120).
func TestTestdata_GeneralBindGin(t *testing.T) {
	out := loadTestdata(t, "general_bind_gin", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	page := []boundParam{{name: "page", in: "query", typ: "integer"}}
	for _, tc := range []struct {
		path, method string
		params       []boundParam
		body         string
	}{
		{"/list", "GET", []boundParam{{name: "term", in: "query", typ: "string"}}, ""},
		{"/must", "GET", page, ""},
		{"/shared", "GET", page, ""},
		{"/shared", "POST", nil, "Q"},
		{"/match", "GET", page, ""},
		{"/match", "POST", nil, "Q"},
		{"/dispatch", "GET", page, ""},
		{"/dispatch", "POST", nil, "Q"},
		{"/wrapped", "GET", page, ""},
		{"/wrapped", "POST", nil, "Q"},
		// These read the body themselves, so a GET keeps it.
		{"/json", "GET", nil, "Payload"},
		{"/both", "GET", page, "Payload"},
		{"/mixed", "GET", page, "Payload"},
	} {
		assertBoundParams(t, out, tc.path, tc.method, tc.params)
		assertBindBody(t, out, tc.path, tc.method, tc.body)
	}

	head := out.Paths["/shared"].Head
	if head == nil {
		t.Fatal("/shared has no HEAD operation")
	}
	if head.RequestBody != nil || findParam(head, "page") == nil {
		t.Errorf("HEAD /shared = body %+v, params %+v; want the page parameter alone", head.RequestBody, head.Parameters)
	}

	for name := range out.Components.Schemas {
		if strings.HasSuffix(name, "OnlyQuery") {
			t.Errorf("component %s is emitted, but nothing references it", name)
		}
	}
}

func TestTestdata_GeneralBindEcho(t *testing.T) {
	out := loadTestdata(t, "general_bind_echo", spec.DefaultEchoConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	page := []boundParam{{name: "page", in: "query", typ: "integer"}}
	assertBoundParams(t, out, "/shared", "GET", page)
	assertBindBody(t, out, "/shared", "GET", "")
	assertBoundParams(t, out, "/shared", "POST", nil)
	assertBindBody(t, out, "/shared", "POST", "Q")
	// echo reads the query on a DELETE too, and a DELETE may carry a body.
	assertBoundParams(t, out, "/shared", "DELETE", page)
	assertBindBody(t, out, "/shared", "DELETE", "Q")
	assertBoundParams(t, out, "/match", "GET", page)
	assertBindBody(t, out, "/match", "GET", "")
	assertBoundParams(t, out, "/match", "POST", nil)
	assertBindBody(t, out, "/match", "POST", "Q")
	assertBindBody(t, out, "/decode", "GET", "Payload")
}
