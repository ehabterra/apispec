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

// TestTestdata_BuilderCopies: one call statement of a chain is one response,
// and a recursion that reads the same every time is read once (issue #1297).
// The limit is set low on purpose: a copy per chain link, or a recursion read
// again below every call, uses it up before the success at the end.
func TestTestdata_BuilderCopies(t *testing.T) {
	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = filepath.Join("..", "testdata", "builder_copies")
	cfg.MaxResponseInstancesPerKey = 8
	out, err := engine.NewEngine(cfg).GenerateOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for at, want := range map[string]string{
		"DELETE /items": "204 400 401 403 404 406",
		// A chain in a guard, and one in a handler that also sets up routes.
		"GET /items":  "204 401 406",
		"POST /mount": "202 406",
		// A recursion reached from two arms of a method dispatch.
		"GET /arms":     "400 406",
		"POST /arms":    "401 406",
		"GET /recorded": "200",
	} {
		verb, path, _ := strings.Cut(at, " ")
		got := strings.Join(slices.Sorted(maps.Keys(opAt(t, out, verb, path).Responses)), " ")
		if got != want {
			t.Errorf("%s: statuses %q, want %q", at, got, want)
		}
	}
}
