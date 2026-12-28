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

func TestTestdata_MuxPackageVerbSlice(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "mux_package_verb_slice", spec.DefaultMuxConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactVerbs(t, out, map[string][]string{
		"/pkg":           {"GET", "DELETE"},
		"/first":         {"GET", "DELETE"},
		"/path-handler":  {"GET", "DELETE"},
		"/handle":        {"GET", "DELETE"},
		"/api/nested":    {"GET", "DELETE"},
		"/consts":        {"PUT", "HEAD"},
		"/other":         {"PUT", "PATCH"},
		"/read":          {"POST", "PUT"},
		"/both":          {"POST"},
		"/explicit":      {"GET"},
		"/dispatch":      {"GET", "DELETE"},
		"/set-here":      {"GET", "PATCH"},
		"/sub-one":       {"POST"},
		"/deep/sub-deep": {"POST"},
		"/sub-two":       {"POST"},
		"/sub-three":     {"POST"},
		"/sub-literal":   {"PATCH"},
		"/sub-chained":   {"POST"},
		"/x":             {"POST"},
		"/sub-after":     {"POST"},
		"/held-route":    {"POST"},
		"/held-early":    {"POST"},
		"/accessor":      {"POST"},
		"/helper":        {"POST"},
		"/field":         {"POST"},
		"/map":           {"POST"},
		"/index":         {"POST"},
		"/reslice":       {"POST"},
		"/local":         {"POST"},
	})
	if len(out.Paths) != 29 {
		t.Errorf("got %d paths, want 29: %v", len(out.Paths), mapPathKeys(out.Paths))
	}
}
