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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_SwitchTagStatus guards issue #933: a response that sends the
// value a switch tests goes under the status of its case, and stays under
// `default` where the switch does not say what is sent.
func TestTestdata_SwitchTagStatus(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		config  *spec.APISpecConfig
		// statuses is each route's responses with their body's component, ""
		// for a body that is no component.
		statuses map[string]map[string]string
	}{
		{"switch_tag_status", spec.DefaultHTTPConfig(), map[string]map[string]string{
			"/field":    {"401": "Body", "429": "Problem"},
			"/several":  {"401": "", "403": ""},
			"/fallen":   {"404": "", "410": ""},
			"/assigned": {"423": "Body"},
			// The switch is in a helper, between the handler and the reply.
			"/narrowed": {"401": "Body"},
			// The helper sends another code than the one tested.
			"/remapped":   {"403": "Body"},
			"/hidden":     {"500": "Body"},
			"/reassigned": {"default": "Body"},
			"/reset":      {"default": "Body"},
			"/other":      {"default": "Body"},
			"/fallback":   {"default": "Body"},
			"/looped":     {"default": "Body"},
		}},
		{"switch_tag_status_gin", spec.DefaultGinConfig(), map[string]map[string]string{
			"/session": {"200": "H", "401": "ErrBody", "429": "ErrBody"},
			"/local":   {"200": "H", "429": "ErrBody"},
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.config)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			for path, want := range tc.statuses {
				op := opFor(pathItem(t, out, path), "GET")
				if op == nil {
					t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
					continue
				}
				got := map[string]string{}
				for status, response := range op.Responses {
					got[status] = ""
					for _, media := range response.Content {
						if media.Schema != nil && media.Schema.Ref != "" {
							got[status] = media.Schema.Ref[strings.LastIndex(media.Schema.Ref, "_")+1:]
						}
					}
				}
				if !maps.Equal(got, want) {
					t.Errorf("GET %s answers %v (%v), want %v", path, slices.Sorted(maps.Keys(got)), got, want)
				}
			}
		})
	}
}
