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

// A list spread into Use or With (`r.Use(std...)`) is not read: it is neither
// applied nor reported "could not be read", and the result is main's, whatever
// it holds (reading spread lists is #797, which these pins mark). Two results
// are not nothing: a list a call returns keeps the result of the call (a guard
// returned by a function guards), and a mapping that names only the package of
// the routes, which guarded a spread variable before copies were read, is
// reported as covering it.
func TestTestdata_AuthSpreadMiddleware(t *testing.T) {
	cases := []struct {
		name    string
		cfg     func() *spec.APISpecConfig
		guarded []string
		open    []string
		covered []string
	}{
		// /jwt holds a guard in a written list that is spread: open until #797.
		{"auth_spread_mw_gin", spec.DefaultGinConfig, []string{"/from-guard/x"},
			[]string{"/std/x", "/app/x", "/chain", "/par/x", "/jwt/x", "/from-plumbing/x", "/from-tuple/x", "/std-sibling", "/app-sibling", "/jwt-sibling"},
			// /app is written by an append, whose callee reads as the builtin `append`
			// (a gap that main has too): open and not reported.
			[]string{"std@@std", "std@@jwt"}},
		{"auth_spread_mw_chi", spec.DefaultChiConfig, []string{"/from-guard"},
			[]string{"/std", "/with", "/app", "/jwt", "/from-plumbing", "/from-tuple", "/std-sibling", "/app-sibling", "/jwt-sibling"},
			[]string{"std@@std", "std@/jwt", "std@/with"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := copiedFixture{name: tc.name, cfg: tc.cfg}
			run := f.run(t)
			for _, p := range tc.guarded {
				if got := run.security(t, p); got != "bearerAuth" {
					t.Errorf("%s: %q, want bearerAuth", p, got)
				}
			}
			for _, p := range tc.open {
				if got := run.security(t, p); got != "" {
					t.Errorf("%s: %q, want open", p, got)
				}
			}
			if all := slices.Concat(run.reported, run.unread, run.covered); len(all) != 0 {
				t.Errorf("spread lists are reported on the default config: %v", all)
			}
			if len(run.strict) != 0 {
				t.Errorf("--strict fails on spread lists: %v", run.strict)
			}
			// Under a package-only mapping the routes stay as they are, and the
			// variables it matches are reported as covered.
			mapped := f.run(t, f.pkgMapping(false))
			for _, p := range tc.open {
				if mapped.security(t, p) != "" && !strings.Contains(p, "chain") && !strings.Contains(p, "par") && !strings.Contains(p, "from-") {
					t.Errorf("%s: a package-only mapping decided a spread variable", p)
				}
			}
			assertSites(t, "covered by a package", mapped.covered, tc.covered)
			if len(mapped.unread) != 0 {
				t.Errorf("unread under a package-only mapping: %v", mapped.unread)
			}
		})
	}
}
