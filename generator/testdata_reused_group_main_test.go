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

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ReusedGroupMain locks in a group variable reassigned inside the
// branches of main (#1116, #1117). main has no caller, so its writes are filed
// on each call's own edge; reading the variable at a write found only that
// write, placed none of them, and every prefix was hung under every other:
// /ie/v1/v2/x and /ie/v2/v1/x, served by no run. Each arm of an if, an else-if
// chain or a switch is a group of its own, and so is each block's own variable
// of the same name.
//
// The set is exact: a path nothing serves is a wrong answer, not a bonus.
func TestTestdata_ReusedGroupMain(t *testing.T) {
	want := []string{
		"/ie/v1/x", "/ie/v2/x", // if / else
		"/ei/1/x", "/ei/2/x", "/ei/3/x", // else-if chain
		"/sw/one/x", "/sw/def/x", // switch with a default
		"/ret/1/x",                                 // the other arm returns
		"/b1/a/x", "/b1/b/x", "/b2/c/y", "/b2/d/y", // two blocks, one name (#1117)
		// A plain if: only the made group is documented. The unreassigned
		// group's own routes (/pi/x, /b3/x, /b4/y) are missing until #1071; the
		// fixture flips when it lands, and no prefix may be mixed meanwhile.
		"/pi/admin/x", "/b3/admin/x", "/b4/staff/y",
	}
	for _, tc := range []struct {
		name string
		cfg  func() *spec.APISpecConfig
		auth bool
		verb string // mux registers without one, which documents POST
	}{
		{"gin", spec.DefaultGinConfig, true, "GET"},
		{"echo", spec.DefaultEchoConfig, true, "GET"},
		{"fiber", spec.DefaultFiberConfig, false, "GET"},
		{"mux", spec.DefaultMuxConfig, false, "POST"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gen := NewGenerator(tc.cfg())
			out, err := gen.GenerateFromDirectory("../testdata/reused_group_main_" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)

			wantAll := want
			if tc.auth {
				wantAll = append(slices.Clone(want), "/sec/open/x", "/sec/guarded/x")
			}
			have := mapPathKeys(out.Paths)
			slices.Sort(have)
			wantAll = slices.Sorted(slices.Values(wantAll))
			if !slices.Equal(have, wantAll) {
				t.Fatalf("paths\n have %v\n want %v", have, wantAll)
			}
			for _, p := range have {
				if opFor(out.Paths[p], tc.verb) == nil {
					t.Errorf("%s has no %s operation", p, tc.verb)
				}
			}
			if tc.auth {
				if !hasSecurityScheme(opFor(out.Paths["/sec/guarded/x"], "GET").Security, "bearerAuth") {
					t.Errorf("/sec/guarded/x: the arm adds the guard, expected bearerAuth")
				}
				if sec := opFor(out.Paths["/sec/open/x"], "GET").Security; sec != nil && len(*sec) > 0 {
					t.Errorf("/sec/open/x: the arm adds no guard, got security %v", *sec)
				}
				for _, p := range have {
					if p != "/sec/guarded/x" {
						if sec := opFor(out.Paths[p], "GET").Security; sec != nil && len(*sec) > 0 {
							t.Errorf("%s: no guard on its group, got security %v", p, *sec)
						}
					}
				}
			}
			if missing := gen.UnresolvedPaths(); len(missing) != 0 {
				t.Errorf("registrations reported as not documented: %+v", missing)
			}
		})
	}
}
