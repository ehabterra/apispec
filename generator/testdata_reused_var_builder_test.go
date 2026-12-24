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

// TestTestdata_ReusedVarBuilder locks in that a variable written more than once
// which no routing code uses keeps the reading it always had (#1053): a query
// builder rebuilt step by step (`q = q.Where(..., c.Query("x"))`), a string
// builder, a context extended with WithValue, a request replaced with
// WithContext, a struct filled in steps. Reading each write against its own
// call dropped the parameters read after the reassignment; every one must stay.
func TestTestdata_ReusedVarBuilder(t *testing.T) {
	want := map[string][]string{
		"/users":   {"active", "name", "sort"}, // through two nested helpers
		"/inline":  {"a", "b"},
		"/twice":   {"active", "name"}, // the shape that lost "name"
		"/builder": {"first", "second"},
		"/context": {"trace", "tenant"},
		"/request": {"k"},
	}
	for _, tc := range []struct {
		name  string
		cfg   func() *spec.APISpecConfig
		extra map[string][]string
	}{
		{"gin", spec.DefaultGinConfig, map[string][]string{"/page": {"who"}}},
		{"nethttp", spec.DefaultHTTPConfig, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := loadTestdata(t, "reused_var_builder_"+tc.name, tc.cfg())
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			all := map[string][]string{}
			for p, names := range want {
				all[p] = names
			}
			for p, names := range tc.extra {
				all[p] = names
			}
			for path, names := range all {
				if item := out.Paths[path]; item.Get == nil {
					t.Errorf("GET %s is not documented", path)
					continue
				}
				var got []string
				for _, p := range paramNamesAt(t, out, path) {
					got = append(got, p[0])
				}
				for _, n := range names {
					if !slices.Contains(got, n) {
						t.Errorf("%s: parameter %q missing; have %v", path, n, got)
					}
				}
			}
			// The handlers that send a body still do.
			for _, p := range []string{"/users", "/inline", "/twice"} {
				op := out.Paths[p].Get
				if op == nil || len(op.Responses["200"].Content) == 0 {
					t.Errorf("%s: the 200 response lost its body", p)
				}
			}
		})
	}
}
