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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_MuxVariadicMethods guards issue #870: every verb of a
// gorilla/mux `Methods("GET", "POST")` is an operation, not the first alone.
func TestTestdata_MuxVariadicMethods(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "mux_variadic_methods", spec.DefaultMuxConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := map[string]string{
		"/two":         "PUT DELETE",
		"/constants":   "POST PUT PATCH",
		"/first":       "GET POST",
		"/middle":      "PUT PATCH",
		"/named":       "GET HEAD",
		"/repeated":    "PUT",
		"/split":       "GET DELETE",
		"/one":         "PATCH",
		"/spread":      "PUT DELETE",
		"/literal":     "GET PUT",
		"/partly":      "PUT",
		"/api/sub":     "POST PUT",
		"/helper":      "PUT PATCH",
		"/helper-list": "POST PATCH",
		"/helper-pair": "GET DELETE",
	}
	for path, verbs := range want {
		item := pathItem(t, out, path)
		var got []string
		ids := map[string]bool{}
		for _, verb := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"} {
			op := opFor(item, verb)
			if op == nil {
				continue
			}
			got = append(got, verb)
			if ids[op.OperationID] {
				t.Errorf("%s %s repeats operationId %q", verb, path, op.OperationID)
			}
			ids[op.OperationID] = true
			// A HEAD response has no body to check (#1017).
			if path != "/split" && verb != "HEAD" && !responseRefsType(op.Responses, "Item") {
				t.Errorf("%s %s: want the Item response, got %v", verb, path, keysOf(op.Responses))
			}
		}
		if strings.Join(got, " ") != verbs {
			t.Errorf("%s has %v, want %s", path, got, verbs)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("got %d paths, want %d: %v", len(out.Paths), len(want), mapPathKeys(out.Paths))
	}
}
