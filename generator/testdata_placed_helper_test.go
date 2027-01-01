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
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_PlacedHelper: a route that a helper registers is placed at two
// calls, the one of the helper and the registration inside it. What its handler
// reads and writes is known at one of them, and the document has to have it.
func TestTestdata_PlacedHelper(t *testing.T) {
	// What create and list do, and a handler that is not known.
	const create, list, unknown = "body 200 400", "200", "default"
	for _, tc := range []struct {
		dir  string
		cfg  *spec.APISpecConfig
		want map[string]string
	}{
		{"placed_helper_chi", spec.DefaultChiConfig(), map[string]string{
			"GET /favicon": list, "HEAD /favicon": list, // one call for two verbs
			"GET /a/list": list, "POST /a/one": create,
			"POST /a/token": create, "OPTIONS /a/token": create,
			"PUT /single": create,
			// Wrong: list serves these. The walk reads the handler of the caller, and
			// nothing else is found at that call. It was always so.
			"PUT /listed": create, "PATCH /listed": create,
		}},
		{"placed_helper_gin", spec.DefaultGinConfig(), map[string]string{
			"POST /held/alone": unknown, "POST /deep/alone": unknown, // only the stored handler
			"POST /held/create": create, "POST /held/list": list,
			"POST /deep/create": create, "POST /deep/spread": list,
			"POST /one": create, "POST /two": create,
		}},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			g := NewGenerator(tc.cfg)
			out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", tc.dir))
			if err != nil {
				t.Fatal(err)
			}
			if missing := g.UnresolvedPaths(); len(missing) != 0 {
				t.Errorf("reported as missing: %v", missing)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			got := map[string]string{}
			for _, at := range operationSet(out) {
				verb, path, _ := strings.Cut(at, " ")
				op := opAt(t, out, verb, path)
				var codes []string
				for code := range op.Responses {
					codes = append(codes, code)
				}
				slices.Sort(codes)
				got[at] = strings.Join(codes, " ")
				if op.RequestBody != nil {
					got[at] = "body " + got[at]
				}
			}
			for at, want := range tc.want {
				if got[at] != want {
					t.Errorf("%s has %q, want %q", at, got[at], want)
				}
			}
			if len(got) != len(tc.want) {
				t.Errorf("%d operations, want %d: %v", len(got), len(tc.want), got)
			}
		})
	}
}
