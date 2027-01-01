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

// TestTestdata_HeldWithHelperChi locks in a helper that keeps chi's With in a
// variable and registers through it (#1247). The registration hangs under the
// one With call in the helper, so every call of the helper reached it with the
// same identity, and only the first was documented.
func TestTestdata_HeldWithHelperChi(t *testing.T) {
	out := loadTestdata(t, "held_with_helper_chi", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"/a", "/b", // the reported case
		"/c", "/d", // the same without the variable
		"/twice/a", "/twice/b", // a held router made from a held router
		"/forward/a", "/forward/b", "/forward/twice/a", "/forward/twice/b", // the helper called through another
		"/handler/a", "/handler/b", "/forward/handler/a", "/forward/handler/b", // every argument is a parameter
		"/joined/a", "/joined/b", // the path is a local built from the parameter
		"/mounted/a", "/mounted/b", // a sub-router mounted on the held router
		"/ctor/a", "/ctor/b", // a constructor that forwards only the router
		"/local/a", "/local/b", // the helper is a local function value
		"/sub/e", "/sub/f", "/sub/g", "/sub/h", // the helper is handed a held router
	}
	for _, p := range want {
		if opFor(out.Paths[p], "GET") == nil {
			t.Errorf("GET %s: expected operation, missing", p)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("expected %d paths, got %d: %v", len(want), len(out.Paths), mapPathKeys(out.Paths))
	}
}
