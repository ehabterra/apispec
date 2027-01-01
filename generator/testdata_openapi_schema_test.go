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
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"

	"github.com/ehabterra/apispec/spec"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"
)

// oasSchemaFile is the official OpenAPI 3.1 document schema, vendored from
// https://spec.openapis.org/oas/3.1/schema/2026-08-03 so the test needs no
// network. It validates the document's structure — required fields, allowed
// keys, `x-` extensions only where the spec permits them — but not Schema
// Objects against the JSON Schema dialect.
const (
	oasSchemaFile = "testdata/oas-3.1-schema-2026-08-03.json"
	oasSchemaID   = "https://spec.openapis.org/oas/3.1/schema/2026-08-03"
)

// TestTestdata_ValidOpenAPIDocument validates every fixture's generated spec
// against the OpenAPI 3.1 document schema, in both serialisations the CLI
// writes.
//
// The per-fixture structural tests check what a spec says — routes, $refs,
// placeholders — and none of them checked that it is a valid document at all.
// JSON and YAML are each checked because they are produced by different
// encoders from different struct tags, and either can break alone: the YAML
// was valid while the JSON — the CLI's default — wrote every synthesized
// parameter's `x-warning` under a forbidden "Extensions" key, invalid in 75
// of 163 fixtures (issue #589).
//
// Its specs are also the ones checked against the routes the gin fixtures serve
// (checkRuntimeRoutes), so that check generates nothing of its own.
//
// The schema is looser than the prose spec in places: it accepts an empty
// `license.name`, so TestInfoLicenseNeverEmittedWithoutName guards that one.
func TestTestdata_ValidOpenAPIDocument(t *testing.T) {
	schema := compileOASSchema(t)

	dirs, err := filepath.Glob(filepath.Join("..", "testdata", "*", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) == 0 {
		t.Fatal("no fixtures found under ../testdata")
	}
	served, _ := runtimeRoutes(t)
	others, gaps, known := servedLists(t), map[string][]string{}, map[string][]string{}
	silent, knownSilent := map[string][]string{}, map[string][]string{}
	if !*updateServedGaps {
		known, knownSilent = readGaps(t, servedGapsFile), readGaps(t, silentFile)
	} else {
		t.Cleanup(func() {
			writeGaps(t, servedGapsFile, servedGapsHead, gaps)
			writeGaps(t, silentFile, silentHead, silent)
		})
	}
	var mu sync.Mutex // for gaps and silent
	for _, modFile := range dirs {
		dir := filepath.Dir(modFile)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			out, err := NewGenerator(nil).GenerateFromDirectory(dir)
			if err != nil {
				t.Fatalf("GenerateFromDirectory: %v", err)
			}

			checkRuntimeRoutes(t, filepath.Base(dir), served[filepath.Base(dir)], out)
			if routes := others[filepath.Base(dir)]; routes != nil {
				lines := servedGaps(routes, out)
				mu.Lock()
				gaps[filepath.Base(dir)] = lines
				mu.Unlock()
				if !*updateServedGaps {
					checkServedGaps(t, lines, known[filepath.Base(dir)])
				}
			}
			lines := silentOperations(out)
			mu.Lock()
			silent[filepath.Base(dir)] = lines
			mu.Unlock()
			if !*updateServedGaps {
				checkSilent(t, lines, knownSilent, filepath.Base(dir))
			}
			uniquePathParams(t, out)

			jsonDoc, err := json.Marshal(out)
			if err != nil {
				t.Fatalf("json.Marshal: %v", err)
			}
			validateOASDocument(t, schema, "json", jsonDoc)

			yamlDoc, err := yaml.Marshal(out)
			if err != nil {
				t.Fatalf("yaml.Marshal: %v", err)
			}
			// The validator reads JSON values, so the YAML is decoded and
			// re-encoded: a mapping key YAML decodes as a non-string (an
			// unquoted `200:`) cannot round-trip and fails here, as it would
			// in any tool that reads the YAML.
			var decoded any
			if err := yaml.Unmarshal(yamlDoc, &decoded); err != nil {
				t.Fatalf("yaml.Unmarshal of the generated YAML: %v", err)
			}
			viaYAML, err := json.Marshal(decoded)
			if err != nil {
				t.Fatalf("generated YAML is not representable as JSON: %v", err)
			}
			validateOASDocument(t, schema, "yaml", viaYAML)
		})
	}
}

// uniquePathParams: a path may name a parameter once, which the schema cannot say.
func uniquePathParams(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	for path := range out.Paths {
		seen := map[string]bool{}
		for _, name := range regexp.MustCompile(`\{[^}]*\}`).FindAllString(path, -1) {
			if seen[name] {
				t.Errorf("%s has the parameter %s twice", path, name)
			}
			seen[name] = true
		}
	}
}

func compileOASSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	raw, err := os.ReadFile(oasSchemaFile)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("parse %s: %v", oasSchemaFile, err)
	}
	c := jsonschema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource(oasSchemaID, doc); err != nil {
		t.Fatal(err)
	}
	schema, err := c.Compile(oasSchemaID)
	if err != nil {
		t.Fatalf("compile OAS schema: %v", err)
	}
	return schema
}

func validateOASDocument(t *testing.T, schema *jsonschema.Schema, format string, doc []byte) {
	t.Helper()
	inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(doc))
	if err != nil {
		t.Fatalf("%s: re-read generated document: %v", format, err)
	}
	if err := schema.Validate(inst); err != nil {
		t.Errorf("%s output is not a valid OpenAPI 3.1 document:\n%v", format, err)
	}
}
