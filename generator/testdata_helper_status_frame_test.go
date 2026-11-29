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
	"sort"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_HelperStatusFrame locks in that a status the handler writes
// before calling a helper is the status the helper's body goes out under
// (issue #622).
//
// Pairing looked for a status on the body's own frame only, so on /branchy the
// 202 went out bodyless, Err took the implicit 200 and Item was dropped
// colliding with it there: measured before the fix, /branchy, /early and
// /methods were `200(Err) 202()`, /nested `200(Item) 201()`.
//
// The negative cases are the shapes where the handler's write is NOT the one in
// effect: written after the call, written on a branch the call does not always
// follow, or superseded by a write in the helper itself.
func TestTestdata_HelperStatusFrame(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "helper_status_frame", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	// status -> the body it carries: a schema name, "A|B" for an alternation of
	// both, "" for a bodyless response.
	want := map[string]map[string]string{
		// Each helper sends its body on one arm; both arms went out under the
		// 202, so it carries either.
		"/branchy": {"202": "Err|Item"},
		// One helper returns early; that leaves the helper, not the handler,
		// and both bodies still follow the 202.
		"/early": {"202": "Err|Item"},
		// The helpers as methods of a receiver.
		"/methods": {"202": "Err|Item"},
		// Two calls below the write.
		"/nested": {"201": "Item"},
		// A closure handler: the write and the call sit in a function literal.
		"/closure": {"202": "Item"},
		// The early-return arm's own status never reaches the call, so the
		// write above it still does.
		"/guarded": {"202": "Item", "400": ""},
		// A shared responder: the status traced in from each route reaches the
		// helper below it, one status per route.
		"/shared-created":  {"201": "Item"},
		"/shared-conflict": {"409": "Item"},
		// A status the handler writes but we cannot read: the body goes out
		// under it, so it is undetermined, not the implicit 200 (#369).
		"/unread": {"default": "Item"},
		// The helper's own status sits on an arm that returns before its
		// body, so the caller's status is the one the body goes out under.
		"/guarded-helper": {"202": "Item", "400": ""},
		// The helper's body is on an early-return arm above the frame's own
		// body: they never run together, so both are the 202's alternatives.
		"/helper-then-own": {"202": "Err|Item"},
		// Negative: the frame's own body claimed the status, and the helper's
		// body after it on the same path is a different response. It keeps the
		// implicit status it had before, whether the status was traced in from
		// a caller or written in the frame (#391).
		"/shared-both":     {"201": "Item", "200": "Err"},
		"/own-then-helper": {"202": "Item", "200": "Err"},
		// Negative: the helper's own status may precede its body, so the
		// caller's is not known to be in effect.
		"/maybe-helper": {"200": "Item", "202": "", "400": ""},
		// Negative: the status is written after the helper sent its body.
		"/status-after": {"200": "Item", "202": ""},
		// Negative: the status sits in a branch the call does not always
		// follow, so the body's status is not the 400.
		"/branch-status": {"200": "Item", "400": ""},
		// Negative: the helper's own write is the nearest one to its body.
		"/own-status": {"202": "", "409": "Err"},
	}

	for path, wantResponses := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		op := opFor(item, "POST")
		if op == nil {
			t.Errorf("POST %s: expected operation, missing", path)
			continue
		}
		got := map[string]string{}
		for status, resp := range op.Responses {
			got[status] = responseBodyNames(resp)
		}
		if !maps.Equal(got, wantResponses) {
			t.Errorf("POST %s: responses %v, want %v", path, got, wantResponses)
		}
	}
}

// responseBodyNames names the body a JSON response carries: the component name
// of a $ref, the sorted names of an anyOf's members joined by "|", or "" when
// there is no body.
func responseBodyNames(resp intspec.Response) string {
	media, ok := resp.Content["application/json"]
	if !ok || media.Schema == nil {
		return ""
	}
	if len(media.Schema.AnyOf) == 0 {
		return schemaRefName(media.Schema)
	}
	names := make([]string, 0, len(media.Schema.AnyOf))
	for _, member := range media.Schema.AnyOf {
		names = append(names, schemaRefName(member))
	}
	sort.Strings(names)
	return strings.Join(names, "|")
}
