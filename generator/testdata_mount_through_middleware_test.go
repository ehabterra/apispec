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

import "testing"

// TestTestdata_NetHTTPMountThroughMiddleware covers issue #734: a sub-mux
// mounted through a handler-to-handler middleware on either side of
// http.StripPrefix lost its prefix, and the mount itself was documented as an
// invented POST route whose handler was the wrapper.
func TestTestdata_NetHTTPMountThroughMiddleware(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "nethttp_mount_through_middleware", nil)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertUnstrippedMountGETPaths(t, out, []unstrippedMountPathCase{
		{"/api/users", "middleware outside the strip wrapper"},
		{"/in/items", "middleware inside the strip wrapper"},
		{"/both/b", "middleware on both sides of the strip wrapper"},
		{"/lh/l", "wrapped mount held in a local"},
		{"/sl/s", "strip held in a local, wrapped in another local"},
		{"/li/x", "middleware inside the strip held in a local"},
		{"/to/t", "multi-argument middleware outside the strip wrapper"},
		{"/full/c", "unstripped sub-mux behind a middleware keeps its own path (#730)"},
		// Change-detector: stacked strips do not compose into one mount path
		// yet, so the sub-mux keeps its own path rather than a guessed one.
		{"/k", "sub-mux behind two stacked strips keeps its own path"},
		// Change-detector: a wrapper reassigned through itself
		// (`rw = logMW(rw)`) is not read back to its strip yet.
		{"/r", "sub-mux behind a self-reassigned wrapper keeps its own path"},
		// Change-detector: the mount reads through `alias := as`, but the
		// tracker has no producer link for an alias, so the routes stay put.
		{"/ta", "sub-mux behind an aliased strip keeps its own path"},
		// Change-detector: a strip local rewritten after a middleware captured
		// it is not read, since the tracker binds the local to its last write.
		{"/tf", "sub-mux behind a later-rewritten strip local keeps its own path"},
		{"/wb/ts", "rewritten strip local mounted at its own registration"},
		// Change-detector: a router passed only to a configuration call
		// (`timeoutFor(cfg)`) is counted as served, since nothing records
		// that the call's result cannot carry a handler; the mount is
		// declined as ambiguous, so the stripped sub-mux keeps its own path.
		{"/c", "sub-mux beside a router in a configuration argument keeps its own path"},
		{"/cf/g", "router used in a configuration argument mounted at its own registration"},
	}, []unstrippedMountPathCase{
		{"/users", "outer-middleware mount dropped its prefix"},
		{"/items", "inner-middleware mount dropped its prefix"},
		{"/b", "both-sides mount dropped its prefix"},
		{"/l", "local-held wrapped mount dropped its prefix"},
		{"/s", "strip held in a local, wrapped in another local, dropped its prefix"},
		{"/x", "local-held inner middleware mount dropped its prefix"},
		{"/t", "multi-argument middleware mount dropped its prefix"},
		{"/api/", "mount through an outer middleware documented as a route"},
		{"/in/", "mount through an inner middleware documented as a route"},
		{"/both/", "mount through middleware on both sides documented as a route"},
		{"/lh/", "local-held wrapped mount documented as a route"},
		{"/sl/", "local-held strip behind a local-held middleware documented as a route"},
		{"/li/", "mount through a local-held inner middleware documented as a route"},
		{"/to/", "mount through a multi-argument middleware documented as a route"},
		{"/full/", "unstripped sub-mux behind a middleware documented as a route"},
		{"/full/full/c", "unstripped mount behind a middleware doubled its prefix"},
		{"/n/", "stacked-strip mount documented as a route"},
		{"/n/k", "stacked strips documented under only the outer prefix"},
		{"/m/k", "stacked strips documented under only the inner prefix"},
		{"/al/", "mount through an aliased strip documented as a route"},
		{"/wa/ts", "routes of a strip local's later write hung under its earlier mount"},
		{"/tc/", "mount beside a router in a configuration argument documented as a route"},
		{"/tc/g", "router in a configuration argument hung under the strip's mount"},
		{"/g", "router used in a configuration argument dropped its own mount prefix"},
	})
	for _, route := range []string{"/static/", "/plain", "/rh/"} {
		if _, ok := out.Paths[route]; !ok {
			t.Errorf("%s missing: a middleware around a non-router stays a route; have %v", route, mapPathKeys(out.Paths))
		}
	}
	// Change-detector: the later-rewritten strip local is not read as a
	// mount yet, so its registration stays a route.
	if _, ok := out.Paths["/wa/"]; !ok {
		t.Errorf("/wa/ missing: the unread mount should stay a route until it is read; have %v", mapPathKeys(out.Paths))
	}
}

// TestTestdata_MuxMountThroughMiddleware is the gorilla/mux twin:
// `PathPrefix(p).Handler(...)` with a middleware on either side of the strip.
func TestTestdata_MuxMountThroughMiddleware(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "mux_mount_through_middleware", nil)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertUnstrippedMountGETPaths(t, out, []unstrippedMountPathCase{
		{"/api/users", "middleware outside the strip wrapper"},
		{"/in/items", "middleware inside the strip wrapper"},
		{"/lh/l", "wrapped mount held in a local"},
		{"/to/t", "multi-argument middleware outside the strip wrapper"},
		{"/p", "unstripped router behind a middleware keeps its own path"},
	}, []unstrippedMountPathCase{
		{"/users", "outer-middleware mount dropped its prefix"},
		{"/items", "inner-middleware mount dropped its prefix"},
		{"/l", "local-held wrapped mount dropped its prefix"},
		{"/t", "multi-argument middleware mount dropped its prefix"},
		{"/plain/p", "unstripped mux mount prefixed: mux does not strip"},
		{"/static/", "a stripped FileServer is no router mount"},
	})
}

// TestTestdata_ChiMountThroughMiddleware pins chi's Mount through a
// middleware, which strips by itself and needs no wrapper to compose (#734).
func TestTestdata_ChiMountThroughMiddleware(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "chi_mount_through_middleware", nil)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertUnstrippedMountGETPaths(t, out, []unstrippedMountPathCase{
		{"/api/users", "router mounted through a middleware"},
		{"/ls/items", "router mounted through a middleware held in a local"},
	}, []unstrippedMountPathCase{
		{"/users", "mount through a middleware dropped its prefix"},
		{"/items", "local-held mount through a middleware dropped its prefix"},
		{"/api", "mount through a middleware documented as a route"},
	})
}
