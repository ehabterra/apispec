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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_HandlerValueReach: which handlers a route documents when a loop
// brings a write to a registration written above it, when the function that
// wraps the handler was given another it never uses, and when a variable is
// called nil (issue #814).
func TestTestdata_HandlerValueReach(t *testing.T) {
	t.Run("detected", func(t *testing.T) {
		checkHandlerValueReach(t, loadTestdata(t, "handler_value_reach", nil))
	})
	t.Run("net/http config", func(t *testing.T) {
		checkHandlerValueReach(t, loadTestdata(t, "handler_value_reach", spec.DefaultHTTPConfig()))
	})
}

func checkHandlerValueReach(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	for path, want := range map[string][]string{ // every body of the 200
		"/post":       {"Cat", "Dog"}, // the body's write runs before the post statement
		"/primary":    {"Cat"},
		"/chained":    {"Cat"}, // nor the rest of a variadic parameter's arguments
		"/fallback":   {"Cat", "Dog"},
		"/nil":        {"Dog"},
		"/nil/typed":  {"Dog"},
		"/own/held":   {"Cat"},
		"/own/inline": {"Cat"},
	} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		var got []string
		for _, ref := range responseRefTargets(out, op.Responses["200"]) {
			got = append(got, ref[strings.LastIndex(ref, "_")+1:])
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("GET %s: 200 documents %v, want exactly %v", path, got, want)
		}
		// Only never answers 418, and nothing registers it. /own/inline has it
		// today: the middleware's call to next.ServeHTTP goes through an
		// interface the module declares, which the tree follows into every
		// implementer (LIMITATIONS.md). Expect no 418 there once that call's
		// receiver is resolved.
		_, leaked := op.Responses["418"]
		if known := path == "/own/inline"; leaked != known {
			t.Errorf("GET %s: never's 418 documented = %v, want %v", path, leaked, known)
		}
	}
}
