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
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// A constructor that returns a handler or a middleware by name documents what
// that function does, as one that returns a literal always did (#1148).
func TestTestdata_ReturnedHandlerName(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		cfg     *spec.APISpecConfig
		want    map[string]string // path -> what its GET documents
	}{
		{"returned_handler_name", spec.DefaultHTTPConfig(), map[string]string{
			"/named":        "[show] [202]",
			"/method":       "[list] [202]",
			"/interface":    "[list] [202]",
			"/converted":    "[show] [202]",
			"/nested":       "[show] [202]",
			"/package":      "[about] [202]",
			"/selector":     "[home] [202]",
			"/logged":       "[show] [202]",
			"/local":        "[show] [202]",
			"/checked":      "[show] [202]",
			"/helper":       "[show] [202]",
			"/helper-other": "[other] [201]",
			"/either":       "[other show] [201 202]",
			"/passed":       "[other] [201]",
			"/second":       "[other] [201]",
			"/one":          "[show] [202]",
			"/two":          "[other] [201]",
			"/twice":        "[show] [202]",
			"/recursive":    "[show] [202]",
			"/mixed":        "[show] [202]",
			// Not known: the variable was given another handler, or holds a
			// library's. Never the constructor's own handler.
			"/replaced": "[] [default]",
			"/library":  "[] [default]",
		}},
		{"returned_handler_name_gin", spec.DefaultGinConfig(), map[string]string{
			"/handler":    "[show] [202]",
			"/middleware": "[X-Client show] [202 429]",
			"/variable":   "[X-Client show] [202 429]",
			"/plain":      "[show] [202]",
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdata(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			have := mapPathKeys(out.Paths)
			slices.Sort(have)
			if want := slices.Sorted(maps.Keys(tc.want)); !slices.Equal(have, want) {
				t.Fatalf("paths\n have %v\n want %v", have, want)
			}
			for path, want := range tc.want {
				op := opFor(out.Paths[path], "GET")
				if op == nil {
					t.Errorf("GET %s missing", path)
					continue
				}
				params := []string{}
				for _, p := range op.Parameters {
					params = append(params, p.Name)
				}
				slices.Sort(params)
				if got := fmt.Sprint(params, " ", slices.Sorted(maps.Keys(op.Responses))); got != want {
					t.Errorf("GET %s documents %s, want %s", path, got, want)
				}
			}
		})
	}
}
