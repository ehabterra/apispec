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
	"net/http"
	"slices"
	"sort"
	"strconv"
	"testing"
)

// TestImplicitStatusIsDeclaredWhereItApplies pins which frameworks imply a
// status (issue #369). net/http states it outright — the first Write sends 200 —
// and fiber's c.JSON(v) sends the context's status, which is 200 unless
// c.Status() set one. gin and echo declare none because their renderers always
// carry the status (c.JSON(200, v)), so there is no absent case to fill.
func TestImplicitStatusIsDeclaredWhereItApplies(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  *APISpecConfig
		want int
	}{
		{"net/http", DefaultHTTPConfig(), http.StatusOK},
		{"chi", DefaultChiConfig(), http.StatusOK},
		{"mux", DefaultMuxConfig(), http.StatusOK},
		{"fiber", DefaultFiberConfig(), http.StatusOK},
		{"gin", DefaultGinConfig(), 0},
		{"echo", DefaultEchoConfig(), 0},
	} {
		if got := tc.cfg.Framework.ResponseContext.ImplicitStatus; got != tc.want {
			t.Errorf("%s: ImplicitStatus = %d, want %d", tc.name, got, tc.want)
		}
	}
}

// TestImplicitStatusSurvivesBeingSecondary keeps issue #212's rule: which
// framework the detector happens to meet first must not change the spec. The
// implicit status is a property of HTTP, so a chi handler still writes 200 when
// gin is primary. (The writer types travel too, now — see TestMergeResponseContext.)
func TestImplicitStatusSurvivesBeingSecondary(t *testing.T) {
	secondary := SecondaryView(DefaultChiConfig())
	if got := secondary.Framework.ResponseContext.ImplicitStatus; got != http.StatusOK {
		t.Errorf("SecondaryView dropped the implicit status: got %d, want %d", got, http.StatusOK)
	}

	// A primary without one adopts the secondary's...
	primary := MergeFrameworkConfigs(DefaultGinConfig(), secondary)
	if got := primary.Framework.ResponseContext.ImplicitStatus; got != http.StatusOK {
		t.Errorf("merged config: ImplicitStatus = %d, want %d", got, http.StatusOK)
	}

	// ...and one that declares its own keeps it.
	own := &APISpecConfig{Framework: FrameworkConfig{
		ResponseContext: ResponseContextConfig{ImplicitStatus: http.StatusCreated},
	}}
	merged := MergeFrameworkConfigs(own, secondary)
	if got := merged.Framework.ResponseContext.ImplicitStatus; got != http.StatusCreated {
		t.Errorf("a secondary overrode the primary's implicit status: got %d, want %d", got, http.StatusCreated)
	}
}

// TestHTTPSecondaryConfigCarriesTheImplicitStatus covers the other merge path:
// the stdlib surface is layered under every non-stdlib framework, so a plain
// ServeMux handler in a gin project implies 200 too.
func TestHTTPSecondaryConfigCarriesTheImplicitStatus(t *testing.T) {
	if got := HTTPSecondaryConfig().Framework.ResponseContext.ImplicitStatus; got != http.StatusOK {
		t.Errorf("HTTPSecondaryConfig: ImplicitStatus = %d, want %d", got, http.StatusOK)
	}
}

// stubResponseMatcher returns pre-programmed responses per node, so the pairing
// logic can be exercised without a tracker tree or real patterns.
type stubResponseMatcher struct {
	byNode map[TrackerNodeInterface][]*ResponseInfo
}

func (s *stubResponseMatcher) MatchNode(node TrackerNodeInterface) bool {
	_, ok := s.byNode[node]
	return ok
}
func (s *stubResponseMatcher) GetPattern() interface{} { return nil }
func (s *stubResponseMatcher) GetPriority() int        { return 0 }
func (s *stubResponseMatcher) ExtractResponse(node TrackerNodeInterface, _ *RouteInfo) []*ResponseInfo {
	return s.byNode[node]
}

// TestPairAndFillResponsesImplicitStatus covers the pairing states the implicit
// status introduces (issue #369), at the layer that decides them: the body is
// unclaimed, the body is claimed by a stated status, and the body follows a
// status write whose value could not be read.
func TestPairAndFillResponsesImplicitStatus(t *testing.T) {
	// One fragment per call site, positioned so source order is unambiguous —
	// pairing walks fragments in that order.
	build := func(resps ...[]*ResponseInfo) (*Extractor, []responseCandidate, *RouteInfo) {
		meta := exSweepMeta()
		stub := &stubResponseMatcher{byNode: map[TrackerNodeInterface][]*ResponseInfo{}}
		candidates := make([]responseCandidate, 0, len(resps))
		for i, r := range resps {
			pos := "h.go:" + string(rune('1'+i)) + ":1"
			node := &fakeNode{edge: sweepEdge(meta, "handler", "app", "write", "app", "", pos)}
			stub.byNode[node] = r
			candidates = append(candidates, responseCandidate{node: node, chain: "chain"})
		}
		e := &Extractor{responseMatchers: []ResponsePatternMatcher{stub}}
		return e, candidates, &RouteInfo{Metadata: meta, Response: map[string]*ResponseInfo{}}
	}
	body := func(implicit int) *ResponseInfo {
		return &ResponseInfo{StatusCode: -1, ContentType: "application/json", BodyType: "Item", ImplicitStatus: implicit}
	}

	t.Run("an unclaimed body takes the implicit status", func(t *testing.T) {
		e, candidates, route := build([]*ResponseInfo{body(200)})
		e.pairAndFillResponses(route, candidates)
		if resp, ok := route.Response["200"]; !ok || resp.BodyType != "Item" {
			t.Errorf("body should be documented as 200, got %v", statusKeysOf(route))
		}
	})

	t.Run("a stated status claims the body instead", func(t *testing.T) {
		e, candidates, route := build(
			[]*ResponseInfo{{StatusCode: 201, ContentType: "application/json"}},
			[]*ResponseInfo{body(200)},
		)
		e.pairAndFillResponses(route, candidates)
		if resp, ok := route.Response["201"]; !ok || resp.BodyType != "Item" {
			t.Errorf("the stated 201 should claim the body, got %v", statusKeysOf(route))
		}
		if _, ok := route.Response["200"]; ok {
			t.Errorf("the implicit status must not also be emitted, got %v", statusKeysOf(route))
		}
	})

	t.Run("a body after an unreadable status write stays undetermined", func(t *testing.T) {
		e, candidates, route := build(
			[]*ResponseInfo{{StatusCode: -1, ContentType: "application/json", StatusUnresolved: true}},
			[]*ResponseInfo{body(200)},
		)
		e.pairAndFillResponses(route, candidates)
		if _, ok := route.Response["200"]; ok {
			t.Errorf("the handler states a status we cannot read; 200 would be a guess, got %v", statusKeysOf(route))
		}
		if resp, ok := route.Response["-1"]; !ok || resp.BodyType != "Item" {
			t.Errorf("the body should keep an undetermined status, got %v", statusKeysOf(route))
		}
	})

	t.Run("a body with no implicit status stays undetermined", func(t *testing.T) {
		e, candidates, route := build([]*ResponseInfo{body(0)})
		e.pairAndFillResponses(route, candidates)
		if _, ok := route.Response["-1"]; !ok {
			t.Errorf("a framework declaring no implicit status leaves the body undetermined, got %v", statusKeysOf(route))
		}
	})
}

// TestPairAndFillResponsesUnreadStatus covers where a status write whose value
// could not be read ends up when no body documents it (issue #828).
func TestPairAndFillResponsesUnreadStatus(t *testing.T) {
	// frag is one response call: its enclosing function and its frame chain.
	type frag struct {
		caller, chain string
		resp          *ResponseInfo
	}
	pair := func(preset map[string]*ResponseInfo, frags ...frag) *RouteInfo {
		meta := exSweepMeta()
		stub := &stubResponseMatcher{byNode: map[TrackerNodeInterface][]*ResponseInfo{}}
		var candidates []responseCandidate
		for i, f := range frags {
			edge := sweepEdge(meta, f.caller, "app", "write", "app", "", "h.go:"+strconv.Itoa(i+1)+":1")
			node := &fakeNode{edge: edge}
			stub.byNode[node] = []*ResponseInfo{f.resp}
			candidates = append(candidates, responseCandidate{node: node, chain: f.chain})
		}
		if preset == nil {
			preset = map[string]*ResponseInfo{}
		}
		route := &RouteInfo{Metadata: meta, Response: preset}
		e := &Extractor{responseMatchers: []ResponsePatternMatcher{stub}, cfg: DefaultHTTPConfig()}
		e.pairAndFillResponses(route, candidates)
		return route
	}
	unread := func() *ResponseInfo {
		return &ResponseInfo{StatusCode: -1, ContentType: "application/json", StatusUnresolved: true}
	}
	known := func(code int) *ResponseInfo {
		return &ResponseInfo{StatusCode: code, ContentType: "application/json"}
	}
	item := func() *ResponseInfo {
		return &ResponseInfo{StatusCode: -1, ContentType: "application/json", BodyType: "Item", ImplicitStatus: 200}
	}
	csv := func() *ResponseInfo {
		return &ResponseInfo{StatusCode: 200, ContentType: "text/csv", MediaTypeDeclared: true,
			HeaderDeclaration: true, Schema: &Schema{Type: "string", Format: "binary"}}
	}
	h := func(r *ResponseInfo) frag { return frag{"handler", "", r} }
	check := func(t *testing.T, route *RouteInfo, want ...string) {
		t.Helper()
		if got := statusKeysOf(route); !slices.Equal(got, want) {
			t.Errorf("slots = %v, want %v", got, want)
		}
	}

	t.Run("alone it is a response with no body", func(t *testing.T) {
		route := pair(nil, h(unread()))
		check(t, route, "-1")
		if r := route.Response["-1"]; r != nil && (!bodyless(r) || !r.StatusUnresolved) {
			t.Errorf("want a bodyless unread status, got %+v", r)
		}
	})
	t.Run("a body after it documents it", func(t *testing.T) {
		route := pair(nil, h(unread()), h(item()))
		check(t, route, "-1")
		if r := route.Response["-1"]; r != nil && r.BodyType != "Item" {
			t.Errorf("the body should hold the slot, got %+v", r)
		}
	})
	t.Run("two writes take two slots", func(t *testing.T) {
		check(t, pair(nil, frag{"helper", "app.a@h.go:8:1", unread()}, frag{"helper", "app.b@h.go:9:1", unread()}), "-1", "-2")
	})
	t.Run("a second write on one path is ignored", func(t *testing.T) {
		check(t, pair(nil, h(unread()), h(unread())), "-1")
	})
	t.Run("a taken slot is not overwritten", func(t *testing.T) {
		taken := &ResponseInfo{StatusCode: -1, BodyType: "Other"}
		route := pair(map[string]*ResponseInfo{"-1": taken}, h(unread()))
		check(t, route, "-1", "-2")
		if route.Response["-1"] != taken {
			t.Error("the preset slot was displaced")
		}
	})
	t.Run("a declaration ahead of it goes with it", func(t *testing.T) {
		route := pair(nil, h(csv()), h(unread()))
		check(t, route, "-1")
		if r := route.Response["-1"]; r != nil && (r.ContentType != "text/csv" || !r.StatusUnresolved) {
			t.Errorf("want text/csv under the unread status, got %+v", r)
		}
	})
	t.Run("after a committed status it is ignored", func(t *testing.T) {
		check(t, pair(nil, h(known(202)), h(unread())), "202")
	})
	t.Run("after a recorded status it is not", func(t *testing.T) {
		recorded := known(202)
		recorded.DefersHeaders = true
		check(t, pair(nil, h(recorded), h(unread())), "-1", "202")
	})
	t.Run("a recorded one is replaced by a later status", func(t *testing.T) {
		recorded := unread()
		recorded.DefersHeaders = true
		check(t, pair(nil, h(recorded), h(known(200))), "200")
	})
	t.Run("deeper than the handler's own response it adds nothing", func(t *testing.T) {
		check(t, pair(nil, h(known(502)), frag{"helper", "app.call@h.go:9:1", unread()}), "502")
	})
	t.Run("a detached writer sends nothing", func(t *testing.T) {
		detached := unread()
		detached.detached = func() bool { return true }
		check(t, pair(nil, h(detached)))
	})
	t.Run("nor does it answer for the response", func(t *testing.T) {
		recorded := func(r *ResponseInfo) frag {
			r.detached = func() bool { return true }
			return h(r)
		}
		check(t, pair(nil, recorded(unread()), h(unread())), "-1")
		check(t, pair(nil, recorded(known(202)), h(unread())), "-1", "202")
		check(t, pair(nil, recorded(item()), h(unread())), "-1", "200")
		// Nor sent after the write: a body documents it no more than a status
		// replaces it.
		check(t, pair(nil, h(unread()), recorded(item())), "-1", "-2")
		deferred := unread()
		deferred.DefersHeaders = true
		check(t, pair(nil, h(deferred), recorded(known(202))), "-1", "202")
	})
	t.Run("nor does it close the response's headers", func(t *testing.T) {
		recorded := func(r *ResponseInfo) frag {
			r.detached = func() bool { return true }
			return h(r)
		}
		header := func() frag {
			return h(&ResponseInfo{HeaderWrite: &ResponseHeaderWrite{Name: "X-Proxied", Example: "1"}})
		}
		for _, tc := range []struct {
			name   string
			before []frag
			sent   bool
		}{
			{"a recorder's status", []frag{recorded(known(202))}, true},
			{"a recorder's unread status", []frag{recorded(unread())}, true},
			{"the response's status, then a recorder's", []frag{h(known(202)), recorded(known(202))}, false},
		} {
			r := pair(nil, append(tc.before, h(csv()), header(), h(unread()))...).Response["-1"]
			if sent := r != nil && r.ContentType == "text/csv" && r.Headers["X-Proxied"].Example == "1"; sent != tc.sent {
				t.Errorf("after %s: headers sent = %v, want %v (%+v)", tc.name, sent, tc.sent, r)
			}
		}
	})
}

// TestBuildResponsesUnreadStatus covers the one "default" several undetermined
// responses share (issue #828).
func TestBuildResponsesUnreadStatus(t *testing.T) {
	unread := &ResponseInfo{StatusCode: -2, ContentType: "application/json", StatusUnresolved: true}
	csv := &ResponseInfo{StatusCode: -3, ContentType: "text/csv", StatusUnresolved: true,
		MediaTypeDeclared: true, Schema: &Schema{Type: "string", Format: "binary"}}
	table := &ResponseInfo{StatusCode: -1, ContentType: "text/csv", BodyType: "Row", Schema: &Schema{Ref: "#/components/schemas/Row"}}
	pdf := &ResponseInfo{StatusCode: -4, ContentType: "application/pdf", StatusUnresolved: true,
		MediaTypeDeclared: true, Schema: &Schema{Type: "string", Format: "binary"}}
	bad := &ResponseInfo{StatusCode: 502, ContentType: "application/json", BodyType: "E", Schema: &Schema{Ref: "#/components/schemas/E"}}
	generic := &ResponseInfo{StatusCode: -1, ContentType: "application/json", BodyType: "any", Schema: &Schema{Type: "object"}}
	text := &ResponseInfo{StatusCode: -1, ContentType: "application/json", BodyType: "string", Schema: &Schema{Type: "string"}}

	for _, tc := range []struct {
		name string
		in   []*ResponseInfo
		want []string // the default's media types; nil for no default
	}{
		{"kept beside a resolved status", []*ResponseInfo{bad, unread}, []string{}},
		{"kept where an uninformative body is dropped", []*ResponseInfo{bad, generic, unread}, []string{}},
		{"the uninformative body alone is still dropped", []*ResponseInfo{bad, generic}, nil},
		{"a body wins over a bodyless write", []*ResponseInfo{bad, text, unread}, []string{"application/json"}},
		{"a declared one joins the body", []*ResponseInfo{bad, text, csv}, []string{"application/json", "text/csv"}},
		{"one of the body's media type brings its others", []*ResponseInfo{bad, table, csv, pdf}, []string{"application/pdf", "text/csv"}},
		{"a declared one wins over a bodyless one", []*ResponseInfo{unread, csv}, []string{"text/csv"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := map[string]*ResponseInfo{}
			for _, r := range tc.in {
				in[strconv.Itoa(r.StatusCode)] = r
			}
			def, ok := buildResponses(in)["default"]
			if ok != (tc.want != nil) {
				t.Fatalf("default documented = %v, want %v", ok, tc.want != nil)
			}
			if got := sortedKeys(def.Content); !slices.Equal(got, tc.want) && len(got)+len(tc.want) > 0 {
				t.Errorf("default content = %v, want %v", got, tc.want)
			}
		})
	}
}

// The one "default" carries the headers of every response folded into it, and an
// example only where those that set the header agree.
func TestBuildResponsesUnreadStatusHeaders(t *testing.T) {
	with := func(r ResponseInfo, line int, headers ...string) *ResponseInfo {
		for i := 0; i < len(headers); i += 2 {
			addResponseHeader(&r, headers[i], ResponseHeaderWrite{Name: headers[i], Example: headers[i+1],
				origins: []headerSetAt{{codePos{file: "h.go", line: line, col: 1}, headers[i+1]}}})
		}
		return &r
	}
	item := with(ResponseInfo{StatusCode: -1, ContentType: "application/json", BodyType: "Item",
		Schema: &Schema{Ref: "#/components/schemas/Item"}}, 1, "X-Same", "a", "X-Differs", "a")
	csv := with(ResponseInfo{StatusCode: -2, ContentType: "text/csv", StatusUnresolved: true, MediaTypeDeclared: true,
		Schema: &Schema{Type: "string", Format: "binary"}}, 2, "X-Same", "a", "X-Differs", "b", "X-CSV", "1")
	bare := with(ResponseInfo{StatusCode: -3, ContentType: "application/json", StatusUnresolved: true}, 3, "X-Bare", "1")

	for _, tc := range []struct {
		name string
		in   []*ResponseInfo
		want map[string]any // header -> its example
	}{
		{"typed beside declared", []*ResponseInfo{item, csv}, map[string]any{"X-Same": "a", "X-Differs": nil, "X-CSV": "1"}},
		{"typed beside bodyless", []*ResponseInfo{item, bare}, map[string]any{"X-Same": "a", "X-Differs": "a", "X-Bare": "1"}},
		{"declared beside bodyless", []*ResponseInfo{csv, bare}, map[string]any{"X-Same": "a", "X-Differs": "b", "X-CSV": "1", "X-Bare": "1"}},
	} {
		in := map[string]*ResponseInfo{}
		for _, r := range tc.in {
			in[strconv.Itoa(r.StatusCode)] = r
		}
		got := map[string]any{}
		for name, h := range buildResponses(in)["default"].Headers {
			got[name] = h.Example
		}
		if !maps.Equal(got, tc.want) {
			t.Errorf("%s: headers = %v, want %v", tc.name, got, tc.want)
		}
	}
	if len(item.Headers) != 2 {
		t.Errorf("the merge changed its input: %v", item.Headers)
	}
}

func statusKeysOf(route *RouteInfo) []string {
	keys := make([]string, 0, len(route.Response))
	for k := range route.Response {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// A body of unknown schema is a fallback beside a status that is read, unless it
// documents a status write that could not be read: the handler answers there.
func TestBuildResponsesBodyUnderUnreadStatus(t *testing.T) {
	failed := func() *ResponseInfo {
		return &ResponseInfo{StatusCode: 502, ContentType: "application/json", BodyType: "E", Schema: &Schema{Ref: "#/components/schemas/E"}}
	}
	for _, tc := range []struct {
		name   string
		body   *ResponseInfo
		wanted bool
	}{
		{"unknown, under an unread write", &ResponseInfo{Schema: &Schema{}, underUnread: true}, true},
		{"unknown, under none", &ResponseInfo{Schema: &Schema{}}, false},
		{"the 502's own, under an unread write", &ResponseInfo{BodyType: "E", Schema: failed().Schema, underUnread: true}, false},
	} {
		tc.body.StatusCode, tc.body.ContentType = -1, "application/json"
		out := buildResponses(map[string]*ResponseInfo{"502": failed(), "-1": tc.body})
		if _, got := out["default"]; got != tc.wanted || len(out["502"].Content) != 1 {
			t.Errorf("%s: default documented = %v, want %v (%v)", tc.name, got, tc.wanted, out)
		}
	}
}

// TestPairAndFillResponsesStatedComposesWithImplicit covers the store gate
// issue #829 changed: a 200 the handler stated composes with a body that
// defaulted to 200, in either fragment order, while two bodies that only
// defaulted to it still do not.
func TestPairAndFillResponsesStatedComposesWithImplicit(t *testing.T) {
	type frag struct {
		chain string
		resp  *ResponseInfo
	}
	pair := func(frags ...frag) *RouteInfo {
		meta := exSweepMeta()
		stub := &stubResponseMatcher{byNode: map[TrackerNodeInterface][]*ResponseInfo{}}
		var candidates []responseCandidate
		for i, f := range frags {
			node := &fakeNode{edge: sweepEdge(meta, "handler", "app", "write", "app", "", "h.go:"+strconv.Itoa(i+1)+":1")}
			stub.byNode[node] = []*ResponseInfo{f.resp}
			candidates = append(candidates, responseCandidate{node: node, chain: f.chain})
		}
		route := &RouteInfo{Metadata: meta, Response: map[string]*ResponseInfo{}}
		e := &Extractor{responseMatchers: []ResponsePatternMatcher{stub}, cfg: DefaultHTTPConfig()}
		e.pairAndFillResponses(route, candidates)
		return route
	}
	schema := func(name string) *Schema { return &Schema{Ref: "#/components/schemas/" + name} }
	implicit := func(name string) frag {
		return frag{"", &ResponseInfo{StatusCode: -1, ContentType: "application/json", BodyType: name,
			Schema: schema(name), ImplicitStatus: 200}}
	}
	stated := func(name string) frag {
		return frag{"", &ResponseInfo{StatusCode: 200, ContentType: "application/json", BodyType: name,
			Schema: schema(name), StatusInFrame: true}}
	}
	members := func(t *testing.T, route *RouteInfo) []string {
		t.Helper()
		if got := statusKeysOf(route); !slices.Equal(got, []string{"200"}) {
			t.Fatalf("slots = %v, want [200]", got)
		}
		r := route.Response["200"]
		if len(r.OneOfTypes) == 0 {
			return []string{r.BodyType}
		}
		got := slices.Clone(r.OneOfTypes)
		sort.Strings(got)
		return got
	}

	for _, tc := range []struct {
		name  string
		frags []frag
		want  []string // nil: one body, whichever the slot kept
	}{
		{"stated then implicit", []frag{stated("APIError"), implicit("Item")}, []string{"APIError", "Item"}},
		{"implicit then stated", []frag{implicit("Item"), stated("APIError")}, []string{"APIError", "Item"}},
		{"a third implicit body joins a stated slot",
			[]frag{stated("APIError"), implicit("Item"), implicit("Page")}, []string{"APIError", "Item", "Page"}},
		// The stated body walked after two implicit ones: it is evidence for
		// both, so the result must not depend on which of the pair the slot
		// would keep. Holds because implicit bodies are stored after the walk
		// (review of #829).
		{"a stated body after two implicit ones composes all three",
			[]frag{implicit("Item"), implicit("Page"), stated("APIError")}, []string{"APIError", "Item", "Page"}},
		{"a stated body between two implicit ones composes all three",
			[]frag{implicit("Item"), stated("APIError"), implicit("Page")}, []string{"APIError", "Item", "Page"}},
		// A body with no Go type claims a stated 200, then an implicit typed
		// body displaces it as the more informative: the slot no longer
		// holds a stated body, so it states nothing for the next one.
		{"a dropped stated body does not make implicit bodies compose",
			[]frag{implicit("Item"),
				{"c", &ResponseInfo{StatusCode: 200, ContentType: "application/json", StatusInFrame: true}},
				{"c", &ResponseInfo{StatusCode: -1, ContentType: "application/json",
					Schema: &Schema{Type: "object"}, ImplicitStatus: 200}},
				implicit("Page")},
			nil},
		// The same, when the preference drops the stated body: a generic
		// stated body loses the slot to a resolved implicit one, which is no
		// evidence for the next implicit body (review of #829).
		{"an outranked stated body does not make implicit bodies compose",
			[]frag{{"", &ResponseInfo{StatusCode: 200, ContentType: "application/json", BodyType: "map[string]any",
				Schema: &Schema{Type: "object"}, StatusInFrame: true}},
				implicit("Item"), implicit("Page")},
			nil},
		// Two renderings of one body: the stated one's evidence holds for the
		// one the preference kept.
		{"a stated body kept as an equivalent one still composes",
			[]frag{stated("Item"), {"", &ResponseInfo{StatusCode: -1, ContentType: "application/json", BodyType: "Alias",
				Schema: schema("Item"), ImplicitStatus: 200}}, implicit("Page")},
			[]string{"Alias", "Page"}},
		// #369: defaulting to one status is no evidence the status carries both.
		{"two implicit bodies do not compose", []frag{implicit("APIError"), implicit("Item")}, nil},
		// A bare write sends no body, so it states nothing about the bodies
		// that defaulted to its status. On its own chain it claims neither.
		{"a bare stated write does not make implicit bodies compose",
			[]frag{{"app.x@h.go:9:1", &ResponseInfo{StatusCode: 200, ContentType: "application/json", StatusInFrame: true}},
				implicit("APIError"), implicit("Item")},
			nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := members(t, pair(tc.frags...))
			if tc.want == nil && len(got) != 1 || tc.want != nil && !slices.Equal(got, tc.want) {
				t.Errorf("200 carries %v, want %v", got, tc.want)
			}
		})
	}
}
