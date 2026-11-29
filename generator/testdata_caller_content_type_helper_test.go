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
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
	"github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_CallerContentTypeHelper pins a Content-Type the handler sets
// before calling the helper that writes the status and body (issue #665). The
// declaration used to be read on the body's own frame only: it stayed at a 200
// the handler never sends, and the helper's status went out under the JSON
// default.
func TestTestdata_CallerContentTypeHelper(t *testing.T) {
	out := loadTestdata(t, "caller_content_type_helper", spec.DefaultChiConfig())
	noDanglingRefs(t, out)

	// want is every status an operation documents, each with its only media
	// type; ref, when set, is the component that media type's schema names.
	type resp struct{ media, ref string }
	cases := []struct {
		path string
		want map[string]resp
	}{
		// The caller declares, the helper writes the status and the bytes:
		// one response, as when the same statements sit in the handler.
		{"/raw", map[string]resp{"201": {media: "application/pdf"}}},
		{"/inline-raw", map[string]resp{"201": {media: "application/pdf"}}},
		// A serializer that writes no Content-Type sends the caller's.
		{"/problem", map[string]resp{"403": {"application/problem+json", "Problem"}}},
		// Two frames down.
		{"/deep-raw", map[string]resp{"201": {media: "text/csv"}}},
		{"/deep-json", map[string]resp{"409": {"application/problem+json", "Problem"}}},
		// The helper writes only on one path: the declaration goes with the
		// helper's 400 and still with the handler's own 200 on the other.
		{"/conditional-helper", map[string]resp{
			"200": {media: "application/problem+json"},
			"400": {"application/problem+json", "Problem"},
		}},
		// The helper can stream under the status already in effect before
		// its 201 and bytes: the bytes take the caller's media type, and the
		// 200 the stream goes out under stays, as when the statements sit in
		// the handler.
		{"/stream-helper", map[string]resp{"200": {media: "text/csv"}, "201": {media: "text/csv"}}},
		{"/inline-stream", map[string]resp{"200": {media: "text/csv"}, "201": {media: "text/csv"}}},
		// An early exit that sends its own response leaves no 200 behind.
		{"/fail-helper", map[string]resp{"201": {media: "text/csv"}, "400": {media: "text/plain; charset=utf-8"}}},
		// The caller sets the Content-Type twice: only the second is sent,
		// and the first keeps no 200 of its own, as on the handler's frame.
		{"/overridden", map[string]resp{"201": {media: "application/zip"}}},
		{"/inline-overridden", map[string]resp{"201": {media: "application/zip"}}},
		// The helper shared with /problem, reached without a declaration:
		// nothing leaks from the route that declares one.
		{"/undeclared", map[string]resp{"202": {"application/json", "Item"}}},
		// A declaration on one arm of the caller may or may not be sent: the
		// bytes keep the honest default (golden rule #7).
		{"/one-arm", map[string]resp{"200": {media: "application/pdf"}, "202": {media: "application/json"}}},
		// The helper declares on one branch of its own: that is its say, and
		// the caller's declaration is not in effect past it.
		{"/own-branch", map[string]resp{"200": {media: "application/pdf"}, "201": {media: "application/json"}}},
		// Set after the helper already sent the body: not what it went out
		// under.
		{"/after", map[string]resp{"200": {media: "application/pdf"}, "201": {media: "application/json"}}},
		// WriteHeader commits the headers before the declaration: the bytes
		// the helper writes under the inherited 201 do not adopt it.
		{"/committed", map[string]resp{"201": {media: "application/json"}}},
		// The helper sets its own Content-Type, replacing the caller's: the
		// body is JSON.
		//
		// Change detector: the caller's text/csv, overridden from a frame
		// below, keeps a 200 of its own the handler never sends — an override
		// clears a declaration's slot only on its own frame. When it reaches
		// across frames these lose their 200.
		{"/own-type", map[string]resp{"200": {media: "text/csv"}, "500": {"application/json", "Problem"}}},
		{"/render-type", map[string]resp{"200": {media: "text/csv"}, "502": {"application/json", "Problem"}}},
	}
	for _, tc := range cases {
		op := opFor(out.Paths[tc.path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", tc.path, mapPathKeys(out.Paths))
			continue
		}
		got := statusKeys(op)
		sort.Strings(got)
		var wantStatuses []string
		for status := range tc.want {
			wantStatuses = append(wantStatuses, status)
		}
		sort.Strings(wantStatuses)
		if strings.Join(got, ",") != strings.Join(wantStatuses, ",") {
			t.Errorf("GET %s statuses = %v, want %v", tc.path, got, wantStatuses)
			continue
		}
		for _, status := range wantStatuses {
			w := tc.want[status]
			media := contentTypesOf(op, status)
			if len(media) != 1 || media[0] != w.media {
				t.Errorf("GET %s %s content = %v, want only %q", tc.path, status, media, w.media)
				continue
			}
			if w.ref == "" {
				continue
			}
			if s := op.Responses[status].Content[w.media].Schema; s == nil || !strings.HasSuffix(s.Ref, "_"+w.ref) {
				t.Errorf("GET %s %s: schema %+v, want a $ref to %s", tc.path, status, s, w.ref)
			}
		}
	}
}

// TestTestdata_CallerContentTypeHelperErrorHelpers pins the error helpers a
// feed writer reaches after declaring its own media type: a helper that
// declares one of its own replaces it, and a failure answered before the
// declaration never sees it.
//
// Also under a response-instance budget that drops the error helper's own
// declaration from some of its copies while keeping its status write. Read off
// that copy alone, the helper inherited the feed type, and gitea documented
// atom and RSS on its HTML and plain-text 404 and 500 pages.
func TestTestdata_CallerContentTypeHelperErrorHelpers(t *testing.T) {
	feedTypes := []string{"application/atom+xml", "application/rss+xml"}
	check := func(t *testing.T, out *spec.OpenAPISpec, exact bool) {
		t.Helper()
		noDanglingRefs(t, out)
		for _, path := range []string{"/feed", "/feed-html"} {
			op := opFor(out.Paths[path], "GET")
			if op == nil {
				t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
				continue
			}
			for _, status := range statusKeys(op) {
				if status == "200" {
					continue
				}
				for _, media := range contentTypesOf(op, status) {
					if slices.Contains(feedTypes, media) {
						t.Errorf("GET %s %s documents the feed type %s: %v", path, status, media, contentTypesOf(op, status))
					}
				}
			}
		}
		if !exact {
			return
		}
		op := opFor(out.Paths["/feed"], "GET")
		for status, want := range map[string]string{
			"200": strings.Join(feedTypes, ","),
			"404": "text/plain",
			"500": "text/plain",
		} {
			if got := strings.Join(contentTypesOf(op, status), ","); got != want {
				t.Errorf("GET /feed %s content = %s, want %s", status, got, want)
			}
		}
	}

	t.Run("default", func(t *testing.T) {
		check(t, loadTestdata(t, "caller_content_type_helper", spec.DefaultChiConfig()), true)
	})
	// 2 drops the helper's declaration from the 404 it answers inside the
	// feed writer, 3 from the 500. What a starved copy then documents is not
	// this test's concern; that it never takes the caller's type is.
	for _, budget := range []int{2, 3} {
		t.Run("budget-"+strconv.Itoa(budget), func(t *testing.T) {
			cfg := engine.DefaultEngineConfig()
			cfg.InputDir = filepath.Join("..", "testdata", "caller_content_type_helper")
			cfg.APISpecConfig = spec.DefaultChiConfig()
			cfg.MaxResponseInstancesPerKey = budget
			eng := engine.NewEngine(cfg)
			out, err := eng.GenerateOpenAPI()
			if err != nil {
				t.Fatalf("GenerateOpenAPI: %v", err)
			}
			if eng.GetExpansionStats().InstanceTruncations == 0 {
				t.Fatalf("budget %d truncated nothing: the case no longer starves a copy", budget)
			}
			check(t, out, false)
		})
	}
}
