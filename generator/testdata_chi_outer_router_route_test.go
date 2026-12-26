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

// TestTestdata_ChiOuterRouterRoute locks in a route registered on a router from
// outside a chi Route or Group callback (#1124). The callback is handed a
// router of its own, so only registrations on that router take the callback's
// prefix. A registration on the router the callback was written beside, or on
// the root, keeps that router's own prefix. The set is exact: the callback's
// prefix on an outer route, or a dropped callback route, fails it.
func TestTestdata_ChiOuterRouterRoute(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "chi_outer_router_route", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	have := mapPathKeys(out.Paths)
	slices.Sort(have)
	want := []string{
		"/api/five",
		"/api/gapi",
		"/api/ginner",
		"/api/own",
		"/api/sub/four",
		"/groot",
		"/six",
	}
	if !slices.Equal(have, want) {
		t.Fatalf("paths\n have %v\n want %v", have, want)
	}
	for _, p := range want {
		if opFor(out.Paths[p], "GET") == nil {
			t.Errorf("GET %s: expected operation, missing", p)
		}
	}
}
