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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ForwardedParamBinding locks in issue #636: a helper that
// forwards its router parameter to another registering helper
//
//	func IdReg(g *gin.RouterGroup, p string)        { g.GET(p, h) }
//	func WrapReg(parent *gin.RouterGroup, p string) { IdReg(parent, p) }
//
// documents each caller's route under that caller's own group. The binding was
// traced to the first call site of WrapReg and applied to all of them: the
// fixture documented /ra/{p} and /one (the other callers merged into those or
// lost), /oa/{p} for two levels of forwarding, nothing for an inline group,
// and /sa/swapin for a helper that reassigns the parameter it forwards.
//
// The whole path set is asserted, so a route under the wrong group, a merged
// placeholder path or a stray unprefixed copy fails as loudly as a missing one.
func TestTestdata_ForwardedParamBinding(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "forwarded_param_binding", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactGetPaths(t, out, []string{
		// One level of forwarding, two callers with a group variable each.
		"/ra/one",
		"/rb/two",
		// One group handed over three times: each call keeps its own path.
		"/sm/x",
		"/sm/y",
		"/sm/z",
		// The same helper fed a group made inline in the argument list.
		"/rc/three",
		// Two levels (OuterReg → WrapReg → IdReg), two callers.
		"/oa/four",
		"/ob/five",
		// A literal path on a forwarded group, by variable and inline.
		"/la/lit",
		"/lb/lit",
		// A forwarding helper with one caller, which the first-caller trace
		// already got right.
		"/solo/solo",
		// A forwarded group returned as a subgroup (OuterP → LocalFwd →
		// p.Group("/lf")): one copy per caller.
		"/opub/lf/pub",
		"/oadm/lf/adm",
		// BothLit forwards each subgroup to two helpers. The second binding
		// read the first one's memoised answer while OuterP's binding was
		// still pending and was dropped: /t2 lost both prefixes.
		"/opub/lf/t1",
		"/opub/lf/t2",
		"/oadm/lf/t1",
		"/oadm/lf/t2",
		// A forwarded group returned by Suffixed and a sibling group on the
		// same parent. A frame beneath Suffixed's Group copy listed mk's other
		// calls again, nesting the sibling: /mk/sx/sy/lit, which then
		// subsumed both real paths.
		"/mk/sx/lit",
		"/mk/sy/lit",
		// SwapFwd reassigns the parameter it forwards on one path, so the
		// group is sa or sb: neither prefix (golden rule #7).
		"/swapin",
		// PartFwd's second caller passes a struct field no binding places
		// (issue #676): the first caller keeps its prefix, the second's own
		// route is documented bare rather than under the first's group. It
		// was not documented at all: both calls reach PartInner's g.GET
		// through the same PartInner call site with no mount between them,
		// and the route walk's visit key could not tell the two invocations
		// apart (issue #675).
		"/pa/p1",
		"/p2",
		// The same helper from two more callers with placed groups.
		"/qa/q1",
		"/qb/q2",
	})

	for _, bad := range []string{"/ra/two", "/rb/one", "/rb/three", "/oa/five", "/ob/four", "/pa/p2", "/pd/p2", "/qa/q2", "/qb/q1", "/q1", "/q2", "/qa/p2", "/qb/p2", "/sa/swapin", "/sb/swapin", "/t2", "/mk/sx/sy/lit"} {
		if _, ok := out.Paths[bad]; ok {
			t.Errorf("path %q documented: a route under another caller's group", bad)
		}
	}
	for path, item := range out.Paths {
		if strings.Contains(path, "{") {
			t.Errorf("path %q carries a placeholder: a forwarded path argument went unresolved", path)
		}
		if op := item.Get; op != nil && len(op.Responses) == 0 {
			t.Errorf("GET %s: no responses — the handler did not travel with the route", path)
		}
	}
}

// TestTestdata_ForwardedParamBindingEcho is the echo form of issue #636: the
// binding is framework-agnostic, so the same shapes resolve the same way.
func TestTestdata_ForwardedParamBindingEcho(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "forwarded_param_binding_echo", spec.DefaultEchoConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactGetPaths(t, out, []string{
		"/ra/one",
		"/ra/again",
		"/rb/two",
		"/rc/three",
		"/oa/four",
		"/ob/five",
		"/opub/lf/pub",
		"/oadm/lf/adm",
		"/opub/lf/t1",
		"/opub/lf/t2",
		"/oadm/lf/t1",
		"/oadm/lf/t2",
		"/mk/sx/lit",
		"/mk/sy/lit",
	})
	for path := range out.Paths {
		if strings.Contains(path, "{") {
			t.Errorf("path %q carries a placeholder: a forwarded path argument went unresolved", path)
		}
	}
}
