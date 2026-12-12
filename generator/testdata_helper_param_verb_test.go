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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// documentedVerbs lists the verbs a path item documents, in a fixed order.
func documentedVerbs(item intspec.PathItem) []string {
	var verbs []string
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"} {
		if opFor(item, m) != nil {
			verbs = append(verbs, m)
		}
	}
	return verbs
}

// assertExactVerbs checks every path documents exactly the verbs listed for it.
func assertExactVerbs(t *testing.T, out *spec.OpenAPISpec, want map[string][]string) {
	t.Helper()
	for path, verbs := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if got := documentedVerbs(item); !slices.Equal(got, verbs) {
			t.Errorf("%s: documented %v, want %v", path, got, verbs)
		}
	}
}

// TestTestdata_HelperParamVerb pins issue #694: a verb that reaches the
// registration as a helper's parameter is the verb the caller passed, at each
// call site. Every route here took the POST default before. A value only known
// at runtime still keeps that default (golden rule #7), and neither the head nor
// the continuation of a mux chain adds a verb nobody wrote. A known value that
// names no verb is the router's verb, not a POST: a one-call registration
// (chi's Method) documents no operation for it (issue #766). A mux chain still
// keeps the default there; it composes the route across calls and is outside
// that gate.
func TestTestdata_HelperParamVerb(t *testing.T) {
	t.Run("mux", func(t *testing.T) {
		out := loadTestdata(t, "helper_param_verb", spec.DefaultMuxConfig())
		noDanglingRefs(t, out)
		assertExactVerbs(t, out, map[string][]string{
			"/paramverb": {"DELETE"},
			// One helper, two invocations, each with its own verb: on two paths,
			// on one path passed in, and on one path written in the helper with
			// the verb at the head and at the tail of the chain.
			"/twice/put":   {"PUT"},
			"/twice/patch": {"PATCH"},
			"/same":        {"PUT", "PATCH"},
			"/fixedfirst":  {"PUT", "PATCH"},
			"/fixedlast":   {"PUT", "PATCH"},
			// A project constant, and a verb forwarded one helper deeper by two
			// invocations passing the same verb on different paths.
			"/constverb":  {"DELETE"},
			"/forwarded":  {"GET"},
			"/forwarded2": {"GET"},
			// Forwarded one helper deeper with different verbs, the verb at the
			// tail of a chain whose head forwards nothing.
			"/fwdlast": {"PUT", "PATCH"},
			// Honest: no verb was named, so the default stays.
			"/notverb":     {"POST"},
			"/runtimeverb": {"POST"},
			// On a package-level router the helper is handed no router, so no
			// argument sits above the registration: each invocation is still
			// told apart, directly and one helper deeper. The "everything"
			// invocation keeps the default beside the named verbs.
			"/pkgsame": {"POST", "PUT", "PATCH"},
			"/pkgpath": {"PUT", "PATCH"},
			"/pkgfwd":  {"GET", "DELETE"},
		})
		if n := len(out.Paths); n != 15 {
			t.Errorf("paths = %d, want 15; have %v", n, mapPathKeys(out.Paths))
		}
	})

	t.Run("chi", func(t *testing.T) {
		out := loadTestdata(t, "helper_param_verb", spec.DefaultChiConfig())
		noDanglingRefs(t, out)
		assertExactVerbs(t, out, map[string][]string{
			"/chiverb":        {"DELETE"},
			"/chitwice":       {"PUT", "PATCH"},
			"/chiconst":       {"DELETE"},
			"/chiruntimeverb": {"POST"},
		})
		// Method("everything", …) serves that verb only: no POST is invented
		// for it (issue #766).
		if _, ok := out.Paths["/chinotverb"]; ok {
			t.Errorf("/chinotverb documented %v; a known non-verb value is no operation", documentedVerbs(out.Paths["/chinotverb"]))
		}
		if n := len(out.Paths); n != 4 {
			t.Errorf("paths = %d, want 4; have %v", n, mapPathKeys(out.Paths))
		}
	})
}
