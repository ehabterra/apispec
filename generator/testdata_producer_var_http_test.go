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

// TestTestdata_ProducerVarHTTP covers issue #895 on net/http: a handler
// variable built by a library call (`h := http.TimeoutHandler(…)`) documents
// what the inline form does. A variable that no longer holds that call's value
// at the registration — overwritten with a conversion, with a value of its own
// type, a struct field written twice, a package variable built by a function
// that drops its argument — documents only the handler that is registered.
func TestTestdata_ProducerVarHTTP(t *testing.T) {
	out := loadTestdata(t, "producer_var_http", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	statuses := func(path string) []string {
		t.Helper()
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
		var got []string
		for status := range op.Responses {
			got = append(got, status)
		}
		slices.Sort(got)
		return got
	}

	inline := statuses("/timeout-inline")
	if !slices.Contains(inline, "201") {
		t.Fatalf("GET /timeout-inline statuses = %v, want one's 201 among them", inline)
	}
	if got := statuses("/timeout"); !slices.Equal(got, inline) {
		t.Errorf("GET /timeout statuses = %v, want the inline form's %v", got, inline)
	}

	for _, path := range []string{"/reassigned", "/reassigned-type", "/field", "/pkg-drop"} {
		if got := statuses(path); !slices.Equal(got, []string{"200"}) {
			t.Errorf("GET %s statuses = %v, want [200]: one is not the registered handler", path, got)
		}
	}
}
