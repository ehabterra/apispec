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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// A list of ordinary middleware spread into Use or With (`r.Use(std...)` with
// Logger and Recovery) is the most common way to write one. It guards nothing,
// so with the default config nothing is reported and --strict passes, as it did
// before spread lists were read (#996). A spread list that holds a guard
// documents it, and a list the function takes as a parameter is not read and
// stays as it was.
func TestTestdata_AuthSpreadMiddleware(t *testing.T) {
	cases := []struct {
		name    string
		cfg     func() *spec.APISpecConfig
		guarded []string
		open    []string
	}{
		{"auth_spread_mw_gin", spec.DefaultGinConfig, []string{"/jwt/x"},
			[]string{"/std/x", "/app/x", "/chain", "/par/x", "/std-sibling", "/app-sibling", "/jwt-sibling"}},
		{"auth_spread_mw_chi", spec.DefaultChiConfig, []string{"/jwt"},
			[]string{"/std", "/with", "/app", "/std-sibling", "/app-sibling", "/jwt-sibling"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := copiedFixture{name: tc.name, cfg: tc.cfg}.run(t)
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
				t.Errorf("spread lists of ordinary middleware are reported: %v", all)
			}
			if len(run.strict) != 0 {
				t.Errorf("--strict fails on ordinary spread lists: %v", run.strict)
			}
		})
	}
}
