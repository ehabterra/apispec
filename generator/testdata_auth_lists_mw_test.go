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

// The ways code really builds a middleware list and ranges over it into Use,
// each with ordinary middleware (ord), middleware that guards (auth), and each
// added on one path only (ordc, authc) (#996). The rule for every one of them:
//
//   - a list that can be read and holds ordinary middleware is open and reports
//     nothing, so --strict does not start failing on code it passed before;
//   - a list that holds a guard is guarded, or reported (it may guard);
//   - a list made in the function that cannot be read (stored into) is
//     reported; one that comes from outside it (returned by a call, a field, a
//     package variable, a parameter) was never read, and is quiet (#1044).
//
// A list SPREAD into Use is not read at all (#797): see auth_spread_mw.
type listOutcome int

const (
	listQuiet    listOutcome = iota // open, nothing reported
	listGuarded                     // documented with bearerAuth
	listReported                    // open, reported at its Use
)

func listExpectations() map[string]listOutcome {
	want := map[string]listOutcome{}
	for _, shape := range []string{"literal", "var", "make0", "several", "spreadapp"} {
		want[shape+"-ord"], want[shape+"-ordc"] = listQuiet, listQuiet
		want[shape+"-auth"], want[shape+"-authc"] = listGuarded, listReported
	}
	// A list made in the function that cannot be read is reported whatever it
	// holds: stored into in place.
	for _, v := range []string{"ord", "ordc", "auth", "authc"} {
		want["makeN-"+v] = listReported
	}
	// One that comes from outside (returned by a call, a field, a package
	// variable, a parameter) was never read: quiet, and #1044. A guard appended
	// to a parameter's list is visible, and reported.
	for _, shape := range []string{"returned", "field", "pkgvar", "param"} {
		for _, v := range []string{"ord", "ordc", "auth", "authc"} {
			want[shape+"-"+v] = listQuiet
		}
	}
	want["param-authc"] = listReported
	for _, e := range []string{"empty-var", "empty-lit", "empty-make"} {
		want[e] = listQuiet
	}
	return want
}

func TestTestdata_AuthListsMiddleware(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  func() *spec.APISpecConfig
		path func(tag string) string
	}{
		{"auth_lists_mw_gin", spec.DefaultGinConfig, func(tag string) string { return "/" + tag + "/x" }},
		{"auth_lists_mw_chi", spec.DefaultChiConfig, func(tag string) string { return "/" + tag }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := copiedFixture{name: tc.name, cfg: tc.cfg}.run(t)
			reported := slices.Concat(run.reported, run.unread, run.covered)
			for tag, want := range listExpectations() {
				got := run.security(t, tc.path(tag))
				at := slices.ContainsFunc(reported, func(r string) bool { return strings.HasSuffix(r, "@@"+tag) })
				if sib := run.security(t, "/"+tag+"-sib"); sib != "" {
					t.Errorf("%s: its open sibling documents %q", tag, sib)
				}
				switch want {
				case listQuiet:
					if got != "" || at {
						t.Errorf("%s: security %q, reported %v; want open and silent", tag, got, at)
					}
				case listGuarded:
					if got != "bearerAuth" || at {
						t.Errorf("%s: security %q, reported %v; want guarded", tag, got, at)
					}
				case listReported:
					if got != "" || !at {
						t.Errorf("%s: security %q, reported %v; want open and reported", tag, got, at)
					}
				}
			}
			// --strict fails only for the lists that may guard, never for ordinary ones.
			for _, r := range reported {
				tag := r[strings.LastIndex(r, "@@")+2:]
				if o, ok := listExpectations()[tag]; !ok || o != listReported {
					t.Errorf("%s is reported but is not a list that may guard", r)
				}
			}
		})
	}
}

// A project's own Router over chi takes variadic handlers, splits them into
// middleware and a handler, and registers them with With(middlewares...). The
// list is returned by a method that builds it with append from the caller's
// arguments: router plumbing, not authentication, so nothing is reported and
// --strict passes. With a mapping that names the module's packages, the routes
// are documented as they are without the list being read (a function of a mapped
// package is decided by it, as ever).
func TestTestdata_AuthPlumbingMiddleware(t *testing.T) {
	f := copiedFixture{name: "auth_plumbing_mw_chi", cfg: spec.DefaultChiConfig}
	run := f.run(t)
	for _, p := range []string{"/plain", "/any", "/guarded", "/spreading", "/ranging"} {
		if got := run.security(t, p); got != "" {
			t.Errorf("%s: %q, want open", p, got)
		}
	}
	if all := slices.Concat(run.reported, run.unread, run.covered); len(all) != 0 || len(run.strict) != 0 {
		t.Errorf("router plumbing is reported: %v, strict %v", all, run.strict)
	}
	mod := f.run(t, spec.SecurityMapping{PkgRegex: `^auth-plumbing-mw-chi`, Schemes: []spec.SecurityRequirement{{"bearerAuth": {}}}})
	// The called methods are decided by the mapping, as on main; the ranged
	// list is not read, and is open as on main, reported as covered.
	for p, want := range map[string]string{"/plain": "bearerAuth", "/any": "bearerAuth", "/guarded": "bearerAuth", "/spreading": "bearerAuth", "/ranging": ""} {
		if got := mod.security(t, p); got != want {
			t.Errorf("%s under a module-wide mapping: %q, want %q as on main", p, got, want)
		}
	}
}

// Middleware that comes from outside the function (a parameter, a field, a
// package variable, a call's result, or a part or copy of one) was never read,
// so it stays quiet on the default config, and --strict passes; #1044 is what
// would read it. A package-only mapping matching the variable still reports it
// as covered. The same shapes made in the function, and a guard beside a value
// from outside, are reported (#996).
func TestTestdata_AuthOutsideMiddleware(t *testing.T) {
	asAuth := []string{"w-param-guard", "w-loop-guard", "w-param-plus-guard"}
	asUnread := []string{"w-store", "w-fill", "w-index", "w-map", "w-reslice", "w-cycle"}
	for _, tc := range []struct {
		name string
		cfg  func() *spec.APISpecConfig
		path func(tag string) string
	}{
		{"auth_outside_mw_gin", spec.DefaultGinConfig, func(tag string) string { return "/" + tag + "/x" }},
		{"auth_outside_mw_chi", spec.DefaultChiConfig, func(tag string) string { return "/" + tag }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := copiedFixture{name: tc.name, cfg: tc.cfg}
			run := f.run(t)
			tagsOf := func(sites []string) []string {
				var tags []string
				for _, s := range sites {
					tags = append(tags, s[strings.LastIndex(s, "@@")+2:])
				}
				slices.Sort(tags)
				return tags
			}
			wantAuth, wantUnread := slices.Clone(asAuth), slices.Clone(asUnread)
			slices.Sort(wantAuth)
			slices.Sort(wantUnread)
			if got := tagsOf(run.reported); !slices.Equal(got, wantAuth) {
				t.Errorf("reported as auth: %v, want %v", got, wantAuth)
			}
			if got := tagsOf(run.unread); !slices.Equal(got, wantUnread) {
				t.Errorf("reported as unread: %v, want %v", got, wantUnread)
			}
			if len(run.covered) != 0 {
				t.Errorf("covered on the default config: %v", run.covered)
			}
			for _, tag := range []string{"q-param", "q-field", "q-pkg", "q-call", "q-loop-param", "q-map-field", "q-shadow-param", "w-store"} {
				if got := run.security(t, tc.path(tag)); got != "" {
					t.Errorf("%s: %q, want open", tag, got)
				}
			}
			if got := run.security(t, "/setup"); got != "" {
				t.Errorf("/setup: %q, want open", got)
			}
			// Under a package-only mapping, every variable from outside is
			// covered, and nothing of it is decided by the mapping.
			mapped := f.run(t, f.pkgMapping(false))
			covered := tagsOf(mapped.covered)
			for _, tag := range []string{"q-param", "q-param-copy", "q-field", "q-field-copy", "q-pkg", "q-call", "q-call-copy",
				"q-param-append", "q-std-plus-param", "q-loop-param", "q-index-param", "q-map-field", "q-map-pkg", "q-map-field-ok",
				"q-shadow-param", "q-reslice-param"} {
				if !slices.Contains(covered, tag) {
					t.Errorf("%s is not reported as covered under a package-only mapping; covered %v", tag, covered)
				}
				if got := mapped.security(t, tc.path(tag)); got != "" {
					t.Errorf("%s: a package-only mapping decided it: %q", tag, got)
				}
			}
		})
	}
}
