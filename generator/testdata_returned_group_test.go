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

// TestTestdata_ReturnedGroup locks in issue #633: a group a helper creates and
// returns keeps its prefix when the caller registers on it. The caller's routes
// used to hang under the helper's call, beside the Group() call that carries
// the prefix rather than beneath it, so they were documented at the root.
//
// Covered side by side: an ident return, a call return, a two-hop helper, a
// group nested inside the helper, one helper called twice from one parent (one
// group, both routes) and from two parents (each caller's route under its own
// parent only), and a parameter forwarded through one and two helpers before it
// is returned, or grouped on through a local (each call resolves to its own
// argument). A helper that returns or groups on one of two groups takes the one
// the program's own calls give, a recursive helper keeps its route, and a fresh
// engine that nothing mounts stays unprefixed. A group made in a helper and handed
// back through one, two or three more helpers stays per invocation, each under its
// own caller's group.
func TestTestdata_ReturnedGroup(t *testing.T) {
	out := loadTestdata(t, "returned_group", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactGetPaths(t, out, []string{
		"/ident/x",
		"/ident/again",
		"/direct/x",
		"/hop/x",
		"/api/nested/x",
		"/public/v/a",
		"/admin/v/b",
		"/passed/reg",
		"/witherr/x",
		"/fresh",
		"/kept/same",
		// Pick returns /alt on one path and /main on the other; the call decides.
		"/alt/pick",
		// The same, written as a reassignment.
		"/second/reassigned",
		// Rec returns its own call. Following it bound the route beneath a
		// recursive copy of Rec that expansion never builds, dropping it.
		"/rec",
		"/wpub/w1",
		"/wadm/w2",
		"/wtwo/w3",
		"/vx/via/one",
		// ViaTwice groups on `g := Identity(parent)`, and its two callers
		// pass /ty and /tz: each route is under its own parent (issue #702).
		"/ty/via/t1",
		"/tz/via/t2",
		// Suffixed returns parent.Group(suffix), called twice (issue #756).
		"/vp/a/sa",
		"/vp/b/sb",
		// The same shape on a group Mk returns, with the first returned
		// group passed on to RegO before the second Suffixed call.
		"/mk/oa/o",
		"/mk/ob/p",
		// Swap and SwapRet assign `parent = other` on the path this call takes,
		// before returning it (through Identity, or directly).
		"/so/swap",
		"/so/swapret",
		// LocalWrap and LocalVersion return a helper's result for a group of
		// their own local. Each invocation builds its own copy of that local's
		// Group, so each caller's route belongs beneath its own copy only;
		// resolved without the invocation, both copies took both routes.
		"/lpub/lv/l1",
		"/ladm/lv/l2",
		"/lpub/lw/v/m1",
		"/ladm/lw/v/m2",
		// SwapGroup does so before grouping on it.
		"/so/leaf/swapgroup",
		// Branch's Group is moved under /bp by both calls, once named by bp
		// and once by Identity(bp) (issue #760).
		"/bp/a/ba",
		"/bp/b/bb",
		// Area's calls move the Group under distinct parents.
		"/ap/a/aa",
		"/aq/b/ab",
		// LocalFwd's local group reaches Version's Group through Fwd: two
		// helpers deeper than its own invocation. Each node on that path has
		// a copy per invocation, so the place is read in the whole chain of
		// calls; cut short, every caller's route landed under every copy.
		"/fpub/lf/v/f1",
		"/fadm/lf/v/f2",
		// OuterP adds one more forwarding call: LocalFwd's Group is made on
		// OuterP's parameter, which holds each caller's own group, an inline
		// one included. Traced to the first caller it was bound under /opub
		// only, so /o2 and /o3 lost their prefix (issue #636).
		"/opub/lf/v/o1",
		"/oadm/lf/v/o2",
		"/oin/lf/v/o3",
		// LocalCallArg passes Fwd an inline Group made per invocation.
		"/lca/ic/v/lc1",
		"/lcb/ic/v/lc2",
		// GroupSwap* assign `p = q.Group("/other")` on a path that this call
		// does not take.
		"/gp/gs",
		"/gp/gsret",
		"/gp/v/gsv",
		// Issue #639: the same helpers with the call made inline on their
		// result, `Version(pub).GET(...)`. It hung under the helper's call,
		// beside the group the helper returns, so every one was documented at
		// the root.
		"/direct/inl",
		"/public/v/ia",
		"/admin/v/ib",
		"/lpub/lv/l3",
		"/kept/inl",
		"/alt/pickinl",
		"/freshinl",
	})
}

// TestTestdata_ReturnedGroupEcho is the echo form of issue #633.
func TestTestdata_ReturnedGroupEcho(t *testing.T) {
	out := loadTestdata(t, "returned_group_echo", spec.DefaultEchoConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactGetPaths(t, out, []string{
		"/ident/x",
		"/direct/x",
		"/public/v/a",
		"/admin/v/b",
		"/kept/same",
		// Inline on the helper's result (issue #639).
		"/direct/inl",
		"/public/v/ia",
		"/kept/inl",
	})
}

// TestTestdata_ReturnedGroupMux is the gorilla/mux form of issue #633: a
// PathPrefix(...).Subrouter() built in a helper and returned, both directly
// and through a local, and with the registration chained inline on the
// helper's result (issue #639).
func TestTestdata_ReturnedGroupMux(t *testing.T) {
	out := loadTestdata(t, "returned_group_mux", spec.DefaultMuxConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactGetPaths(t, out, []string{"/api/items", "/admin/users", "/api/inline"})
}

// TestTestdata_ReturnedGroupFiber is the fiber form of issues #633 and #639:
// an app a helper mounts on its parameter and returns, assigned or inline, and
// a group a helper returns. Twice mounts at one prefix on one app from two
// calls, so the copies of its Mount differ only in the invocation above them:
// each must keep its own route. SubBase mounts an app a factory with a body
// built, so the caller's route reaches it through that body. Other mounts a different app than the one it
// returns, which keeps its route unprefixed.
func TestTestdata_ReturnedGroupFiber(t *testing.T) {
	out := loadTestdata(t, "returned_group_fiber", spec.DefaultFiberConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactGetPaths(t, out, []string{
		"/sub/x",
		"/inl/y",
		"/tw/t1",
		"/tw/t2",
		"/grp/gx",
		"/grp/gy",
		"/base/own",
		"/base/xb",
		"/notmounted",
	})
}

// TestTestdata_ReturnedGroupChi covers the chi form of issue #633, where the
// returned value is a router mounted by the caller: routes the caller registers
// on it keep the mount prefix beside the ones the factory registered itself.
//
// Issue #639: a helper that mounts the router it returns (`Sub` mounts `s`
// under "/sub" and returns it) carries that Mount to the caller's
// registrations, assigned or inline, and per invocation: SubAt mounts at its
// prefix parameter and SubS under the caller's own mounted router, so each
// call's route lands under its own prefix only, and the prefixes compose; With
// mounts through a chained receiver; SubBase mounts a router a factory with a
// body built, whose own route and the caller's both take the prefix — per
// invocation for SubBaseAt, and through two factories for SubDeep. The
// negative: Other mounts a different router than the one it returns, which is
// placed nowhere and keeps its route unprefixed.
func TestTestdata_ReturnedGroupChi(t *testing.T) {
	out := loadTestdata(t, "returned_group_chi", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactGetPaths(t, out, []string{
		"/api/inside",
		"/api/outside",
		"/sub/x",
		"/in/y",
		"/a/ya",
		"/b/yb",
		"/v1/s/z1",
		"/v2/s/z2",
		"/with/w",
		"/base/own",
		"/base/xb",
		"/ba/own",
		"/ba/xa",
		"/bb/own",
		"/bb/xbb",
		"/deep/own",
		"/deep/xd",
		"/notmounted",
	})
}
