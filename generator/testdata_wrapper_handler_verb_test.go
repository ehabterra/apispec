// Copyright 2025 Ehab Terra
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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_WrapperHandlerVerb guards issue #873: a registration that states
// no verb documents the same operations through a method as directly.
func TestTestdata_WrapperHandlerVerb(t *testing.T) {
	verbsOf := func(item intspec.PathItem) string {
		var verbs []string
		for _, verb := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
			if opFor(item, verb) != nil {
				verbs = append(verbs, verb)
			}
		}
		return strings.Join(verbs, " ")
	}
	for _, tc := range []struct {
		fixture string
		config  *spec.APISpecConfig
		want    map[string]string
		ways    []string
	}{
		{"wrapper_handler_verb", spec.DefaultChiConfig(),
			map[string]string{"item": "GET", "create": "POST", "delete": "DELETE", "both": "GET PUT"},
			[]string{"direct", "function", "method", "handle"}},
		{"wrapper_handler_verb_gin", spec.DefaultGinConfig(),
			map[string]string{"item": "GET", "create": "POST", "delete": "DELETE"},
			[]string{"direct", "function", "method"}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.config)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			for _, way := range tc.ways {
				for name, want := range tc.want {
					path := "/" + way + "/" + name
					if got := verbsOf(pathItem(t, out, path)); got != want {
						t.Errorf("%s documents %q, want %q", path, got, want)
					}
				}
			}
			if !slices.Contains(tc.ways, "handle") {
				return
			}
			for path, want := range map[string]string{"/named": "POST", "/stated": "PATCH"} {
				if got := verbsOf(pathItem(t, out, path)); got != want {
					t.Errorf("%s documents %q, want %q", path, got, want)
				}
			}
		})
	}
}
