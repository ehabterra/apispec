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

// returnedGroupPassedOnPaths is what every framework form of the fixture
// documents: each helper's own route under each of its four (or two) sites,
// and the routes registered on a passed-on result under the site that
// produced it only. Their absence elsewhere is the negative half:
// /gt/d/regmore, /dt/c/regmore, /dt/d/regmore, /ht/d/hopmore, /bt/d/bothmore,
// /et/c/bothmore, a /{at} placeholder or an unprefixed /inlmore all fail it.
var returnedGroupPassedOnPaths = []string{
	"/gt/c/own",
	"/gt/d/own",
	"/dt/c/own",
	"/dt/d/own",
	"/gt/c/regmore",
	"/ht/c/own",
	"/ht/d/own",
	"/ht/c/hopmore",
	"/bt/c/own",
	"/bt/d/own",
	"/et/c/own",
	"/et/d/own",
	"/bt/c/bothmore",
	"/et/d/bothmore",
	"/it/c/own",
	"/it/d/own",
	"/it/c/inlmore",
}

// TestTestdata_ReturnedGroupPassedOn locks in issue #760: a helper making a
// group at its prefix parameter, called from several sites, with one site's
// returned group passed on to a function that registers on it,
//
//	gc := dirAt(gt, "/c"); reg(gc); dirAt(gt, "/d"); dirAt(dt, "/c"); ...
//
// documented reg's route under every site's group. Registering on the
// returned group directly already sat under its own site's copy (issue
// #756); passed on, the binding was placed before the helper's sites had
// framed their copies, found none of them, and fell back to the group's
// node shared by all four. The route now sits under the copy of the site
// whose result was passed — through two hops as through one, and for two
// sites passing their results, under exactly those two.
//
// Two neighbours of the shape went with it. The argument node of the passed
// variable listed the helper's body, Group included, though every call site
// had moved that Group out: with no invocation to read `at` from it was
// documented again as /{at}/own. And a result passed inline,
// `regInl(inlAt(it, "/c"))`, was never followed into the helper at all: the
// parameter's copy of the argument had no edge, so its route stayed at
// /inlmore.
func TestTestdata_ReturnedGroupPassedOn(t *testing.T) {
	out := loadTestdata(t, "returned_group_passed_on", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	assertExactGetPaths(t, out, returnedGroupPassedOnPaths)
}

// TestTestdata_ReturnedGroupPassedOnMux is the gorilla/mux form of issue
// #760, a subrouter made by PathPrefix(at).Subrouter() in the helper: it
// documented the passed-on routes under every site's subrouter, beside
// /{at}/own, /{at}/bothmore and /inlmore.
func TestTestdata_ReturnedGroupPassedOnMux(t *testing.T) {
	out := loadTestdata(t, "returned_group_passed_on_mux", spec.DefaultMuxConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	assertExactGetPaths(t, out, returnedGroupPassedOnPaths)
}

// TestTestdata_ReturnedGroupPassedOnChi is the chi form of issue #760, a
// factory's router the helper mounts at its prefix parameter and returns. The
// returned router is the factory's, not a call the bindings move, so the
// passed-on routes already sat under their own site's mount; the /{at}/own
// copy under the passed argument and the inline /inlmore did not.
func TestTestdata_ReturnedGroupPassedOnChi(t *testing.T) {
	out := loadTestdata(t, "returned_group_passed_on_chi", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	assertExactGetPaths(t, out, returnedGroupPassedOnPaths)
}
