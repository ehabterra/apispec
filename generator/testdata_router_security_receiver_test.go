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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_RouterSecurityReceiver pins router-scope middleware to the
// router it is called on (issue #718). Each shape wires two routers from one
// function; a `Use` on one of them must guard that router's routes only, and a
// copy of the router (`local := admin`) must count as the router itself.
//
// Router-scope middleware was folded into every sibling sharing the Use's
// caller, so wherever the two routers' registrations stayed flat under the
// helper the admin Use secured the public routes too (C, D), and a Use through
// a copy belonged to no router at all (B).
func TestTestdata_RouterSecurityReceiver(t *testing.T) {
	cases := []struct {
		name    string
		cfg     func() *spec.APISpecConfig
		secured []string
		open    []string
		absent  []string
	}{
		{
			name: "router_security_receiver",
			cfg:  spec.DefaultChiConfig,
			secured: []string{
				"/admin/a/adm",
				"/admin/b/adm", // through `local := admin`
				// C and D: struct-field routers have no producer link (#676),
				// so these paths stay unprefixed until that is fixed.
				"/c/adm",
				"/d/adm",
				"/e/adm",
				// Routers derived from the Use receiver keep its middleware.
				"/admin/f/v1/sub",
				"/admin/f/with",
				"/admin/i/adm",
				// J: the local may hold either router, so the Use still reaches
				// both siblings, as before — nothing pins it to one.
				"/j/adm",
				"/j/pub",
				// K: two locals read from one field may be one router; a read
				// is not a distinct router, so the Use is not confined.
				"/k/s",
				// L: a call may return the router it was handed, so its
				// result is not a distinct router either.
				"/b/l/s",
				"/n/adm",
				// O: link sets one field to the other, so the two fields may
				// hold one router; the Use reaches both, as before.
				"/o/adm",
				"/o/pub",
				// P: both fields are made from the same router.
				"/p/adm",
				"/p/pub",
				// Q: the Use is on a copy that may hold another value, so it
				// is not confined to p's admin router.
				"/q/adm",
				"/q/pub",
				// S: the fields are promoted from an embedded struct handed
				// in holding one router in both.
				"/s/adm",
				"/s/pub",
				// T: two wrappers made apart forward to one router.
				"/t/adm",
				"/t/pub",
				// U: the factory may hand back a shared router through a
				// bare return of its named result.
				"/u/adm",
				"/u/pub",
				// V and W: the value is replaced wholesale with one holding
				// a single router in both fields, by a positional literal
				// (V) or a call (W).
				"/v/adm",
				"/v/pub",
				"/w/adm",
				"/w/pub",
				"/x/adm",
			},
			open: []string{
				"/public/a/pub",
				"/public/b/pub",
				"/c/pub",
				"/d/pub",
				"/e/pub",
				"/public/f/pub",
				// G: the local is written twice and nothing nests its Use with
				// either router's routes, so neither is guarded — as before.
				"/admin/g/adm",
				"/public/g/pub",
				// I and N: a Use on one field of a value leaves a sibling
				// field's routes alone, mounted (I) or flat (N).
				"/public/i/pub",
				"/n/pub",
				// X: each wrapper holds a router of its own.
				"/x/pub",
			},
		},
		{
			name: "router_security_receiver_gin",
			cfg:  spec.DefaultGinConfig,
			secured: []string{
				"/aa/a/adm",
				"/ab/b/adm", // through `local := admin`
				"/c/adm",    // unprefixed: struct-field groups, #676
				"/d/adm",
				"/e/adm",
				"/af/v1/f/sub", // a group derived from the Use receiver
				"/h/adm",       // engines passed in, Use through a copy
				"/am/new/m/new",
				"/i/adm",
				// P: both fields hold the same engine.
				"/p/adm",
				"/p/pub",
				// Change-detector for R: field writes are found by name, and
				// Groups sets fields of the same names from r.Group(...), a
				// method call that may return a router held elsewhere — so
				// the Use is not confined. Flips to open if writes are told
				// apart by the type they write.
				"/r/adm",
				"/r/pub",
			},
			open: []string{
				"/pa/a/pub",
				"/pb/b/pub",
				"/c/pub",
				"/d/pub",
				"/e/pub",
				"/pf/f/pub",
				"/h/pub",
				// M: the copy was taken before the parameter was reassigned
				// to a derived group, so it is the passed group, unguarded.
				// Change-detector: it belongs at /am/m/loc, but a copy of a
				// parameter the frame writes again is not followed, so the
				// route has no producer link (as on main); flips when it does.
				"/m/loc",
				// I: another field's Use, on another engine.
				"/i/pub",
			},
			// M: the copy must not take on the derived group's prefix or Use.
			absent: []string{"/am/new/m/loc"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := loadTestdata(t, tc.name, tc.cfg())
			noDanglingRefs(t, out)

			get := func(path string) *intspec.Operation {
				t.Helper()
				item, ok := out.Paths[path]
				if !ok {
					t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
				}
				if item.Get == nil {
					t.Fatalf("GET %s: no GET operation", path)
				}
				return item.Get
			}
			for _, path := range tc.secured {
				if op := get(path); !hasSecurityScheme(op.Security, "bearerAuth") {
					t.Errorf("GET %s: expected bearerAuth from the router's Use, got none", path)
				}
			}
			for _, path := range tc.open {
				if op := get(path); op.Security != nil {
					t.Errorf("GET %s: expected no security (another router's Use), got %v", path, *op.Security)
				}
			}
			for _, path := range tc.absent {
				if _, ok := out.Paths[path]; ok {
					t.Errorf("unexpected path %s", path)
				}
			}
		})
	}
}
