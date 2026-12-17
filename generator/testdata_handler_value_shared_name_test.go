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
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_HandlerValueSharedName: a handler variable keeps its own values
// when the function gives its name to another one too, as a middleware written
// in place does with its parameter (issue #814). Writes are recorded by name,
// so the other's must not count as its own, nor leave it unknown.
func TestTestdata_HandlerValueSharedName(t *testing.T) {
	t.Run("detected", func(t *testing.T) {
		checkSharedNameHandlers(t, loadTestdata(t, "handler_value_shared_name", nil))
	})
	t.Run("net/http config", func(t *testing.T) {
		checkSharedNameHandlers(t, loadTestdata(t, "handler_value_shared_name", spec.DefaultHTTPConfig()))
	})
}

func checkSharedNameHandlers(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	cat, dog := []string{"Cat"}, []string{"Dog"}
	want := map[string][]string{ // every body of the 200, nil for no 200
		"/cats":       cat,
		"/cats/in":    cat,
		"/dogs":       dog,
		"/dogs/in":    dog,
		"/once":       cat,
		"/writes":     cat,
		"/writes/in":  cat,
		"/writes2":    dog,
		"/writes2/in": dog,
		"/beside":     cat,
		"/beside2":    dog,
		"/method":     cat,
		"/method/in":  cat,
		"/method2":    dog,
		"/method2/in": dog,
		"/local":      {"Cat", "Dog"},
		"/block":      cat,
		"/block2":     dog,
		// What a closure is passed and what a range yields are not followed:
		// general, and never the body of the variable they share a name with.
		"/passed":       nil,
		"/passed/local": cat,
		"/rest":         nil,
	}
	for path, bodies := range want {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		var got []string
		for _, ref := range responseRefTargets(out, op.Responses["200"]) {
			got = append(got, ref[strings.LastIndex(ref, "_")+1:])
		}
		slices.Sort(got)
		if !slices.Equal(got, bodies) {
			t.Errorf("GET %s: 200 documents %v, want exactly %v", path, got, bodies)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("%d paths, want %d: %v", len(out.Paths), len(want), mapPathKeys(out.Paths))
	}
	// The wrapper's own answer stays beside its handler's.
	for _, path := range []string{"/block", "/block2"} {
		if op := opFor(out.Paths[path], "GET"); op != nil {
			if _, ok := op.Responses["401"]; !ok {
				t.Errorf("GET %s: guard's 401 missing; have %v", path, keysOf(op.Responses))
			}
		}
	}
	if out.Components != nil {
		for name := range out.Components.Schemas {
			if strings.HasSuffix(name, "_Never") {
				t.Errorf("component %s registered for a handler no value holds", name)
			}
		}
	}
}
