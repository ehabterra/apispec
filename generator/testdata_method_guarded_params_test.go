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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_MethodGuardedParams checks that a parameter read in an r.Method
// arm of a middleware is documented on the verbs that reach the read, and on
// no other. A route registered without a verb keeps them all.
func TestTestdata_MethodGuardedParams(t *testing.T) {
	out := loadTestdata(t, "method_guarded_params", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	items, anyVerb := out.Paths["/items"], out.Paths["/any"]
	if items.Get == nil || items.Post == nil || items.Delete == nil || anyVerb.Post == nil {
		t.Fatalf("operations missing: /items %+v, /any %+v", items, anyVerb)
	}
	for _, tc := range []struct {
		name string
		op   *intspec.Operation
		want []string
	}{
		{"GET /items", items.Get, []string{
			"Authorization", "X-Cond", "X-Else-Init", "X-Init", "X-Mixed", "X-Request-ID", "X-Switch-Init", "X-Trace",
		}},
		// The token of a POST is in its form, so no Authorization and no T in the query.
		{"POST /items", items.Post, []string{
			"X-Cond", "X-Else-Init", "X-Fall", "X-Init", "X-Mixed", "X-Request-ID", "X-Switch-Init", "X-Trace",
		}},
		// X-Confirm is read by a function the DELETE arm calls; X-Trace by the
		// default arm, which DELETE does not enter, and X-Else-Init in the
		// `else` of a DELETE test.
		{"DELETE /items", items.Delete, []string{
			"Authorization", "X-Cond", "X-Confirm", "X-Fall", "X-Init", "X-Mixed", "X-Request-ID", "X-Switch-Init",
		}},
		{"POST /any", anyVerb.Post, []string{
			"Authorization", "X-Cond", "X-Confirm", "X-Else-Init", "X-Fall", "X-Init", "X-Mixed", "X-Request-ID", "X-Switch-Init", "X-Trace",
		}},
	} {
		var got []string
		for _, p := range tc.op.Parameters {
			got = append(got, p.Name)
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s parameters = %v, want %v", tc.name, got, tc.want)
		}
	}
}
