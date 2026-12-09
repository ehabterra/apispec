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

// TestTestdata_MultiValueProducers locks in issue #711: each name of a
// parallel assignment is produced by its own right-hand side, even when both
// sides call the same constructor.
//
//	c1, c2 := New(), New()
//	root.Mount("/m1", c1); root.Mount("/m2", c2)
//
// Both names were linked to one New() call, so each mount carried the routes
// of both routers. The two-statement form (control), mixed constructors, and a
// pair with only one name mounted are asserted beside it.
func TestTestdata_MultiValueProducers(t *testing.T) {
	out := loadTestdata(t, "multi_value_producers", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"/m1/c1", "/m2/c2", // the issue's shape
		"/s1/a", "/s2/b", // two statements (control)
		"/x1/x", "/y1/y", // New() beside Other()
		"/p1/p", // the mounted name of a pair
		"/q",    // the unmounted name keeps no prefix
	}
	for _, path := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if opFor(item, "GET") == nil {
			t.Errorf("GET %s: operation missing", path)
		}
	}

	// A shared producer documented every route under every mount of the pair.
	for _, p := range []string{
		"/m1/c2", "/m2/c1", "/c1", "/c2",
		"/s1/b", "/s2/a",
		"/x1/y", "/y1/x",
		"/p1/q", "/p",
	} {
		if _, ok := out.Paths[p]; ok {
			t.Errorf("path %q present: a route is under the wrong prefix", p)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("got %d paths, want %d: %v", len(out.Paths), len(want), mapPathKeys(out.Paths))
	}
}
