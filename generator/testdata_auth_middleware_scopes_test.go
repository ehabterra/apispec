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
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_AuthMiddlewareScopes locks in #993: which variable a name stands
// for where a route is registered.
//
//   - a parameter named like a package function is not that function;
//   - a method's `var mw = jwtAuth()` is a write like a function's, so a
//     conditional write after it leaves the variable undecided, and reported;
//   - writes to a same-named variable of an inner block are not the outer one's;
//   - a write whose value cannot be read leaves the variable undecided, and a
//     mapping that only names a package must not decide it.
func TestTestdata_AuthMiddlewareScopes(t *testing.T) {
	out, unresolved, _ := generateReassignedRefs(t, "auth_middleware_scopes_gin", spec.DefaultGinConfig())
	checkReassigned(t, out, []reassignedCase{
		{"/ref", "GET", true},
		{"/func-var", "GET", false},
		{"/method-var", "GET", false},
		{"/method-single", "GET", true},
		{"/shadow", "GET", true},
		// A parameter copied is used as the parameter is (#996).
		{"/param", "GET", false},
		// A copy is what it was made of: jwtAuth() here, where it was copied.
		// The write after it is not part of it.
		{"/copy", "GET", true},
		{"/copy-after", "GET", false},
		{"/same-alternatives", "GET", true},
		{"/var-unset-shadow", "GET", true},
		{"/method-var-unset-shadow", "GET", true},
		{"/range-outer", "GET", true},
		{"/param-direct", "GET", false},
		{"/inner-var", "GET", false},
		{"/inner-var-outer", "GET", true},
		{"/range-inner", "GET", false},
		{"/literal", "GET", false},
	})
	// The two with a guard among their values are reported as auth, and so is the
	// range element, which a list of guards may hold; the copied parameter holds
	// nothing readable as auth, so it is listed quietly instead.
	checkReported(t, "auth_middleware_scopes_gin", unresolved, map[string]string{
		"/func-var": "mw", "/method-var": "mw", "/range-inner": "mw", "/inner-var": "mw",
	})
}

// A mapping that names only the package must not decide a variable whose value
// cannot be read, `public: true` included: that would document a route that may
// need a login as open. A copy is not such a variable: it is read, and what it
// holds is mapped as its twin is (#996).
func TestTestdata_AuthMiddlewareScopesPackageMapping(t *testing.T) {
	for _, public := range []bool{false, true} {
		cfg := spec.DefaultGinConfig()
		m := spec.SecurityMapping{PkgRegex: `^auth-middleware-scopes-gin$`, Public: public}
		if !public {
			m.Schemes = []spec.SecurityRequirement{{"bearerAuth": {}}}
		}
		cfg.SecurityMappings = append(cfg.SecurityMappings, m)
		out, _, _ := generateReassignedRefs(t, "auth_middleware_scopes_gin", cfg)
		for _, path := range []string{"/range-inner"} {
			if op := opFor(out.Paths[path], "GET"); op == nil || op.Security != nil {
				t.Errorf("public=%v GET %s: a package-only mapping decided an unreadable variable: %v", public, path, op)
			}
		}
		// The copy holds jwtAuth() and the copied parameter is used as the
		// parameter is: each documents what its uncopied twin does.
		for _, pair := range [][2]string{{"/copy", "/ref"}, {"/param", "/param-direct"}} {
			got, want := opFor(out.Paths[pair[0]], "GET"), opFor(out.Paths[pair[1]], "GET")
			if got == nil || want == nil || !reflect.DeepEqual(got.Security, want.Security) {
				t.Errorf("public=%v GET %s: %v, but its twin %s has %v", public, pair[0], got.Security, pair[1], want.Security)
			}
		}
	}
}

// Two middleware documenting the same alternatives in a different order agree:
// `A OR B` and `B OR A` are one answer, so the variable keeps it.
func TestTestdata_AuthMiddlewareScopesAlternativesOrder(t *testing.T) {
	cfg := spec.DefaultGinConfig()
	cfg.SecurityMappings = append([]spec.SecurityMapping{
		{FunctionNameRegex: `^jwtAuth$`, SchemesAnyOf: [][]spec.SecurityRequirement{{{"bearerAuth": {}}}, {{"apiKeyAuth": {}}}}},
		{FunctionNameRegex: `^jwtAuth2$`, SchemesAnyOf: [][]spec.SecurityRequirement{{{"apiKeyAuth": {}}}, {{"bearerAuth": {}}}}},
	}, cfg.SecurityMappings...)
	out, unresolved, _ := generateReassignedRefs(t, "auth_middleware_scopes_gin", cfg)
	op := opFor(out.Paths["/same-alternatives"], "GET")
	if op == nil || op.Security == nil || len(*op.Security) != 2 {
		t.Fatalf("GET /same-alternatives: want bearerAuth OR apiKeyAuth, got %v", op)
	}
	// Exactly those two, each with no scopes, whatever the order: not
	// `bearerAuth OR {}`, which would allow anonymous access.
	var names []string
	for _, req := range *op.Security {
		if len(req) != 1 {
			t.Fatalf("GET /same-alternatives: want one scheme per alternative, got %v", *op.Security)
		}
		for name, scopes := range req {
			if len(scopes) != 0 {
				t.Errorf("GET /same-alternatives: %s has scopes %v", name, scopes)
			}
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "apiKeyAuth,bearerAuth" {
		t.Errorf("GET /same-alternatives: alternatives %v, want apiKeyAuth and bearerAuth", names)
	}
	// Its two values agree, so it is not among those reported.
	checkReported(t, "auth_middleware_scopes_gin", unresolved, map[string]string{
		"/func-var": "mw", "/method-var": "mw", "/range-inner": "mw", "/inner-var": "mw",
	})
}

// A func literal in a variable is a known value, written in this package, so a
// mapping on the package applies to it as it did to the same literal passed
// directly.
func TestTestdata_AuthMiddlewareScopesLiteralKeepsPackageMapping(t *testing.T) {
	cfg := spec.DefaultGinConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
		PkgRegex: `^auth-middleware-scopes-gin$`, Schemes: []spec.SecurityRequirement{{"bearerAuth": {}}},
	})
	out, _, _ := generateReassignedRefs(t, "auth_middleware_scopes_gin", cfg)
	if op := opFor(out.Paths["/literal"], "GET"); op == nil || !onlyBearer(op.Security) {
		t.Errorf("GET /literal: want the package mapping's bearerAuth, got %v", op)
	}
}
