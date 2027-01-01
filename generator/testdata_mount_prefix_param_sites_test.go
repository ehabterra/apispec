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
// site's path.
//
// The helper reached through one forwarding call site, `viaPre(g, "/ga");
// viaPre(g, "/gb")`, documented /{pre}/own beside both (issue #753): the
// binding moved the Mount under g with no frame of viaPre's invocation above
// it, so the copy read `pre` from neither. Each invocation now hangs a copy
// of its own beneath its frames — through two forwarding levels as through
// one — and a runtime prefix passed to one invocation keeps its placeholder,
// once, beside the literal one.
//
// Called directly beside a forwarding call site, the helper documented
// /{mx}/own as well: the forwarded copies no longer counted as moved under
// the router, so the direct site's copy stood alone, unframed, and was
// listed for the forwarded invocations too.
//
// A helper called directly from two sites whose first caller registers on
// the router it returns (issue #756) already resolves on chi: the returned
// router is the factory's, not a call the bindings move. Kept as regression
// coverage beside the gin and mux forms, variable-first and inline.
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
		"/{dyn}/own", // and /{kp}/own, the same path
		"/fa/own",
		"/fb/own",
		"/lit/own",
		"/ga/own",
		"/gb/own",
		"/ka/own",
		"/ha/own",
		"/hb/own",
		"/ma/own",
		"/mb/own",
		"/mc/own",
		"/md/own",
		"/me/own",
		"/dc/own",
		"/dd/own",
		"/dc/dmore",
		"/ic/own",
		"/id/own",
		"/ic/imore",
	})
}

// TestTestdata_MountPrefixParamSitesGin is the gin form of issue #697: a
// helper making a group at its prefix parameter documented /sh/{at}/own from
// two call sites, and two helpers sharing a parameter name read each other's
// (/v/sa/ownb, and /sb/owna without v's prefix).
//
// A helper returning the group it makes at its prefix parameter, reached
// through one forwarding function invoked twice on /t (issue #753),
// documented /t/{at}/own only; the forwarding function's own routes on the
// returned group lost /t and the prefix (/more). Each invocation's Group now
// sits under /t with its own prefix, and carries that invocation's routes.
// So does an invocation handed a group made in its argument list, and each
// invocation of the outer of two forwarding levels. A prefix read at runtime
// keeps its placeholder, once, beside the literal one. The helper called
// directly between two forwarded invocations keeps /x on every copy, and no
// /x/{mx}/own.
//
// Called directly from two sites, the helper's own routes had their prefixes
// but the caller's routes on the returned group had none (issue #756):
// `c := dirAt(dt, "/c"); c.GET("/dmore", h)` beside `dirAt(dt, "/d")`
// documented /dmore. Both sites move the helper's Group under dt, so the
// shared copy names neither invocation; each site's copy beneath its own
// frame does, and the caller's route now sits there, inline as well as
// through a variable. A site whose prefix is read at runtime keeps its
// placeholder for its caller's route too, beside the literal site's. A
// helper that may group on another router than its parameter places its group
// on the one it is.
func TestTestdata_MountPrefixParamSitesGin(t *testing.T) {
	out := loadTestdata(t, "mount_prefix_param_sites_gin", spec.DefaultGinConfig())
	for _, wrong := range []string{"/dmore", "/c/dmore", "/dt/dmore", "/dt/{at}/dmore", "/dt/d/dmore", "/imore", "/it/d/imore", "/rmore", "/also", "/rt/c/also"} {
		if hasPath(out, wrong) {
			t.Errorf("unexpected path %q: the caller's route is not under its own call site's group", wrong)
		}
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	assertExactGetPaths(t, out, []string{
		"/sh/a/own",
		"/sh/b/own",
		"/v/sa/owna",
		"/v/sb/ownb",
		"/v/sc/owna",
		"/t/c/own",
		"/t/d/own",
		"/t/c/more",
		"/t/d/more",
		"/i/e/own",
		"/i/e/more",
		"/u/m/own",
		"/u/n/own",
		"/u/m/more",
		"/u/n/more",
		"/k/ka/own",
		"/k/ka/more",
		"/k/{kp}/own",
		"/k/{kp}/more",
		"/w/wa/own",
		"/w/wb/own",
		"/w/wa/more",
		"/w/wb/more",
		"/x/mc/own",
		"/x/md/own",
		"/x/me/own",
		"/x/mc/more",
		"/x/me/more",
		"/dt/c/own",
		"/dt/d/own",
		"/dt/c/dmore",
		"/it/c/own",
		"/it/d/own",
		"/it/c/imore",
		"/ot/c/own",
		"/ot/c/omore",
		"/rt/c/own",
		"/rt/{rp}/own",
		"/rt/c/rmore",
		"/rt/{rp}/also",
		"/st/c/smore",
	})
}

// TestTestdata_MountPrefixParamSitesMux is the gorilla/mux form of issue
// #697, with PathPrefix(at).Subrouter(), and of issue #753: reached through
// one forwarding function invoked twice, the helper documented /f/{at}/own
// in place of /f/c/own and /f/d/own. Called directly beside a forwarding
// call site, the helper lost the router's prefix on the direct copy and
// documented /x/{mx}/own.
//
// Called directly from two sites, the helper's subrouter carried each site's
// prefix but the caller's routes on the returned subrouter had none (issue
// #756): /dmore and /imore in place of /d/c/dmore and /d/ic/imore.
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
		"/f/c/own",
		"/f/d/own",
		"/x/ma/own",
		"/x/mb/own",
		"/y/mc/own",
		"/y/md/own",
		"/y/me/own",
		"/d/c/own",
		"/d/e/own",
		"/d/c/dmore",
		"/d/ic/own",
		"/d/id/own",
		"/d/ic/imore",
	})
}
