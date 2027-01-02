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
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

func mediaTypesByStatus(op *spec.Operation) string {
	var out []string
	for _, status := range slices.Sorted(maps.Keys(op.Responses)) {
		types := slices.Sorted(maps.Keys(op.Responses[status].Content))
		out = append(out, fmt.Sprintf("%s[%s]", status, strings.Join(types, ",")))
	}
	return strings.Join(out, " ")
}

func TestTestdata_ContentTypePaths(t *testing.T) {
	out := loadTestdata(t, "content_type_paths", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for path, want := range map[string]string{
		"/early-return":       "200[application/json,application/xml]",
		"/conditions":         "200[application/json,application/xml]",
		"/conditions-literal": "200[application/json,application/xml,text/plain; charset=utf-8]",
		"/status-arms":        "201[application/xml] 202[application/json]",
	} {
		op := opAt(t, out, "GET", path)
		if got := mediaTypesByStatus(op); got != want {
			t.Errorf("GET %s: %s, want %s", path, got, want)
		}
	}
}
