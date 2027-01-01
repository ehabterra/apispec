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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_LocalFuncVar covers issue #999: routes registered by a function
// held in a local variable. Every shape in the fixtures documents its route
// under the prefix of the group it was called with. A variable that an if may
// replace documents both literals (issue #1250). A literal replaced before the
// call is not documented.
func TestTestdata_LocalFuncVar(t *testing.T) {
	want := []string{
		"/g/local", "/g/named", "/a/twice", "/b/twice", "/captured", "/re/second",
		"/one/before", "/two/after", "/d/declared", "/held/named", "/nest/v1/deep",
		"/fwd/named", "/copy/copied", "/outer/inner", "/iife/immediate", "/s/shadow",
		"/factory", "/main/direct", "/amb/plain", "/amb/alt",
	}
	absent := []string{"/re/first", "/plain", "/alt", "/first"}

	for _, tc := range []struct {
		fixture string
		cfg     *spec.APISpecConfig
		// Paths a Gorilla subrouter loses its prefix on when it is passed on
		// through a second function; declared functions behave the same.
		skip map[string]bool
		// Shapes only this fixture has: paths it must document, and must not.
		extra, extraAbsent []string
	}{
		{"local_func_var_gin", spec.DefaultGinConfig(), nil,
			[]string{"/mv/get", "/made/here", "/param/fixed", "/param/p1", "/param/p2", "/ptr/b"},
			[]string{"/get", "/ptr/a", "/v2/x", "/field", "/fld/field", "/new/moved", "/p1", "/p2", "/fixed", "/param/{path}"}},
		{"local_func_var_echo", spec.DefaultEchoConfig(), nil, nil, nil},
		{"local_func_var_mux", spec.DefaultMuxConfig(), map[string]bool{"/fwd/named": true, "/outer/inner": true}, nil, nil},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdata(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			for _, p := range append(append([]string{}, want...), tc.extra...) {
				if tc.skip[p] {
					continue
				}
				item, ok := out.Paths[p]
				if !ok || item.Get == nil {
					t.Errorf("GET %s is not documented", p)
				}
			}
			for _, p := range append(append([]string{}, absent...), tc.extraAbsent...) {
				if _, ok := out.Paths[p]; ok {
					t.Errorf("%s is documented, want it left out", p)
				}
			}
		})
	}
}
