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
)

// TestTestdata_ConvertedStatus: a status is read through the conversions that
// keep it, and not through one that may cut it off (issue #1295).
func TestTestdata_ConvertedStatus(t *testing.T) {
	g := NewGenerator(nil)
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "converted_status"))
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	for at, want := range map[string]string{
		"/created": "201", "/relayed": "202", "/short": "203", "/named": "409", "/branch": "200 201",
		"/rewritten": "default", "/rewritten/relayed": "default", "/computed": "default",
		"/shadowed": "201", "/shadowed/local": "203",
		"/cut": "default", "/wide": "default", "/fail": "409",
	} {
		op := opAt(t, out, "GET", at)
		if op == nil {
			continue
		}
		var codes []string
		for code := range op.Responses {
			codes = append(codes, code)
		}
		slices.Sort(codes)
		if got := strings.Join(codes, " "); got != want {
			t.Errorf("%s answers %q, want %q", at, got, want)
		}
	}
}
