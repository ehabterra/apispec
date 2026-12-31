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
	"maps"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// A copy of a parameter holds what each caller passes for it (#1060), whatever
// kind of value that is.
func TestTestdata_CopiedParameterValues(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		cfg     *spec.APISpecConfig
		want    map[string][]string // path -> statuses of its GET
	}{
		{"copied_param_values_chi", spec.DefaultChiConfig(), map[string][]string{
			"/function": {"201"},
			"/method":   {"202"},
			"/users/u":  {"204"},
			"/items/i":  {"204"},
		}},
		{"copied_param_values_gin", spec.DefaultGinConfig(), map[string][]string{
			"/recursive":  {"204", "403"},
			"/either":     {"204", "403", "429"},
			"/rewritten":  {"204", "429"},
			"/self":       {"204", "403"},
			"/ping":       {"204", "403"},
			"/pong":       {"204", "403"},
			"/forwarded":  {"204", "403"},
			"/own":        {"204", "429"}, // the inner p holds newLimited(), the outer p holds tenant
			"/literal":    {"204", "403"},
			"/shadowed":   {"204", "429"},
			"/declared":   {"204", "429"},
			"/unshadowed": {"204", "403"},
			"/assigned":   {"204", "429"},
			"/replaced":   {"204", "423", "429"},

			"/redeclared":       {"204", "429"},
			"/redeclared/inner": {"204", "423"},
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdata(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			have := mapPathKeys(out.Paths)
			slices.Sort(have)
			if want := slices.Sorted(maps.Keys(tc.want)); !slices.Equal(have, want) {
				t.Fatalf("paths\n have %v\n want %v", have, want)
			}
			for path, want := range tc.want {
				op := opFor(out.Paths[path], "GET")
				if op == nil {
					t.Errorf("GET %s missing", path)
					continue
				}
				if got := slices.Sorted(maps.Keys(op.Responses)); !slices.Equal(got, want) {
					t.Errorf("GET %s responses = %v, want %v", path, got, want)
				}
			}
		})
	}
}
