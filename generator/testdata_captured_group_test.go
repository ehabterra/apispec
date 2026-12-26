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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_CapturedGroup locks in a route registered in a function literal
// on a group the literal takes from the function around it (#1061). The route
// was documented under its own path alone (`/x`), silently: the group's prefix
// reaches a call only through the tree, and a literal's call hangs beneath the
// literal, not beneath the variable it reads.
//
// The write that reaches the call decides the group: a literal called on the
// spot, or handed to a call, reads the variable where it is written; one that
// is stored and run after the variable was given another group, or deferred,
// has no write that can be named, and is left out and reported rather than put
// under the first group or none. The set is exact, so a path nothing serves, or
// a bare `/x`, fails it.
func TestTestdata_CapturedGroup(t *testing.T) {
	common := []string{
		"/main/x", "/main/direct", // called on the spot, in main
		"/loc/x", "/loc/direct", // ... in another function, on a local
		"/par/x",              // ... on a parameter
		"/pkg/x",              // ... on a package variable
		"/stored/x",           // stored, one write: it is that one
		"/cond/x", "/cond2/x", // reassigned under an if: either may reach it
		"/with/x", // handed to a function that runs it
		"/nest/x", // a literal in a literal
	}
	for _, tc := range []struct {
		name  string
		cfg   func() *spec.APISpecConfig
		extra []string
		verb  string // mux registers without one, which documents POST
		auth  bool
		lost  int // registrations reported: the deferred literals
	}{
		{"gin", spec.DefaultGinConfig, []string{"/root", "/loop/n/x", "/sec/guarded", "/sec/direct", "/open/free"}, "GET", true, 2},
		{"echo", spec.DefaultEchoConfig, []string{"/sec/guarded", "/sec/direct", "/open/free"}, "GET", true, 1},
		{"fiber", spec.DefaultFiberConfig, nil, "GET", false, 2},
		{"chi", spec.DefaultChiConfig, nil, "GET", false, 1},
		{"mux", spec.DefaultMuxConfig, nil, "POST", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gen := NewGenerator(tc.cfg())
			out, err := gen.GenerateFromDirectory("../testdata/captured_group_" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)

			want := slices.Sorted(slices.Values(slices.Concat(common, tc.extra)))
			have := mapPathKeys(out.Paths)
			slices.Sort(have)
			if !slices.Equal(have, want) {
				t.Fatalf("paths\n have %v\n want %v", have, want)
			}
			for _, p := range have {
				if opFor(out.Paths[p], tc.verb) == nil {
					t.Errorf("%s has no %s operation", p, tc.verb)
				}
			}

			// A deferred literal runs after its group changed: reported.
			missing := gen.UnresolvedPaths()
			if len(missing) != tc.lost {
				t.Errorf("%d registrations reported, want %d: %+v", len(missing), tc.lost, missing)
			}
			for _, m := range missing {
				if !strings.Contains(m.Reason, "function literal") || !strings.Contains(m.Position, "main.go:") {
					t.Errorf("want a deferred registration, got %+v", m)
				}
			}

			if tc.auth {
				if !hasSecurityScheme(opFor(out.Paths["/sec/guarded"], "GET").Security, "bearerAuth") {
					t.Errorf("/sec/guarded: its group is guarded, expected bearerAuth")
				}
				for _, p := range have {
					if p == "/sec/guarded" || p == "/sec/direct" {
						continue
					}
					if sec := opFor(out.Paths[p], "GET").Security; sec != nil && len(*sec) > 0 {
						t.Errorf("%s: no guard on its group, got security %v", p, *sec)
					}
				}
			}
		})
	}
}

// TestTestdata_CapturedGroupAuth locks in that a guard travels with a captured
// group (#1061). A route moved under its group in the literal that holds it was
// left behind by the `Use` that guards the group, which stayed where it was
// written when the route did not: the route was open. The guard reaches the
// routes of its group in the literal that holds it, in another literal, in a
// literal nested in the one holding the route, through a chained call, and in
// the function that declares the group; it reaches no route of another group,
// not even one in the same literal, and not the routes of a group the variable
// held before or after.
func TestTestdata_CapturedGroupAuth(t *testing.T) {
	guarded := []string{"/a/lit", "/a/outside", "/b/other", "/c/x", "/e1/x", "/fa/ya", "/u/x"}
	open := []string{"/e2/y", "/fb/x", "/o/x"}
	for _, tc := range []struct {
		name  string
		cfg   func() *spec.APISpecConfig
		chain bool // `Use(mw).Get(...)` on the group is recognised
		verb  string
	}{
		{"gin", spec.DefaultGinConfig, false, "GET"},
		{"echo", spec.DefaultEchoConfig, false, "GET"},
		{"fiber", spec.DefaultFiberConfig, true, "GET"},
		{"chi", spec.DefaultChiConfig, true, "GET"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gen := NewGenerator(tc.cfg())
			out, err := gen.GenerateFromDirectory("../testdata/captured_group_auth_" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			g := slices.Clone(guarded)
			if tc.chain {
				g = append(g, "/d/x")
			}
			want := slices.Concat(g, open)
			if tc.name == "gin" {
				want = append(want, "/p/x")
			}
			have := mapPathKeys(out.Paths)
			slices.Sort(have)
			slices.Sort(want)
			if !slices.Equal(have, want) {
				t.Fatalf("paths\n have %v\n want %v", have, want)
			}
			for _, p := range g {
				if sec := opFor(out.Paths[p], tc.verb).Security; sec == nil || len(*sec) == 0 {
					t.Errorf("%s: its group is guarded, got no security", p)
				}
			}
			for _, p := range open {
				if sec := opFor(out.Paths[p], tc.verb).Security; sec != nil && len(*sec) > 0 {
					t.Errorf("%s: no guard on its group, got security %v", p, *sec)
				}
			}
		})
	}

	// The guard is a parameter only its name tells: the mapping on that name
	// decides it, in the literal as it does outside one.
	t.Run("mapping by variable name", func(t *testing.T) {
		for _, mapped := range []bool{false, true} {
			cfg := spec.DefaultGinConfig()
			if mapped {
				cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
					FunctionNameRegex: `^guard$`, Schemes: []spec.SecurityRequirement{{"bearerAuth": {}}},
				})
			}
			out, err := NewGenerator(cfg).GenerateFromDirectory("../testdata/captured_group_auth_gin")
			if err != nil {
				t.Fatal(err)
			}
			sec := opFor(out.Paths["/p/x"], "GET").Security
			if got := sec != nil && len(*sec) > 0; got != mapped {
				t.Errorf("mapped=%v: /p/x guarded = %v", mapped, got)
			}
		}
	})
}
