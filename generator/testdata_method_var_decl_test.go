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

// TestTestdata_MethodVarDecl locks in issue #1341: a var declaration inside a
// METHOD handler answers exactly as it does inside the identical FUNCTION
// handler. Method bodies used to leave their var declarations out of
// AssignmentMap, so a status held in one fell back to default and a query key
// held in one produced no parameter.
func TestTestdata_MethodVarDecl(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "method_var_decl", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for _, tc := range []struct {
		shape  string
		method string
		want   map[string]string
	}{
		{shape: "status", method: "GET", want: map[string]string{"201": "Item"}},
		{shape: "query", method: "GET", want: map[string]string{"204": ""}},
	} {
		fn := responseSummary(t, out, tc.method, "/fn/"+tc.shape)
		m := responseSummary(t, out, tc.method, "/m/"+tc.shape)
		if fn == nil || m == nil {
			continue
		}
		if !equalSummaries(fn, m) {
			t.Errorf("%s: method handler documents %v, the identical function %v", tc.shape, m, fn)
		}
		for _, got := range []map[string]string{fn, m} {
			if !equalSummaries(got, tc.want) {
				t.Errorf("%s: responses %v, want %v", tc.shape, got, tc.want)
			}
		}
	}

	for _, path := range []string{"/fn/query", "/m/query"} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		found := false
		for _, p := range op.Parameters {
			if p.Name == "page" && p.In == "query" {
				found = true
			}
		}
		if !found {
			t.Errorf("GET %s parameters = %+v, want query parameter page", path, op.Parameters)
		}
	}
}
