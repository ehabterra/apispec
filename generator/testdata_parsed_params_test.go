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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ParsedParams guards issue #911: a parameter the handler parses,
// and refuses the request over, is documented as the parsed type. One it would
// accept as any string stays a string.
func TestTestdata_ParsedParams(t *testing.T) {
	const (
		text    = `{"type":"string"}`
		integer = `{"type":"integer"}`
	)
	for _, tc := range []struct {
		fixture string
		config  *spec.APISpecConfig
		routes  map[string]map[string]string
	}{
		{"parsed_params", spec.DefaultHTTPConfig(), map[string]map[string]string{
			"/typed/{id}": {
				"path id": integer, "query big": integer, "query count": `{"type":"integer","minimum":0}`,
				"header X-Ratio": `{"type":"number"}`, "query full": `{"type":"boolean"}`, "query limit": integer,
			},
			"/loose": {
				"query ignored": text, "query fallback": text, "query optional": text, "query logged": text,
				"query partly": text, "query also": text, "query hex": text, "query trimmed": text,
				"query either": text, "query twice": text,
			},
			// Only the helper that answers the request itself settles the type.
			// A helper that only returns its error leaves the answer to its caller.
			"/recovered": {"query page": text, "query size": integer},
			"/dismissed": {"query page": text},
			"/unsure":    {"query early": text, "query noted": text},
			"/signs":     {"query n": integer},
			"/helpers":   {"query page": text, "query size": text, "query offset": integer},
		}},
		{"parsed_params_gin", spec.DefaultGinConfig(), map[string]map[string]string{
			"/items/{id}": {
				"path id": integer, "query page": `{"type":"integer","default":1}`,
				// The handler refuses its own fallback: 300 is no uint8.
				"query size": `{"type":"integer","minimum":0}`,
			},
			"/loose/{id}":  {"path id": text},
			"/inline/{id}": {"path id": `{"type":"boolean"}`},
		}},
		{"parsed_params_echo", spec.DefaultEchoConfig(), map[string]map[string]string{
			"/items/{id}":  {"path id": integer, "query page": integer},
			"/method/{id}": {"path id": integer},
			"/inline/{id}": {"path id": integer},
			"/helped":      {"query page": text},
			"/answered":    {"query size": integer},
			"/loose/{id}":  {"path id": text},
		}},
		{"parsed_params_fiber", spec.DefaultFiberConfig(), map[string]map[string]string{
			"/items/{id}": {"path id": integer, "query page": integer},
			"/loose/{id}": {"path id": text},
		}},
		{"parsed_params_chi", spec.DefaultChiConfig(), map[string]map[string]string{
			"/items/{id}": {"path id": integer, "query page": integer},
			"/loose/{id}": {"path id": text},
		}},
		{"parsed_params_mux", spec.DefaultMuxConfig(), map[string]map[string]string{
			"/items/{id}":                 {"path id": integer},
			"/items/{id}/children/{name}": {"path id": integer, "path name": text},
			// Read as text too, here or in a helper.
			"/twice/{id}":  {"path id": text},
			"/helped/{id}": {"path id": text},
			// The handler is a method, one of two of the same name.
			"/method/{id}":  {"path id": integer},
			"/pointer/{id}": {"path id": text},
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.config)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			for path, want := range tc.routes {
				op := opFor(pathItem(t, out, path), "GET")
				if op == nil {
					t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
					continue
				}
				got := map[string]string{}
				for _, param := range op.Parameters {
					raw, err := json.Marshal(param.Schema)
					if err != nil {
						t.Fatal(err)
					}
					got[param.In+" "+param.Name] = string(raw)
				}
				for name, schema := range want {
					if got[name] != schema {
						t.Errorf("GET %s: %s = %s, want %s", path, name, got[name], schema)
					}
				}
				if len(got) != len(want) {
					t.Errorf("GET %s has parameters %v, want %d", path, got, len(want))
				}
			}
		})
	}

	out := loadTestdataWithFixtureConfig(t, "parsed_params", spec.DefaultHTTPConfig())
	op := opFor(pathItem(t, out, "/form"), "POST")
	if op == nil || op.RequestBody == nil {
		t.Fatalf("POST /form has no body; have %v", mapPathKeys(out.Paths))
	}
	raw, err := json.Marshal(op.RequestBody.Content["application/x-www-form-urlencoded"].Schema)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"type":"object","properties":{"size":` + integer + `,"twice":` + text + `}}`; string(raw) != want {
		t.Errorf("POST /form body = %s, want %s", raw, want)
	}
}
