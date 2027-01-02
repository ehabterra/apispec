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
	"reflect"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_UserRouteLateHandler: a route the user's own pattern reads where
// the handler is named keeps what the handler sends, although the router is
// filled in at a later call where the handler is a variable (issue #1343).
func TestTestdata_UserRouteLateHandler(t *testing.T) {
	dir := filepath.Join("..", "testdata", "user_route_late_handler")
	cfg, err := spec.LoadAPISpecConfigOnto(filepath.Join(dir, "apispec.yaml"), spec.DefaultChiConfig())
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	out, err := NewGenerator(cfg).GenerateFromDirectory(dir)
	if err != nil {
		t.Fatalf("GenerateFromDirectory: %v", err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	// A wrapper that sends something of its own, around a handler that is not
	// known where it is registered, keeps what it sends.
	if op := opFor(out.Paths["/limited"], "GET"); op == nil {
		t.Errorf("GET /limited: missing")
	} else if _, ok := op.Responses["429"]; !ok {
		t.Errorf("GET /limited: 429 missing; have %v", responseCodesOf(op.Responses))
	}

	// What such a wrapper reads is still asked of the caller.
	if op := opFor(out.Paths["/logged"], "GET"); op != nil {
		var names []string
		for _, p := range op.Parameters {
			names = append(names, p.In+" "+p.Name)
		}
		slices.Sort(names)
		if want := []string{"query trace"}; !slices.Equal(names, want) {
			t.Errorf("GET /logged: parameters %v, want %v", names, want)
		}
	}

	// /logged and /traced are wrapped where the router is filled in, by a
	// wrapper that sends nothing.
	for _, path := range []string{"/users", "/users/{id}", "/logged", "/traced"} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Fatalf("GET %s: missing; have %v", path, mapPathKeys(out.Paths))
		}
		if resp, ok := op.Responses["200"]; !ok || resp.Content["application/json"].Schema == nil {
			t.Errorf("GET %s: 200 with a JSON body missing; have %v", path, responseCodesOf(op.Responses))
		}
		// auth is known only where the router is filled in, requireKey only
		// where the handler is named: both guard the route that has both.
		want := []spec.SecurityRequirement{{"BearerAuth": {}}}
		if path == "/users/{id}" {
			want = []spec.SecurityRequirement{{"BearerAuth": {}, "KeyAuth": {}}}
		}
		if op.Security == nil || !reflect.DeepEqual(*op.Security, want) {
			t.Errorf("GET %s: security = %v, want %v", path, op.Security, want)
		}
	}
}
