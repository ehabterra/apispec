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
	"path/filepath"
	"reflect"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestDocumentsShareNoSchema generates documents twice in one process, with one
// configuration, and looks for schemas that are in both, or in the configuration:
// the later passes write into the schemas of a document, so a shared one is a data
// race for a caller that generates two at the same time, as the web UI does.
func TestDocumentsShareNoSchema(t *testing.T) {
	cases := map[string]func() *spec.APISpecConfig{
		"returned_error_echo": spec.DefaultEchoConfig, // echo's HTTPError, from the registry
		"generic": func() *spec.APISpecConfig { // types of the configuration
			cfg := spec.DefaultHTTPConfig()
			cfg.ExternalTypes = append(cfg.ExternalTypes, intspec.ExternalType{
				Name: "github.com/ehabterra/apispec/testdata/generic.CreateUserRequest",
				OpenAPIType: &spec.Schema{Type: "object", Properties: map[string]*spec.Schema{
					"id": {Type: "string"}, "tags": {Type: "array", Items: &spec.Schema{Type: "string"}},
				}},
			})
			return cfg
		},
	}
	for fixture, config := range cases {
		t.Run(fixture, func(t *testing.T) {
			cfg := config()
			seen := map[*intspec.Schema]string{}
			schemasIn(reflect.ValueOf(cfg), "the configuration", seen, map[uintptr]bool{}, t)
			if fixture == "generic" && len(seen) == 0 {
				t.Fatal("no schema in the configuration, so the test shows nothing")
			}
			for _, name := range []string{"the first document", "the second document"} {
				out, err := NewGenerator(cfg).GenerateFromDirectory(filepath.Join("..", "testdata", fixture))
				if err != nil {
					t.Fatal(err)
				}
				before := len(seen)
				schemasIn(reflect.ValueOf(out), name, seen, map[uintptr]bool{}, t)
				if len(seen) == before {
					t.Fatalf("no schema of its own in %s", name)
				}
			}
		})
	}
}

// schemasIn notes every schema below v, and fails for one that another place has.
func schemasIn(v reflect.Value, place string, seen map[*intspec.Schema]string, done map[uintptr]bool, t *testing.T) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() || done[v.Pointer()] {
			return
		}
		done[v.Pointer()] = true
		if s, ok := v.Interface().(*intspec.Schema); ok {
			if other, had := seen[s]; had && other != place {
				t.Errorf("a schema of %s is in %s too: %+v", other, place, *s)
			}
			seen[s] = place
		}
		schemasIn(v.Elem(), place, seen, done, t)
	case reflect.Interface:
		if !v.IsNil() {
			schemasIn(v.Elem(), place, seen, done, t)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				schemasIn(v.Field(i), place, seen, done, t)
			}
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			schemasIn(v.MapIndex(k), place, seen, done, t)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			schemasIn(v.Index(i), place, seen, done, t)
		}
	}
}
