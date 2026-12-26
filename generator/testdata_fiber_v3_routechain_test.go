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

// TestTestdata_FiberV3RouteChain locks the RouteChain shapes from the review of
// #1126. The path set is exact: a verb documented at the group or Route prefix
// around the chain, or a path composed from the wrong RouteChain, fails it.
// PUT /a/b/c is still missing; see LIMITATIONS.md.
func TestTestdata_FiberV3RouteChain(t *testing.T) {
	out := loadTestdata(t, "fiber_v3_routechain", intspec.DefaultFiberConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	type route struct{ method, path string }
	want := []route{
		{"GET", "/api/events"},
		{"POST", "/api/events"},
		{"GET", "/admin/users"},
		{"POST", "/admin/users"},
		{"GET", "/a"},
		{"GET", "/a/b"},
		{"POST", "/a/b"},
		{"GET", "/held"},
		{"GET", "/held/in"},
		{"GET", "/alias"},
		{"GET", "/api"},
		{"GET", "/"},
		{"POST", "/api/{runtimePath}"},
		{"GET", "/x/"},
		{"GET", "/api/nested"},
	}
	havePaths := mapPathKeys(out.Paths)
	slices.Sort(havePaths)
	wantPaths := []string{"/", "/a", "/a/b", "/admin/users", "/alias", "/api", "/api/events", "/api/nested", "/api/{runtimePath}", "/held", "/held/in", "/x/"}
	if !slices.Equal(havePaths, wantPaths) {
		t.Fatalf("paths\n have %v\n want %v", havePaths, wantPaths)
	}
	for _, w := range want {
		if opFor(out.Paths[w.path], w.method) == nil {
			t.Errorf("%s %s missing", w.method, w.path)
		}
	}
	for path, item := range out.Paths {
		for _, method := range []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"} {
			if opFor(item, method) == nil {
				continue
			}
			if !slices.Contains(want, route{method, path}) {
				t.Errorf("%s %s is documented, and nothing in the fixture serves it", method, path)
			}
		}
	}
}
