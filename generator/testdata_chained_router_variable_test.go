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

// TestTestdata_ChainedRouterVariable locks in issue #1184 (and #1070): a
// subrouter or group made by a chain of calls in ONE statement and kept in a
// variable.
//
//	s := r.PathPrefix("/p").Subrouter().PathPrefix("/q").Subrouter()
//
// Every call of the chain names s as its variable, but s holds the LAST one.
// Taking the first kept only the first prefix, so the route was documented at
// /p/a while the router served /p/q/a. Nothing was reported, which is why the
// WHOLE path set is asserted: a wrong path is as much a failure as a missing
// one. The shapes that were already right (the chain in main, with no variable,
// one variable per link) are in the same list so a change that trades one for
// the other fails here.
func TestTestdata_ChainedRouterVariable(t *testing.T) {
	cases := []struct {
		fixture string
		cfg     *spec.APISpecConfig
		want    []string
	}{
		{"chained_subrouter_variable", spec.DefaultMuxConfig(), []string{
			"/p1/q1/a",     // two links in a variable
			"/p2/q2/s2/a",  // three links
			"/p3/q3/a",     // StrictSlash between the links
			"/p4/q4/a",     // the variable passed to a helper
			"/p5/q5/a",     // the router is a struct field
			"/p6/q6/a",     // a builder returning the router
			"/p7/q7/a",     // one variable written twice
			"/p8/q8/b",     //
			"/p9/q9/a",     // two variables
			"/p10/q10/b",   //
			"/{pfx}/q11/a", // a call in the first link's argument stays a placeholder
			"/p12/q12/a",   // no variable
			"/p13/q13/a",   // one variable per link
			"/p14/q14/a",   // passed around a cycle
			"/p16/q16/a",   // returned from the function that chains it
			"/pm/qm/a",     // the same chain in main
		}},
		{"chained_group_variable", spec.DefaultGinConfig(), []string{
			"/p1/q1/a", "/p2/q2/s2/a", "/p4/q4/a", "/p5/q5/a", "/p6/q6/a",
			"/p7/q7/a", "/p8/q8/b", "/p9/q9/a", "/p10/q10/b", "/{pfx}/q11/a",
			"/p12/q12/a", "/p13/q13/a", "/p14/q14/a", "/p15/q15/a", "/p16/q16/a", "/m/p17/q17/a", "/n/p17/q17/b",
			"/p20/a", "/v18/a", "/v19/a", "/pm/qm/a",
		}},
		{"chained_group_variable_echo", spec.DefaultEchoConfig(), []string{
			"/p1/q1/a", "/p2/q2/a", "/p3/q3/s3/a", "/pm/qm/a",
		}},
		{"chained_group_variable_fiber", spec.DefaultFiberConfig(), []string{
			"/p1/q1/a", "/p2/q2/a", "/p3/q3/s3/a", "/pm/qm/a",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			got := mapPathKeys(out.Paths)
			slices.Sort(got)
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("paths differ\n got  %v\n want %v", got, want)
			}
			for path, item := range out.Paths {
				if opFor(item, "GET") == nil {
					t.Errorf("%s: GET missing", path)
				}
			}
		})
	}
}
