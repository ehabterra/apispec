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
	"time"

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
		"GET /books":        "book_key default",
		"GET /chosen":       "default",
		"GET /films":        "film_key default",
		"GET /pages":        "page_key default",
		"GET /posts":        "post_key default",
		"GET /picked":       "default",
		"GET /serve/one":    "one_key default",
		"GET /serve/two":    "two_key default",
		"GET /delta":        "delta_key default",
		"GET /delta.view":   "delta_key default",
		"GET /old":          "410",
		"GET /older":        "410",
		"GET /oldest":       "410",
	}

	// Handlers of one name: the summary tells which was read.
	summaries := map[string]string{
		"GET /books": "List lists the books.",
		"GET /films": "List lists the films.",
		"GET /pages": "show shows a page.",
		"GET /posts": "show shows a post.",
	}

	for _, limit := range []int{1, 2, engine.DefaultMaxInstancesPerKey} {
		cfg := engine.DefaultEngineConfig()
		cfg.InputDir = filepath.Join("..", "testdata", "handler_of_registration_chi")
		cfg.MaxInstancesPerKey = limit
		var reports []string
		cfg.OnPhase = func(phase string, _ time.Duration) {
			if strings.Contains(phase, "handler that is not known") {
				reports = append(reports, phase)
			}
		}
		out, err := engine.NewEngine(cfg).GenerateOpenAPI()
		if err != nil {
			t.Fatal(err)
		}
		noDanglingRefs(t, out)
		noUnresolvedPlaceholders(t, out)

		// With one copy allowed, /chosen is read again at its own call, which
		// does not tell which handler runs there either: that is reported.
		if limit == 1 && (len(reports) != 1 || !strings.Contains(reports[0], "1 route(s)") || !strings.Contains(reports[0], "GET /chosen")) {
			t.Errorf("limit %d: reports %q", limit, reports)
		}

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
			if is, ok := summaries[at]; ok && op.Summary != is &&
				(op.Summary != "" || limit == engine.DefaultMaxInstancesPerKey) {
				t.Errorf("limit %d, %s: summary %q, want %q", limit, at, op.Summary, is)
			}
			got[at] = strings.Join(append(say, slices.Sorted(maps.Keys(op.Responses))...), " ")
		}
		for at, is := range got {
			if slices.ContainsFunc(strings.Fields(is), func(word string) bool {
				return word != "default" && !slices.Contains(strings.Fields(want[at]), word)
			}) {
				// With two copies allowed /chosen takes another handler's
				// summary (issue #1352), and with the copies a chain no longer
				// spends it takes its parameter too. Wrong, and kept here so
				// that a change says so.
				if limit == 2 && at == "GET /chosen" && is == "page_key default" {
					continue
				}
				t.Errorf("limit %d, %s: %q, want %q or nothing", limit, at, is, want[at])
			}
			if limit == engine.DefaultMaxInstancesPerKey && is != want[at] {
				t.Errorf("%s: %q, want %q", at, is, want[at])
			}
		}
		if is, wanted := slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)); !slices.Equal(is, wanted) {
			t.Errorf("limit %d: routes %v, want %v", limit, is, wanted)
		}
	}
}
