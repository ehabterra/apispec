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
func TestTestdata_FiberV3RouteChain(t *testing.T) {
	cfg := intspec.DefaultFiberConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings, intspec.SecurityMapping{
		FunctionNameRegex: `^guard$`,
		Schemes:           []intspec.SecurityRequirement{{"bearerAuth": {}}},
	})
	out := loadTestdata(t, "fiber_v3_routechain", cfg)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	type route struct {
		method, path string
		secured      bool
	}
	want := []route{
		{"GET", "/api/events", false},
		{"POST", "/api/events", false},
		{"GET", "/admin/users", false},
		{"POST", "/admin/users", false},
		{"GET", "/a", false},
		{"GET", "/a/b", false},
		{"POST", "/a/b", false},
		{"PUT", "/a/b/c", false},
		{"GET", "/held", false},
		{"GET", "/held/in", false},
		{"GET", "/alias", false},
		{"GET", "/api", false},
		{"GET", "/", false},
		{"POST", "/api/runtime", false},
		{"GET", "/runtime", false},
		{"GET", "/x/", false},
		{"GET", "/api/nested", false},
		{"GET", "/plain", true},
		{"GET", "/direct", true},
		{"GET", "/add", true},
		{"PUT", "/add", true},
		{"GET", "/open", false},
		{"DELETE", "/open", true},
		{"GET", "/allguard", true},
	}
	havePaths := mapPathKeys(out.Paths)
	slices.Sort(havePaths)
	wantPaths := []string{"/", "/a", "/a/b", "/a/b/c", "/add", "/admin/users", "/alias", "/allguard", "/api", "/api/events", "/api/nested", "/api/runtime", "/direct", "/held", "/held/in", "/open", "/plain", "/runtime", "/x/"}
	if !slices.Equal(havePaths, wantPaths) {
		t.Fatalf("paths\n have %v\n want %v", havePaths, wantPaths)
	}
	for _, w := range want {
		op := opFor(out.Paths[w.path], w.method)
		if op == nil {
			t.Errorf("%s %s missing", w.method, w.path)
			continue
		}
		if got := hasSecurityScheme(op.Security, "bearerAuth"); got != w.secured {
			t.Errorf("%s %s secured = %v, want %v", w.method, w.path, got, w.secured)
		}
	}
	for path, item := range out.Paths {
		for _, method := range []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"} {
			if opFor(item, method) == nil {
				continue
			}
			if !slices.ContainsFunc(want, func(w route) bool { return w.method == method && w.path == path }) {
				t.Errorf("%s %s is documented, and nothing in the fixture serves it", method, path)
			}
		}
	}
}
