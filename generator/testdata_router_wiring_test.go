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
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
)

// TestTestdata_RouterWiring: a router handed on through a field, a variable, a
// copy, a callback, a helper's result or an http.Handler keeps its prefix and its
// guards. What the program serves and is not read (a method value) is reported.
//
// The lists of what each program serves are compared in ValidOpenAPIDocument;
// this one names the shapes.
func TestTestdata_RouterWiring(t *testing.T) {
	for _, tc := range []struct {
		name          string
		guarded, open []string
		reported      []string
	}{
		{
			name: "router_wiring_chi",
			guarded: []string{"/guarded/helped", "/with/slice", "/with/field", "/with/package", "/with-mounted/x",
				"/with-callback/copy", "/with-callback/mounted/x"},
			open: []string{"/outer", "/nested/inner", "/helper", "/callback/short/x", "/callback/typed/x",
				"/returned-a", "/returned-b", "/handed/x", "/with-callback/open", "/branch/first", "/branch/second",
				"/switch/first", "/switch/second", "/as-handler/x", "/as-mux/", "/as-mux/x"},
			reported: []string{"/method-value"},
		},
		{
			name: "router_wiring_gin",
			open: []string{"/field/x", "/field-prefix/x", "/again/before", "/again/below/after", "/twice/a/x", "/twice/a/b/y",
				"/copy", "/copied/copy", "/constant/x", "/one/in", "/one/below/x", "/other/in", "/other/below/x",
				"/table/one", "/table/two", "/callback-a/x", "/callback-b/y", "/both-a/1", "/both-a/2", "/both-b/1", "/both-b/2",
				"/direct", "/handed", "/late/stored", "/late/deferred", "/stripped/users", "/writes",
				"/based", "/based-group/x"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGenerator(nil)
			out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", tc.name))
			if err != nil {
				t.Fatal(err)
			}
			run := copiedRun{out: out}
			got := slices.Sorted(slices.Values(mapPathKeys(out.Paths)))
			if want := slices.Sorted(slices.Values(slices.Concat(tc.guarded, tc.open))); !slices.Equal(got, want) {
				t.Fatalf("paths\n got  %v\n want %v", got, want)
			}
			for _, p := range tc.guarded {
				if run.security(t, p) == "" {
					t.Errorf("%s: open, want guarded", p)
				}
			}
			for _, p := range tc.open {
				if s := run.security(t, p); s != "" {
					t.Errorf("%s: %q, want open", p, s)
				}
			}
			var reported []string
			for _, r := range g.engine.GetUnresolvedPaths() {
				reported = append(reported, r.Path)
				if !strings.Contains(r.Position, "main.go:") {
					t.Errorf("%s is reported without its place: %q", r.Path, r.Position)
				}
			}
			if !slices.Equal(reported, tc.reported) {
				t.Errorf("reported %v, want %v", reported, tc.reported)
			}
			if n := len(g.engine.StrictFindings([]engine.StrictCategory{engine.StrictPaths, engine.StrictSecurity})); (n > 0) != (len(tc.reported) > 0) {
				t.Errorf("%d strict findings", n)
			}
		})
	}
}
