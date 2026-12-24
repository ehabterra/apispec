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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_FiberRoute locks in issue #998: routes registered on the router
// fiber's Route hands its callback are served under Route's prefix.
func TestTestdata_FiberRoute(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "fiber_route", spec.DefaultFiberConfig())
	noDanglingRefs(t, out)
	noNullSchemas(t, out)

	want := map[string]string{
		"/api/x":           "GET",  // function literal, with the name argument
		"/api/nested/deep": "POST", // Route inside Route
		"/api/sub/g":       "GET",  // Group on the callback's router
		"/v1/users/list":   "GET",  // Route on a group
		"/fn/named":        "GET",  // named function as the callback
		"/grp/y":           "GET",  // inline Group keeps its prefix
		"/root":            "GET",  // a sibling route gains no prefix
	}

	for path, method := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		op := opFor(item, method)
		if op == nil {
			t.Errorf("%s %s: operation missing", method, path)
			continue
		}
		if len(op.Responses) == 0 {
			t.Errorf("%s %s: no responses — the handler body did not travel with the route", method, path)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("got %d paths, want %d: %v", len(out.Paths), len(want), mapPathKeys(out.Paths))
	}
}
