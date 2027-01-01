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

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_RouteListRuntime pins registrations whose path is in a list that
// the program reads from a file (issue #1085). Each stands for as many routes as
// the file has entries, and was documented as one made-up path, /api/{Pattern},
// with no report.
func TestTestdata_RouteListRuntime(t *testing.T) {
	gen := NewGenerator(spec.DefaultGinConfig())
	out, err := gen.GenerateFromDirectory(filepath.Join("..", "testdata", "route_list_runtime_gin"))
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	assertExactOperations(t, out, map[string][]string{
		"/api/plugins/{n}": {"GET"},           // a text says where they all are
		"/api/base":        {"GET"},           // one setting, at its default
		"/api/{path}":      {"GET", "DELETE"}, // one value of a map, one entry
		"/api/known":       {"GET"},
		"/api/more":        {"GET"},
		"/api/first":       {"PATCH"}, // the known entry of a list that grows
	})
	var got []string
	for _, r := range gen.UnresolvedPaths() {
		got = append(got, r.Method+" "+r.Path)
		if !strings.Contains(r.Reason, "list that is filled when the program runs") {
			t.Errorf("%s %s: reported for another reason: %s", r.Method, r.Path, r.Reason)
		}
	}
	slices.Sort(got)
	want := []string{"GET /api/added/{Pattern}", "GET /api/{Pattern}", "PATCH /api/{Pattern}", "POST /api/{Pattern}", "PUT /api/{n}"}
	if !slices.Equal(got, want) {
		t.Errorf("reported %v, want %v", got, want)
	}
}
