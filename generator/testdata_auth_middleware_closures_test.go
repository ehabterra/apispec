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

// TestTestdata_AuthMiddlewareClosuresChi locks in #984: a middleware variable
// read inside a nested function (chi's Route and Group callbacks, a closure in
// a closure, in a method) is read from the declaration around it, where the
// closure's own writes are filed. Routes were documented as open.
func TestTestdata_AuthMiddlewareClosuresChi(t *testing.T) {
	out, unresolved, _ := generateReassignedRefs(t, "auth_middleware_closures_chi", spec.DefaultChiConfig())
	checkReassigned(t, out, []reassignedCase{
		// Bearer.
		{"/route/jwt", "GET", true},
		{"/group-jwt", "GET", true},
		{"/gwith-jwt", "GET", true},
		{"/n1/n2/jwt", "GET", true},
		{"/m/jwt", "GET", true},
		{"/mv/jwt", "GET", true},
		{"/above/jwt", "GET", true},
		{"/ownonly/jwt", "GET", true},
		{"/ownseq/jwt", "GET", true},
		{"/inw/jwt", "GET", true},
		{"/stored/jwt", "GET", true},
		{"/loop-jwt", "GET", true},
		// A sibling closure reads the outer variable, not the other's own.
		{"/own2/jwt", "GET", true},
		// Open: no middleware, or the closure's own `mw := rate()`.
		{"/gwith-open", "GET", false},
		{"/n1/open", "GET", false},
		{"/basic-open", "GET", false},
		{"/own/open", "GET", false},
		{"/ownseq/open", "GET", false},
		{"/b2/open", "GET", false},
		// Undecided, reported: a write below the closure, a branch above it, a
		// read after a closure that writes the variable.
		{"/b1/unknown", "GET", false},
		{"/br/unknown", "GET", false},
		{"/inw-after-unknown", "GET", false},
		// Unknown, verbose list only: the declaration's own parameter.
		{"/dp/unknown", "GET", false},
		// The declaration's own parameter, set above the callback.
		{"/declparam-set-jwt/x", "GET", true},
		// The receiver written above, read in the method and in a closure.
		{"/recv-jwt", "GET", true},
		// A closure of the method reads the receiver, or a parameter named like
		// it that holds what the caller passed: undecided, and reported.
		{"/recv-closure-jwt", "GET", false},
		{"/recv-litparam-open", "GET", false},
	})
	checkReported(t, "auth_middleware_closures_chi", unresolved, map[string]string{
		"/b1": "mw", "/br": "mw", "/inw-after-unknown": "mw", "/recv-closure-jwt": "mw", "/recv-litparam-open": "mw",
	})
}
