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

// TestTestdata_ChiOuterRouterRoute locks in a route registered on a router from
// outside a chi Route or Group callback (#1124, #1133). The callback is handed a
// router of its own, so only registrations on that router take the callback's
// prefix or middleware guard. A registration on the router the callback was
// written beside — whether from an outer literal, a named callback, a helper
// parameter, or the root — keeps that router's own prefix and security.
func TestTestdata_ChiOuterRouterRoute(t *testing.T) {
	cfg := intspec.DefaultChiConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings, intspec.SecurityMapping{
		FunctionNameRegex: `^guard$`,
		Schemes:           []intspec.SecurityRequirement{{"bearerAuth": {}}},
	})
	out := loadTestdataWithFixtureConfig(t, "chi_outer_router_route", cfg)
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
		"/direct/both",
		"/groot",
		"/h/guarded",
		"/h/open",
		"/local/guarded",
		"/local/open",
		"/local/outer",
		"/local/sub/in",
		"/named/outer",
		"/named/sub/in",
		"/six",
		"/value/both",
	}
	if !slices.Equal(have, want) {
		t.Fatalf("paths\n have %v\n want %v", have, want)
	}
	for _, p := range want {
		if opFor(out.Paths[p], "GET") == nil {
			t.Errorf("GET %s: expected operation, missing", p)
		}
	}
	for _, p := range []string{"/h", "/local"} {
		if op := opFor(out.Paths[p+"/guarded"], "GET"); op == nil || !hasSecurityScheme(op.Security, "bearerAuth") {
			t.Errorf("GET %s/guarded: expected bearerAuth security, got %+v", p, op)
		}
		if op := opFor(out.Paths[p+"/open"], "GET"); op != nil && hasSecurityScheme(op.Security, "bearerAuth") {
			t.Errorf("GET %s/open: must not inherit guard security from inner Group, got %v", p, *op.Security)
		}
	}
}
