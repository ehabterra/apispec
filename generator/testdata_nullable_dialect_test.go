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
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
	intspec "github.com/ehabterra/apispec/internal/spec"
)

// nullableDialectSpec generates the nullable_dialect fixture for one OpenAPI
// version, with nullableWhenNil on.
func nullableDialectSpec(t *testing.T, version string) *intspec.OpenAPISpec {
	t.Helper()
	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = filepath.Join("..", "testdata", "nullable_dialect")
	cfg.OpenAPIVersion = version
	cfg.APISpecConfig = nullableBodyConfig(intspec.DefaultHTTPConfig(), true)
	out, err := engine.NewEngine(cfg).GenerateOpenAPI()
	if err != nil {
		t.Fatalf("GenerateOpenAPI: %v", err)
	}
	noDanglingRefs(t, out)
	return out
}

// mediaSchema returns the schema of one GET response representation.
func mediaSchema(t *testing.T, out *intspec.OpenAPISpec, path, status, media string) *intspec.Schema {
	t.Helper()
	op := opFor(out.Paths[path], "GET")
	if op == nil {
		t.Fatalf("GET %s missing", path)
	}
	s := op.Responses[status].Content[media].Schema
	if s == nil {
		t.Fatalf("GET %s %s: no %s schema", path, status, media)
	}
	return s
}

func assertSchemaJSON(t *testing.T, name string, s *intspec.Schema, want string) {
	t.Helper()
	got, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s:\n got %s\nwant %s", name, got, want)
	}
}

// TestTestdata_NullableDialect30 pins the 3.0 spelling of null (issue #947):
// 3.0 has no `type: "null"`, so nothing in the document may carry one.
func TestTestdata_NullableDialect30(t *testing.T) {
	out := nullableDialectSpec(t, "3.0.3")
	doc, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(doc), `"type":"null"`) {
		t.Errorf("a 3.0 document carries type: \"null\":\n%s", doc)
	}

	const item = `{"$ref":"#/components/schemas/nullable-dialect_Item"}`
	for _, c := range []struct{ path, want string }{
		{"/tags", `{"type":"array","items":{"type":"string"},"nullable":true}`},
		// A $ref's siblings are ignored in 3.0.
		{"/item", `{"allOf":[` + item + `],"nullable":true}`},
		{"/nil", `{"type":"object","enum":[null],"nullable":true}`},
		{"/negotiate", `{"type":"array","items":` + item + `,"nullable":true}`},
	} {
		assertSchemaJSON(t, "GET "+c.path, mediaSchema(t, out, c.path, "200", "application/json"), c.want)
	}

	post := componentByName(out, "Post")
	if post == nil {
		t.Fatal("no Post component")
	}
	for _, c := range []struct{ field, want string }{
		{"author", `{"type":"string","nullable":true}`},
		{"tags", `{"type":"array","items":{"type":"string"},"nullable":true}`},
		{"item", `{"allOf":[` + item + `],"nullable":true}`},
		// An enum lists every value allowed, null too.
		{"state", `{"type":"string","enum":["off","on",null],"nullable":true}`},
		{"extra", `{"nullable":true}`},
		{"title", `{"type":"string"}`},
		{"links", `{"type":"object","description":"Links by name.","additionalProperties":` + item + `,"nullable":true}`},
	} {
		assertSchemaJSON(t, "Post."+c.field, post.Properties[c.field], c.want)
	}
}

// TestTestdata_NullableDialect31 pins that a 3.1 document keeps the union with
// `type: "null"` and never says `nullable`, which 3.1 does not have.
func TestTestdata_NullableDialect31(t *testing.T) {
	out := nullableDialectSpec(t, "3.1.1")
	doc, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(doc), `"nullable"`) {
		t.Errorf("a 3.1 document carries nullable:\n%s", doc)
	}
	assertSchemaJSON(t, "GET /tags", mediaSchema(t, out, "/tags", "200", "application/json"),
		`{"anyOf":[{"type":"array","items":{"type":"string"}},{"type":"null"}]}`)
	assertSchemaJSON(t, "GET /nil", mediaSchema(t, out, "/nil", "200", "application/json"), `{"type":"null"}`)
}

// TestTestdata_NullableXMLBody pins that an XML body is not widened: encoding/xml
// writes nothing for a nil slice, so the client never reads a null (issue #947).
func TestTestdata_NullableXMLBody(t *testing.T) {
	for _, version := range []string{"3.0.3", "3.1.1"} {
		out := nullableDialectSpec(t, version)
		for _, c := range []struct{ path, status string }{
			{"/xml", "200"},
			{"/xml-helper", "200"},
			{"/negotiate", "200"},
			{"/negotiate-unknown", "default"},
		} {
			assertSchemaJSON(t, version+" GET "+c.path, mediaSchema(t, out, c.path, c.status, "application/xml"),
				`{"type":"array","items":{"$ref":"#/components/schemas/nullable-dialect_Item"}}`)
		}
	}

	// The JSON representation beside the XML one still admits null.
	out := nullableDialectSpec(t, "3.1.1")
	if _, ok := admitsNull(mediaSchema(t, out, "/negotiate", "200", "application/json")); !ok {
		t.Error("GET /negotiate: the JSON body no longer admits null")
	}
}
