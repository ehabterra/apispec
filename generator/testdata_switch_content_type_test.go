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
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
	intspec "github.com/ehabterra/apispec/internal/spec"
)

// mediaByStatus renders an operation's responses as "200[a,b] 201[c]".
func mediaByStatus(op *intspec.Operation) string {
	var out []string
	for _, status := range slices.Sorted(maps.Keys(op.Responses)) {
		types := slices.Sorted(maps.Keys(op.Responses[status].Content))
		out = append(out, fmt.Sprintf("%s[%s]", status, strings.Join(types, ",")))
	}
	return strings.Join(out, " ")
}

// TestTestdata_SwitchContentType: a Content-Type set in each arm of a switch or
// an if stays with the write after them (issue #1323).
func TestTestdata_SwitchContentType(t *testing.T) {
	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = filepath.Join("..", "testdata", "switch_content_type")
	out, err := engine.NewEngine(cfg).GenerateOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	for path, want := range map[string]string{
		// A `break` to the end of its own switch ends the arm there, and what
		// it set is sent: the shape of one responder every route shares
		// (issue #1323).
		"/item-break":   "200[application/javascript,application/json,application/xml]",
		"/envelope":     "200[application/javascript,application/json,application/xml] 429[]",
		"/break-first":  "200[application/json,application/xml]",
		"/break-named":  "200[application/json,application/xml,application/yaml]",
		"/break-inner":  "200[application/json,application/xml,application/yaml]",
		"/break-select": "200[application/json,application/xml,application/yaml]",
		// Read as before: a `break` out of a loop around the switch, a write
		// ahead of the `break`, an earlier type beside one, and a
		// `fallthrough`.
		"/break-out":     "200[application/json]",
		"/break-written": "200[application/yaml]",
		"/falls":         "200[text/plain; charset=utf-8]",
		"/falls-unless":  "200[text/plain; charset=utf-8]",
		"/falls-empty":   "200[text/plain; charset=utf-8]",
		"/breaks":        "200[text/csv]",
		"/item":          "200[application/javascript,application/json,application/xml]",
		"/other":         "200[application/javascript,application/json,application/xml]",
		"/arms":          "200[application/json,application/xml]",
		"/status":        "201[application/xml,text/csv]",
		"/encoder":       "200[application/javascript,application/json]",
		"/no-default":    "200[application/json,application/xml]",
		"/kept":          "200[application/json,text/csv]",
		"/replaced":      "200[application/json,application/xml]",
		"/overridden":    "200[text/markdown]",
		"/own-write":     "200[application/xml,text/csv] 202[application/json]",
		// A type the arm always replaces is not listed.
		"/replaced-in-arm":     "200[application/xml,text/csv]",
		"/replaced-past-break": "200[application/xml,text/csv]",
		// A handler that can end ahead of the write keeps the earlier type.
		"/early-write":     "200[application/json,application/xml,text/csv]",
		"/early-write-201": "200[text/csv] 201[application/json,application/xml]",
		"/early-return":    "200[text/csv] 201[application/json,application/xml]",
		"/no-exit":         "201[application/json,application/xml]",
		"/in-loop":         "200[application/json,application/xml,text/csv]",
		// A `goto`, a write ahead of the types, and an arm that answers itself:
		// what is sent stays.
		"/jump":        "200[text/csv]",
		"/jump-status": "201[text/csv] 204[]",
		"/late":        "200[text/plain; charset=utf-8]",
		"/pdf":         "200[application/pdf,text/csv]",
	} {
		if got := mediaByStatus(opAt(t, out, "GET", path)); got != want {
			t.Errorf("GET %s: %s, want %s", path, got, want)
		}
	}
}

// The same on the other routers: the types go out under the status written
// after the switch, and under no other.
func TestTestdata_SwitchContentTypeFrameworks(t *testing.T) {
	for _, framework := range []string{"gin", "echo", "fiber", "chi", "mux"} {
		t.Run(framework, func(t *testing.T) {
			cfg := engine.DefaultEngineConfig()
			cfg.InputDir = filepath.Join("..", "testdata", "switch_content_type_"+framework)
			out, err := engine.NewEngine(cfg).GenerateOpenAPI()
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			if framework == "gin" {
				media := opAt(t, out, "GET", "/text").Responses["200"].Content["application/json"]
				if media.Schema == nil || media.Schema.Type == "string" {
					t.Errorf("GET /text: application/json schema %+v", media.Schema)
				}
			}
			want := "201[application/xml,text/csv]"
			if got := mediaByStatus(opAt(t, out, "GET", "/status")); got != want {
				t.Errorf("GET /status: %s, want %s", got, want)
			}
		})
	}
}
