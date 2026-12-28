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
	"path/filepath"
	"testing"
	"time"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ChiWithVariableCycles pins that a router variable written many
// times, or from itself (`r = r.With(a)`, a loop, two variables writing each
// other), is resolved once per declaration: the first version read every write
// again at every level and did not finish on two writes. The run is bounded, and
// every variable that may carry authentication is still named in the report.
func TestTestdata_ChiWithVariableCycles(t *testing.T) {
	type result struct {
		out *spec.OpenAPISpec
		g   *Generator
		err error
	}
	done := make(chan result, 1)
	go func() {
		g := NewGenerator(spec.DefaultChiConfig())
		out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "chi_with_variable_cycles"))
		done <- result{out, g, err}
	}()
	var res result
	select {
	case res = <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("resolving the router variables did not finish: the walk over writes is not linear")
	}
	if res.err != nil || res.out == nil {
		t.Fatalf("GenerateFromDirectory: %v", res.err)
	}
	// /a_loop is not documented at all (a loop's registrations are not walked, as
	// before); the point of it is that the run finishes.
	for _, path := range []string{"/a_twice", "/a_ten", "/b_each", "/c_copy", "/c_alias"} {
		item, ok := res.out.Paths[path]
		if !ok || item.Get == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(res.out.Paths))
			continue
		}
		if item.Get.Security != nil {
			t.Errorf("GET %s: written more than once, expected no security of its own, got %v", path, *item.Get.Security)
		}
	}
	named := map[string]bool{}
	for _, v := range res.g.engine.GetUndecidedRouters() {
		named[v.FunctionName] = true
	}
	// c_copy: the copy of a guarded router is one candidate (an alias list, not
	// the last copy); c_alias: what an undecided router passes on is not lost.
	for _, path := range []string{"/e_ladder", "/e_ladder2"} {
		if res.out.Paths[path].Get == nil {
			t.Errorf("GET %s missing", path)
		}
	}
	// v24a is With(auth) whichever write ran, so only v24b is undecided.
	for _, name := range []string{"r", "a", "b", "v24b"} {
		if !named[name] {
			t.Errorf("router variable %q not reported; reported: %v", name, named)
		}
	}
	if named["v24a"] {
		t.Error("v24a reported, though every write of it applies auth")
	}
	// The mount's route carries auth with admin beside it: nothing to report.
	for _, v := range res.g.engine.GetUndecidedRouters() {
		if v.FunctionName == "With(...)" {
			t.Errorf("mount whose route carries auth with admin beside it was reported: %v", v)
		}
	}
}
