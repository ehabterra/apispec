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

// TestTestdata_FieldRouterMounted: a router read from a struct field is handed
// to a function and mounted by another read of the field. Its route has the
// mount's prefix.
func TestTestdata_FieldRouterMounted(t *testing.T) {
	gen := NewGenerator(spec.DefaultChiConfig())
	out, err := gen.GenerateFromDirectory("../testdata/field_router_mounted")
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	for _, path := range []string{"/rooted", "/v1/nested", "/built/own", "/built/extra", "/shadowed", "/api/lost"} {
		if item, ok := out.Paths[path]; !ok || item.Get == nil {
			t.Errorf("GET %s is not documented", path)
		}
	}
	if unknown := gen.UnknownPrefixes(); len(unknown) != 0 {
		t.Errorf("reported %+v, want none", unknown)
	}
}
