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
)

// TestTestdata_SSEEventStream covers issue #374: a Server-Sent Events
// endpoint is documented as a text/event-stream response of text, on every
// framework with an SSE shape, and nothing that is not an event stream is
// read as one.
//
// The SSE shapes per module: the stream declared by hand on each framework's
// header API (net/http, gin, echo, fiber), gin's c.SSEvent helper directly, in
// a c.Stream closure, in a helper the handler calls and after a c.Status. The
// negatives: a flush loop with no Content-Type, SSEvent/Stream methods on a
// type that is not gin's, an SSE helper the handler only references, and one
// ordinary JSON route per module.
func TestTestdata_SSEEventStream(t *testing.T) {
	type want struct {
		status    string
		mediaType string
	}
	cases := []struct {
		fixture string
		sse     map[string]string // path -> the one status it answers with
		other   map[string]want   // path -> the one response it keeps
	}{
		{
			fixture: "sse_event_stream",
			sse:     map[string]string{"/events": "200", "/helper": "200"},
			other: map[string]want{
				"/flush": {"200", "text/plain; charset=utf-8"},
				"/items": {"200", "application/json"},
			},
		},
		{
			fixture: "sse_event_stream_gin",
			sse: map[string]string{
				"/sse": "200", "/stream": "200", "/hdr": "200", "/helper": "200",
				"/accepted": "202",
			},
			other: map[string]want{
				"/flush":    {"200", "text/plain; charset=utf-8"},
				"/ws":       {"200", "text/plain; charset=utf-8"},
				"/notgin":   {"200", "application/json"},
				"/uncalled": {"200", "application/json"},
				"/items":    {"200", "application/json"},
			},
		},
		{
			fixture: "sse_event_stream_echo",
			sse:     map[string]string{"/events": "200", "/direct": "200"},
			other: map[string]want{
				"/flush": {"200", "text/plain; charset=utf-8"},
				"/items": {"200", "application/json"},
			},
		},
		{
			fixture: "sse_event_stream_fiber",
			sse:     map[string]string{"/events": "200"},
			other: map[string]want{
				"/items": {"200", "application/json"},
				// A stream writer with no Content-Type is sent by fasthttp as
				// text/plain (issue #902). It must never become an event stream.
				"/plain": {"200", "text/plain; charset=utf-8"},
				// A Content-Type the handler declares before the stream is
				// what the response is, however it was set: c.Set, the
				// fasthttp context's SetContentType, or c.Type(ext). None of
				// them may fall back to text/plain (review of #902).
				"/declared": {"200", "application/json"},
				"/ctxset":   {"200", "application/x-ndjson"},
				"/typed":    {"200", "application/json"},
				// Fiber's built-in extension mappings, not octet-stream.
				"/png": {"200", "image/png"},
				// An empty declaration clears it: fasthttp's text/plain default.
				"/empty": {"200", "text/plain; charset=utf-8"},
				// A header set after the stream is sent, not dropped
				// (DefersHeaders on the stream pattern).
				"/header-after": {"200", "text/plain; charset=utf-8"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, nil)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)

			only := func(path string) (string, intspec.Response) {
				t.Helper()
				op := opFor(out.Paths[path], "GET")
				if op == nil {
					t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
				}
				var statuses []string
				for status := range op.Responses {
					statuses = append(statuses, status)
				}
				slices.Sort(statuses)
				if len(statuses) != 1 {
					t.Fatalf("GET %s statuses = %v, want exactly one", path, statuses)
				}
				return statuses[0], op.Responses[statuses[0]]
			}

			for path, wantStatus := range tc.sse {
				status, resp := only(path)
				if status != wantStatus {
					t.Errorf("GET %s status = %s, want %s", path, status, wantStatus)
				}
				var types []string
				for ct := range resp.Content {
					types = append(types, ct)
				}
				if len(types) != 1 || types[0] != "text/event-stream" {
					t.Errorf("GET %s media types = %v, want [text/event-stream]", path, types)
					continue
				}
				// Text, not bytes: an event stream is UTF-8 lines.
				s := resp.Content["text/event-stream"].Schema
				if s == nil || s.Type != "string" || s.Format != "" || s.Ref != "" {
					t.Errorf("GET %s event-stream schema = %+v, want {type: string}", path, s)
				}
			}

			for path, w := range tc.other {
				status, resp := only(path)
				if status != w.status {
					t.Errorf("GET %s status = %s, want %s", path, status, w.status)
				}
				if _, ok := resp.Content["text/event-stream"]; ok {
					t.Errorf("GET %s is documented as an event stream; it is not one", path)
				}
				if _, ok := resp.Content[w.mediaType]; !ok || len(resp.Content) != 1 {
					t.Errorf("GET %s content = %v, want only %s", path, mediaTypesOf(resp), w.mediaType)
				}
			}

			if tc.fixture == "sse_event_stream_fiber" {
				_, resp := only("/header-after")
				if _, ok := resp.Headers["X-Mode"]; !ok {
					t.Errorf("GET /header-after headers = %v, want X-Mode", resp.Headers)
				}
			}
		})
	}
}

func mediaTypesOf(r intspec.Response) []string {
	out := make([]string, 0, len(r.Content))
	for ct := range r.Content {
		out = append(out, ct)
	}
	slices.Sort(out)
	return out
}
