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
	"encoding/json"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// A generic helper that calls another generic function with its own type
// parameter — `body[T]` calling `dec[T]` — passes on what it was given. The
// inner call is written `dec[T=T]`, and the route that entered the helper bound
// `T=Item`; reading the inner call's own binding alone hid the one it stood for,
// so nothing behind the call reached the route (issue #1150).
//
// The twins matter as much as the forwards: `body[Item]` and `body[User]` go
// through one helper and each keeps its own type.
func TestTestdata_GenericForward(t *testing.T) {
	out := loadTestdata(t, "generic_forward", intspec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	const ns = "#/components/schemas/github_com_ehabterra_apispec_testdata_generic_forward_"
	ref := func(name string) string { return `{"$ref":"` + ns + name + `"}` }
	item := ref("Item")

	body := func(path string) string {
		t.Helper()
		op := opFor(pathItem(t, out, path), "POST")
		if op == nil || op.RequestBody == nil {
			t.Errorf("POST %s: no request body", path)
			return ""
		}
		b, _ := json.Marshal(op.RequestBody.Content["application/json"].Schema)
		return string(b)
	}

	for _, tc := range []struct{ path, want string }{
		{"/direct", item}, // the shape that always worked
		{"/helper", item},
		{"/renamed", item},      // outer parameter named differently from the inner one
		{"/twohops", item},      // body -> body -> dec
		{"/threehops", item},    // bodyU -> body -> dec, names alternating
		{"/twin1", item},        // the same helper at two types...
		{"/twin2", ref("User")}, // ...which must not mix
		{"/list", `{"type":"array","items":` + item + `}`},
		{"/ptr", item},
		{"/map", `{"type":"object","additionalProperties":` + item + `}`},
		{"/page", ref("Page_Item")},
		{"/swapped", ref("Pair_User-Item")},   // swapped[Item, User] calls decPair[B, A]
		{"/rec", item},                        // rec -> recB -> rec -> dec
		{"/crosswise", ref("Pair_User-Item")}, // outerAB[Item, User] calls innerAB[User, Item], same names
		{"/shadow", ref("User")},              // a parameter named like a real type of the package
		{"/realt", ref("T")},                  // and a real type named like the parameters
		{"/shared1", item},                    // one middle helper, three entries, two types
		{"/shared2", ref("User")},
		{"/shared3", ref("User")},
		{"/crosspkg", item}, // the helper and what it calls live in another package
		{"/libdirect", ref("User")},
	} {
		if got := body(tc.path); got != tc.want {
			t.Errorf("POST %s body = %s, want %s", tc.path, got, tc.want)
		}
	}

	// A parameter read through the helper is documented like the direct one.
	for _, path := range []string{"/direct", "/helper"} {
		op := opFor(pathItem(t, out, path), "GET")
		if op == nil || findParam(op, map[string]string{"/direct": "direct", "/helper": "page"}[path]) == nil {
			t.Errorf("GET %s lacks its query parameter", path)
		}
	}

	// No operation may document a type parameter's own name as a schema.
	for name := range out.Components.Schemas {
		for _, bad := range []string{"_U", "_V", "_W", "_X", "_Y"} {
			if strings.HasSuffix(name, bad) {
				t.Errorf("component %s names a type parameter", name)
			}
		}
	}
}

// The same forwarding through echo v5's generic accessor: the parameter's type
// is the one the route's handler asked the helper for, however many helpers sit
// between, and a second route through the same helper keeps its own.
func TestTestdata_GenericForwardEcho(t *testing.T) {
	out := loadTestdata(t, "generic_forward_echo", intspec.DefaultEchoConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for _, tc := range []struct{ path, param, typ string }{
		{"/direct/{n}", "n", "integer"},
		{"/int/{n}", "n", "integer"},
		{"/bool/{flag}", "flag", "boolean"},
		{"/pair/{a}/{b}", "a", "boolean"}, // swapped[int, bool] reads pair[bool, int]
		{"/pair/{a}/{b}", "b", "integer"},
	} {
		op := opFor(pathItem(t, out, tc.path), "GET")
		p := findParam(op, tc.param)
		if p == nil || p.Schema == nil {
			t.Errorf("GET %s lacks %q", tc.path, tc.param)
			continue
		}
		if p.Schema.Type != tc.typ {
			t.Errorf("GET %s %s: type %q, want %q", tc.path, tc.param, p.Schema.Type, tc.typ)
		}
	}
}
