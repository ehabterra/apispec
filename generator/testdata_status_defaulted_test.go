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
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// A helper that replaces a status in a branch sends it only when the branch is
// taken (issue #1294).
func TestTestdata_StatusDefaulted(t *testing.T) {
	out := loadTestdata(t, "status_defaulted", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	for path, want := range map[string][]string{
		"/created": {"201"},
		"/zero":    {"200"},
		"/local":   {"202"},
		// What the other value sends has the same body, so a "default" beside
		// the 200 would say nothing more, and is left out like any such one.
		"/unknown":         {"200"},
		"/direct/created":  {"201"},
		"/direct/zero":     {"200"},
		"/clamped/zero":    {"500"},
		"/clamped/missing": {"404"},
		"/later":           {"201"},
		"/later/zero":      {"200"},
		"/switched":        {"201", "202"},
		"/flagged":         {"201", "418"},
		"/rewritten":       {"200", "201"},
		"/always":          {"203"},
		"/shadowed":        {"201"},
		// Writes that one pass does not follow keep every value written.
		"/stepped":  {"200"},
		"/aliased":  {"200"},
		"/looped":   {"201", "202"},
		"/twice":    {"203"},
		"/either":   {"200", "203"},
		"/inside":   {"201", "203"},
		"/returned": {"201", "418"},
	} {
		op := out.Paths[path].Get
		if op == nil {
			t.Errorf("GET %s: no operation", path)
			continue
		}
		got := statusKeys(op)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("GET %s: responses %v, want %v", path, got, want)
		}
	}
}
