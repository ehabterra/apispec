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
	"os"
	"path/filepath"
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
	email := []boundParam{{name: "email", in: "query", typ: "string"}}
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
		// A handler that checks the method binds per branch.
		{"/login", "GET", nil, ""},
		{"/login", "POST", nil, "Login"},
		{"/items", "GET", page, ""},
		{"/items", "POST", nil, "Payload"},
		{"/post-arm", "GET", nil, ""},
		{"/post-arm", "POST", nil, "Login"},
		// Binds the GET does get to.
		{"/ahead", "GET", email, ""},
		{"/ahead", "POST", nil, "Login"},
		{"/logged", "GET", email, ""},
		{"/sometimes", "GET", email, ""},
		{"/init", "GET", email, ""},
		{"/switch-init", "GET", email, ""},
		{"/sibling", "GET", email, ""},
		{"/chained", "GET", nil, ""},
		{"/falls", "GET", email, ""},
		{"/falls-default", "GET", email, ""},
		// What leaves an arm ahead of its return still reaches the bind.
		{"/breaks", "GET", email, ""},
		{"/returns", "GET", nil, ""},
		{"/labelled", "GET", email, ""},
		{"/looped", "GET", nil, ""},
		{"/named", "GET", nil, ""},
		// A test of another request, and a panic that returns, say nothing
		// about what the GET gets to.
		{"/ranged", "GET", email, ""},
		{"/shadowed", "GET", email, ""},
		{"/shadowed-switch", "GET", email, ""},
		{"/inner-request", "GET", email, ""},
		{"/panics", "GET", email, ""},
	} {
		assertBoundParams(t, out, tc.path, tc.method, tc.params)
		assertBindBody(t, out, tc.path, tc.method, tc.body)
	}

	// What runs ahead of every arm answers every verb.
	answers := out.Paths["/answers"].Get
	if answers == nil || answers.Responses["200"].Content == nil {
		t.Errorf("GET /answers = %+v; want its 200", answers)
	}

	// Only a GET always takes the form binder: a HEAD goes by its content
	// type.
	head := out.Paths["/shared"].Head
	if head == nil {
		t.Fatal("/shared has no HEAD operation")
	}
	if head.RequestBody == nil || findParam(head, "page") != nil {
		t.Errorf("HEAD /shared = body %+v, params %+v; want the body alone", head.RequestBody, head.Parameters)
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
	// A verb that is not known may be the DELETE; two constants cannot.
	assertBoundParams(t, out, "/part", "DELETE", []boundParam{{name: "email", in: "query", typ: "string"}})
	assertBoundParams(t, out, "/constants", "DELETE", nil)

	for _, path := range []string{"/group/shared", "/group/added", "/wrapped"} {
		assertBoundParams(t, out, path, "GET", page)
		assertBindBody(t, out, path, "GET", "")
	}
	assertBindBody(t, out, "/wrapped", "POST", "Q")

	email := []boundParam{{name: "email", in: "query", typ: "string"}}
	assertBoundParams(t, out, "/login", "GET", nil)
	assertBindBody(t, out, "/login", "GET", "")
	assertBoundParams(t, out, "/login", "POST", nil)
	assertBindBody(t, out, "/login", "POST", "Login")
	assertBoundParams(t, out, "/login", "DELETE", email)
	assertBoundParams(t, out, "/items", "GET", page)
	assertBindBody(t, out, "/items", "GET", "")
	assertBoundParams(t, out, "/items", "POST", nil)
	assertBindBody(t, out, "/items", "POST", "Login")
}

// A program that rewrites a request's method runs arms its verb does not name,
// so no parameter is left out for the arm it is bound in. The same handler
// without the rewrite is `/login` of the fixture above.
func TestTestdata_GeneralBindRewrittenMethod(t *testing.T) {
	out := loadTestdata(t, "general_bind_rewritten", spec.DefaultEchoConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	assertBoundParams(t, out, "/rewritten", "GET", []boundParam{{name: "name", in: "query", typ: "string"}})
}

// A pattern that says nothing about GET keeps the body there, so a
// configuration written before the setting gives what it gave. That includes
// one with allowForGetMethods, which is no longer a setting and still loads.
func TestTestdata_GeneralBindOldConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "apispec.yaml")
	const old = `framework:
  requestBodyPatterns:
    - callRegex: ^(?i)(BindJSON|ShouldBindJSON|ShouldBind)$
      typeFromArg: true
      deref: true
      allowForGetMethods: false
`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := spec.LoadAPISpecConfigOnto(path, spec.DefaultGinConfig())
	if err != nil {
		t.Fatalf("loading an old configuration: %v", err)
	}
	out := loadTestdata(t, "general_bind_gin", cfg)
	assertBindBody(t, out, "/json", "GET", "Payload")
	assertBindBody(t, out, "/list", "GET", "OnlyQuery")
}
