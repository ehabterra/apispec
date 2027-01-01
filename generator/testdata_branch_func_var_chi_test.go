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

// TestTestdata_BranchFuncVarChi pins issue #1250 on chi. A variable that an
// if may leave as one of two functions registers both functions' routes, and
// only those: a function the variable cannot hold at the call is left out.
func TestTestdata_BranchFuncVarChi(t *testing.T) {
	out := loadTestdata(t, "branch_func_var_chi", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"/public", "/private",
		"/return/A", "/panic/A", "/overwritten/A", "/overwritten/C",
		"/checked/A", "/checked/B",
		// Mounted after the routes were registered.
		"/var/A", "/var/B", "/fwd/fwd-a", "/fwd/fwd-b", "/args/item/a", "/args/item/b",
		"/mw-direct", "/mw-var", "/mw-nested", "/verb", "/ra/other", "/rb/other",
		// A function that returns a router, out of a variable.
		"/sub/sub-a", "/sub/sub-b",
	}
	for _, p := range want {
		if _, ok := out.Paths[p]; !ok {
			t.Errorf("%s is not documented", p)
		}
	}
	// Anything else is a function that cannot run there, or a route without
	// its prefix.
	for p := range out.Paths {
		if !slices.Contains(want, p) {
			t.Errorf("%s is documented, want it left out", p)
		}
	}

	// A handler keeps its details whichever function the variable holds: one
	// that wraps it, or one that registers it.
	for _, op := range []struct{ method, path string }{
		{"GET", "/mw-direct"}, {"GET", "/mw-var"}, {"GET", "/mw-nested"},
		{"GET", "/args/item/a"}, {"POST", "/args/item/b"},
		{"GET", "/verb"}, {"POST", "/verb"},
	} {
		o := opFor(out.Paths[op.path], op.method)
		if o == nil {
			t.Errorf("%s %s is not documented", op.method, op.path)
			continue
		}
		if len(o.Parameters) != 1 || o.Parameters[0].Name != "q" {
			t.Errorf("%s %s: parameters %v, want q", op.method, op.path, o.Parameters)
		}
		if _, ok := o.Responses["204"]; !ok || len(o.Responses) != 1 {
			t.Errorf("%s %s: responses %v, want 204 only", op.method, op.path, o.Responses)
		}
	}
}
