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
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// A middleware variable written from another (`cp := src`) is what that one held
// where the copy was made (#996). Before, a copy was a variable nothing could
// read: its route was open, and the report named it only under --verbose, so
// `--strict` passed. With a mapping that named only the package of the routes it
// had been guarded, so the same project turned open on upgrade.
//
// Every fixture puts each case in a function of its own with an open sibling
// route, and holds the same shapes in the styles its framework registers
// middleware in. The tests ask three things of each, in every mapping style:
//
//   - what resolves is exactly what its uncopied twin documents;
//   - what cannot be read is reported, at the line the variable is used, and
//     `--strict` fails on it;
//   - a route that a package-only mapping guarded is never left open without a
//     report, and such a mapping never decides what a variable holds.
type copiedFixture struct {
	name string
	cfg  func() *spec.APISpecConfig
	// guarded are the routes the default config documents with bearerAuth, open
	// every other route of the fixture. Together they are all of its routes, so
	// one that generation drops, or adds, fails.
	guarded, open []string
	// asIs are routes whose middleware is a field, a package variable or a
	// parameter used directly, or a copy of one: nothing reads what they hold,
	// as before this change, and a mapping on the package decides them (#1044).
	asIs []string
	// quiet are open routes that no mapping ever covered and nothing reports: a
	// plain local holding a logger, a route with no middleware at all.
	quiet []string
	// site maps a route registered through a Use to the line of that Use, which
	// a report names instead of the route's own.
	site map[string]string
	// reported, unread, covered are the variables each report names, as
	// name@site, under the default config (reported, unread) and with a mapping
	// naming only the fixture's package (covered).
	reported, unread, covered []string
	// twins are routes that must document the same as the one they copy.
	twins [][2]string
}

var copiedFixtures = []copiedFixture{
	{
		name: "auth_copied_mw_gin", cfg: spec.DefaultGinConfig,
		guarded: []string{"/direct", "/copy", "/copy2", "/copy-var", "/copy-typed", "/copy-paren", "/copy-conv", "/copy-conv-call",
			"/snap-guarded", "/swap-guarded", "/lit-copy", "/method-copy", "/same", "/grp/x", "/use/x", "/guse/all", "/guse-lit/all", "/plain-guarded", "/l-same/x", "/sp-auth/x", "/list-guarded/x", "/list-other"},
		open:     []string{"/list-guarded-sibling", "/list-open/x", "/list-open-sibling", "/name-source", "/name-copy", "/name-copy2", "/name-either", "/name-list/x", "/name-sibling", "/copies-open", "/copy-open", "/direct-sibling", "/field-copy", "/field-direct", "/grp-sibling", "/guse-lit-sibling", "/guse-open/all", "/guse-sibling", "/l-alias-sibling", "/l-alias/x", "/l-fill-sibling", "/l-fill/x", "/l-same-sibling", "/l-store-open-sibling", "/l-store-open/x", "/l-store-route", "/l-store-route-sibling", "/l-store-sibling", "/l-store/x", "/lit-sibling", "/method-sibling", "/open-open", "/param-copy", "/param-direct", "/param-sibling", "/pkgvar", "/pkgvar-copy", "/plain-open", "/range-lit", "/range-open", "/range-sibling", "/range-var", "/same-sibling", "/snap-open", "/snap-sibling", "/sp-app-sibling", "/sp-app/x", "/sp-auth-sibling", "/sp-maybe-sibling", "/sp-maybe/x", "/sp-std-sibling", "/sp-std/x", "/swap-open", "/u-branch", "/u-branch-sibling", "/u-break-sibling", "/u-break/x", "/u-called", "/u-called-sibling", "/u-changed", "/u-changed-sibling", "/u-cond-sibling", "/u-cond/x", "/u-cycle", "/u-cycle-sibling", "/u-held", "/u-held-sibling", "/u-index", "/u-index-sibling", "/u-map", "/use-sibling"},
		asIs:     []string{"/field-direct", "/field-copy", "/pkgvar", "/pkgvar-copy", "/param-direct", "/param-copy"},
		quiet:    []string{"/copies-open", "/open-open", "/plain-open", "/snap-open", "/sp-std/x", "/sp-app/x"},
		site:     map[string]string{"/list-open/x": "@list-open", "/name-list/x": "@name-list", "/l-store/x": "@l-store", "/l-store-open/x": "@l-store-open", "/l-fill/x": "@l-fill", "/l-alias/x": "@l-alias", "/sp-maybe/x": "@sp-maybe", "/u-cond/x": "@u-cond", "/u-break/x": "@u-break", "/guse-open/all": "@guse-open"},
		reported: []string{"cp@/u-branch", "m@/range-lit", "m@/range-var", "m@@u-break", "m@@u-cond", "m@/u-changed", "m@@sp-maybe"},
		unread:   []string{"a@/u-cycle", "m@/l-store-route", "m@@l-store", "m@@l-store-open", "m@@l-fill", "m@@l-alias", "ix@/u-index", "mv@/u-map"},
		covered:  []string{"a@/swap-open", "m@/range-open", "m@@guse-open", "oc@/copy-open", "m@@sp-app", "m@/u-called", "m@/u-held", "m@@list-open", "m@@name-list", "ce@/name-either", "cn@/name-copy", "cn2@/name-copy2", "named@/name-source"},
		twins: [][2]string{{"/copy", "/direct"}, {"/copy2", "/direct"}, {"/copy-var", "/direct"}, {"/copy-typed", "/direct"},
			{"/copy-paren", "/direct"}, {"/copy-conv", "/direct"}, {"/lit-copy", "/direct"}, {"/method-copy", "/direct"},
			{"/grp/x", "/direct"}, {"/use/x", "/direct"}, {"/copy-open", "/open-open"}, {"/param-copy", "/param-direct"},
			{"/field-copy", "/field-direct"}, {"/pkgvar-copy", "/pkgvar"}},
	},
	{
		name: "auth_copied_mw_chi", cfg: spec.DefaultChiConfig,
		guarded: []string{"/direct", "/copy", "/copy2", "/copy-var", "/copy-typed", "/snap-guarded", "/swap-guarded", "/lit-copy",
			"/same", "/group", "/route/x", "/mount/x", "/guse/all", "/l-same", "/sp-auth"},
		open:     []string{"/copies-open", "/copy-open", "/direct-sibling", "/field-copy", "/field-direct", "/group-sibling", "/guse-open/all", "/guse-sibling", "/l-alias", "/l-alias-sibling", "/l-fill", "/l-fill-sibling", "/l-same-sibling", "/l-store", "/l-store-open", "/l-store-open-sibling", "/l-store-route", "/l-store-route-sibling", "/l-store-sibling", "/lit-sibling", "/mount-sibling", "/open-open", "/param-copy", "/param-direct", "/param-sibling", "/pkgvar", "/pkgvar-copy", "/range-lit", "/range-open", "/range-sibling", "/range-var", "/route-sibling", "/same-sibling", "/snap-open", "/snap-sibling", "/sp-app", "/sp-app-sibling", "/sp-auth-sibling", "/sp-maybe", "/sp-maybe-sibling", "/sp-std", "/sp-std-sibling", "/swap-open", "/u-branch", "/u-branch-sibling", "/u-cond-sibling", "/u-cond/x", "/u-cycle", "/u-cycle-sibling", "/u-held", "/u-held-sibling", "/u-index", "/u-index-sibling"},
		asIs:     []string{"/field-direct", "/field-copy", "/pkgvar", "/pkgvar-copy", "/param-direct", "/param-copy"},
		quiet:    []string{"/copies-open", "/open-open", "/snap-open", "/sp-std", "/sp-app"},
		site:     map[string]string{"/l-store": "@l-store", "/l-store-open": "@l-store-open", "/l-fill": "@l-fill", "/l-alias": "@l-alias", "/sp-maybe": "@sp-maybe", "/u-cond/x": "@u-cond", "/guse-open/all": "@guse-open"},
		reported: []string{"cp@/u-branch", "m@/range-lit", "m@/range-var", "m@@u-cond", "m@@sp-maybe"},
		unread:   []string{"a@/u-cycle", "m@/l-store-route", "m@@l-store", "m@@l-store-open", "m@@l-fill", "m@@l-alias", "ix@/u-index"},
		covered:  []string{"a@/swap-open", "m@/range-open", "m@@guse-open", "oc@/copy-open", "m@@sp-std", "m@@sp-app", "m@/u-held"},
		twins: [][2]string{{"/copy", "/direct"}, {"/copy2", "/direct"}, {"/copy-var", "/direct"}, {"/copy-typed", "/direct"},
			{"/lit-copy", "/direct"}, {"/group", "/direct"}, {"/route/x", "/direct"}, {"/mount/x", "/direct"},
			{"/copy-open", "/open-open"}, {"/param-copy", "/param-direct"}, {"/field-copy", "/field-direct"}, {"/pkgvar-copy", "/pkgvar"}},
	},
	{
		name: "auth_copied_mw_echo", cfg: spec.DefaultEchoConfig,
		guarded: []string{"/direct", "/copy", "/copy2", "/copy-var", "/copy-typed", "/copy-conv", "/snap-guarded", "/swap-guarded",
			"/lit-copy", "/same", "/grp/x", "/use/x", "/guse/all"},
		open:     []string{"/copies-open", "/copy-open", "/direct-sibling", "/field-copy", "/field-direct", "/grp-sibling", "/guse-open/all", "/guse-sibling", "/lit-sibling", "/open-open", "/param-copy", "/param-direct", "/param-sibling", "/pkgvar", "/pkgvar-copy", "/range-lit", "/range-open", "/range-sibling", "/range-var", "/same-sibling", "/snap-open", "/snap-sibling", "/swap-open", "/u-branch", "/u-branch-sibling", "/u-cond-sibling", "/u-cond/x", "/u-cycle", "/u-cycle-sibling", "/u-held", "/u-held-sibling", "/u-index", "/u-index-sibling", "/use-sibling"},
		asIs:     []string{"/field-direct", "/field-copy", "/pkgvar", "/pkgvar-copy", "/param-direct", "/param-copy"},
		quiet:    []string{"/copies-open", "/open-open", "/snap-open"},
		site:     map[string]string{"/u-cond/x": "@u-cond", "/guse-open/all": "@guse-open"},
		reported: []string{"cp@/u-branch", "m@/range-lit", "m@/range-var", "m@@u-cond"},
		unread:   []string{"a@/u-cycle", "ix@/u-index"},
		covered:  []string{"a@/swap-open", "m@/range-open", "m@@guse-open", "oc@/copy-open", "m@/u-held"},
		twins: [][2]string{{"/copy", "/direct"}, {"/copy2", "/direct"}, {"/copy-var", "/direct"}, {"/copy-typed", "/direct"},
			{"/copy-conv", "/direct"}, {"/lit-copy", "/direct"}, {"/grp/x", "/direct"}, {"/use/x", "/direct"},
			{"/copy-open", "/open-open"}, {"/param-copy", "/param-direct"}, {"/field-copy", "/field-direct"}, {"/pkgvar-copy", "/pkgvar"}},
	},
	{
		name: "auth_copied_mw_fiber", cfg: spec.DefaultFiberConfig,
		guarded: []string{"/direct", "/copy", "/copy2", "/copy-var", "/copy-typed", "/copy-conv", "/snap-guarded", "/swap-guarded",
			"/lit-copy", "/same", "/grp/x", "/use/x", "/route/x", "/guse/all"},
		open:     []string{"/copies-open", "/copy-open", "/direct-sibling", "/field-copy", "/field-direct", "/grp-sibling", "/guse-open/all", "/guse-sibling", "/lit-sibling", "/open-open", "/param-copy", "/param-direct", "/param-sibling", "/pkgvar", "/pkgvar-copy", "/range-lit", "/range-open", "/range-sibling", "/range-var", "/route-sibling", "/same-sibling", "/snap-open", "/snap-sibling", "/swap-open", "/u-branch", "/u-branch-sibling", "/u-cond-sibling", "/u-cond/x", "/u-cycle", "/u-cycle-sibling", "/u-held", "/u-held-sibling", "/u-index", "/u-index-sibling", "/use-sibling"},
		asIs:     []string{"/field-direct", "/field-copy", "/pkgvar", "/pkgvar-copy", "/param-direct", "/param-copy"},
		quiet:    []string{"/copies-open", "/open-open", "/snap-open"},
		site:     map[string]string{"/u-cond/x": "@u-cond", "/guse-open/all": "@guse-open"},
		reported: []string{"cp@/u-branch", "m@/range-lit", "m@/range-var", "m@@u-cond"},
		unread:   []string{"a@/u-cycle", "ix@/u-index"},
		covered:  []string{"a@/swap-open", "m@/range-open", "m@@guse-open", "oc@/copy-open", "m@/u-held"},
		twins: [][2]string{{"/copy", "/direct"}, {"/copy2", "/direct"}, {"/copy-var", "/direct"}, {"/copy-typed", "/direct"},
			{"/copy-conv", "/direct"}, {"/lit-copy", "/direct"}, {"/grp/x", "/direct"}, {"/use/x", "/direct"}, {"/route/x", "/direct"},
			{"/copy-open", "/open-open"}, {"/param-copy", "/param-direct"}, {"/field-copy", "/field-direct"}, {"/pkgvar-copy", "/pkgvar"}},
	},
	{
		name: "auth_copied_mw_mux", cfg: spec.DefaultMuxConfig,
		guarded: []string{"/direct/x", "/copy/x", "/copy2/x", "/snap-guarded/x", "/swap-guarded/x", "/same/x", "/guse/all",
			"/wrap-direct", "/wrap-copy", "/wrap-copy2", "/wrap-snap-guarded"},
		open:  []string{"/copy-open/x", "/copy-sibling", "/copy2-sibling", "/direct-sibling", "/guse-open/all", "/guse-sibling", "/param-copy/x", "/param-direct/x", "/same-sibling", "/snap-open/x", "/snap-sibling", "/swap-open/x", "/u-branch-sibling", "/u-branch/x", "/u-cond-sibling", "/u-cond/x", "/u-held-sibling", "/u-held/x", "/u-index-sibling", "/u-index/x", "/u-wrap-branch", "/u-wrap-cycle", "/u-wrap-sibling", "/wrap-open", "/wrap-param-copy", "/wrap-param-direct", "/wrap-sibling", "/wrap-snap-open", "/wrap-snap-sibling"},
		asIs:  []string{"/param-direct/x", "/param-copy/x", "/wrap-param-direct", "/wrap-param-copy"},
		quiet: []string{"/snap-open/x"},
		site: map[string]string{"/u-cond/x": "@u-cond", "/u-held/x": "@u-held", "/guse-open/all": "@guse-open", "/copy-open/x": "@copy-open",
			"/swap-open/x": "@swap-open", "/u-branch/x": "@u-branch", "/u-index/x": "@u-index"},
		reported: []string{"br@/u-wrap-branch", "cp@@u-branch", "m@@u-cond"},
		unread:   []string{"a@/u-wrap-cycle", "ix@@u-index"},
		covered:  []string{"a@@swap-open", "m@@guse-open", "oc@/wrap-open", "oc@@copy-open", "re@/wrap-snap-open", "m@@u-held"},
		twins: [][2]string{{"/copy/x", "/direct/x"}, {"/copy2/x", "/direct/x"}, {"/wrap-copy", "/wrap-direct"}, {"/wrap-copy2", "/wrap-direct"},
			{"/copy-open/x", "/snap-open/x"}, {"/param-copy/x", "/param-direct/x"}, {"/wrap-param-copy", "/wrap-param-direct"}},
	},
	{
		name: "auth_copied_mw_http", cfg: spec.DefaultHTTPConfig,
		guarded:  []string{"/direct", "/copy", "/copy2", "/copy-var", "/copy-typed", "/snap-guarded", "/swap-guarded", "/lit-copy", "/method-copy", "/same"},
		open:     []string{"/copies-open", "/copy-open", "/lit-sibling", "/method-sibling", "/open-open", "/param-copy", "/param-direct", "/param-sibling", "/range-lit", "/range-open", "/range-sibling", "/range-var", "/same-sibling", "/snap-open", "/snap-sibling", "/swap-open", "/u-branch", "/u-branch-sibling", "/u-cycle", "/u-cycle-sibling", "/u-held", "/u-held-sibling", "/u-index", "/u-index-sibling"},
		asIs:     []string{"/param-direct", "/param-copy"},
		quiet:    []string{"/copies-open"},
		reported: []string{"cp@/u-branch", "w@/range-lit", "w@/range-var"},
		unread:   []string{"a@/u-cycle", "ix@/u-index"},
		covered:  []string{"a@/swap-open", "oc@/copy-open", "open@/open-open", "re@/snap-open", "w@/range-open", "w@/u-held"},
		twins: [][2]string{{"/copy", "/direct"}, {"/copy2", "/direct"}, {"/copy-var", "/direct"}, {"/copy-typed", "/direct"},
			{"/lit-copy", "/direct"}, {"/method-copy", "/direct"}, {"/copy-open", "/open-open"}, {"/param-copy", "/param-direct"}},
	},
}

// copiedRun is one generation of a fixture under one mapping.
type copiedRun struct {
	out                       *spec.OpenAPISpec
	reported, unread, covered []string
	strict                    []engine.StrictFinding
}

func (f copiedFixture) run(t *testing.T, extra ...spec.SecurityMapping) copiedRun {
	t.Helper()
	cfg := f.cfg()
	cfg.SecurityMappings = append(cfg.SecurityMappings, extra...)
	g := NewGenerator(cfg)
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", f.name))
	if err != nil || out == nil || out.Paths == nil {
		t.Fatalf("GenerateFromDirectory(%s): %v", f.name, err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	src, err := os.ReadFile(filepath.Join("..", "testdata", f.name, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(src), "\n")
	tag, quoted := regexp.MustCompile(`// @(\S+)`), regexp.MustCompile(`"(/[^"]*)"`)
	// A variable is reported where it is used: named by the `// @tag` on that
	// line when it has one, by the route's path when it is registered there.
	named := func(refs []intspec.MiddlewareRef) []string {
		var got []string
		for _, r := range refs {
			parts := strings.Split(r.Position, ":")
			line, convErr := strconv.Atoi(parts[len(parts)-2])
			if convErr != nil || line < 1 || line > len(lines) {
				t.Fatalf("reported %v has no usable position", r)
			}
			site := ""
			if m := tag.FindStringSubmatch(lines[line-1]); m != nil {
				site = "@" + m[1]
			} else if m := quoted.FindStringSubmatch(lines[line-1]); m != nil {
				site = m[1]
			} else {
				t.Fatalf("%s:%d: the variable %s is used where no path or @tag names it", f.name, line, r.FunctionName)
			}
			got = append(got, r.FunctionName+"@"+site)
		}
		sort.Strings(got)
		return got
	}
	return copiedRun{
		out:      out,
		reported: named(g.engine.GetUnresolvedSecurity()),
		unread:   named(g.engine.GetUnreadMiddleware()),
		covered:  named(g.engine.GetPackageMappedMiddleware()),
		strict:   g.engine.StrictFindings([]engine.StrictCategory{engine.StrictSecurity}),
	}
}

// security is the documented security of a route, whatever its method: "" for
// none, "public" for `security: []`, else each requirement in turn, with "none"
// for an empty one, which lets a request in without a login: `bearerAuth` and
// `bearerAuth OR none` are not the same answer.
func (r copiedRun) security(t *testing.T, path string) string {
	t.Helper()
	item, ok := r.out.Paths[path]
	if !ok {
		t.Fatalf("route %s missing; have %v", path, mapPathKeys(r.out.Paths))
	}
	var op *intspec.Operation
	for _, m := range []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"} {
		if o := opFor(item, m); o != nil {
			op = o
		}
	}
	if op == nil {
		t.Fatalf("route %s has no operation", path)
	}
	if op.Security == nil {
		return ""
	}
	if len(*op.Security) == 0 {
		return "public"
	}
	var alternatives []string
	for _, req := range *op.Security {
		var names []string
		for name, scopes := range req {
			names = append(names, strings.Join(append([]string{name}, scopes...), ":"))
		}
		sort.Strings(names)
		if len(names) == 0 {
			names = []string{"none"}
		}
		alternatives = append(alternatives, strings.Join(names, " AND "))
	}
	return strings.Join(alternatives, " OR ")
}

// assertRoutes fails when the document's routes are not exactly the ones the
// fixture declares, open ones included: the security checks walk the document,
// so they say nothing of a route that is not in it.
func (f copiedFixture) assertRoutes(t *testing.T, run copiedRun) {
	t.Helper()
	want := slices.Sorted(slices.Values(slices.Concat(f.guarded, f.open)))
	got := slices.Sorted(slices.Values(mapPathKeys(run.out.Paths)))
	for _, p := range want {
		if !slices.Contains(got, p) {
			t.Errorf("route %s is not documented", p)
		}
	}
	for _, p := range got {
		if !slices.Contains(want, p) {
			t.Errorf("route %s is documented and not declared by the fixture's table", p)
		}
	}
}

func (f copiedFixture) pkgMapping(public bool) spec.SecurityMapping {
	m := spec.SecurityMapping{PkgRegex: `^` + strings.ReplaceAll(f.name, "_", "-") + `$`, Public: public}
	if !public {
		m.Schemes = []spec.SecurityRequirement{{"bearerAuth": {}}}
	}
	return m
}

// routes are the fixture's routes, siblings apart: a sibling is registered
// beside a case with no middleware and must stay open under every mapping.
func (r copiedRun) routes() (all, siblings []string) {
	for p := range r.out.Paths {
		if strings.Contains(p, "sibling") {
			siblings = append(siblings, p)
		} else {
			all = append(all, p)
		}
	}
	sort.Strings(all)
	sort.Strings(siblings)
	return all, siblings
}

// TestTestdata_AuthCopiedMiddleware: with the default config, what a copy holds
// is documented as its twin, and what cannot be read is reported once each, at
// its use, for the strict gate to fail on.
func TestTestdata_AuthCopiedMiddleware(t *testing.T) {
	for _, f := range copiedFixtures {
		t.Run(f.name, func(t *testing.T) {
			run := f.run(t)
			f.assertRoutes(t, run)
			all, siblings := run.routes()
			for _, p := range all {
				want := ""
				if slices.Contains(f.guarded, p) {
					want = "bearerAuth"
				}
				if got := run.security(t, p); got != want {
					t.Errorf("%s: security %q, want %q", p, got, want)
				}
			}
			for _, p := range siblings {
				if got := run.security(t, p); got != "" {
					t.Errorf("%s: an open sibling documents %q: a Use leaked", p, got)
				}
			}
			assertSites(t, "reported as auth", run.reported, f.reported)
			assertSites(t, "reported unread", run.unread, f.unread)
			assertSites(t, "reported covered by a package", run.covered, nil)
			// The gate fails: one finding for what looks like authentication and
			// one for what could not be read, counting each variable.
			want := map[string]int{}
			if len(f.reported) > 0 {
				want["auth"] = len(f.reported)
			}
			if len(f.unread) > 0 {
				want["unread"] = len(f.unread)
			}
			got := map[string]int{}
			for _, s := range run.strict {
				if strings.Contains(s.Detail, "could not be read") {
					got["unread"] += s.Count
				} else {
					got["auth"] += s.Count
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("strict security findings %v, want %v", got, want)
			}
			for _, pair := range f.twins {
				if g, w := run.security(t, pair[0]), run.security(t, pair[1]); g != w {
					t.Errorf("%s documents %q but its twin %s documents %q", pair[0], g, pair[1], w)
				}
			}
		})
	}
}

func assertSites(t *testing.T, what string, got, want []string) {
	t.Helper()
	want = slices.Clone(want)
	sort.Strings(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got  %v\n want %v", what, got, want)
	}
}

// TestTestdata_AuthCopiedMiddlewarePackageMapping: a mapping that names only
// the package of the routes guarded every copy before its value was read, and a
// project that had it saw routes turn open. Now such a mapping decides nothing
// about what a variable holds, `public` included, and no route it guarded is
// left open without a report.
func TestTestdata_AuthCopiedMiddlewarePackageMapping(t *testing.T) {
	for _, f := range copiedFixtures {
		for _, public := range []bool{false, true} {
			name := f.name + "/bearer"
			if public {
				name = f.name + "/public"
			}
			t.Run(name, func(t *testing.T) {
				run := f.run(t, f.pkgMapping(public))
				f.assertRoutes(t, run)
				all, siblings := run.routes()
				reported := slices.Concat(run.reported, run.unread, run.covered)
				for _, p := range all {
					site := p
					if s, ok := f.site[p]; ok {
						site = s
					}
					got := run.security(t, p)
					switch {
					case slices.Contains(f.asIs, p):
						// Held directly, so the mapping on the package decides them,
						// as it did.
						want := "bearerAuth"
						if public {
							want = "public"
						}
						if got != want {
							t.Errorf("%s: a variable held directly is documented %q, want %q", p, got, want)
						}
					case got == "public":
						t.Errorf("%s: a package-only public mapping documented a variable's route as open to all", p)
					case slices.Contains(f.guarded, p):
						if got != "bearerAuth" {
							t.Errorf("%s: %q, want bearerAuth", p, got)
						}
					case slices.Contains(f.quiet, p):
						if got != "" {
							t.Errorf("%s: %q, want open", p, got)
						}
					case got == "bearerAuth":
						t.Errorf("%s: a package-only mapping decided a variable that is not read", p)
					default:
						// Open, and a mapping on the package guarded it before: it
						// must be reported, or the route turned open in silence.
						if !slices.ContainsFunc(reported, func(r string) bool { return strings.HasSuffix(r, "@"+site) }) {
							t.Errorf("%s: open with no report at %s; reported %v", p, site, reported)
						}
					}
				}
				for _, p := range siblings {
					if got := run.security(t, p); got != "" {
						t.Errorf("%s: an open sibling documents %q", p, got)
					}
				}
				assertSites(t, "reported as auth", run.reported, f.reported)
				assertSites(t, "reported unread", run.unread, f.unread)
				assertSites(t, "reported covered by a package", run.covered, f.covered)
				// Each copy documents what its twin does, under this mapping too.
				for _, pair := range f.twins {
					if g, w := run.security(t, pair[0]), run.security(t, pair[1]); g != w {
						t.Errorf("%s documents %q but its twin %s documents %q", pair[0], g, pair[1], w)
					}
				}
				if len(run.strict) == 0 {
					t.Error("--strict passes with unread and covered variables")
				}
			})
		}
	}
}

// TestTestdata_AuthCopiedMiddlewareByName: the advice the report gives works. A
// mapping on the variable's own name decides it when what it holds has no
// mapping of its own, `public` and `skip` included; what it holds wins when it
// has one.
func TestTestdata_AuthCopiedMiddlewareByName(t *testing.T) {
	f := copiedFixtures[0]
	bearer := []spec.SecurityRequirement{{"bearerAuth": {}}}
	named := func(re string) spec.SecurityMapping {
		return spec.SecurityMapping{FunctionNameRegex: re, Schemes: bearer}
	}

	// A copy of a logger takes the mapping on its own name.
	run := f.run(t, named(`^oc$`))
	if got := run.security(t, "/copy-open"); got != "bearerAuth" {
		t.Errorf("/copy-open: %q, want bearerAuth from the ^oc$ rule", got)
	}
	if got := run.security(t, "/open-open"); got != "" {
		t.Errorf("/open-open: %q, the rule on oc reached the logger it copies", got)
	}

	// What it holds wins when that has a mapping: cp is jwt-guarded, and a
	// `public` rule on its name does not open it.
	run = f.run(t, spec.SecurityMapping{FunctionNameRegex: `^cp$`, Public: true})
	if got := run.security(t, "/copy"); got != "bearerAuth" {
		t.Errorf("/copy: %q, want the copied middleware's bearerAuth", got)
	}

	// A rule on the name of the variable that was copied decides the copies as it
	// decides the variable: one that is only sometimes that value is reported.
	run = f.run(t, named(`^named$`))
	for _, p := range []string{"/name-source", "/name-copy", "/name-copy2", "/name-list/x"} {
		if got := run.security(t, p); got != "bearerAuth" {
			t.Errorf("%s: %q, want bearerAuth from the ^named$ rule", p, got)
		}
	}
	if got := run.security(t, "/name-either"); got != "" {
		t.Errorf("/name-either: %q, want open: it may hold a value the rule says nothing of", got)
	}
	if !slices.Contains(run.reported, "ce@/name-either") {
		t.Errorf("/name-either is open and not reported: %v", run.reported)
	}
	if got := run.security(t, "/name-sibling"); got != "" {
		t.Errorf("/name-sibling: %q, want open", got)
	}

	// `public` and `skip` on the name of a copy of an unmapped value.
	run = f.run(t, spec.SecurityMapping{FunctionNameRegex: `^oc$`, Public: true})
	if got := run.security(t, "/copy-open"); got != "public" {
		t.Errorf("/copy-open: %q, want public from the ^oc$ rule", got)
	}
	run = f.run(t, spec.SecurityMapping{FunctionNameRegex: `^oc$`, Skip: true}, f.pkgMapping(false))
	if got := run.security(t, "/copy-open"); got != "" {
		t.Errorf("/copy-open: %q, want open: skip says it guards nothing", got)
	}
	if slices.Contains(run.covered, "oc@/copy-open") {
		t.Errorf("/copy-open is reported though a rule on its name settled it: %v", run.covered)
	}

	// A rule on the name of a variable that cannot be settled is the user's
	// answer, and it is not reported any more.
	run = f.run(t, named(`^m$`))
	for _, p := range []string{"/range-lit", "/range-var", "/u-held", "/u-called", "/u-changed"} {
		if got := run.security(t, p); got != "bearerAuth" {
			t.Errorf("%s: %q, want bearerAuth from the ^m$ rule", p, got)
		}
	}
	for _, r := range slices.Concat(run.reported, run.unread) {
		if strings.HasPrefix(r, "m@") {
			t.Errorf("%s is reported though the ^m$ rule settled it", r)
		}
	}
}
