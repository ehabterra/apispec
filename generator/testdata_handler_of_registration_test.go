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

// TestTestdata_HandlerOfRegistration: routes registered at one call of a wrapper
// are documented from the handler their own registration names (issue #1319).
// The walk reads a call a limited number of times, and with a low limit the later
// routes were given the first one's handler.
func TestTestdata_HandlerOfRegistration(t *testing.T) {
	// The handler's query parameter and statuses: "" for none read.
	want := map[string]string{
		"GET /first":        "first_key 200",
		"GET /second":       "second_key 200",
		"GET /walked/first": "first_key 200",
		"GET /alpha":        "alpha_key default",
		"POST /alpha":       "make_alpha_key 201",
		"GET /beta":         "beta_key default",
		"POST /beta":        "make_beta_key 202",
		"GET /gamma":        "gamma_key default",
		"POST /gamma":       "make_gamma_key 204",
		"GET /items":        "items_key default",
		"GET /picked":       "default",
		"GET /serve/one":    "one_key default",
		"GET /serve/two":    "two_key default",
		"GET /delta":        "delta_key default",
		"GET /delta.view":   "delta_key default",
		"GET /old":          "410",
		"GET /older":        "410",
		"GET /oldest":       "410",
	}

	for _, limit := range []int{1, 2, engine.DefaultMaxInstancesPerKey} {
		cfg := engine.DefaultEngineConfig()
		cfg.InputDir = filepath.Join("..", "testdata", "handler_of_registration_chi")
		cfg.MaxInstancesPerKey = limit
		out, err := engine.NewEngine(cfg).GenerateOpenAPI()
		if err != nil {
			t.Fatal(err)
		}
		noDanglingRefs(t, out)

		got := map[string]string{}
		for _, at := range operationSet(out) {
			verb, path, _ := strings.Cut(at, " ")
			op := opAt(t, out, verb, path)
			var say []string
			for _, p := range op.Parameters {
				if strings.HasSuffix(p.Name, "_key") {
					say = append(say, p.Name)
				}
			}
			got[at] = strings.Join(append(say, slices.Sorted(maps.Keys(op.Responses))...), " ")
		}
		for at, is := range got {
			// Known limit: where the wrapper is handed an http.Handler and no
			// function, nothing marks the call as another route's, and past the
			// limit a route still shows an earlier one's data. This flips when
			// that is fixed.
			if limit == 1 && at == "GET /serve/two" {
				if is != "one_key default" {
					t.Errorf("limit 1, %s: %q, the known limit shows %q", at, is, "one_key default")
				}
				continue
			}
			// A route may say nothing of its handler, never another's.
			if slices.ContainsFunc(strings.Fields(is), func(word string) bool {
				return word != "default" && !slices.Contains(strings.Fields(want[at]), word)
			}) {
				t.Errorf("limit %d, %s: %q, want %q or nothing", limit, at, is, want[at])
			}
			if limit == engine.DefaultMaxInstancesPerKey && is != want[at] {
				t.Errorf("%s: %q, want %q", at, is, want[at])
			}
		}
		if len(got) != len(want) {
			t.Errorf("limit %d: routes %v", limit, got)
		}
	}
}
