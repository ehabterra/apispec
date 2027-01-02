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
		"GET /constructor": "200",
		"GET /once":        "201",
		"GET /twice":       "202",
		"GET /split":       "202",
		"GET /variable":    "203",
		"GET /two":         "201 400",
		"GET /parameter":   "409",
		"GET /text":        "200",
		"GET /nocontent":   "204",
		"GET /cached":      "200 304",
		"GET /branch":      "default",
		"GET /loop":        "default",
		"GET /unclear":     "default",
		"GET /handed":      "default",
		"GET /never":       "default",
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
