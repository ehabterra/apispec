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
)

// TestTestdata_MultiFrameworkResponseContext covers issue #803: a secondary
// framework keeps its own response context. With gorilla/mux primary (its file
// sorts first, and detection makes the first framework it sees the primary
// one), gin used to merge in without its writer type or its c.Header write, so
// a gin handler's declared media type and response headers went undocumented.
// The gin routes must read exactly as they do in a gin-only module; the config
// is nil so the engine's own detection and merge run.
func TestTestdata_MultiFrameworkResponseContext(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "multi_framework_response_context", nil)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	media := func(path string) []string {
		t.Helper()
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
		var types []string
		for _, resp := range op.Responses {
			for mt := range resp.Content {
				types = append(types, mt)
			}
		}
		slices.Sort(types)
		return types
	}
	header := func(path, status, name string) (any, bool) {
		t.Helper()
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
		h, ok := op.Responses[status].Headers[name]
		return h.Example, ok
	}

	// gin (secondary): the media type declared through c.Header, in place of
	// one sniffed from the bytes.
	if got := media("/api/v1/labels"); !slices.Equal(got, []string{"application/vnd.labels+json"}) {
		t.Errorf("GET /api/v1/labels media types = %v, want [application/vnd.labels+json]", got)
	}
	// gin (secondary): a response header set through c.Header.
	if ex, ok := header("/api/v1/export", "200", "X-Export-Id"); !ok || ex != "exp-1" {
		t.Errorf("GET /api/v1/export: X-Export-Id header = %v (present %v), want example exp-1", ex, ok)
	}

	// mux (primary) keeps its own declaration and header.
	if got := media("/admin/report"); !slices.Equal(got, []string{"text/csv"}) {
		t.Errorf("GET /admin/report media types = %v, want [text/csv]", got)
	}
	if ex, ok := header("/admin/report", "200", "X-Report-Id"); !ok || ex != "r-1" {
		t.Errorf("GET /admin/report: X-Report-Id header = %v (present %v), want example r-1", ex, ok)
	}

	// Negative: a Content-Type set on an outbound request, or through a house
	// type's own Header method, is not the response's.
	if got := media("/api/v1/outbound"); !slices.Equal(got, []string{"application/json"}) {
		t.Errorf("GET /api/v1/outbound media types = %v, want [application/json] alone", got)
	}
	// Negative: a route that declares nothing gains no phantom media type or
	// header from the merged writes.
	if got := media("/api/v1/plain"); !slices.Equal(got, []string{"application/json"}) {
		t.Errorf("GET /api/v1/plain media types = %v, want [application/json] alone", got)
	}
	for _, path := range []string{"/api/v1/outbound", "/api/v1/plain"} {
		if op := opFor(out.Paths[path], "GET"); op != nil {
			for status, resp := range op.Responses {
				if len(resp.Headers) != 0 {
					t.Errorf("GET %s %s: unexpected response headers %v", path, status, resp.Headers)
				}
			}
		}
	}
}
