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
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// reassignedCase is one route and the security it must be documented with.
type reassignedCase struct {
	path   string
	method string
	// bearer: the route is guarded. Otherwise it has no security of its own.
	bearer bool
}

// checkReassigned asserts the security of every route, in both directions: a
// guarded route that reads as open and an open route that reads as guarded
// are the same bug.
func checkReassigned(t *testing.T, out *spec.OpenAPISpec, cases []reassignedCase) {
	t.Helper()
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	for _, tc := range cases {
		item, ok := out.Paths[tc.path]
		if !ok {
			t.Errorf("%s %s missing; have %v", tc.method, tc.path, mapPathKeys(out.Paths))
			continue
		}
		op := opFor(item, tc.method)
		if op == nil {
			t.Errorf("%s %s: no such operation", tc.method, tc.path)
			continue
		}
		switch {
		case tc.bearer && !onlyBearer(op.Security):
			// The whole requirement, not "contains bearerAuth": `[{bearerAuth}, {}]`
			// says login is optional, which is the answer this fix refuses.
			t.Errorf("%s %s: want exactly [{bearerAuth: []}], got security=%v", tc.method, tc.path, op.Security)
		case !tc.bearer && op.Security != nil:
			t.Errorf("%s %s: want no security, got %v", tc.method, tc.path, *op.Security)
		}
	}
}

// onlyBearer reports whether reqs is exactly one requirement, bearerAuth with no
// scopes.
func onlyBearer(reqs *[]spec.SecurityRequirement) bool {
	if reqs == nil || len(*reqs) != 1 || len((*reqs)[0]) != 1 {
		return false
	}
	scopes, ok := (*reqs)[0]["bearerAuth"]
	return ok && len(scopes) == 0
}

// generateReassigned runs a fixture and returns its spec with the names of the
// middleware reported as auth that could not be mapped, and those reported
// quietly (verbose) because nothing shows them to be auth.
func generateReassigned(t *testing.T, name string, cfg *spec.APISpecConfig) (*spec.OpenAPISpec, []string, []string) {
	t.Helper()
	out, unresolved, quiet := generateReassignedRefs(t, name, cfg)
	var names, quietNames []string
	for _, r := range unresolved {
		names = append(names, r.String())
	}
	for _, r := range quiet {
		quietNames = append(quietNames, r.String())
	}
	return out, names, quietNames
}

// generateReassignedRefs is generateReassigned with the middleware itself, for
// a test that needs where each was read.
func generateReassignedRefs(t *testing.T, name string, cfg *spec.APISpecConfig) (*spec.OpenAPISpec, []intspec.MiddlewareRef, []intspec.MiddlewareRef) {
	t.Helper()
	g := NewGenerator(cfg)
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", name))
	if err != nil || out == nil || out.Paths == nil {
		t.Fatalf("GenerateFromDirectory(%s): %v", name, err)
	}
	// Every generated fixture gets the structural checks, so a test that reads
	// only some routes cannot miss a dangling ref or a placeholder.
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	return out, g.engine.GetUnresolvedSecurity(), g.engine.GetUnclassifiedMiddleware()
}

// TestTestdata_AuthReassignedMiddlewareGin locks in issue #977: a middleware
// variable was read at its LAST write in the function, so `mw := jwtAuth();
// r.GET("/a", mw, h); mw = rateLimit(); r.GET("/b", mw, h)` documented /a as
// open, and the reverse order documented an open route as guarded.
//
// A route is read at its own registration. Where the value cannot be settled
// (a branch with no else, a loop, an incoming parameter, an address handed
// out) the route gets no security of its own and the variable is reported, since
// choosing one value is a guess and `[{bearerAuth}, {}]` claims login is
// optional.
func TestTestdata_AuthReassignedMiddlewareGin(t *testing.T) {
	out, unresolvedRefs, quiet := generateReassignedRefs(t, "auth_reassigned_mw_gin", spec.DefaultGinConfig())
	quietNames := []string{}
	for _, r := range quiet {
		quietNames = append(quietNames, r.String())
	}

	checkReassigned(t, out, []reassignedCase{
		// Decided: both directions, in a function and in a method.
		{"/protected", "GET", true},
		{"/open", "GET", false},
		{"/open2", "GET", false},
		{"/late-protected", "GET", true},
		{"/m/protected", "GET", true},
		{"/m/open", "GET", false},
		// The same variable at Use and at Group.
		{"/use1/x", "GET", true},
		{"/use2/x", "GET", false},
		{"/grp1/x", "GET", true},
		{"/grp2/x", "GET", false},
		// An early return: /after never sees the write inside the branch.
		{"/in", "GET", true},
		{"/after", "GET", false},
		// An inner declaration is another variable.
		{"/outer", "GET", true},
		{"/inner", "GET", false},
		// `var mw T` written on one branch only: nil cannot serve.
		{"/declared", "GET", true},
		// Two values, one security.
		{"/same", "GET", true},
		// A plain function is a value (a gain over reading nothing).
		{"/plain", "GET", true},
		// Undecided: no security of its own.
		{"/u/if", "GET", false},
		{"/u/else", "GET", false},
		{"/u/loop", "GET", false},
		{"/u/param", "GET", false},
		{"/u/addr", "GET", false},
		// An incoming value is unknown: a package variable, a parameter, and a
		// parameter whose address is handed out. They are not "started nil".
		{"/u/global", "GET", false},
		{"/u/paramaddr", "GET", false},
		{"/u/paramread", "GET", false},
		{"/paramread-after", "GET", true},
		{"/global-set", "GET", true},
		// A goto: source order says nothing about what ran first.
		{"/u/goto", "GET", false},
		// A copy of a variable the facts cannot read.
		{"/u/copy", "GET", false},
		{"/u/cross", "GET", false},
		// Inside a function literal.
		{"/closure-jwt", "GET", true},
		{"/closure-open", "GET", false},
		// A literal's own parameter named like a package function, one named
		// like an unwritten function parameter, and the declaration's parameter
		// they shadow: open, since no mapping covers any of them.
		{"/lit-param-named", "GET", false},
		{"/shadowed-unwritten", "GET", false},
		{"/outer-unwritten", "GET", false},
		{"/inner-known", "GET", true},
		{"/outer-after", "GET", false},
		{"/lit-open", "GET", false},
		{"/lit-one-open", "GET", false},
		{"/both-open", "GET", false},
		{"/both-closure-jwt", "GET", false},
		{"/both-outer-jwt", "GET", true},
		{"/param-set-jwt", "GET", true},
		// Two non-auth middleware: nothing to document.
		{"/neg", "GET", false},
	})

	// An undecided variable that may hold auth is reported, so the missing
	// security is not silent: exactly these, once each (if, else, loop, param,
	// address, package variable, parameter address, goto, cross-package).
	// Exactly these, each once, where it is read: a decided variable reported,
	// or one reported twice, must not pass for an expected one.
	wantReported := map[string]string{
		"/u/if": "mw", "/u/else": "mw", "/u/loop": "mw", "/u/param": "mw", "/u/addr": "mw",
		"/u/global": "gmw", "/u/paramaddr": "mw", "/u/goto": "mw", "/u/cross": "mw",
		// A copy is what its source held where it was made: m2 is jwtAuth() or
		// rateLimit(), so it may guard (#996; it was listed quietly before).
		"/u/copy":    "m2",
		"/both-open": "mw", "/both-closure-jwt": "mw",
	}
	checkReported(t, "auth_reassigned_mw_gin", unresolvedRefs, wantReported)
	// One that holds nothing readable as auth is still listed, quietly: a
	// parameter's incoming value may be a guard.
	for _, name := range []string{".mw"} {
		found := false
		for _, r := range quietNames {
			found = found || strings.HasSuffix(r, name)
		}
		if !found {
			t.Errorf("undecided variable %q missing from the unclassified list: %v", name, quietNames)
		}
	}
}

// TestTestdata_AuthReassignedMiddlewareFrameworks is #977 for the other
// frameworks, each in the styles it registers middleware in. The undecided
// variable must also be reported, or the missing security is silent.
func TestTestdata_AuthReassignedMiddlewareFrameworks(t *testing.T) {
	cases := []struct {
		name  string
		cfg   func() *spec.APISpecConfig
		cases []reassignedCase
	}{
		{"auth_reassigned_mw_chi", spec.DefaultChiConfig, []reassignedCase{
			{"/protected", "GET", true},
			{"/open", "GET", false},
			{"/open2", "GET", false},
			{"/late-protected", "GET", true},
			{"/undecided", "GET", false},
		}},
		{"auth_reassigned_mw_echo", spec.DefaultEchoConfig, []reassignedCase{
			{"/protected", "GET", true},
			{"/open", "GET", false},
			{"/grp1/x", "GET", true},
			{"/grp2/x", "GET", false},
			{"/use1/x", "GET", true},
			{"/use2/x", "GET", false},
			{"/undecided", "GET", false},
			{"/closure-jwt", "GET", true},
			{"/closure-open", "GET", false},
		}},
		{"auth_reassigned_mw_fiber", spec.DefaultFiberConfig, []reassignedCase{
			{"/protected", "GET", true},
			{"/open", "GET", false},
			{"/grp1/x", "GET", true},
			{"/grp2/x", "GET", false},
			{"/use1/x", "GET", true},
			{"/use2/x", "GET", false},
			{"/undecided", "GET", false},
			{"/closure-jwt", "GET", true},
			{"/closure-open", "GET", false},
			{"/hook", "GET", false},
			{"/list", "GET", false},
		}},
		{"auth_reassigned_mw_mux", spec.DefaultMuxConfig, []reassignedCase{
			{"/use1/x", "GET", true},
			{"/use2/x", "GET", false},
			{"/undecided/x", "GET", false},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, unresolved, _ := generateReassigned(t, tc.name, tc.cfg())
			checkReassigned(t, out, tc.cases)
			if tc.name == "auth_reassigned_mw_fiber" {
				// A Route callback's routes lose the Route's prefix today, so the
				// route is found by its own segment; only its security is asserted.
				var extra []reassignedCase
				for suffix, bearer := range map[string]bool{"/route-jwt": true, "/route-open": false} {
					var found []string
					for path := range out.Paths {
						if strings.HasSuffix(path, suffix) {
							found = append(found, path)
							extra = append(extra, reassignedCase{path, "GET", bearer})
						}
					}
					if len(found) != 1 {
						t.Fatalf("want exactly one route ending in %s, got %v", suffix, found)
					}
				}
				checkReassigned(t, out, extra)
			}
			if len(unresolved) != 1 || !strings.HasSuffix(unresolved[0], ".mw3") && !strings.HasSuffix(unresolved[0], ".bm") && !strings.HasSuffix(unresolved[0], ".um") {
				t.Errorf("want the undecided variable reported once, got %v", unresolved)
			}
		})
	}
}

// A mapping the user writes for the variable itself decides it: the report's
// advice has to work, and an undecided variable is no exception (#977).
func TestTestdata_AuthReassignedMiddlewareMapping(t *testing.T) {
	cfg := spec.DefaultGinConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
		FunctionNameRegex: `^mw$`,
		Schemes:           []spec.SecurityRequirement{{"bearerAuth": {}}},
	})
	out, unresolved, _ := generateReassigned(t, "auth_reassigned_mw_gin", cfg)
	checkReassigned(t, out, []reassignedCase{
		{"/u/else", "GET", true},
		{"/u/loop", "GET", true},
		// Decided variables are not the user's concern: a value they read wins.
		{"/open", "GET", false},
		{"/protected", "GET", true},
	})
	for _, r := range unresolved {
		if strings.HasSuffix(r, ".mw") {
			t.Errorf("mapped variable still reported: %v", unresolved)
		}
	}
}

// A mapping that names only a package or receiver says nothing about which
// middleware an undecided variable holds. It must neither settle the variable
// nor silence its report, and a `public` one must never yield `security: []`
// for a route that may need a login. Only a mapping naming a function counts,
// and the package-only rule beside it does not join in.
func TestTestdata_AuthReassignedMiddlewarePackageMapping(t *testing.T) {
	pkg := `^auth-reassigned-mw-gin$`
	bearer := []spec.SecurityRequirement{{"bearerAuth": {}}}

	for _, tc := range []struct {
		name     string
		mappings []spec.SecurityMapping
		// settled: the variable is decided by the `^mw$` rule.
		settled bool
	}{
		{"package-only bearer", []spec.SecurityMapping{{PkgRegex: pkg, Schemes: bearer}}, false},
		{"package-only public", []spec.SecurityMapping{{PkgRegex: pkg, Public: true}}, false},
		{"name beside package-only public", []spec.SecurityMapping{
			{PkgRegex: pkg, Public: true},
			{FunctionNameRegex: `^mw$`, Schemes: bearer},
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := spec.DefaultGinConfig()
			cfg.SecurityMappings = append(cfg.SecurityMappings, tc.mappings...)
			out, unresolved, _ := generateReassigned(t, "auth_reassigned_mw_gin", cfg)
			for _, path := range []string{"/u/cross"} {
				op := opFor(out.Paths[path], "GET")
				if op == nil {
					t.Fatalf("GET %s missing", path)
				}
				switch {
				case tc.settled && !hasSecurityScheme(op.Security, "bearerAuth"):
					t.Errorf("GET %s: want bearerAuth from the ^mw$ rule, got %v", path, op.Security)
				case tc.settled && op.Security != nil && len(*op.Security) != 1:
					t.Errorf("GET %s: the package-only rule joined in: %v", path, *op.Security)
				case !tc.settled && op.Security != nil:
					t.Errorf("GET %s: a package-only mapping decided an undecided variable: %v", path, *op.Security)
				}
			}
			reported := 0
			for _, r := range unresolved {
				if strings.HasSuffix(r, ".mw") {
					reported++
				}
			}
			if tc.settled && reported != 0 {
				t.Errorf("settled variable still reported: %v", unresolved)
			}
			if !tc.settled && reported == 0 {
				t.Errorf("undecided variable no longer reported: %v", unresolved)
			}
		})
	}
}

// checkReported asserts the middleware reported as auth are exactly want: a
// variable name per route path, matched by the line the route is registered on
// (the report places a variable at its use). Each entry once, nothing extra.
func checkReported(t *testing.T, fixture string, got []intspec.MiddlewareRef, want map[string]string) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "testdata", fixture, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(src), "\n")
	var wantSites, gotSites []string
	for path, name := range want {
		line := 0
		for i, l := range lines {
			if strings.Contains(l, `"`+path+`"`) {
				line = i + 1
			}
		}
		if line == 0 {
			t.Fatalf("route %s not found in the fixture", path)
		}
		wantSites = append(wantSites, name+"@"+strconv.Itoa(line))
	}
	for _, r := range got {
		parts := strings.Split(r.Position, ":")
		if len(parts) < 3 {
			t.Fatalf("reported %v has no position", r)
		}
		gotSites = append(gotSites, r.FunctionName+"@"+parts[len(parts)-2])
	}
	sort.Strings(wantSites)
	sort.Strings(gotSites)
	if strings.Join(wantSites, ",") != strings.Join(gotSites, ",") {
		t.Errorf("reported variables\n got  %v\n want %v", gotSites, wantSites)
	}
}

// A parameter nothing writes keeps the mappings it had, a closure's own
// parameter and one that shadows it included: a mapping on the package gives
// all three the package's security.
func TestTestdata_AuthReassignedMiddlewareUnwrittenParams(t *testing.T) {
	cfg := spec.DefaultGinConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
		PkgRegex: `^auth-reassigned-mw-gin$`, Schemes: []spec.SecurityRequirement{{"bearerAuth": {}}},
	})
	out, _, _ := generateReassignedRefs(t, "auth_reassigned_mw_gin", cfg)
	for _, path := range []string{"/lit-param-named", "/shadowed-unwritten", "/outer-unwritten"} {
		if op := opFor(out.Paths[path], "GET"); op == nil || !onlyBearer(op.Security) {
			t.Errorf("GET %s: want the package mapping's bearerAuth, got %v", path, op)
		}
	}
}

// fiber's Use takes the path first. A variable holding it was read as a
// middleware, and one with more than one value was reported as a guard that
// could not be read, which fails --strict.
func TestTestdata_UsePathIsNotMiddleware(t *testing.T) {
	g := NewGenerator(spec.DefaultFiberConfig())
	if _, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "auth_reassigned_mw_fiber")); err != nil {
		t.Fatal(err)
	}
	if unread := g.engine.GetUnreadMiddleware(); len(unread) != 0 {
		t.Errorf("a path variable is reported as an unread middleware: %v", unread)
	}
}
