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

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_MuxMethodsSubrouter keeps the gorilla/mux routes of a subrouter
// made after Methods. The path set is exact.
func TestTestdata_MuxMethodsSubrouter(t *testing.T) {
	out := loadTestdata(t, "mux_methods_subrouter", intspec.DefaultMuxConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	have := mapPathKeys(out.Paths)
	slices.Sort(have)
	want := []string{"/admin/items", "/items"}
	if !slices.Equal(have, want) {
		t.Fatalf("paths\n have %v\n want %v", have, want)
	}
	for _, w := range []struct{ method, path string }{
		{"GET", "/items"},
		{"POST", "/items"},
		{"PUT", "/admin/items"},
	} {
		if opFor(out.Paths[w.path], w.method) == nil {
			t.Errorf("%s %s missing", w.method, w.path)
		}
	}
	for path, item := range out.Paths {
		for _, method := range []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"} {
			if opFor(item, method) == nil {
				continue
			}
			ok := (path == "/items" && (method == "GET" || method == "POST")) ||
				(path == "/admin/items" && method == "PUT")
			if !ok {
				t.Errorf("%s %s is documented, and nothing in the fixture serves it", method, path)
			}
		}
	}
}
