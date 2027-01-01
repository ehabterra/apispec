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

// A list spread into Use or With (`r.Use(std...)`) guards with what it holds
// (#797), and is never reported "could not be read" when it holds no guard. A
// list a call returns keeps the result of the call too (a guard returned by a
// function guards), and a mapping that names only the package of the routes
// decides no spread variable.
func TestTestdata_AuthSpreadMiddleware(t *testing.T) {
	cases := []struct {
		name    string
		cfg     func() *spec.APISpecConfig
		guarded []string
		open    []string
	}{
		{"auth_spread_mw_gin", spec.DefaultGinConfig, []string{"/from-guard/x", "/jwt/x"},
			[]string{"/std/x", "/app/x", "/chain", "/par/x", "/from-plumbing/x", "/from-tuple/x", "/std-sibling", "/app-sibling", "/jwt-sibling"},
		},
		{"auth_spread_mw_chi", spec.DefaultChiConfig, []string{"/from-guard", "/jwt"},
			[]string{"/std", "/with", "/app", "/from-plumbing", "/from-tuple", "/std-sibling", "/app-sibling", "/jwt-sibling"}},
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
			// Under a package-only mapping the routes stay as they are.
			mapped := f.run(t, f.pkgMapping(false))
			for _, p := range tc.open {
				if mapped.security(t, p) != "" && !strings.Contains(p, "chain") && !strings.Contains(p, "par") && !strings.Contains(p, "from-") {
					t.Errorf("%s: a package-only mapping decided a spread variable", p)
				}
			}
			assertSites(t, "covered by a package", mapped.covered, nil)
			if len(mapped.unread) != 0 {
				t.Errorf("unread under a package-only mapping: %v", mapped.unread)
			}
		})
	}
}
