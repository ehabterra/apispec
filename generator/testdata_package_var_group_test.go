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

// packageVarGroupCase is one framework's copy of issue #582's shape: a group
// held in a package-level var, assigned by a setup function main calls, and
// registered on from another file of its package and from another package.
type packageVarGroupCase struct {
	fixture, verb string
	cfg           func() *spec.APISpecConfig
	// extra lists prefixed routes beyond the shared /api/same and /api/cross;
	// absent, paths beyond the shared unprefixed ones that must not appear.
	extra, absent []string
}

// TestTestdata_PackageVarGroup covers issue #582 on every framework with a
// group: a route registered on a package-level var keeps the prefix of the one
// group ever stored in it, wherever the registering function is — and a var
// holding two different groups gets neither, since the tree cannot tell which
// one a registration sees (golden rule #7).
func TestTestdata_PackageVarGroup(t *testing.T) {
	cases := []packageVarGroupCase{
		{fixture: "package_var_group", verb: "GET", cfg: spec.DefaultGinConfig, extra: []string{
			"/api/inline", "/api/method", "/api/helped", "/api/helped-local", "/api/forwarded", "/loc/forwarded",
			"/v1/ret/direct", "/v1/ret/forwarded", "/v1/ret/local-ret",
			"/api/at", "/api/at-local", "/api/identity", "/api/identity-local",
			"/api/n1", "/api/n2", "/api/di-lit", "/api/di-ok", "/v1/ret/rp1", "/v1/ret/rp2",
		}, absent: []string{
			"/forwarded", "/loc/api/forwarded", "/api/loc/forwarded",
			"/direct", "/local-ret", "/ret/direct", "/ret/forwarded", "/ret/local-ret",
			"/at", "/at-local", "/identity", "/identity-local",
			"/with", "/di", "/di-lit", "/di-ok", "/n1", "/n2", "/rp1", "/rp2", "/ret/rp1", "/ret/rp2",
			"/api/rp1", "/api/rp2", "/api/recur",
		}},
		{fixture: "package_var_group_echo", verb: "GET", cfg: spec.DefaultEchoConfig, extra: []string{"/api/p2"}},
		{fixture: "package_var_group_fiber", verb: "GET", cfg: spec.DefaultFiberConfig, extra: []string{"/api/p2"}},
		// chi's prefix comes from Mount, of the var as an argument, and from the
		// router Route returns. Wired is mounted through an in-module wrapper
		// whose Mount argument is its parameter, as is a local beside it: each
		// keeps its own prefix, and neither takes the other's. Discarded is
		// passed to a helper that replaces its parameter before an external
		// call sees it: /secret stays bare, since the Mount of the helper's result
		// mounts another router.
		{fixture: "package_var_group_chi", verb: "GET", cfg: spec.DefaultChiConfig,
			extra:  []string{"/api/p2", "/v2/routed", "/wired/wired-same", "/wired/wired-cross", "/loc/x", "/secret"},
			absent: []string{"/wired-same", "/wired-cross", "/x", "/wired/x", "/loc/wired-same", "/loc/wired-cross", "/public/secret"},
		},
	}
	for _, c := range cases {
		t.Run(c.fixture, func(t *testing.T) {
			out := loadTestdata(t, c.fixture, c.cfg())
			noDanglingRefs(t, out)

			// Plugin registers the path and handler each call site passes, on
			// the group: one frame per call site beneath the group's producer.
			for _, path := range append([]string{"/api/same", "/api/cross", "/api/p1"}, c.extra...) {
				op := opFor(out.Paths[path], c.verb)
				if op == nil {
					t.Errorf("%s %s missing; have %v", c.verb, path, mapPathKeys(out.Paths))
					continue
				}
				// The handler still resolves under the group it moved to.
				if ref := responseSchemaRef(op, "200"); path != "/api/method" && !strings.HasSuffix(ref, "_Item") {
					t.Errorf("%s %s 200 = %q, want a $ref ending _Item", c.verb, path, ref)
				}
			}
			for _, path := range append([]string{"/same", "/cross", "/inline", "/helped", "/helped-local", "/routed", "/p1", "/p2"}, c.absent...) {
				if _, ok := out.Paths[path]; ok {
					t.Errorf("%s documented without its group's prefix", path)
				}
			}
			// A parameter read beneath the group but outside its call site.
			for path := range out.Paths {
				if strings.Contains(path, "{path}") || strings.Contains(path, "{p}") {
					t.Errorf("%s documented: a parameter-bound path was read outside its call site", path)
				}
			}

			// Two groups were stored in Ambig: no prefix, rather than either.
			if opFor(out.Paths["/ambig"], c.verb) == nil {
				t.Errorf("%s /ambig missing; have %v", c.verb, mapPathKeys(out.Paths))
			}
			for _, path := range []string{"/a/ambig", "/b/ambig"} {
				if _, ok := out.Paths[path]; ok {
					t.Errorf("%s documented: one of Ambig's two groups was guessed", path)
				}
			}
		})
	}
}

// TestTestdata_PackageVarGroupScopes pins what the package-var binding must not
// do on gin's copy: take a shadowing local for the package var, mix two
// packages' same-named vars, or move a call out of the invocation that binds
// its arguments.
func TestTestdata_PackageVarGroupScopes(t *testing.T) {
	out := loadTestdata(t, "package_var_group", spec.DefaultGinConfig())

	// admin declares its own API: its reads take admin's prefix, read bare or
	// across packages, and never server's.
	for _, path := range []string{"/admin/dash", "/admin/cross", "/local/shadow"} {
		if opFor(out.Paths[path], "GET") == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
	}
	for _, path := range []string{"/api/dash", "/dash", "/api/shadow", "/api/local/shadow", "/shadow"} {
		if _, ok := out.Paths[path]; ok {
			t.Errorf("%s documented: a package var binding reached a read it does not own", path)
		}
	}

	// Twice is assigned two groups in one function, Inited one in a function
	// after its declaration gave it another, and TupleInited the same after a
	// declaration giving it one result of a multi-value call. One assignment
	// link each is all the tree has — the earlier write and the initializer
	// leave none — so it is the count of assignment sites that keeps any of
	// them from being taken as the only value.
	for _, path := range []string{"/twice", "/inited", "/tuple-inited"} {
		if opFor(out.Paths[path], "GET") == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
	}
	for _, path := range []string{"/t1/twice", "/t2/twice", "/declared/inited", "/reassigned/inited", "/tuple-reassigned/tuple-inited", "/ts/tuple-inited", "/tf/tuple-inited"} {
		if _, ok := out.Paths[path]; ok {
			t.Errorf("%s documented: one of two values was guessed", path)
		}
	}

	// Paren is written twice, once through `(Paren) = …`: two sites, no
	// prefix. Second takes the second result of `_, server.Second = pair()`,
	// made in another package: /second, never pair's first group.
	for _, path := range []string{"/paren", "/second/second-route"} {
		if opFor(out.Paths[path], "GET") == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
	}
	for _, path := range []string{"/pa/paren", "/pb/paren", "/first/second-route", "/second-route"} {
		if _, ok := out.Paths[path]; ok {
			t.Errorf("%s documented: a package var's write site or result index was misread", path)
		}
	}

	// A group held in a field of a local is not server.API, through the helper
	// that registers on its parameter or the one that returns it: never /api.
	for _, path := range []string{"/api/at-field", "/api/field"} {
		if _, ok := out.Paths[path]; ok {
			t.Errorf("%s documented: a field selector was taken for the package var", path)
		}
	}

	// The handlers a frame-reading registration passes are bound per call site
	// too: Plugin's two calls keep their own (OK's Item, listWidgets' array),
	// RegisterWith and RegisterDI's method value resolves to List.
	for path, want := range map[string]string{
		"/api/p1":   "application/json=#/components/schemas/github_com_ehabterra_apispec_testdata_package_var_group_server_Item",
		"/api/p2":   "application/json=[]#/components/schemas/github_com_ehabterra_apispec_testdata_package_var_group_routes_Widget",
		"/api/with": "application/json=[]#/components/schemas/github_com_ehabterra_apispec_testdata_package_var_group_routes_Widget",
		"/api/di":   "application/json=[]#/components/schemas/github_com_ehabterra_apispec_testdata_package_var_group_routes_Widget",
	} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if got := responseSchemaRef(op, "200"); got != want {
			t.Errorf("GET %s 200 = %q, want %q", path, got, want)
		}
	}

	// Recur reaches its registration through a call to itself: the chain of
	// call sites binding its path never ends, so the call keeps its invocation
	// and no prefix rather than a path no call site gave it.
	if opFor(out.Paths["/recur"], "GET") == nil {
		t.Errorf("GET /recur missing; have %v", mapPathKeys(out.Paths))
	}
}
