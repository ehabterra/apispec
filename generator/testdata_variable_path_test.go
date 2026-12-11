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
	"strings"
	"testing"
)

// TestTestdata_VariablePath locks in reading a registration path out of a local
// variable (issue #431).
//
// Before it, `p := "/users"` two lines above the registration was treated as
// unreadable: reported and left out by #428 when it was one operand of a
// concatenation, and — when the whole path was the variable — rendered as the
// variable's TYPE, so `/string` appeared in the document as an endpoint.
//
// The fixture puts the resolvable and the genuinely ambiguous side by side,
// because the value of this change is that they end up different.
func TestTestdata_VariablePath(t *testing.T) {
	out, gen := generateWithReports(t, "variable_path")
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for _, want := range []string{
		"/users",     // the whole path in one variable
		"/bare",      // the same, passed as the bare argument
		"/aliased",   // an alias chain
		"/api/items", // a variable prefix with a literal tail
		"/v2/joined", // a variable assembled from parts that all resolve
	} {
		if _, ok := out.Paths[want]; !ok {
			t.Errorf("missing %s; documented %v", want, mapPathKeys(out.Paths))
		}
	}

	// Nothing may be documented under a variable's TYPE: that is the wrong
	// answer this replaces.
	for path := range out.Paths {
		if path == "/string" || strings.HasPrefix(path, "/string/") {
			t.Errorf("path %q is the variable's TYPE, not its value", path)
		}
	}

	// A write the registration never sees no longer makes its path ambiguous
	// (issue #436, reachability half): the second write is below the call in
	// straight-line code, so only the first can be the value there.
	t.Run("a write below the registration is not counted", func(t *testing.T) {
		if _, ok := out.Paths["/first/c"]; !ok {
			t.Errorf("missing /first/c; the write below the registration must not "+
				"make the path ambiguous; have %v", mapPathKeys(out.Paths))
		}
		// Same rule resolves the OUTER of the two shadowed registrations: the
		// inner block's write comes after it.
		if _, ok := out.Paths["/outer/a"]; !ok {
			t.Errorf("missing /outer/a; have %v", mapPathKeys(out.Paths))
		}
	})

	// A variable's value is read where it is assigned, not where the path is
	// registered: src is written again after copied and joinedLate took it.
	// Reading src at the registration documented /after for both. And a
	// variable extended from itself reads the write before the statement.
	t.Run("a right-hand side is read at its assignment", func(t *testing.T) {
		for _, want := range []string{"/before/v", "/before/cat", "/grown/more"} {
			if _, ok := out.Paths[want]; !ok {
				t.Errorf("missing %s; have %v", want, mapPathKeys(out.Paths))
			}
		}
		for path := range out.Paths {
			if strings.HasPrefix(path, "/after") {
				t.Errorf("path %q took a value written after the variable was assigned", path)
			}
		}
	})

	// A shadow declared in the registration's own block dominates it: the
	// outer write is overwritten on every path there, whichever binding it
	// belongs to, so the inner value is the value (#579).
	t.Run("a shadow dominating the registration resolves", func(t *testing.T) {
		if _, ok := out.Paths["/inner/b"]; !ok {
			t.Errorf("/inner/b missing; have %v", mapPathKeys(out.Paths))
		}
		if _, ok := out.Paths["/{shadowed}/b"]; ok {
			t.Error("/{shadowed}/b is documented: the dominating inner write did not resolve it")
		}
	})

	// CHANGE DETECTOR, not an endorsement (#436): a shadow declared in an arm
	// the registration is NOT in never reaches it, but assignments are matched
	// by NAME and `Assignment` records no token, so `:=` and `=` look alike and
	// the arm's write reads as a second value. The route keeps a placeholder —
	// approximate, never wrong. Flip when bindings are recorded.
	t.Run("a shadow in another arm is not distinguished yet", func(t *testing.T) {
		if _, ok := out.Paths["/outer2/d"]; ok {
			t.Error("/outer2/d now resolves — assignments are matched per binding; " +
				"assert it properly here and close #436")
		}
		if _, ok := out.Paths["/{arm}/d"]; !ok {
			t.Errorf("/{arm}/d is gone — the route must stay documented "+
				"(approximately) while its prefix is unreadable; have %v", mapPathKeys(out.Paths))
		}
	})

	// The two that cannot be read are reported rather than guessed at: one
	// assigned in two branches, one assigned from a call.
	reports := gen.UnresolvedPaths()
	if len(reports) != 2 {
		t.Fatalf("want the ambiguous and the runtime-built registrations reported, got %d: %+v",
			len(reports), reports)
	}
	handlers := map[string]bool{}
	for _, r := range reports {
		handlers[r.Handler[strings.LastIndexByte(r.Handler, '.')+1:]] = true
		if r.Position == "" {
			t.Errorf("report %+v should locate the registration", r)
		}
	}
	for _, want := range []string{"ambiguous", "fromCall"} {
		if !handlers[want] {
			t.Errorf("handler %s should be reported; got %v", want, handlers)
		}
	}
	// Neither may be documented at whichever branch the walk saw last.
	for _, notWanted := range []string{"/first", "/second", "/built"} {
		if _, ok := out.Paths[notWanted]; ok {
			t.Errorf("%s is documented, but the path is not knowable — picking one is a guess", notWanted)
		}
	}
}
