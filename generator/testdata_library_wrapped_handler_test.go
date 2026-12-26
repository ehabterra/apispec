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
	"maps"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

func TestTestdata_LibraryWrappedHandler(t *testing.T) {
	t.Run("detected", func(t *testing.T) {
		checkLibraryWrappedHandler(t, loadTestdata(t, "library_wrapped_handler", nil))
	})
	t.Run("net/http config", func(t *testing.T) {
		checkLibraryWrappedHandler(t, loadTestdata(t, "library_wrapped_handler", spec.DefaultHTTPConfig()))
	})
}

func TestTestdata_LibraryWrappedMiddleware(t *testing.T) {
	checkGetResponses(t, loadTestdata(t, "library_wrapped_middleware", nil), map[string][]string{
		"/plain":      {"202"},
		"/wrapper":    {"202", "418"},
		"/local-func": {"default"},
	})
}

func checkLibraryWrappedHandler(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	checkGetResponses(t, out, map[string][]string{
		"/inline":          {"201"},
		"/var":             {"201"},
		"/strip":           {"201"},
		"/bytes":           {"201"},
		"/semicolons":      {"201"},
		"/missing":         {"default"},
		"/nested":          {"201"},
		"/nested-inline":   {"201"},
		"/built":           {"201"},
		"/param":           {"201"},
		"/helper":          {"201"},
		"/helper-nested":   {"201"},
		"/method":          {"default"},
		"/own":             {"202"},
		"/own-var":         {"202"},
		"/rewrapped":       {"202"},
		"/helper-own":      {"202"},
		"/made":            {"202"},
		"/made-var":        {"202"},
		"/field":           {"202"},
		"/either":          {"default"},
		"/either-wrapped":  {"default"},
		"/must":            {"202"},
		"/must-var":        {"202"},
		"/must-missing":    {"default"},
		"/literal":         {"202"},
		"/literal-pointer": {"202"},
		"/literal-var":     {"202"},
		"/literal-func":    {"default"},
		"/literal-empty":   {"default"},
	})
}

func checkGetResponses(t *testing.T, out *spec.OpenAPISpec, wants map[string][]string) {
	t.Helper()
	for path, want := range wants {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if got := slices.Sorted(maps.Keys(op.Responses)); !slices.Equal(got, want) {
			t.Errorf("GET %s: responses %v, want %v", path, got, want)
		}
	}
}
