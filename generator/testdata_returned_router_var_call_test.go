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

// A router that a helper fills through a function variable and returns is
// mounted like any other: its routes carry the prefix and are not reported as
// possibly missing it. A router that no mount reaches still is.
func TestTestdata_ReturnedRouterVarCall(t *testing.T) {
	gen := NewGenerator(spec.DefaultHTTPConfig())
	out, err := gen.GenerateFromDirectory("../testdata/returned_router_var_call")
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	have := mapPathKeys(out.Paths)
	slices.Sort(have)
	if want := []string{"/lost", "/v/deep"}; !slices.Equal(have, want) {
		t.Fatalf("paths %v, want %v", have, want)
	}
	for _, path := range have {
		if out.Paths[path].Get == nil {
			t.Errorf("GET %s is not documented", path)
		}
	}
	var unknown []string
	for _, r := range gen.UnknownPrefixes() {
		unknown = append(unknown, r.Path)
	}
	if want := []string{"/lost"}; !slices.Equal(unknown, want) {
		t.Errorf("reported as without prefix: %v, want %v", unknown, want)
	}
}
