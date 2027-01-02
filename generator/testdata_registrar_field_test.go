// Copyright 2027 Ehab Terra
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
	"slices"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_RegistrarFieldChi: the functions that register the routes are
// only called through a struct field. The router model alone finds the routes,
// and their handlers have to be read as anywhere (issue #1300).
func TestTestdata_RegistrarFieldChi(t *testing.T) {
	want := map[string]string{
		"GET /api/orders/{id}":     "200=Order 404=Problem",
		"POST /api/orders/":        "body=Order 201=Order 400",
		"GET /api/users/{id}":      "fields 200=User",
		"GET /api/users/closure":   "202=User",
		"GET /api/users/guarded":   "fields 200=User",
		"GET /api/users/wrapped":   "X-Token fields 200=User 403",
		"GET /api/members/{id}":    "fields 200=User",
		"GET /api/members/closure": "202=User",
		"GET /api/members/guarded": "fields 200=User",
		"GET /api/members/wrapped": "X-Token fields 200=User 403",
	}
	g := NewGenerator(nil)
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "registrar_field_chi"))
	if err != nil {
		t.Fatal(err)
	}
	if missing := g.UnresolvedPaths(); len(missing) != 0 {
		t.Errorf("reported as missing: %v", missing)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	short := func(content map[string]intspec.MediaType) string {
		for _, media := range content {
			if media.Schema != nil && media.Schema.Ref != "" {
				return "=" + media.Schema.Ref[strings.LastIndexByte(media.Schema.Ref, '_')+1:]
			}
		}
		return ""
	}
	got := map[string]string{}
	for _, at := range operationSet(out) {
		verb, path, _ := strings.Cut(at, " ")
		op := opAt(t, out, verb, path)
		var read []string
		for _, p := range op.Parameters {
			if p.In != "path" {
				read = append(read, p.Name)
			}
		}
		slices.Sort(read)
		if op.RequestBody != nil {
			read = append(read, "body"+short(op.RequestBody.Content))
		}
		var codes []string
		for code, response := range op.Responses {
			codes = append(codes, code+short(response.Content))
		}
		slices.Sort(codes)
		got[at] = strings.Join(append(read, codes...), " ")
	}
	for at, w := range want {
		if got[at] != w {
			t.Errorf("%s has %q, want %q", at, got[at], w)
		}
	}
	// Nothing else: unused registers a route too, and nothing calls it.
	if len(got) != len(want) {
		t.Errorf("%d operations, want %d: %v", len(got), len(want), got)
	}
}
