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

package spec

import (
	"encoding/json"
	"reflect"
	"regexp"
	"testing"
)

func TestIsOpenAPI30(t *testing.T) {
	for version, want := range map[string]bool{
		"3.0": true, "3.0.0": true, "3.0.3": true, "3.0.4": true,
		"3.1": false, "3.1.0": false, "3.1.1": false, "3.2.0": false, "": false, "3": false,
	} {
		if got := isOpenAPI30(version); got != want {
			t.Errorf("isOpenAPI30(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestLowerNull(t *testing.T) {
	null := func() *Schema { return &Schema{Type: "null"} }
	str := func() *Schema { return &Schema{Type: "string"} }
	for _, tc := range []struct {
		name string
		in   *Schema
		want string
	}{
		{"nothing to lower", str(), `{"type":"string"}`},
		{"null alone", null(), `{"type":"object","enum":[null],"nullable":true}`},
		{"the field keeps its description and deprecation",
			&Schema{Description: "why", Deprecated: true, AnyOf: []*Schema{str(), null()}},
			`{"type":"string","description":"why","deprecated":true,"nullable":true}`},
		{"on a $ref too",
			&Schema{Description: "why", Deprecated: true, AnyOf: []*Schema{{Ref: "#/a"}, null()}},
			`{"description":"why","deprecated":true,"allOf":[{"$ref":"#/a"}],"nullable":true}`},
		{"several bodies stay a union",
			&Schema{AnyOf: []*Schema{str(), {Ref: "#/a"}, null()}},
			`{"anyOf":[{"type":"string"},{"$ref":"#/a"},{"type":"object","enum":[null],"nullable":true}]}`},
		{"keywords beside the union are not dropped",
			&Schema{Title: "t", AnyOf: []*Schema{str(), null()}},
			`{"title":"t","anyOf":[{"type":"string"},{"type":"object","enum":[null],"nullable":true}]}`},
		{"an enum that lists null already",
			&Schema{AnyOf: []*Schema{{Type: "string", Enum: []interface{}{"a", nil}}, null()}},
			`{"type":"string","enum":["a",null],"nullable":true}`},
		{"nested in every position",
			&Schema{
				AllOf: []*Schema{{Properties: map[string]*Schema{"p": {AnyOf: []*Schema{str(), null()}}}}},
				OneOf: []*Schema{{Items: &Schema{AnyOf: []*Schema{str(), null()}}}},
				Not:   &Schema{AdditionalProperties: &Schema{AnyOf: []*Schema{str(), null()}}},
			},
			`{"allOf":[{"properties":{"p":{"type":"string","nullable":true}}}],` +
				`"oneOf":[{"items":{"type":"string","nullable":true}}],` +
				`"not":{"additionalProperties":{"type":"string","nullable":true}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lowerNull(tc.in, map[*Schema]bool{})
			got, err := json.Marshal(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}

// TestLowerNullTypesLeavesTheSourceAlone pins the copy: a component can be the
// schema the configuration holds, and that may be used for a 3.1 document next.
// Every place a document keeps a schema is reached.
func TestLowerNullTypesLeavesTheSourceAlone(t *testing.T) {
	configured := func() *Schema {
		return &Schema{Type: "object", Properties: map[string]*Schema{
			"p": {AnyOf: []*Schema{{Type: "string", Enum: []interface{}{"a"}}, {Type: "null"}}},
		}}
	}
	s := configured()
	content := func() map[string]MediaType { return map[string]MediaType{"application/json": {Schema: s}} }
	headers := func() map[string]Header { return map[string]Header{"X": {Schema: s}} }
	doc := &OpenAPISpec{
		Paths: map[string]PathItem{"/x": {
			Parameters: []Parameter{{Schema: s}},
			Get: &Operation{
				Parameters:  []Parameter{{Schema: s}},
				RequestBody: &RequestBody{Content: content()},
				Responses:   map[string]Response{"200": {Content: content(), Headers: headers()}},
			},
		}},
		Components: &Components{Schemas: map[string]*Schema{"S": s}},
	}
	lowerNullTypes(doc)

	if !reflect.DeepEqual(s, configured()) {
		t.Errorf("the source schema was changed: %+v", s.Properties["p"])
	}
	get := doc.Paths["/x"].Get
	for where, got := range map[string]*Schema{
		"path parameter":  doc.Paths["/x"].Parameters[0].Schema,
		"parameter":       get.Parameters[0].Schema,
		"request body":    get.RequestBody.Content["application/json"].Schema,
		"response body":   get.Responses["200"].Content["application/json"].Schema,
		"response header": get.Responses["200"].Headers["X"].Schema,
		"component":       doc.Components.Schemas["S"],
	} {
		if p := got.Properties["p"]; !p.Nullable || len(p.AnyOf) != 0 || len(p.Enum) != 2 {
			t.Errorf("%s was not lowered: %+v", where, p)
		}
	}
}

// TestWritesNilAsNull reads the answer off the patterns of each framework whose
// renderers are named for what they write (golden rule #5). chi and mux have
// none for XML: there it is the encoder's own pattern, shared by all.
func TestWritesNilAsNull(t *testing.T) {
	for name, cfg := range map[string]*APISpecConfig{
		"net/http": DefaultHTTPConfig(), "gin": DefaultGinConfig(),
		"echo": DefaultEchoConfig(), "fiber": DefaultFiberConfig(),
	} {
		for call, want := range map[string]bool{"JSON": true, "XML": false} {
			var found bool
			for i := range cfg.Framework.ResponsePatterns {
				p := &cfg.Framework.ResponsePatterns[i]
				if !p.TypeFromArg || !regexp.MustCompile(p.CallRegex).MatchString(call) {
					continue
				}
				found = true
				if got := p.writesNilAsNull(); got != want {
					t.Errorf("%s %s (%s): writesNilAsNull = %v, want %v", name, call, p.CallRegex, got, want)
				}
				break // the first pattern that matches is the one used
			}
			if !found {
				t.Errorf("%s: no pattern renders %s", name, call)
			}
		}
	}
	for ct, want := range map[string]bool{
		"": true, contentTypeJSON: true, "application/problem+json; charset=utf-8": true,
		contentTypeJSONP: true, contentTypeJSONPText: true,
		"application/javascript": true, "text/javascript; charset=UTF-8": true,
		contentTypeXML: false, contentTypeYAML: false, contentTypeText: false, contentTypeMsgPack: false,
	} {
		p := ResponsePattern{DefaultContentType: ct}
		if got := p.writesNilAsNull(); got != want {
			t.Errorf("%q: writesNilAsNull = %v, want %v", ct, got, want)
		}
	}
}
