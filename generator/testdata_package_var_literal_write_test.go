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
	"sort"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_PackageVarLiteralWrite locks in issue #801: a package variable
// that a package-level function literal reassigns is not documented by its
// initializer. The literal has no function record, so its writes were seen
// nowhere and every header it names documented the value it merely starts
// with.
//
// A literal that writes a shadowing local leaves the package variable alone,
// and a variable written nowhere keeps its initializer: the fix is the write,
// not a blanket suppression of package variables.
func TestTestdata_PackageVarLiteralWrite(t *testing.T) {
	out := loadTestdata(t, "package_var_literal_write", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	for path, want := range map[string][]string{
		"/range-key":    nil,
		"/range-value":  nil,
		"/range-shadow": {"X-Range-Shadow-Initial"},
		"/mutable":      nil,
		"/nested":       nil,
		"/deep":         nil,
		"/shadowed":     {"X-Shadow-Initial"},
		"/steady":       {"X-Steady"},
	} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		resp, ok := op.Responses["200"]
		if !ok {
			t.Errorf("GET %s: 200 missing; have %v", path, responseKeys(op.Responses))
			continue
		}
		got := make([]string, 0, len(resp.Headers))
		for name := range resp.Headers {
			got = append(got, name)
		}
		sort.Strings(got)
		if !slices.Equal(got, want) && (len(got) > 0 || len(want) > 0) {
			t.Errorf("GET %s: headers = %v, want %v", path, got, want)
		}
	}
}
