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

package spec

import (
	"maps"
	"slices"
	"testing"
)

// TestPairingAttachesResponseHeaders pins how a header write pairs (issue
// #363): it goes with the responses it precedes on its chain, never makes one
// of its own, and is not sent once a status write has put the headers on the
// wire.
func TestPairingAttachesResponseHeaders(t *testing.T) {
	type frag struct {
		chain string
		resp  *ResponseInfo
	}
	run := func(frags ...frag) *RouteInfo {
		meta := exSweepMeta()
		stub := &stubResponseMatcher{byNode: map[TrackerNodeInterface][]*ResponseInfo{}}
		candidates := make([]responseCandidate, 0, len(frags))
		for i, f := range frags {
			pos := "h.go:" + string(rune('1'+i)) + ":1"
			node := &fakeNode{edge: sweepEdge(meta, "handler", "app", "write", "app", "", pos)}
			stub.byNode[node] = []*ResponseInfo{f.resp}
			candidates = append(candidates, responseCandidate{node: node, chain: f.chain})
		}
		e := &Extractor{responseMatchers: []ResponsePatternMatcher{stub}, cfg: DefaultHTTPConfig()}
		route := &RouteInfo{Metadata: meta, Response: map[string]*ResponseInfo{}}
		e.pairAndFillResponses(route, candidates)
		return route
	}
	header := func(name, example string) *ResponseInfo {
		return &ResponseInfo{StatusCode: -1, HeaderWrite: &ResponseHeaderWrite{Name: name, Example: example}}
	}
	status := func(code int, defers bool) *ResponseInfo {
		return &ResponseInfo{StatusCode: code, ContentType: "application/json", StatusInFrame: true, DefersHeaders: defers}
	}
	body := func() *ResponseInfo {
		return &ResponseInfo{
			StatusCode: -1, ContentType: "application/json", BodyType: "Item",
			Schema: &Schema{Ref: "#/components/schemas/Item"}, ImplicitStatus: 200,
		}
	}
	headersAt := func(route *RouteInfo, slot string) []string {
		resp := route.Response[slot]
		if resp == nil {
			return nil
		}
		names := make([]string, 0, len(resp.Headers))
		for _, h := range resp.Headers {
			names = append(names, h.Name)
		}
		slices.Sort(names)
		return names
	}

	t.Run("a header ahead of the status goes with it", func(t *testing.T) {
		route := run(
			frag{"c", header("Location", "/items/1")},
			frag{"c", status(201, false)},
			frag{"c", body()},
		)
		if got := statusKeysOf(route); !slices.Equal(got, []string{"201"}) {
			t.Fatalf("statuses = %v, want [201]", got)
		}
		if got := headersAt(route, "201"); !slices.Equal(got, []string{"Location"}) {
			t.Errorf("201 headers = %v, want [Location]", got)
		}
		if ex := route.Response["201"].Headers["Location"].Example; ex != "/items/1" {
			t.Errorf("Location example = %q", ex)
		}
	})

	t.Run("a header alone makes no response", func(t *testing.T) {
		route := run(frag{"c", header("X-Only", "1")})
		if got := statusKeysOf(route); len(got) != 0 {
			t.Errorf("statuses = %v, want none", got)
		}
	})

	t.Run("a header set after the status went out is not sent", func(t *testing.T) {
		route := run(
			frag{"c", status(202, false)},
			frag{"c", header("X-Late", "1")},
			frag{"c", body()},
		)
		if got := headersAt(route, "202"); len(got) != 0 {
			t.Errorf("202 headers = %v, want none", got)
		}
	})

	t.Run("a status that defers the headers leaves them open", func(t *testing.T) {
		route := run(
			frag{"c", status(201, true)},
			frag{"c", header("Location", "/items/1")},
			frag{"c", body()},
		)
		if got := headersAt(route, "201"); !slices.Equal(got, []string{"Location"}) {
			t.Errorf("201 headers = %v, want [Location]", got)
		}
	})

	t.Run("a header on another chain is not this response's", func(t *testing.T) {
		route := run(
			frag{"other", header("X-Other", "1")},
			frag{"c", body()},
		)
		if got := headersAt(route, "200"); len(got) != 0 {
			t.Errorf("200 headers = %v, want none", got)
		}
	})

	t.Run("writes that disagree on the value keep no example", func(t *testing.T) {
		route := run(
			frag{"c", header("Retry-After", "30")},
			frag{"c", header("retry-after", "60")},
			frag{"c", body()},
		)
		hs := route.Response["200"].Headers
		if len(hs) != 1 {
			t.Fatalf("200 headers = %v, want one entry for both spellings", hs)
		}
		if h := hs["Retry-After"]; h.Name != "Retry-After" || h.Example != "" {
			t.Errorf("Retry-After = %+v, want the first spelling and no example", h)
		}
	})
}

// TestAddResponseHeader pins that a disagreement on the value is sticky: a
// third write agreeing with the first does not bring its example back.
func TestAddResponseHeader(t *testing.T) {
	resp := &ResponseInfo{}
	addResponseHeader(resp, "Etag", ResponseHeaderWrite{Name: "ETag", Example: "a", origins: []headerSetAt{{example: "a"}}})
	addResponseHeader(resp, "Etag", ResponseHeaderWrite{Name: "ETag", Example: "a", origins: []headerSetAt{{example: "a"}}})
	if h := resp.Headers["Etag"]; h.Example != "a" {
		t.Fatalf("agreeing writes: example = %q, want a", h.Example)
	}
	addResponseHeader(resp, "Etag", ResponseHeaderWrite{Name: "ETag", Example: "b", origins: []headerSetAt{{example: "b"}}})
	addResponseHeader(resp, "Etag", ResponseHeaderWrite{Name: "ETag", Example: "a", origins: []headerSetAt{{example: "a"}}})
	if h := resp.Headers["Etag"]; h.Example != "" || h.Name != "ETag" {
		t.Errorf("after a disagreement: %+v, want the spelling kept and no example", h)
	}

	// The handler statements the writes run through accumulate, once each,
	// and a cloned Headers map never sees the other copy's.
	at := func(line int) []headerSetAt { return []headerSetAt{{top: codePos{file: "h.go", line: line}}} }
	base := &ResponseInfo{}
	// Spare capacity, as a slice grown by append has.
	spare := append(make([]headerSetAt, 0, 4), at(3)...)
	addResponseHeader(base, "X-A", ResponseHeaderWrite{Name: "X-A", origins: spare})
	left := &ResponseInfo{Headers: maps.Clone(base.Headers)}
	right := &ResponseInfo{Headers: maps.Clone(base.Headers)}
	addResponseHeader(left, "X-A", ResponseHeaderWrite{Name: "X-A", origins: at(5)})
	addResponseHeader(right, "X-A", ResponseHeaderWrite{Name: "X-A", origins: at(6)})
	addResponseHeader(right, "X-A", ResponseHeaderWrite{Name: "X-A", origins: at(6)})
	lines := func(r *ResponseInfo) (out []int) {
		for _, p := range r.Headers["X-A"].origins {
			out = append(out, p.top.line)
		}
		return out
	}
	if got := lines(left); !slices.Equal(got, []int{3, 5}) {
		t.Errorf("left origins = %v, want [3 5]", got)
	}
	if got := lines(right); !slices.Equal(got, []int{3, 6}) {
		t.Errorf("right origins = %v, want [3 6]", got)
	}
}

func TestChainFrames(t *testing.T) {
	const a, b, c = "app.F@h.go:3:2", "app.G@h.go:9:4", "app.H@h.go:12:1"
	ab, ac := a+chainSep+b, a+chainSep+c
	cases := []struct{ x, y, want string }{
		{"", ab, ""},
		{ab, ab, ab},
		{a, ab, a},
		{ab, a, a},
		{ab, ac, a},
		{b, c, ""},
		// A shared prefix inside an instance ID is not a shared frame.
		{"app.F@h.go:3:2", "app.F@h.go:3:20", ""},
	}
	for _, tc := range cases {
		if got := commonFrame(tc.x, tc.y); got != tc.want {
			t.Errorf("commonFrame(%q, %q) = %q, want %q", tc.x, tc.y, got, tc.want)
		}
	}
	if !isFrameOf("", ab) || !isFrameOf(a, ab) || isFrameOf(b, ab) || isFrameOf(a, a+"x") {
		t.Error("isFrameOf answers wrong")
	}
	at := codePos{file: "h.go", line: 20, col: 1}
	if got := pointIn(ab, ab, at); got != at {
		t.Errorf("pointIn on its own frame = %+v, want %+v", got, at)
	}
	if got := pointIn(ab, a, at); got != (codePos{file: "h.go", line: 9, col: 4}) {
		t.Errorf("pointIn(ab, a) = %+v, want the call to G", got)
	}
	if got := pointIn(ab, "", at); got != (codePos{file: "h.go", line: 3, col: 2}) {
		t.Errorf("pointIn(ab, handler) = %+v, want the call to F", got)
	}
}

func TestLiteralValue(t *testing.T) {
	cases := map[string]string{
		`"text/csv"`:                   "text/csv",
		"`</items?page=2>; rel=\"n\"`": `</items?page=2>; rel="n"`,
		`"a\"b"`:                       `a"b`,
		`42`:                           "42",
		`"unterminated`:                "unterminated",
	}
	for in, want := range cases {
		if got := literalValue(in); got != want {
			t.Errorf("literalValue(%s) = %q, want %q", in, got, want)
		}
	}
}

// TestBuildResponsesEmitsHeaders pins the emitted shape: every header a string,
// a constant as the example, and the headers kept on a bodyless status too.
func TestBuildResponsesEmitsHeaders(t *testing.T) {
	out := buildResponses(map[string]*ResponseInfo{
		"201": {StatusCode: 201, ContentType: "application/json", BodyType: "Item", Schema: &Schema{Type: "object"},
			Headers: map[string]ResponseHeaderWrite{
				"Location":      {Name: "Location", Example: "/items/1"},
				"X-Total-Count": {Name: "X-Total-Count"},
			}},
		"204": {StatusCode: 204, Headers: map[string]ResponseHeaderWrite{"Etag": {Name: "ETag", Example: "v1"}}},
		"400": {StatusCode: 400, ContentType: "application/json", BodyType: "Error", Schema: &Schema{Type: "object"}},
	})
	created := out["201"].Headers
	if len(created) != 2 || created["Location"].Example != "/items/1" || created["X-Total-Count"].Example != nil {
		t.Errorf("201 headers = %+v", created)
	}
	for name, h := range created {
		if h.Schema == nil || h.Schema.Type != "string" {
			t.Errorf("201 %s schema = %+v, want type string", name, h.Schema)
		}
	}
	if h, ok := out["204"].Headers["ETag"]; !ok || h.Example != "v1" {
		t.Errorf("204 headers = %+v, want ETag under the handler's spelling", out["204"].Headers)
	}
	if out["400"].Headers != nil {
		t.Errorf("400 headers = %+v, want none", out["400"].Headers)
	}
}
