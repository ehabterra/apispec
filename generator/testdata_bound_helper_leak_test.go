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

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_BoundHelperLeak locks in issue #649: a helper's calls on a value
// it was handed belong to the route that handed it over, not to every route
// that calls the value's producer.
//
//	v := requestValues(r)   // in listItems AND getItem
//	readVerbose(v, &b)      // in getItem only
//
// The handlers are registered as values, so nothing calls them and their
// locals had no assignment link. `v` was traced into requestValues' body
// instead, to the ParseQuery call there — one node shared by every invocation
// of requestValues — and readVerbose's `values.Get("verbose")` hung beneath it,
// so every route calling requestValues documented every helper's parameter.
//
// Asserted beside it: a helper both routes call (on both), one reached through
// a forwarding helper (only on its route), a producer call written in the
// argument list, a method handler, and a header map handed to a helper through
// a variable (#546), which must still declare the media type.
func TestTestdata_BoundHelperLeak(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "bound_helper_leak", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := map[string][]string{
		"/items":        nil,
		"/items/{id}":   {"verbose"},
		"/pages":        {"page"},
		"/pages/{id}":   {"page"},
		"/sorted":       {"sort"},
		"/unsorted":     nil,
		"/inline":       {"inline"},
		"/catalog":      nil,
		"/catalog/{id}": {"show"},
		"/pdf":          nil,
		"/bytes":        nil,
	}
	for path, query := range want {
		var got []string
		for _, p := range paramNamesAt(t, out, path) {
			if p[1] == "query" {
				got = append(got, p[0])
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, query) {
			t.Errorf("GET %s query parameters = %v, want %v — a parameter read by a helper another route calls", path, got, query)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("documented %d paths, want %d: %v", len(out.Paths), len(want), mapPathKeys(out.Paths))
	}

	for path, media := range map[string]string{"/pdf": "application/pdf", "/bytes": "text/plain; charset=utf-8"} {
		resp, ok := out.Paths[path].Get.Responses["200"]
		if !ok {
			t.Errorf("GET %s: no 200 response", path)
			continue
		}
		if _, ok := resp.Content[media]; !ok || len(resp.Content) != 1 {
			t.Errorf("GET %s 200 content has %d media types, want only %s", path, len(resp.Content), media)
		}
	}
}

// TestTestdata_BoundHelperLeakGin is the gin side of issue #649: a helper's
// query read stays on the route that hands it the value, and the group shapes
// golden rule #11 lists keep each route under its own prefix, once — a group
// handed to a helper by two callers, built in the argument list, and returned
// by a helper two callers share — and each of them handed on through an alias
// (`alias := g`), which is resolved as the local it copies.
func TestTestdata_BoundHelperLeakGin(t *testing.T) {
	// The detected config: the url.Values read comes from the net/http
	// surface merged under gin.
	out := loadTestdataWithFixtureConfig(t, "bound_helper_leak_gin", nil)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactGetPaths(t, out, []string{
		"/a/list",
		"/a/both",
		"/b/other",
		"/b/both",
		"/c/list",
		"/pub/api/list",
		"/adm/api/other",
		"/al/list",
		"/ma/other",
		"/pa/list",
		"/tagged",
		"/aliased",
		"/untagged",
	})
	for path, query := range map[string][]string{"/tagged": {"tag"}, "/aliased": {"tag"}, "/untagged": nil} {
		var got []string
		for _, p := range paramNamesAt(t, out, path) {
			if p[1] == "query" {
				got = append(got, p[0])
			}
		}
		if !slices.Equal(got, query) {
			t.Errorf("GET %s query parameters = %v, want %v", path, got, query)
		}
	}
}
