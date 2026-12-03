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

type unstrippedMountPathCase struct {
	path, why string
}

// assertUnstrippedMountGETPaths fails for every present path that is missing or has no GET,
// and for every absent path that is emitted at all.
func assertUnstrippedMountGETPaths(t *testing.T, out *spec.OpenAPISpec, present, absent []unstrippedMountPathCase) {
	t.Helper()
	for _, tc := range present {
		item, ok := out.Paths[tc.path]
		if !ok {
			t.Errorf("%s missing (%s); have %v", tc.path, tc.why, mapPathKeys(out.Paths))
			continue
		}
		if opFor(item, "GET") == nil {
			t.Errorf("GET %s missing (%s)", tc.path, tc.why)
		}
	}
	for _, tc := range absent {
		if _, ok := out.Paths[tc.path]; ok {
			t.Errorf("%s emitted: %s; have %v", tc.path, tc.why, mapPathKeys(out.Paths))
		}
	}
}

// TestTestdata_NetHTTPUnstrippedMount covers issue #730: http.ServeMux never
// strips the pattern it matched, so a sub-mux mounted with `Handle(p, sub)`
// serves its own routes at their own paths. Composing p in front documented
// `/full/full/c` for the idiomatic nesting and invented `/sb/b`. Only
// `Handle(p, http.StripPrefix(s, sub))` serves sub's routes under s.
func TestTestdata_NetHTTPUnstrippedMount(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "nethttp_unstripped_mount", nil)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertUnstrippedMountGETPaths(t, out, []unstrippedMountPathCase{
		{"/b", "unstripped sub-mux keeps its own bare path"},
		{"/full/c", "unstripped sub-mux spelling the whole path"},
		{"/hu/hh", "unstripped sub-mux mounted inside a helper"},
		{"/api/users", "sub-mux behind an inline StripPrefix"},
		{"/v/vv", "StripPrefix assigned to a local first"},
		{"/rp/items", "local StripPrefix strips the prefix it was built with"},
		{"/lp/items", "prefix reassigned before the wrapper was built"},
		{"/m/mm", "stripped mount with a Go 1.22 method pattern"},
		{"/x/y/z", "stripped mount inside a sub-mux that is itself served stripped"},
		{"/x/w/q", "unstripped sub-mux inside a stripped one"},
		{"/status", "an ordinary handler value stays a route"},
		{"/mw/items", "unstripped sub-mux behind a middleware"},
		{"/ml/items", "unstripped sub-mux behind a middleware held in a local"},
		{"/wrapped", "a middleware around an ordinary handler stays a route"},
	}, []unstrippedMountPathCase{
		{"/sb/b", "unstripped mount prefix composed: ServeMux does not strip"},
		{"/full/full/c", "unstripped mount prefix doubled"},
		{"/hu/hu/hh", "helper's unstripped mount prefix doubled"},
		{"/x/w/w/q", "unstripped mount inside a stripped one doubled its prefix"},
		{"/sb/", "unstripped sub-mux documented as a route of its own"},
		{"/full/", "unstripped sub-mux documented as a route of its own"},
		{"/hu/", "helper's unstripped sub-mux documented as a route of its own"},
		{"/v/", "a local-held StripPrefix mount documented as a route"},
		{"/vv", "local-held StripPrefix mount dropped its prefix"},
		{"/late/items", "local StripPrefix read its prefix at the mount, after a reassignment"},
		{"/early/items", "prefix overwritten before the wrapper was built still used"},
		{"/mm", "method-pattern StripPrefix mount dropped its prefix"},
		{"/users", "stripped mount dropped its prefix"},
		{"/y/z", "inner strip dropped the outer stripped prefix"},
		{"/z", "nested stripped mount documented without any prefix"},
		{"/mw/", "middleware around an unstripped sub-mux documented as a route"},
		{"/mw/mw/items", "unstripped mount behind a middleware doubled its prefix"},
		{"/ml/", "local-held middleware around a sub-mux documented as a route"},
		{"/ml/ml/items", "local-held middleware mount doubled its prefix"},
	})
	// A stripped FileServer is no router mount: it stays a route at its pattern.
	if _, ok := out.Paths["/static/"]; !ok {
		t.Errorf("/static/ missing: a stripped non-router is a route; have %v", mapPathKeys(out.Paths))
	}
}

// TestTestdata_NetHTTPUnstrippedMountMux is the same mount read through the
// stdlib view merged into another framework's config: ServeMux next to
// gorilla/mux, whose own stripped mount must compose onto the ServeMux strip.
func TestTestdata_NetHTTPUnstrippedMountMux(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "nethttp_unstripped_mount_mux", nil)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertUnstrippedMountGETPaths(t, out, []unstrippedMountPathCase{
		{"/b", "unstripped mux router keeps its own bare path"},
		{"/full/c", "unstripped sub-mux spelling the whole path"},
		{"/api/users", "mux router behind an inline StripPrefix"},
		{"/x/y/z", "mux stripped mount inside a ServeMux stripped mount"},
		{"/x/q/late", "mux local StripPrefix strips the prefix it was built with"},
	}, []unstrippedMountPathCase{
		{"/sb/b", "unstripped mount prefix composed: ServeMux does not strip"},
		{"/full/full/c", "unstripped mount prefix doubled"},
		{"/sb/", "unstripped router documented as a route of its own"},
		{"/full/", "unstripped sub-mux documented as a route of its own"},
		{"/y/z", "inner strip replaced the outer ServeMux strip"},
		{"/users", "stripped mount dropped its prefix"},
		{"/x/gone/late", "mux local StripPrefix read its prefix at the mount, after a reassignment"},
	})
}
