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

// TestTestdata_CallReturnOrigin locks in issue #640: a router whose
// constructor returns a composite literal, passed to a registering function
// and then mounted, keeps the mount's prefix.
//
//	comp := New()             // return &Router{mux: chi.NewRouter()}
//	V1(comp)                  // V1 registers /x on its parameter
//	root.Mount("/comp", comp)
//
// The parameter binding traced comp into New's return and came out with the
// literal's type name, so V1's route had no producer and was documented at
// "/x". The returned-call and returned-variable shapes, which already
// resolved, are asserted alongside, as is a helper returning one of two
// routers, which must not be bound to either.
func TestTestdata_CallReturnOrigin(t *testing.T) {
	out := loadTestdata(t, "call_return_origin", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"/comp/x",         // composite literal returned by a function
		"/method/m",       // composite literal returned by a method
		"/wrapped/y",      // a call returned (control)
		"/plain/p",        // a framework call returned (control)
		"/namedcall/z",    // a local assigned from a call returned (control)
		"/nameddirect/nd", // registered on the result directly (control)
		"/pick",           // negative: one of two routers, neither prefix
		// Change detector: Named returns a local holding a composite literal.
		// The origin is that local, which no call produced, so the parameter
		// binding still finds no producer and the route stays at the root.
		// Flips to /named/n when a literal-assigned local gets a producer.
		"/n",
	}
	for _, path := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		op := opFor(item, "GET")
		if op == nil {
			t.Errorf("GET %s: operation missing", path)
			continue
		}
		if len(op.Responses) == 0 {
			t.Errorf("GET %s: no responses — the handler body did not travel with the route", path)
		}
	}

	// The defect documented the composite-literal routes at the root; the
	// negative case must not borrow either mount's prefix.
	for _, p := range []string{"/x", "/m", "/pa/pick", "/pb/pick"} {
		if _, ok := out.Paths[p]; ok {
			t.Errorf("path %q present: a route is under the wrong prefix", p)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("got %d paths, want %d: %v", len(out.Paths), len(want), mapPathKeys(out.Paths))
	}
}
