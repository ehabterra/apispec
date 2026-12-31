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
//   - a list that holds ordinary middleware is open and reports nothing, so
//     --strict does not start failing on code it passed before;
//   - a list that holds a guard is guarded, wherever it was made: in the
//     function, by a call, in a field, a package variable or a parameter (#1044);
//   - a list that holds a guard on some runs is reported, or guarded, as a `Use`
//     under a condition is.
type listOutcome int

const (
	listQuiet    listOutcome = iota // open, nothing reported
	listGuarded                     // documented with bearerAuth
	listReported                    // open, reported at its Use
)

func listExpectations() map[string]listOutcome {
	want := map[string]listOutcome{}
	for _, shape := range []string{"literal", "var", "make0", "makeN", "several", "spreadapp", "returned", "field", "pkgvar", "param"} {
		want[shape+"-ord"], want[shape+"-ordc"] = listQuiet, listQuiet
		want[shape+"-auth"], want[shape+"-authc"] = listGuarded, listReported
	}
	for _, shape := range []string{"make0", "makeN", "pkgvar", "param"} {
		want[shape+"-authc"] = listGuarded
	}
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
	for p, want := range map[string]string{"/plain": "", "/any": "", "/guarded": "bearerAuth", "/spreading": "", "/ranging": ""} {
		if got := run.security(t, p); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
	if all := slices.Concat(run.reported, run.unread, run.covered); len(all) != 0 || len(run.strict) != 0 {
		t.Errorf("router plumbing is reported: %v, strict %v", all, run.strict)
	}
	mod := f.run(t, spec.SecurityMapping{PkgRegex: `^auth-plumbing-mw-chi`, Schemes: []spec.SecurityRequirement{{"bearerAuth": {}}}})
	// The mapping decides the functions a list holds; /plain is given none.
	for p, want := range map[string]string{"/plain": "", "/any": "bearerAuth", "/guarded": "bearerAuth", "/spreading": "bearerAuth", "/ranging": "bearerAuth"} {
		if got := mod.security(t, p); got != want {
			t.Errorf("%s under a module-wide mapping: %q, want %q", p, got, want)
		}
	}
}

// Middleware that comes from outside the function (a parameter, a field, a
// package variable, a call's result, or a part or copy of one) is read by the
// router model (#1044): a guard among it is documented, ordinary middleware says
// nothing, and --strict passes. A list that holds a guard on some runs is
// reported (#996). Under a package-only mapping, a variable whose value is still
// not known is reported as covered, and nothing of it is decided by the mapping.
func TestTestdata_AuthOutsideMiddleware(t *testing.T) {
	asAuth, asUnread := []string{"w-param-guard"}, []string{}
	guarded := []string{"w-fill", "w-index", "w-loop-guard", "w-map", "w-param-plus-guard", "w-reslice", "w-store"}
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
			for _, tag := range []string{"q-param", "q-field", "q-pkg", "q-call", "q-loop-param", "q-map-field", "q-shadow-param", "w-param-guard"} {
				if got := run.security(t, tc.path(tag)); got != "" {
					t.Errorf("%s: %q, want open", tag, got)
				}
			}
			for _, tag := range guarded {
				if got := run.security(t, tc.path(tag)); got != "bearerAuth" {
					t.Errorf("%s: %q, want bearerAuth", tag, got)
				}
			}
			if got := run.security(t, "/setup"); got != "" {
				t.Errorf("/setup: %q, want open", got)
			}
			mapped := f.run(t, f.pkgMapping(false))
			if got, want := tagsOf(mapped.covered), []string{"q-map-field", "q-map-field-ok"}; !slices.Equal(got, want) {
				t.Errorf("covered under a package-only mapping: %v, want %v", got, want)
			}
			for _, tag := range []string{"q-param", "q-param-copy", "q-field", "q-field-copy", "q-pkg", "q-call", "q-call-copy",
				"q-param-append", "q-std-plus-param", "q-loop-param", "q-index-param", "q-map-field", "q-map-pkg", "q-map-field-ok",
				"q-shadow-param", "q-reslice-param"} {
				if got := mapped.security(t, tc.path(tag)); got != "" {
					t.Errorf("%s: a package-only mapping decided it: %q", tag, got)
				}
			}
		})
	}
}
