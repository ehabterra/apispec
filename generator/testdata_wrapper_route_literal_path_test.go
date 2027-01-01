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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_WrapperRouteLiteralPath pins a house-router route wrapper whose
// method writes fixed text around its path parameter (issue #630):
//
//	func (r *Router) Join(p string, h http.HandlerFunc) { r.chi.Get(path.Join("/fixed", p), h) }
//
// A derived wrapper records only which parameter feeds the path, so applying it
// documented the caller's argument alone — `/users` — a route at a path the
// server does not serve. None of the literal shapes may leave a route at the
// bare caller path; the forwarding and receiver-helper controls still do.
func TestTestdata_WrapperRouteLiteralPath(t *testing.T) {
	out := loadTestdata(t, "wrapper_route_literal_path", spec.DefaultChiConfig())
	noDanglingRefs(t, out)

	for _, bare := range []string{"/users", "/orders", "/carts", "/books", "/formatted", "/concat"} {
		if _, ok := out.Paths[bare]; ok {
			t.Errorf("%s documented at the bare caller path; the wrapper writes fixed text around it", bare)
		}
	}
	for _, control := range []string{"/plain", "/helper", "/ident"} {
		// At its own path, under the verb the method registers (issue #850).
		if item, ok := out.Paths[control]; !ok || item.Get == nil || item.Post != nil {
			t.Errorf("control %s is not documented as GET alone; have %v", control, mapPathKeys(out.Paths))
		}
	}

	// Where the inner registration's path resolves, it is the one documented:
	// the fixed text is kept. A path.Join resolves once every argument does,
	// cleaned as path.Join cleans it (issue #708).
	want := []string{
		"/v2/orders", "/carts/", "/concat%s",
		"/fixed/users", "/hop/books",
		"/fixed/a", // Join("/a/"): the trailing slash is dropped
		"/fixed/c", // Join("/b/../c"): the parent step is collapsed
		"/only",    // the module's own Join, read through its body
		"/v3/formatted",
		// A part that is only known when the program runs is named.
		"/fixed/{ROUTE}", "/x/{ROUTE}",
	}
	for _, p := range want {
		if item, ok := out.Paths[p]; !ok || item.Get == nil {
			t.Errorf("GET %s missing; have %v", p, mapPathKeys(out.Paths))
		}
	}

	// Negative cases. A runtime argument — the caller's os.Getenv, or one
	// written into the Join — must not leave the route at the literal part
	// alone. Neither the uncleaned path
	// nor the module's own Join read as path.Join may appear.
	for _, never := range []string{"/fixed", "/x", "/fixed/a/", "/fixed/b/../c", "/neg/only"} {
		if _, ok := out.Paths[never]; ok {
			t.Errorf("%s must not be documented", never)
		}
	}

	allowed := map[string]bool{"/plain": true, "/helper": true, "/ident": true}
	for _, p := range want {
		allowed[p] = true
	}
	for path := range out.Paths {
		if !allowed[path] {
			t.Errorf("unexpected path %q", path)
		}
	}
}
