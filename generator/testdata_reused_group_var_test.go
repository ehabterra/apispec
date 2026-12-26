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
	"path/filepath"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ReusedGroupVar locks in a group variable that is written more
// than once (#1053): `g := r.Group("/a"); g.GET("/x", h); g = r.Group("/b");
// g.GET("/y", h)`. A call on the variable belongs to the group the variable
// holds WHERE the call is written; every call used to be filed under one write
// and documented under its prefix. Where the variable may hold one of several
// groups — after an `if`, or on a loop's first and later turns — each of them
// registers the call on some run, and it is documented under each, as the same
// registration written in both arms of the `if` is. It must never be dropped:
// `if debug { e = gin.Default() } else { e = gin.New() }` is a whole API.
func TestTestdata_ReusedGroupVar(t *testing.T) {
	routed := []string{
		"/branch1/x", "/branch2/x", "/loop1/in", "/loop2/in", "/loop2/out", // each group that may reach it
		"/ext/x", "/ext/admin/y", // the new group is made from the old one
		"/same/x", "/same/s/y", "/either/x", // the choice changes no path
		"/passed1/r", "/passed2/r", "/passed3/x", // a helper handed the variable
		// A group chosen under an if, inside the old one (#1071).
		"/chosen/x", "/chosen/admin/x", "/chosen/s/y", "/chosen/admin/s/y", "/chosen/deep/s/y", "/chosen/admin/deep/s/y",
		// The same, handed to a helper.
		"/pick1/r", "/pick2/r", "/pick2/only", "/pick3/x", "/in/r", "/in/sub/r", "/fwd1/r", "/fwd2/r",
		// Every arm moves the group; with no default, the first one stays too.
		"/every/v1/x", "/every/v2/x", "/chain/a/r", "/chain/b/r", "/chain/c/r", "/switch/a/x", "/switch/b/x",
		"/quit/on/x", "/part/x", "/part/a/x", "/part/b/x",
		// A break or a goto gets to the call on the first group.
		"/brk/x", "/brknew/x", "/fall/x", "/fallnew/x", "/fatal/on/x", "/jump/x", "/jumpa/x", "/jumpb/x",
	}
	cases := []struct {
		name string
		cfg  func() *spec.APISpecConfig
		// nested is the sub-group's prefix under each group of the "nested"
		// case, which chi spells with Mount and a router of its own.
		nested [2]string
		// more are paths only this framework's fixture has.
		more []string
	}{
		{name: "gin", cfg: spec.DefaultGinConfig, nested: [2]string{"/nested1/s/x", "/nested2/t/y"}, more: routed},
		{name: "echo", cfg: spec.DefaultEchoConfig, nested: [2]string{"/nested1/s/x", "/nested2/t/y"}, more: routed},
		{name: "fiber", cfg: spec.DefaultFiberConfig, nested: [2]string{"/nested1/s/x", "/nested2/t/y"}, more: routed},
		{name: "mux", cfg: spec.DefaultMuxConfig, nested: [2]string{"/nested1/s/x", "/nested2/t/y"}, more: routed},
		// KNOWN GAP: /back/x is served at /back/sub/x. The variable takes its next
		// value from a helper it was handed to, which no write pairing follows; it
		// must at least keep its mount, as it did. Pin /back/sub/x when it does.
		{name: "chi", cfg: spec.DefaultChiConfig, nested: [2]string{"/nested1/t/x", "/nested2/u/y"}, more: []string{"/branch/x", "/loop1/in", "/back/y", "/back/x"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join("..", "testdata", "reused_group_var_"+tc.name)
			gen := NewGenerator(tc.cfg())
			out, err := gen.GenerateFromDirectory(dir)
			if err != nil {
				t.Fatalf("GenerateFromDirectory(%s): %v", dir, err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)

			// Documented under the group that reaches them.
			want := []string{
				"/plain1/x", "/plain2/y", // plain reuse
				tc.nested[0], tc.nested[1], // a nested group from a reused variable
				"/shadow1/x", "/shadow1/z", "/shadow2/y", // := in an inner block
				"/m4a/x", "/m4b/y", // reassigned in main, the entry function
			}
			want = append(want, tc.more...)
			for _, p := range want {
				item, ok := out.Paths[p]
				if !ok {
					t.Errorf("%s missing; have %v", p, mapPathKeys(out.Paths))
					continue
				}
				// Every route of the fixtures is a GET; mux's HandleFunc carries
				// no verb of its own, so there any operation will do.
				if tc.name == "mux" {
					if item.Get == nil && item.Post == nil && item.Put == nil && item.Delete == nil && item.Patch == nil {
						t.Errorf("%s has no operation", p)
					}
				} else if item.Get == nil {
					t.Errorf("%s: expected a GET operation", p)
				}
			}
			// Never under the other group's prefix.
			wrong := []string{
				"/plain1/y", "/plain2/x", "/shadow1/y", "/shadow2/x", "/shadow2/z",
				"/m4a/y", "/m4b/x", "/ext/y", "/passed3/r", "/passed1/x",
				"/admin/x", "/deep/s/y", "/sub/r", "/chosen/deep/x", "/pick1/only", "/pick3/r", "/pick3/only",
				"/every/x", "/chain/r", "/switch/x", "/quit/x", "/fatal/x", // no run gets past the arms on the first group
			}
			if tc.name == "chi" {
				wrong = append(wrong, "/nested1/u/y", "/nested2/t/x", "/nested1/t/y", "/nested2/u/x")
			} else {
				wrong = append(wrong, "/nested1/t/y", "/nested2/s/x", "/nested1/s/y", "/nested2/t/x")
			}
			for _, p := range wrong {
				if _, ok := out.Paths[p]; ok {
					t.Errorf("%s documented: the call sits on the other group", p)
				}
			}

			if missing := gen.UnresolvedPaths(); len(missing) != 0 {
				t.Errorf("registrations reported as not documented: %+v", missing)
			}
		})
	}
}

// TestTestdata_ReusedGroupVar_FieldGap pins a router held in a struct field:
// `a.g = r.Group("/f1")` then `a.g = r.Group("/f2")`. A field receiver carries
// no prefix at all, reused or not, so the routes are documented bare. Kept as a
// change detector so this flips when field receivers resolve; the gap is filed
// separately.
func TestTestdata_ReusedGroupVar_FieldGap(t *testing.T) {
	out := loadTestdata(t, "reused_group_var_gin", spec.DefaultGinConfig())
	for _, p := range []string{"/x", "/y"} {
		if _, ok := out.Paths[p]; !ok {
			t.Errorf("%s: the field-held group's routes are documented without a prefix today; have %v", p, mapPathKeys(out.Paths))
		}
	}
	if _, ok := out.Paths["/field1/x"]; ok {
		t.Error("field receivers now resolve their prefix; update this test and the fixture's expectations")
	}
}

// TestTestdata_ReusedGroupAuth locks in that group-level middleware follows the
// group that holds it where it is applied. On a reused variable, every route
// took the middleware of one write: open routes were documented as guarded and
// guarded ones as open, a security error in both directions.
func TestTestdata_ReusedGroupAuth(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  func() *spec.APISpecConfig
	}{
		{"gin", spec.DefaultGinConfig},
		{"echo", spec.DefaultEchoConfig},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := loadTestdata(t, "reused_group_auth_"+tc.name, tc.cfg())
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			guarded := []string{"/guarded/a", "/guarded2/d", "/cond/e", "/cond/in/e", "/member/admin/f", "/team/private/users"}
			open := []string{"/open/b", "/open2/c", "/member/f", "/team/users"}
			for _, p := range guarded {
				item, ok := out.Paths[p]
				if !ok {
					t.Errorf("%s missing; have %v", p, mapPathKeys(out.Paths))
					continue
				}
				if !hasSecurityScheme(opFor(item, "GET").Security, "bearerAuth") {
					t.Errorf("%s: the group was guarded, expected bearerAuth", p)
				}
			}
			for _, p := range open {
				item, ok := out.Paths[p]
				if !ok {
					t.Errorf("%s missing; have %v", p, mapPathKeys(out.Paths))
					continue
				}
				if sec := opFor(item, "GET").Security; sec != nil && len(*sec) > 0 {
					t.Errorf("%s: the group was open, got security %v", p, *sec)
				}
			}
			for _, p := range []string{"/guarded/b", "/open2/d", "/in/e", "/admin/f", "/private/users"} {
				if _, ok := out.Paths[p]; ok {
					t.Errorf("%s documented: the call sits on the other group", p)
				}
			}
		})
	}
}
