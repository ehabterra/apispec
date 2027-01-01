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
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

// A helper of the project called JSON, Data or XML is documented from its own
// code. The rule that goes by the name read the status or the request as the body
// of a 200 that nothing sends (issue #1290).
func TestTestdata_NamedRenderer(t *testing.T) {
	out := loadTestdata(t, "named_renderer", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	ref := func(name string) string {
		return `application/json {"$ref":"#/components/schemas/github_com_ehabterra_apispec_testdata_named_renderer_` + name + `"}`
	}
	user, text := ref("User"), `text/plain; charset=utf-8 {"type":"string"}`
	xml := strings.Replace(user, "application/json", "application/xml", 1)
	for path, want := range map[string]map[string]string{
		"/status-first": {"201": user},
		"/generic":      {"201": user},
		"/method":       {"201": user},
		"/body-first":   {"201": user},
		"/request":      {"200": user},
		"/converted":    {"default": user}, // the status is not read through int(code)
		"/by-name":      {"200": user},
		"/number":       {"200": `application/json {"type":"integer","format":"int64"}`},
		"/two":          {"200": user, "400": ref("Problem")},
		"/html":         {"200": `text/html; charset=utf-8 {"type":"string"}`}, // io.Copy does not tell, the name does
		"/json":         {"200": user, "500": text},
		"/find":         {"200": user, "500": text},
		"/nothing":      {"204": ""},
		// The write a helper's name stood for counts as deep as the name did.
		"/mixed":  {"200": user + ", " + xml},
		"/xml":    {"200": xml},
		"/shadow": {"200": user},
		// A declared type wins over the name's.
		"/text": {"200": `text/plain {"type":"string","format":"binary"}`},
		"/pdf":  {"200": `application/pdf {"type":"string","format":"binary"}`},
		// The name's type stands beside a declaration that is not in effect.
		"/string-and-pdf": {"200": `application/pdf {"type":"string","format":"binary"}, text/plain; charset=utf-8 {"type":"string","format":"byte"}`},
		"/declared":       {"200": `text/csv {"type":"string","format":"binary"}`},
		// Nor does the name's type stand in for bytes written directly.
		"/pdf-or-named":  {"200": `application/pdf {"type":"string","format":"binary"}, text/plain; charset=utf-8 {"type":"string","format":"byte"}`},
		"/named-or-html": {"200": `text/html; charset=utf-8 {"type":"string","format":"binary"}, text/plain; charset=utf-8 {"type":"string","format":"byte"}`},
	} {
		got := map[string]string{}
		for status, response := range opFor(pathItem(t, out, path), "GET").Responses {
			got[status] = ""
			for _, media := range slices.Sorted(maps.Keys(response.Content)) {
				content := response.Content[media]
				schema, err := json.Marshal(content.Schema)
				if err != nil {
					t.Fatal(err)
				}
				if got[status] != "" {
					got[status] += ", "
				}
				got[status] += media + " " + string(schema)
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("GET %s = %v, want %v", path, got, want)
		}
	}
}
