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
// argument). The negatives: a fresh engine that nothing mounts stays
// unprefixed, a helper returning its parameter keeps the caller's prefix once,
// not twice, a helper whose returned local is reassigned gets no prefix, a
// recursive helper keeps its route, a helper that reassigns the parameter it
// returns, or groups on, gets no prefix, and two calls whose returned groups
// collapse into one node, in either statement order, or are moved copies that
// read their suffix from no one call, get no prefix rather than each other's
// — while two calls on one plain group each find their own site's copy
// (issue #756);
// a local holding a parameter its function's callers disagree on is placed
// once per invocation, each under its own caller's group. A helper-local
// group handed back through one, two or three more helpers stays per
// invocation, and where a copy for the invocation is not built, or not
// placed, the route stays unprefixed rather than under another caller's.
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
		// Pick returns /alt on one path and /main on the other. Neither is the
		// prefix, so none is applied (golden rule #7): the route stays where it
		// was before #633 rather than under a guessed group.
		"/pick",
		// The returned local holds /first or /second depending on the path:
		// the same ambiguity as /pick, written as a reassignment.
		"/reassigned",
		// Rec returns its own call. Following it bound the route beneath a
		// recursive copy of Rec that expansion never builds, dropping it.
		"/rec",
		"/wpub/w1",
		"/wadm/w2",
		"/wtwo/w3",
		"/vx/via/one",
		// ViaTwice groups on `g := Identity(parent)`, and its two callers
		// pass /ty and /tz: tracing parent followed the first caller and put
		// both routes under /ty, and with no one producer at ViaTwice's own
		// scope they then stayed unprefixed. The claim on g is placed once
		// per invocation (issue #702), each route under its own parent.
		"/ty/via/t1",
		"/tz/via/t2",
		// Suffixed returns parent.Group(suffix). Both calls pass /vp, so the
		// parameter binding moves the Group under /vp for the two of them,
		// and that shared node carries neither "/a" nor "/b". Binding the
		// routes there documented each under both suffixes. Each call site
		// hangs a copy of its own beneath its frame under /vp, though, and
		// each caller's route belongs to its site's copy (issue #756).
		"/vp/a/sa",
		"/vp/b/sb",
		// The same shape on a group Mk returns, with the first returned
		// group passed on to RegO before the second Suffixed call. RegO's
		// claim was resolved while only one call site had moved the Group,
		// so it took the node as unshared and documented /mk/{suffix}/o.
		// No call site frames a copy beneath a returned group, so the
		// shared node is the only one and no invocation owns it.
		"/o",
		"/p",
		// Swap and SwapRet assign `parent = other` on one path before
		// returning it (through Identity, or directly): the returned value is
		// the caller's argument only on the other path, so /sp is not the
		// prefix. Both were documented under /sp.
		"/swap",
		"/swapret",
		// LocalWrap and LocalVersion return a helper's result for a group of
		// their own local. Each invocation builds its own copy of that local's
		// Group, so each caller's route belongs beneath its own copy only;
		// resolved without the invocation, both copies took both routes.
		"/lpub/lv/l1",
		"/ladm/lv/l2",
		"/lpub/lw/v/m1",
		"/ladm/lw/v/m2",
		// SwapGroup assigns `parent = other` on one path before grouping on
		// it: the Group runs on /sp or on /so, so neither is the prefix. It
		// was documented under /sp/leaf.
		"/swapgroup",
		// Branch's Group is moved under /bp by both calls, once named by bp
		// and once by Identity(bp): one node carrying neither suffix, which
		// documented /a/ba, /b/ba, /b/bb and /bp/{suffix}/ba. Identity(bp)
		// is now followed to bp (issue #760), so the bp call site's Group
		// sits beneath a frame of its own, carrying its suffix and its
		// caller's route; the inline call site has no frame to name it, and
		// its route stays unprefixed.
		"/bp/a/ba",
		"/bb",
		// Area's calls move the Group under distinct parents, but each moved
		// copy reads the suffix from neither call: /ap/{suffix}/aa beside
		// /a/aa. No invocation's place is known, so no prefix.
		"/aa",
		"/ab",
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
		// LocalCallArg passes Fwd an inline Group made per invocation, which
		// no binding places for one of them: unprefixed, not under both.
		"/lc1",
		"/lc2",
		// GroupSwap* assign `p = q.Group("/other")` on one path. That
		// assignment is a call result, recorded like a local's producer, and
		// was read as the parameter's place: /gq/other/gs although the call
		// passes swap false. p is /gp or /gq/other, so neither is the prefix.
		"/gs",
		"/gsret",
		"/gsv",
		// Issue #639: the same helpers with the call made inline on their
		// result, `Version(pub).GET(...)`. It hung under the helper's call,
		// beside the group the helper returns, so every one was documented at
		// the root. Pick and New stay as their assigned forms do.
		"/direct/inl",
		"/public/v/ia",
		"/admin/v/ib",
		"/lpub/lv/l3",
		"/kept/inl",
		"/pickinl",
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
