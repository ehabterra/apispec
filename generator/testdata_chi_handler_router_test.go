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
)

// TestTestdata_ChiHandlerRouter keeps the response of a chi handler that builds
// its own router. The path set is exact, and the handler's 201 stays.
func TestTestdata_ChiHandlerRouter(t *testing.T) {
	out := loadTestdata(t, "chi_handler_router", intspec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	have := mapPathKeys(out.Paths)
	slices.Sort(have)
	want := []string{"/items"}
	if !slices.Equal(have, want) {
		t.Fatalf("paths\n have %v\n want %v", have, want)
	}
	op := opFor(out.Paths["/items"], "POST")
	if op == nil {
		t.Fatal("POST /items missing")
	}
	if _, ok := op.Responses["201"]; !ok {
		t.Errorf("POST /items responses = %v, want 201", statusKeys(op))
	}
	if _, ok := op.Responses["default"]; ok {
		t.Errorf("POST /items answers default; the handler's 201 was lost")
	}
	for path, item := range out.Paths {
		for _, method := range []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"} {
			if opFor(item, method) == nil {
				continue
			}
			if path != "/items" || method != "POST" {
				t.Errorf("%s %s is documented, and nothing in the fixture serves it", method, path)
			}
		}
	}
}
