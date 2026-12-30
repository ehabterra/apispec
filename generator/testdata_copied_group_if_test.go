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

// TestTestdata_CopiedGroupIf locks in a router variable that starts as a plain
// copy of another router and is replaced under an `if` (#1199):
//
//	var api fiber.Router = app
//	if base != "" { api = app.Group(base) }
//	api.Get("/x", h)
//
// The server serves /x when the condition is false and /base/x when it is true,
// so both are documented: the replacement alone left the other form out. A
// helper handed the variable is documented at both too. Where the replacement is
// unconditional the copy is never what the routes hang on, so one path remains.
func TestTestdata_CopiedGroupIf(t *testing.T) {
	cases := []struct {
		name string
		cfg  func() *spec.APISpecConfig
		// both are served at each of two prefixes.
		both [][2]string
		// once are served at one path only.
		once []string
		// absent must not be documented.
		absent []string
	}{
		{
			name: "fiber",
			cfg:  spec.DefaultFiberConfig,
			both: [][2]string{
				{"/devices", "/{BasePath}/devices"}, // registered inside a helper
				{"/direct", "/{BasePath}/direct"},
				{"/sub/inner", "/{BasePath}/sub/inner"},          // a group made from the replaced router
				{"/c", "/a/c"}, {"/c", "/b/c"}, {"/c", "/a/b/c"}, // two independent ifs
			},
			once:   []string{"/health", "/only/x"},
			absent: []string{"/{BasePath}/health", "/{BasePath}/only/x", "/b/a/c"},
		},
		{
			name: "gin",
			cfg:  spec.DefaultGinConfig,
			both: [][2]string{
				{"/pub/x", "/pub/priv/x"},
				{"/pub/helped", "/pub/priv/helped"},
				{"/direct", "/base/direct"}, // the engine held in a router variable
				{"/api-helped", "/base/api-helped"},
				{"/sub/inner", "/base/sub/inner"},
				{"/pub/c", "/pub/a/c"}, {"/pub/c", "/pub/b/c"}, {"/pub/c", "/pub/a/b/c"},
			},
			once:   []string{"/health", "/pub/only/x"},
			absent: []string{"/base/health", "/pub/priv/only/x", "/pub/b/a/c"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := loadTestdata(t, "copied_group_if_"+tc.name, tc.cfg())
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			for _, pair := range tc.both {
				for _, p := range pair {
					if _, ok := out.Paths[p]; !ok {
						t.Errorf("%s missing; have %v", p, mapPathKeys(out.Paths))
					}
				}
			}
			for _, p := range tc.once {
				if _, ok := out.Paths[p]; !ok {
					t.Errorf("%s missing; have %v", p, mapPathKeys(out.Paths))
				}
			}
			for _, p := range tc.absent {
				if _, ok := out.Paths[p]; ok {
					t.Errorf("%s documented: the call is not served there", p)
				}
			}

			// Every operation has its own id.
			seen := map[string]string{}
			for path, item := range out.Paths {
				for _, op := range []*intspec.Operation{item.Get, item.Post, item.Put, item.Delete, item.Patch} {
					if op == nil || op.OperationID == "" {
						continue
					}
					if other, dup := seen[op.OperationID]; dup {
						t.Errorf("operationId %q is on %s and %s", op.OperationID, other, path)
					}
					seen[op.OperationID] = path
				}
			}
		})
	}

	out := loadTestdata(t, "copied_group_if_fiber", spec.DefaultFiberConfig())
	// A path registered with two verbs is documented with both at each prefix.
	for _, p := range []string{"/devices", "/{BasePath}/devices"} {
		item := out.Paths[p]
		if item.Get == nil || item.Post == nil {
			t.Errorf("%s: GET %v, POST %v; both are registered", p, item.Get != nil, item.Post != nil)
		}
	}

	// The prefix that is set at run time is a parameter of the paths under it,
	// and only of those.
	has := func(path string) bool {
		for _, p := range out.Paths[path].Get.Parameters {
			if p.Ref != "" || p.Name == "BasePath" {
				return true
			}
		}
		return false
	}
	if !has("/{BasePath}/direct") {
		t.Error("the placeholder prefix is not declared as a parameter")
	}
	for _, p := range out.Paths["/direct"].Get.Parameters {
		if p.Name == "BasePath" || p.Ref != "" {
			t.Errorf("the unprefixed path declares the prefix parameter: %+v", p)
		}
	}
}

// TestTestdata_CopiedGroupIf_Literal pins what is not folded: a replacement
// under `if true` is still documented with the copy, as a group written under
// the same condition always was. Flip this when literal conditions are folded.
func TestTestdata_CopiedGroupIf_Literal(t *testing.T) {
	out := loadTestdata(t, "copied_group_if_gin", spec.DefaultGinConfig())
	for _, p := range []string{"/pub/taken/tx", "/pub/tx"} {
		if _, ok := out.Paths[p]; !ok {
			t.Errorf("%s missing; have %v", p, mapPathKeys(out.Paths))
		}
	}
}

// TestTestdata_CopiedGroupGuard locks in the guard of each path of a copied and
// replaced router (#1199). The unprefixed path is served by the router the copy
// stands for, so it has that router's middleware, also for a helper handed the
// variable, where the registration is not written below the router's call. A
// copy is not guarded by what only the replacement was given.
func TestTestdata_CopiedGroupGuard(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  func() *spec.APISpecConfig
	}{
		{"gin", spec.DefaultGinConfig},
		{"fiber", spec.DefaultFiberConfig},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := loadTestdata(t, "copied_group_guard_"+tc.name, tc.cfg())
			guarded := map[string]bool{
				"/direct": true, "/base/direct": true, "/helped": true, "/base/helped": true,
				"/pub/x": false, "/pub/open-helped": false,
				"/pub/priv/x": true, "/pub/priv/open-helped": true,
			}
			for path, want := range guarded {
				item, ok := out.Paths[path]
				if !ok || item.Get == nil {
					t.Errorf("%s missing; have %v", path, mapPathKeys(out.Paths))
					continue
				}
				if got := item.Get.Security != nil && len(*item.Get.Security) > 0; got != want {
					t.Errorf("GET %s: guarded = %v, want %v", path, got, want)
				}
			}
		})
	}
}

// TestTestdata_CopiedGroupCut locks in where a copy gets no second path (#1199):
// the router it copies must have exactly one write, the call that made it. A
// later plain write (stale), a slot of a call's several results (slot) and a
// copy of an unguarded router beside a replacement (unrelated) keep the paths
// they had, and what a copy is given is only what its own router carries.
func TestTestdata_CopiedGroupCut(t *testing.T) {
	out := loadTestdata(t, "copied_group_cut_gin", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	// guarded[path] is whether GET path is documented with a guard.
	guarded := map[string]bool{
		"/new/x1": false, "/new/h1": false, // stale: the later write is not the group
		"/repl/x2": false, "/repl/h2": false, // slot: which result is not known
		"/x3": true, "/h3": true, "/priv/x3": true, "/priv/h3": true,
		"/x4": true, "/h4": true, "/base/x4": false, "/base/h4": false,
		"/root/x5": true, "/root/h5": true, "/root/priv/x5": true, "/root/priv/h5": true,
	}
	for path, want := range guarded {
		item, ok := out.Paths[path]
		if !ok || item.Get == nil {
			t.Errorf("%s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if got := item.Get.Security != nil && len(*item.Get.Security) > 0; got != want {
			t.Errorf("GET %s: guarded = %v, want %v", path, got, want)
		}
	}
	// Not invented: the old group and the first result.
	for _, p := range []string{"/old/x1", "/old/h1", "/first/x2", "/first/h2", "/second/x2"} {
		if _, ok := out.Paths[p]; ok {
			t.Errorf("%s documented: the router is not what the copy holds", p)
		}
	}
}
