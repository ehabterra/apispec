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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ConstantPackageName guards values read from a package whose name
// differs from its directory (`package opid` in v2/): the declaration was looked
// up in v2/opid, so a status code landed under "default" (#1153). status/ and
// status/codes/ declare the same constant, so each must read its own.
func TestTestdata_ConstantPackageName(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "constant_package_name", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for path, status := range map[string]string{
		"/created":         "201",
		"/accepted":        "202",
		"/accepted-nested": "203",
		"/reset":           "205",
	} {
		op := opFor(out.Paths[path], "POST")
		if op == nil {
			t.Errorf("POST %s missing", path)
			continue
		}
		if _, ok := op.Responses[status]; !ok || len(op.Responses) != 1 {
			t.Errorf("POST %s responses = %v, want only %s", path, op.Responses, status)
		}
	}

	// GET /traced is registered with a path that is itself read from v2/.
	for path, want := range map[string]struct{ name, in string }{
		"/traced":     {"X-Trace", "header"},
		"/configured": {"page", "query"},
	} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing", path)
			continue
		}
		if len(op.Parameters) != 1 || op.Parameters[0].Name != want.name || op.Parameters[0].In != want.in {
			t.Errorf("GET %s parameters = %+v, want only %s %q", path, op.Parameters, want.in, want.name)
		}
	}

	// init assigns over the declared value, so it names no parameter.
	if op := opFor(out.Paths["/replaced"], "GET"); op == nil {
		t.Error("GET /replaced missing")
	} else if len(op.Parameters) != 0 {
		t.Errorf("GET /replaced parameters = %+v, want none", op.Parameters)
	}

	op := opFor(out.Paths["/problem"], "GET")
	if op == nil {
		t.Fatal("GET /problem missing")
	}
	if got := contentTypesOf(op, "200"); !slices.Equal(got, []string{"application/problem+json"}) {
		t.Errorf("GET /problem 200 content = %v, want only application/problem+json", got)
	}
}
