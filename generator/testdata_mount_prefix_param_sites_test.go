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

// TestTestdata_MountPrefixParamSitesChi locks in issue #697: a helper that
// mounts a factory's router at its own prefix parameter,
//
//	func MountAt(parent chi.Router, at string) chi.Router {
//		s := base(); parent.Mount(at, s); return s
//	}
//
// called as MountAt(r, "/a") and MountAt(r, "/b"), documented /{at}/own
// beside /a/own and /b/own. Each call site's Mount sits beneath its own frame
// under r and binds its prefix; the copy the bindings moved under r itself ran
// in neither invocation, and with no binding for `at` it documented base's
// route again under the placeholder.
//
// Two helpers sharing the parameter name `prefix` read each other's: every
// argument passing v listed both helpers' Mounts, and a Mount read `prefix`
// from whichever call the argument belonged to, documenting /sa/ownb and
// /sb/owna. The same leak documented /wrong/own for a forwarding function
// whose own `at` is not what it passes.
//
// A prefix read at runtime keeps its placeholder, once, beside the known
// site's path. /{pre}/own is a change detector: one forwarding call site
// invoked twice still leaves a copy that stands for both invocations.
func TestTestdata_MountPrefixParamSitesChi(t *testing.T) {
	out := loadTestdata(t, "mount_prefix_param_sites_chi", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	assertExactGetPaths(t, out, []string{
		"/a/own",
		"/b/own",
		"/sa/owna",
		"/sb/ownb",
		"/sc/owna",
		"/one/own",
		"/e/own",
		"/{dyn}/own",
		"/fa/own",
		"/fb/own",
		"/lit/own",
		"/ga/own",
		"/gb/own",
		// Change detector, not a wanted path: drop it once each invocation of
		// a forwarding function gets a Mount copy of its own.
		"/{pre}/own",
	})
}

// TestTestdata_MountPrefixParamSitesGin is the gin form of issue #697: a
// helper making a group at its prefix parameter documented /sh/{at}/own from
// two call sites, and two helpers sharing a parameter name read each other's
// (/v/sa/ownb, and /sb/owna without v's prefix).
func TestTestdata_MountPrefixParamSitesGin(t *testing.T) {
	out := loadTestdata(t, "mount_prefix_param_sites_gin", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	assertExactGetPaths(t, out, []string{
		"/sh/a/own",
		"/sh/b/own",
		"/v/sa/owna",
		"/v/sb/ownb",
		"/v/sc/owna",
	})
}

// TestTestdata_MountPrefixParamSitesMux is the gorilla/mux form of issue
// #697, with PathPrefix(at).Subrouter().
func TestTestdata_MountPrefixParamSitesMux(t *testing.T) {
	out := loadTestdata(t, "mount_prefix_param_sites_mux", spec.DefaultMuxConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	assertExactGetPaths(t, out, []string{
		"/a/own",
		"/b/own",
		"/v/sa/owna",
		"/v/sb/ownb",
		"/v/sc/owna",
	})
}
