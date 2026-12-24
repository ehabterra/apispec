// Copyright 2026 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package generator

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_GenericReceiverRoutes guards issue #869: the methods of a generic
// type register the same operations as those of a type without parameters.
func TestTestdata_GenericReceiverRoutes(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_receiver_routes", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	compared := 0
	for path := range out.Paths {
		name, ok := strings.CutPrefix(path, "/plain/")
		if !ok {
			continue
		}
		twin := pathItem(t, out, "/generic/"+name)
		for _, verb := range []string{"GET", "POST", "PUT"} {
			want, got := opFor(out.Paths[path], verb), opFor(twin, verb)
			if (want == nil) != (got == nil) {
				t.Errorf("%s /generic/%s documented: %v, %s: %v", verb, name, got != nil, path, want != nil)
				continue
			}
			if want == nil {
				continue
			}
			compared++
			if got.Summary != want.Summary {
				t.Errorf("%s /generic/%s: summary %q, want %q", verb, name, got.Summary, want.Summary)
			}
			for _, part := range [][2]any{{got.RequestBody, want.RequestBody}, {got.Responses, want.Responses}} {
				a, _ := json.Marshal(part[0])
				b, _ := json.Marshal(part[1])
				if string(a) != string(b) {
					t.Errorf("%s /generic/%s has %s, want %s", verb, name, a, b)
				}
			}
		}
	}
	if compared != 8 {
		t.Errorf("compared %d operations, want 8", compared)
	}

	made := opFor(pathItem(t, out, "/made/one"), "POST")
	if made == nil || made.RequestBody == nil || !responseRefsType(made.Responses, "Item") {
		t.Errorf("POST /made/one: want create's bodies, got %+v", made)
	}
	if pair := opFor(pathItem(t, out, "/pair"), "DELETE"); pair == nil || !responseRefsType(pair.Responses, "Item") {
		t.Errorf("DELETE /pair: want the Item response, got %+v", pair)
	}
}
