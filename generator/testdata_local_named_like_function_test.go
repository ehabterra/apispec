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
	"encoding/json"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_LocalNamedLikeFunction guards issue #874: a handler variable is
// documented the same under the name of a function as under any other.
func TestTestdata_LocalNamedLikeFunction(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "local_named_like_function", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	// The function itself, before a variable takes its name.
	for _, path := range []string{"/real", "/real-wrapped", "/before"} {
		op := opFor(pathItem(t, out, path), "POST")
		if op == nil || op.RequestBody == nil || !responseRefsType(op.Responses, "Item") || op.Summary != "create stores an item." {
			t.Errorf("POST %s: want create's operation, got %+v", path, op)
		}
	}
	if op := opFor(pathItem(t, out, "/parameter"), "POST"); op == nil || !responseRefsType(op.Responses, "Other") {
		t.Errorf("POST /parameter: want the handler the caller passes, got %+v", op)
	}

	// What the variable holds, by the same code under another name.
	pairs := map[string]string{"/unknown-parameter": "/general"}
	for path := range out.Paths {
		if name, ok := strings.CutPrefix(path, "/renamed"); ok {
			pairs[name] = path
		}
	}
	if len(pairs) != 9 {
		t.Errorf("compared %d pairs, want 9: %v", len(pairs), pairs)
	}
	for path, twin := range pairs {
		for _, verb := range []string{"GET", "POST", "PUT"} {
			got, want := opFor(pathItem(t, out, path), verb), opFor(pathItem(t, out, twin), verb)
			if (got == nil) != (want == nil) {
				t.Errorf("%s %s documented: %v, as %s: %v", verb, path, got != nil, twin, want != nil)
				continue
			}
			if got == nil {
				continue
			}
			if got.Summary != want.Summary || (got.RequestBody == nil) != (want.RequestBody == nil) {
				t.Errorf("%s %s: summary %q, body %v; %s: summary %q, body %v", verb,
					path, got.Summary, got.RequestBody != nil, twin, want.Summary, want.RequestBody != nil)
			}
			a, _ := json.Marshal(got.Responses)
			b, _ := json.Marshal(want.Responses)
			if string(a) != string(b) {
				t.Errorf("%s %s responds %s, %s responds %s", verb, path, a, twin, b)
			}
		}
	}
}
