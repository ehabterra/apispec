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
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

func TestTestdata_SentRequestField(t *testing.T) {
	cfg := spec.DefaultHTTPConfig()
	cfg.Exclude.Files = []string{"excluded/skipped.go"}
	out := loadTestdata(t, "sent_request_field", cfg)
	noDanglingRefs(t, out)

	want := map[string][]string{
		"/sent":        nil,
		"/responses":   nil,
		"/copies":      {"field"},
		"/derived":     {"X-Mapped", "called", "copied", "field", "filled", "joined", "parsed", "passed", "stored", "viewed"},
		"/configured":  nil,
		"/remote":      {"remote"},
		"/across":      {"called", "filled", "literal", "opened", "overwritten", "written"},
		"/settled":     nil,
		"/bound":       {"expr", "generic", "receiver"},
		"/unbound":     nil,
		"/unread":      {"channel", "closure"},
		"/unmatched":   {"function", "library", "mapped"},
		"/logged":      nil,
		"/fixed":       nil,
		"/incoming":    {"addressed", "aliased", "anonymous", "both", "chained", "converted", "exported", "filled", "forwarded", "ranged", "reassigned", "wrapped"},
		"/answered":    {"done", "fetched", "read", "refetched", "reused"},
		"/latest":      {"latest"},
		"/mocked":      {"mocked"},
		"/excluded":    {"excluded"},
		"/overwritten": {"field", "pointer", "response"},
		"/swapped":     {"swapped"},
		"/generic":     {"generic"},
		"/built":       nil,
		"/unbuilt":     {"X-Kept", "abstract", "copied", "either", "foreign", "handed", "nested", "pointed", "ranged", "replaced", "swappedin", "through", "traced", "valued"},
	}
	for path, names := range want {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
		var got []string
		for _, p := range op.Parameters {
			got = append(got, p.Name)
		}
		slices.Sort(got)
		if !slices.Equal(got, names) {
			t.Errorf("GET %s parameters = %q, want %q", path, got, names)
		}
	}
}
