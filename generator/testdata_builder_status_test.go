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
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
)

// TestTestdata_BuilderStatus: a status kept in a struct field, set by the
// constructor, replaced along a chain of methods and sent by the last one
// (issue #1297). Where a branch, a loop or a value handed elsewhere leaves it
// open, the response stays `default`.
func TestTestdata_BuilderStatus(t *testing.T) {
	want := map[string]string{
		"GET /constructor":          "200",
		"GET /alias":                "default",
		"GET /deferred-chain":       "default",
		"GET /argument-in-chain":    "default",
		"GET /setter-name":          "default",
		"GET /closure-back":         "default",
		"GET /asked":                "201",
		"GET /chained-in-condition": "default",
		"GET /same-name":            "default",
		"GET /other-round":          "default",
		"GET /argument":             "default",
		"GET /once":                 "201",
		"GET /twice":                "202",
		"GET /split":                "202",
		"GET /variable":             "203",
		"GET /two":                  "201 400",
		"GET /parameter":            "409",
		"GET /text":                 "200",
		"GET /nocontent":            "204",
		"GET /cached":               "304 default",
		"GET /branch":               "default",
		"GET /loop":                 "default",
		"GET /unclear":              "default",
		"GET /handed":               "default",
		"GET /never":                "default",
		"GET /chain-on-variable":    "202",
		// Shapes in which the server may send something else than the text
		// before the write suggests.
		"GET /value-chain":   "401",
		"GET /value-dropped": "200",
		"GET /deferred":      "default",
		"GET /captured":      "default",
		"GET /goroutine":     "default",
		"GET /early-return":  "default",
		"GET /embedded":      "default",
		"GET /backward":      "default",
		"GET /bound-write":   "default",
		"GET /bound-setter":  "default",
		"GET /later-link":    "202",
		"GET /other-name":    "default",
		"GET /kept":          "default",
		"GET /labelled":      "default",
		"GET /in-field":      "default",
		"GET /in-package":    "default",
	}

	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = filepath.Join("..", "testdata", "builder_status")
	out, err := engine.NewEngine(cfg).GenerateOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	got := map[string]string{}
	for _, at := range operationSet(out) {
		verb, path, _ := strings.Cut(at, " ")
		got[at] = strings.Join(slices.Sorted(maps.Keys(opAt(t, out, verb, path).Responses)), " ")
	}
	if !maps.Equal(got, want) {
		t.Errorf("statuses %v, want %v", got, want)
	}
}

// The status of a builder is read where a framework's own call sends it.
func TestTestdata_BuilderStatusFrameworks(t *testing.T) {
	for _, framework := range []string{"gin", "echo"} {
		t.Run(framework, func(t *testing.T) {
			cfg := engine.DefaultEngineConfig()
			cfg.InputDir = filepath.Join("..", "testdata", "builder_status_"+framework)
			out, err := engine.NewEngine(cfg).GenerateOpenAPI()
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			for verb, want := range map[string]string{"GET": "200", "POST": "201", "DELETE": "204"} {
				got := strings.Join(slices.Sorted(maps.Keys(opAt(t, out, verb, "/items").Responses)), " ")
				if got != want {
					t.Errorf("%s /items: statuses %q, want %q", verb, got, want)
				}
			}
		})
	}
}
