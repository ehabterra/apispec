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

// TestTestdata_ForwardedHelperReinvoked locks in issue #675: a registration
// helper reached through a forwarding helper from several call sites
//
//	func UInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
//	func UFwd(g *gin.RouterGroup, p string)   { UInner(g, p) }
//	UFwd(e.g, "/u1"); UFwd(e.g, "/u2")
//
// documents every invocation's route. Each invocation reaches the same UInner
// call site and the same g.GET beneath it with no mount in between, and the
// route walk dropped every invocation after the first as already visited:
// /u2, /t4, /c3, /c4 and both forwarded subgroups /g3, /g4 were missing, with
// no warning. Callers with placed groups were spared only because their
// routes also hang under the argument frames of the forwarded binding (#636).
//
// A forwarding call that also passes a value of its own — MTop forwarding its
// group to MFwd(g, "/m1") and MFwd(g, "/m2") — is decided by both the call
// above and itself, and keying it by either alone dropped /m2; reading the
// forwarded values inside an expression (`g.GET(p+q, h)`) dropped /nb/n1 and
// /nb/n2 the same way. Forward-only calls share their frame but may pass on
// different parameters of it — BTop(g, a, b) calling BFwd(g, a) and
// BFwd(g, b) — and keying by the frame alone dropped /b2 and /o2/z. A frame
// keeps only the newest calls of a long chain, and keeping the oldest instead
// dropped /d2 nine forward-and-add calls deep.
//
// The struct-field callers' routes are bare: no binding places a field's
// group yet (issue #676), and borrowing another caller's prefix would be
// wrong. They gain the field's prefix when that lands.
func TestTestdata_ForwardedHelperReinvoked(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "forwarded_helper_reinvoked", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactGetPaths(t, out, []string{
		// One forwarding level, two calls with the same unplaced field.
		"/u1",
		"/u2",
		// Two forwarding levels, placed and unplaced callers.
		"/ta/t1",
		"/tb/t2",
		"/t3",
		"/t4",
		// The forwarding helper called from four different functions.
		"/ca/c1",
		"/cb/c2",
		"/c3",
		"/c4",
		// A forwarded subgroup prefix, under a placed group and bare.
		"/gm/g1/x",
		"/gm/g2/x",
		"/g3/x",
		"/g4/x",
		// Forwarding calls that add a path of their own, at one and two levels.
		"/m1",
		"/m2",
		"/na/n1",
		"/na/n2",
		"/nb/n1",
		"/nb/n2",
		// Forward-only calls that pass on different parameters of one frame.
		"/b1",
		"/b2",
		"/b3",
		"/o1/z",
		"/o2/z",
		// Two calls that differ only in their own literal, nine
		// forward-and-add calls deep.
		"/d1",
		"/d2",
		// Identical arguments twice: one route.
		"/ss/s",
	})

	// A later invocation must not take an earlier one's prefix, nor the
	// reverse.
	for _, bad := range []string{"/ta/t2", "/tb/t1", "/ta/t3", "/ta/t4", "/ca/c2", "/cb/c1", "/ca/c3", "/cb/c4", "/gm/g3/x", "/gm/g4/x", "/ud/u1", "/ud/u2", "/n1", "/n2", "/na", "/nb", "/z", "/ud/b1", "/ud/b2"} {
		if _, ok := out.Paths[bad]; ok {
			t.Errorf("path %q documented: a route under another invocation's group", bad)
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
