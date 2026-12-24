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
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"

	"github.com/ehabterra/apispec/spec"
)

// clauseCases are the routes of testdata/auth_middleware_clauses_gin. After a
// statement whose clause declares `mw` the name is the outer variable, so the
// route keeps its guard; inside it the name is the clause's own and nothing is
// known of it. A `=` range clause writes the outer variable instead.
var clauseCases = []reassignedCase{
	{"/rv-after", "GET", true}, {"/rv-in", "GET", false}, {"/ro-in", "GET", false}, {"/rl-guard", "GET", false}, {"/rl-keyed", "GET", false},
	{"/ri-after", "GET", true}, {"/ri-in", "GET", false},
	{"/rk-after", "GET", true},
	{"/rn-after", "GET", true},
	// Change detector: a closure in the range header writes the OUTER variable,
	// so after the loop it holds rateLimit() and the route should be undecided.
	// The range declaration's scope covers its header, so the closure's write is
	// taken for the range variable's and dropped, and the outer jwtAuth() is
	// read. Fixing it needs the header as a region of its own (#1007; it is visible
	// to neither the range variable nor the body); flip this when it is.
	{"/rh-after", "GET", true},
	{"/rc-after", "GET", true}, {"/rc-in", "GET", false},
	{"/re-after", "GET", false}, {"/re-in", "GET", false},
	{"/ts-after", "GET", true}, {"/ts-in", "GET", false},
	{"/sel-after", "GET", true}, {"/sel-in", "GET", false},
	{"/if-after", "GET", true}, {"/if-in", "GET", false},
}

// An element of a range is reported when the list written in the clause holds
// a guard (a mapping that names or covers it, or an auth signal). `/rl-guard`
// is `{rateLimit(), jwtAuth()}`; `/rv-in`, `/ri-in`, `/re-in`, `/re-after` and
// `/rc-in` are reported for the outer `jwtAuth()` they may also hold. `/ro-in`
// lists only rateLimit(), and a type switch binding or a received value shows
// nothing: those are listed quietly, like a copy.
var clauseReported = map[string]string{
	"/rv-in": "mw", "/ri-in": "mw", "/rc-in": "mw", "/rl-guard": "m", "/rl-keyed": "m",
	"/re-in": "mw", "/re-after": "mw",
}

// TestTestdata_AuthMiddlewareClauses locks in the clause forms of #993: a
// declaration in a range clause, type switch, select case or if initializer
// ends with the statement.
func TestTestdata_AuthMiddlewareClauses(t *testing.T) {
	out, unresolved, _ := generateReassignedRefs(t, "auth_middleware_clauses_gin", spec.DefaultGinConfig())
	checkReassigned(t, out, clauseCases)
	checkReported(t, "auth_middleware_clauses_gin", unresolved, clauseReported)
}

// A mapping that names only the package maps jwtAuth like the default config
// does, and must not decide a variable that holds a clause's element.
func TestTestdata_AuthMiddlewareClausesPackageMapping(t *testing.T) {
	for _, public := range []bool{false, true} {
		cfg := spec.DefaultGinConfig()
		m := spec.SecurityMapping{PkgRegex: `^auth-middleware-clauses-gin$`, Public: public}
		if !public {
			m.Schemes = []spec.SecurityRequirement{{"bearerAuth": {}}}
		}
		cfg.SecurityMappings = append(cfg.SecurityMappings, m)
		out, unresolved, _ := generateReassignedRefs(t, "auth_middleware_clauses_gin", cfg)
		for _, c := range clauseCases {
			op := opFor(out.Paths[c.path], "GET")
			if op == nil {
				t.Errorf("public=%v GET %s missing", public, c.path)
				continue
			}
			// The if initializer's own value is a known call, which a mapping on
			// its package decides: it is not an undecided variable.
			if !c.bearer && c.path != "/if-in" && op.Security != nil {
				t.Errorf("public=%v GET %s: a package-only mapping decided an undecided variable: %v", public, c.path, op.Security)
			}
		}
		if !public {
			for _, path := range []string{"/rv-after", "/ts-after", "/if-after", "/sel-after", "/rn-after"} {
				if op := opFor(out.Paths[path], "GET"); op == nil || !onlyBearer(op.Security) {
					t.Errorf("GET %s: want the outer variable's bearerAuth, got %v", path, op)
				}
			}
		}
		_ = unresolved
	}
}

// A middleware list that holds no guard is no authentication finding, so
// `--strict` (which fails on the unresolved ones) has nothing to say; the same
// loop over a list with a guard does.
func TestTestdata_AuthMiddlewareRangeListStrict(t *testing.T) {
	strict := func(fixture string) (int, []string) {
		g := NewGenerator(spec.DefaultGinConfig())
		out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", fixture))
		if err != nil || out == nil {
			t.Fatal(err)
		}
		// The routes must be there, or "nothing reported" proves nothing.
		noDanglingRefs(t, out)
		noUnresolvedPlaceholders(t, out)
		if fixture == "auth_middleware_rangelist_gin" {
			for _, path := range []string{"/written", "/held"} {
				if opFor(out.Paths[path], "GET") == nil {
					t.Fatalf("GET %s missing from %s", path, fixture)
				}
			}
		}
		var names []string
		for _, r := range g.engine.GetUnresolvedSecurity() {
			names = append(names, r.FunctionName)
		}
		return len(g.engine.StrictFindings([]engine.StrictCategory{engine.StrictSecurity})), names
	}
	// `written` holds no guard and is quiet. `held` ranges over a list its
	// parameter brings, which says nothing: it could not be read, and is
	// reported as such instead of as authentication (#996).
	if n, got := strict("auth_middleware_rangelist_gin"); n != 1 || len(got) != 0 {
		t.Errorf("want only the unread list reported, none as auth: strict findings %d, variables %v", n, got)
	}
	if n, got := strict("auth_middleware_clauses_gin"); n == 0 || !slices.Contains(got, "m") {
		t.Errorf("a list holding jwtAuth is not reported: strict findings %d, variables %v", n, got)
	}
}
