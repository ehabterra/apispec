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
	"maps"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// A gorilla/mux handler registered on a path prefix serves every path under it
// (#832). A router registered there is its own routes, and no operation at the
// prefix.
func TestTestdata_MuxPathPrefixHandler(t *testing.T) {
	out := loadTestdata(t, "mux_path_prefix_handler", spec.DefaultMuxConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := map[string]string{ // path -> method
		"/ok":                              "GET",
		"/func/{wildcard}":                 "POST", // no verb: the rule every registration follows
		"/files/{wildcard}":                "POST",
		"/get/{wildcard}":                  "GET",
		"/last/{wildcard}":                 "GET",
		"/handler/{wildcard}":              "GET",
		"/wrapped/{wildcard}":              "GET",
		"/noslash/{wildcard}":              "GET",
		"/held/{wildcard}":                 "GET",
		"/users/{id}/{wildcard}":           "GET",
		"/api/rest/{wildcard}":             "GET",
		"/api/own":                         "GET", // a path of its own, below the prefix
		"/api/items":                       "GET",
		"/outer/exact":                     "GET", // the prefix and the path join
		"/front/item":                      "GET", // a router in a field of the handler
		"/area/item":                       "GET", // a value that embeds a router
		"/mounted/item":                    "GET",
		"/handed/{wildcard}":               "GET", // a helper's handler, but not its routers
		"/handed-router/item":              "GET",
		"/handed-strip/handed-router/item": "GET",
		"/plain/again":                     "GET",
		"/passed/{wildcard}":               "GET",
		"/plain/item":                      "GET", // the router is given the whole path
	}
	have := mapPathKeys(out.Paths)
	slices.Sort(have)
	if paths := slices.Sorted(maps.Keys(want)); !slices.Equal(have, paths) {
		t.Fatalf("paths\n have %v\n want %v", have, paths)
	}
	for path, method := range want {
		if opFor(out.Paths[path], method) == nil {
			t.Errorf("%s %s missing", method, path)
		}
	}

	op := opFor(out.Paths["/users/{id}/{wildcard}"], "GET")
	for _, name := range []string{"id", "wildcard"} {
		if p := findParam(op, name); p == nil || p.In != "path" || !p.Required {
			t.Errorf("GET /users/{id}/{wildcard}: %s = %+v, want a required path parameter", name, p)
		}
	}
	if _, ok := op.Responses["202"]; !ok {
		t.Errorf("GET /users/{id}/{wildcard} lost its handler: %+v", op)
	}
}
