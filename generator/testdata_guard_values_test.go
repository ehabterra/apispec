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
)

// TestTestdata_GuardValues: middleware that the call which puts it in front of a
// route does not name — it comes from a list, a field, a package variable, a
// constructor or a literal — is documented as the program applies it. One of two
// guards that ask for different credentials is reported and not picked.
func TestTestdata_GuardValues(t *testing.T) {
	for _, tc := range []struct {
		name          string
		guarded, open []string
		reported      []string
	}{
		{"guard_values_chi",
			[]string{"/field", "/group", "/list", "/literal", "/made", "/packaged", "/root/router", "/some"},
			[]string{"/either", "/open", "/root/open"}, []string{"either@/either"}},
		{"guard_values_gin",
			[]string{"/list/a", "/packaged/a", "/route", "/some/a"}, []string{"/open/a"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := copiedFixture{name: tc.name}.run(t)
			if got, want := len(run.out.Paths), len(tc.guarded)+len(tc.open); got != want {
				t.Errorf("%d paths, want %d: %v", got, want, mapPathKeys(run.out.Paths))
			}
			for _, p := range tc.guarded {
				if run.security(t, p) == "" {
					t.Errorf("%s: open, want guarded", p)
				}
			}
			for _, p := range tc.open {
				if got := run.security(t, p); got != "" {
					t.Errorf("%s: %q, want open", p, got)
				}
			}
			assertSites(t, "reported", slices.Concat(run.reported, run.unread, run.covered), tc.reported)
		})
	}
}
