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
	"path/filepath"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// httprouterOperations is every operation testdata/httprouter documents.
// Exact: PROPFIND on /dav/{name} adds no guessed verb, and the local
// fakeRouter's GET("/fake", ...) is not a route.
var httprouterOperations = map[string][]string{
	"/items":                {"GET", "POST"},
	"/items/{id}":           {"GET", "PUT", "PATCH", "DELETE"},
	"/static/{filepath}":    {"GET"},
	"/files/{filepath}":     {"GET"},
	"/dav/{name}":           {"GET"},
	"/users/{user}/profile": {"GET"},
	"/health":               {"GET"},
	"/me":                   {"GET"},
}

// TestTestdata_Httprouter pins julienschmidt/httprouter support (issue #378),
// which documented no paths at all before: the verb methods, Handle with its
// verb argument, the Handler/HandlerFunc adapters, `:name` and `*name`
// segments, ps.ByName and httprouter.ParamsFromContext path reads, and every
// handler value shape — named func, method value, inline and var-assigned
// closure.
func TestTestdata_Httprouter(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "httprouter", spec.DefaultHttprouterConfig())
	noDanglingRefs(t, out)
	assertExactOperations(t, out, httprouterOperations)

	const itemRef = "#/components/schemas/github_com_ehabterra_apispec_testdata_httprouter_Item"

	// Every templated segment is a declared, required path parameter on every
	// operation of its path — and ps.ByName("ghost"), a name the path does not
	// carry, invents none.
	for path, item := range out.Paths {
		segs := templateNameRe.FindAllStringSubmatch(path, -1)
		for _, verb := range documentedVerbs(item) {
			op := opFor(item, verb)
			for _, m := range segs {
				p := paramNamed(op, m[1], "path")
				if p == nil {
					t.Errorf("%s %s: path parameter %q not declared", verb, path, m[1])
					continue
				}
				if !p.Required {
					t.Errorf("%s %s: path parameter %q must be required", verb, path, m[1])
				}
			}
			for _, p := range op.Parameters {
				if p.In == "path" && !strings.Contains(path, "{"+p.Name+"}") {
					t.Errorf("%s %s: path parameter %q is not in the path", verb, path, p.Name)
				}
			}
		}
	}

	// POST /items: the decoded body and the 201 the handler answers with.
	post := opFor(out.Paths["/items"], "POST")
	if post == nil {
		t.Fatal("POST /items missing")
	}
	if post.RequestBody == nil || post.RequestBody.Content["application/json"].Schema == nil ||
		post.RequestBody.Content["application/json"].Schema.Ref != itemRef {
		t.Errorf("POST /items: want a requestBody $ref to Item, got %+v", post.RequestBody)
	}
	created, ok := post.Responses["201"]
	if !ok {
		t.Fatalf("POST /items: want a 201, got %v", keysOf(post.Responses))
	}
	if s := created.Content["application/json"].Schema; s == nil || s.Ref != itemRef {
		t.Errorf("POST /items 201: want the Item schema, got %+v", s)
	}

	// The inline closure's body is reached: PUT decodes an Item too.
	if put := opFor(out.Paths["/items/{id}"], "PUT"); put != nil && put.RequestBody == nil {
		t.Errorf("PUT /items/{id}: the inline closure's request body is missing")
	}
	// The var-assigned closure's body is reached: its 204.
	if del := opFor(out.Paths["/items/{id}"], "DELETE"); del != nil {
		if _, ok := del.Responses["204"]; !ok {
			t.Errorf("DELETE /items/{id}: want the closure's 204, got %v", keysOf(del.Responses))
		}
	}
	// The method value's body is reached: its query parameter.
	if get := opFor(out.Paths["/items"], "GET"); get != nil && paramNamed(get, "limit", "query") == nil {
		t.Errorf("GET /items: the method value's query parameter is missing")
	}
	// ServeFiles registers GET with a file system, not a handler: the route
	// survives with no handler-derived identity, an opaque binary body, and an
	// operationId that is neither empty nor a rendered type.
	if files := opFor(out.Paths["/files/{filepath}"], "GET"); files == nil {
		t.Errorf("GET /files/{filepath} missing")
	} else {
		if files.OperationID == "" || strings.ContainsAny(files.OperationID, "*/") || strings.Contains(files.OperationID, "FileSystem") {
			t.Errorf("GET /files/{filepath}: operationId %q must be a plain method-path id", files.OperationID)
		}
		if ok := files.Responses["200"].Content["application/octet-stream"].Schema; ok == nil || ok.Format != "binary" {
			t.Errorf("GET /files/{filepath}: want a binary 200, got %+v", files.Responses["200"])
		}
		if _, ok := files.Responses["200"].Content["application/json"]; ok {
			t.Errorf("GET /files/{filepath}: must not invent a JSON body")
		}
	}
	for path := range out.Paths {
		if strings.Contains(path, "{local}") || strings.Contains(path, "fake") {
			t.Errorf("unexpected path %q", path)
		}
	}
	// PROPFIND's 207 belongs to no documented operation.
	if get := opFor(out.Paths["/dav/{name}"], "GET"); get != nil {
		if _, ok := get.Responses["207"]; ok {
			t.Errorf("GET /dav/{name} must not carry the PROPFIND handler's 207")
		}
	}
	// The Handler adapter's http.Handler value answers through ServeHTTP.
	if get := opFor(out.Paths["/health"], "GET"); get != nil {
		if _, ok := get.Responses["200"]; !ok {
			t.Errorf("GET /health: want ServeHTTP's 200, got %v", keysOf(get.Responses))
		}
	}

	// httprouter has no middleware slot; auth wraps the handle.
	if me := opFor(out.Paths["/me"], "GET"); me == nil || !hasSecurityScheme(me.Security, "bearerAuth") {
		t.Errorf("GET /me: want bearerAuth from the jwtAuth wrapper")
	}
	if get := opFor(out.Paths["/items"], "GET"); get != nil && get.Security != nil && len(*get.Security) > 0 {
		t.Errorf("GET /items: want no security requirement, got %v", *get.Security)
	}
}

// TestTestdata_HttprouterDetected runs the fixture with no config: the module
// imports net/http too, and detection must still pick httprouter, or the spec
// is empty.
func TestTestdata_HttprouterDetected(t *testing.T) {
	out, err := NewGenerator(nil).GenerateFromDirectory(filepath.Join("..", "testdata", "httprouter"))
	if err != nil {
		t.Fatalf("GenerateFromDirectory: %v", err)
	}
	noDanglingRefs(t, out)
	assertExactOperations(t, out, httprouterOperations)
}
