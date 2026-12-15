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
	"sort"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ResponseHeaders locks in issue #363: the headers a handler
// sets are documented on the responses they are sent with, through the same
// header writes a Content-Type declaration is read from, on every framework.
//
// A header goes with each response its write always precedes — set ahead of
// the branches it is under 400, 429 and 201 alike, set on the 429 arm it is
// under 429 only — and never makes a response of its own. A name decided at
// runtime documents nothing.
func TestTestdata_ResponseHeaders(t *testing.T) {
	// status -> the exact header set expected there, per operation.
	shared := map[string]map[string][]string{
		"GET /items": {"200": {"Link", "X-Total-Count"}},
		"POST /items": {
			"201": {"Location", "X-Request-Id"},
			"400": {"X-Request-Id"},
			"429": {"Retry-After", "X-Request-Id"},
		},
	}
	cases := []struct {
		fixture string
		cfg     *spec.APISpecConfig
		want    map[string]map[string][]string
	}{
		{"response_headers", spec.DefaultHTTPConfig(), map[string]map[string][]string{
			"GET /items":  shared["GET /items"],
			"POST /items": shared["POST /items"],
			// Set by a helper the handler calls first; X-Maybe, which the
			// helper sets on one path only, is not.
			"GET /search": {"200": {"X-Total-Count"}},
			// A runtime name, a read, Content-Type, and an outbound request's
			// header: none is a response header.
			"GET /negatives": {"200": nil},
			// Set after WriteHeader sent the headers — and so whether or not
			// the status it wrote can be read.
			"GET /late":         {"202": nil},
			"GET /late-runtime": {"default": nil},
			// A named constant's value, decoded as Go reads it.
			"GET /named": {"200": {"Link"}},
			// Named by a package variable main overwrites: the name is the
			// environment's, not its initializer's.
			"GET /mutable": {"200": nil},
			// Named by package variables whose address main hands out: a
			// write through it is not an assignment, but it still replaces
			// the initializer.
			"GET /flagged": {"200": nil},
			// Named and valued by package variables spelled with escapes.
			"GET /escaped": {"200": {"X-Test"}},
			// A 103 sends the headers so far but leaves them open.
			"GET /early-hints": {"103": nil, "200": {"X-Final"}},
			// The first Write committed the headers; the second sends no
			// header set between them.
			"GET /two-writes": {"200": nil},
			// The header on the GET arm is GET's; the one ahead of the switch
			// is both methods'; the default arm's is neither's, though it
			// sends the same 200.
			"GET /dispatch":  {"200": {"X-Both", "X-Get"}},
			"POST /dispatch": {"200": {"X-Both"}},
			// The same header set to a different value on each arm.
			"GET /modes":  {"200": {"X-Mode"}},
			"POST /modes": {"200": {"X-Mode"}},
			// Two values on one method's path.
			"GET /mode-clash":  {"200": {"X-Mode"}},
			"POST /mode-clash": {"200": {"X-Mode"}},
			// An arm whose condition names no verb is reached by the verbs
			// that did not take an arm above it.
			"GET /path-arm":        {"200": {"X-Path"}},
			"POST /path-arm":       {"200": {"X-Path"}},
			"GET /path-after-get":  {"200": nil},
			"POST /path-after-get": {"200": {"X-Not-Get"}},
			// A case no verb equals, and an arm a `!=` test keeps GET out of.
			"GET /bogus":   {"200": nil},
			"POST /bogus":  {"200": nil},
			"GET /not-get": {"200": nil},
		}},
		{"response_headers_chi", spec.DefaultChiConfig(), shared},
		{"response_headers_mux", spec.DefaultMuxConfig(), shared},
		{"response_headers_gin", spec.DefaultGinConfig(), shared},
		{"response_headers_echo", spec.DefaultEchoConfig(), shared},
		{"response_headers_fiber", spec.DefaultFiberConfig(), map[string]map[string][]string{
			"GET /items":  shared["GET /items"],
			"POST /items": shared["POST /items"],
			// fasthttp sends the response when the handler returns: a header
			// set between two renders still goes out.
			"GET /twice": {"200": {"X-After"}},
			// ...and so does one set after the only render, but not one set
			// on a path the render can take without it.
			"GET /after":           {"200": {"X-After"}},
			"GET /after-sometimes": {"200": nil},
			"GET /after-helper":    {"200": {"X-Helper"}},
			// A render on one branch, the header past it on every path.
			"GET /after-branch":        {"200": {"X-After"}},
			"GET /after-branch-helper": {"200": {"X-Helper"}},
			// The arm that renders returns, or a return sits between.
			"GET /after-branch-returns": {"200": nil},
			"GET /after-branch-exit":    {"200": nil},
			// A `continue` or `break` leaves the arm and skips what is left of
			// the loop body or case it ends (issue #806)...
			"GET /after-loop-continue":    {"201": nil},
			"GET /after-case-break":       {"202": nil},
			"GET /after-labeled-continue": {"201": nil},
			"GET /after-loop-sometimes":   {"201": nil},
			// ...but not what is past it: a break ends the switch, not the
			// loop around it, and both land before code after the loop.
			"GET /after-switch-break":      {"202": {"X-After"}},
			"GET /after-loop-continue-out": {"201": {"X-After"}},
			"GET /after-loop-break-out":    {"201": {"X-After"}},
			// An exit on the render's sibling arm never runs after it.
			"GET /after-else-continue": {"201": {"X-After"}},
			"GET /after-else-return":   {"201": {"X-After"}},
			// A case exit is an alternative of the render's case only when no
			// `fallthrough` chain joins the two.
			"GET /after-fallthrough-return": {"201": nil},
			"GET /after-case-other-return":  {"201": {"X-After"}},
			// A `break` before the `fallthrough` leaves the chain.
			"GET /after-break-before-fallthrough": {"201": {"X-After"}},
		}},
		{"response_headers_httprouter", spec.DefaultHttprouterConfig(), shared},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdata(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			for opKey, byStatus := range tc.want {
				method, path, _ := strings.Cut(opKey, " ")
				op := opFor(out.Paths[path], method)
				if op == nil {
					t.Fatalf("%s missing; have %v", opKey, mapPathKeys(out.Paths))
				}
				for status, want := range byStatus {
					resp, ok := op.Responses[status]
					if !ok {
						t.Errorf("%s: response %s missing; have %v", opKey, status, responseKeys(op.Responses))
						continue
					}
					got := make([]string, 0, len(resp.Headers))
					for name, h := range resp.Headers {
						got = append(got, name)
						if h.Schema == nil || h.Schema.Type != "string" {
							t.Errorf("%s %s: header %s schema = %+v, want type string", opKey, status, name, h.Schema)
						}
					}
					sort.Strings(got)
					if !slices.Equal(got, want) && (len(got) > 0 || len(want) > 0) {
						t.Errorf("%s %s: headers = %v, want %v", opKey, status, got, want)
					}
				}
				// A header write never adds a status of its own.
				if len(op.Responses) != len(byStatus) {
					t.Errorf("%s: responses = %v, want exactly %d", opKey, responseKeys(op.Responses), len(byStatus))
				}
			}

			create := opFor(out.Paths["/items"], "POST")
			if loc := create.Responses["201"].Headers["Location"]; loc.Example != "/items/1" {
				t.Errorf("Location example = %v, want /items/1", loc.Example)
			}
			list := opFor(out.Paths["/items"], "GET")
			// The value is a function of the data, so no example; the Link
			// value is a constant and is one, unquoted.
			if ex := list.Responses["200"].Headers["X-Total-Count"].Example; ex != nil {
				t.Errorf("X-Total-Count example = %v, want none", ex)
			}
			if ex := list.Responses["200"].Headers["Link"].Example; ex != `</items?page=2>; rel="next"` {
				t.Errorf("Link example = %v", ex)
			}
			if tc.fixture == "response_headers" {
				named := opFor(out.Paths["/named"], "GET")
				if ex := named.Responses["200"].Headers["Link"].Example; ex != `</items?page=2>; rel="next"` {
					t.Errorf("named-constant Link example = %v", ex)
				}
				for path, want := range map[string]map[string]any{
					"/modes":      {"GET": "read", "POST": "write"},
					"/mode-clash": {"GET": nil, "POST": "write"},
				} {
					for method, ex := range want {
						got := opFor(out.Paths[path], method).Responses["200"].Headers["X-Mode"].Example
						if got != ex {
							t.Errorf("%s %s X-Mode example = %v, want %v", method, path, got, ex)
						}
					}
				}
				esc := opFor(out.Paths["/escaped"], "GET")
				if ex := esc.Responses["200"].Headers["X-Test"].Example; ex != `W/"1"` {
					t.Errorf("escaped-variable X-Test example = %v, want W/\"1\"", ex)
				}
			}
		})
	}

	t.Run("header-only handler gains no response", func(t *testing.T) {
		out := loadTestdata(t, "response_headers", spec.DefaultHTTPConfig())
		op := opFor(out.Paths["/header-only"], "GET")
		if op == nil {
			t.Fatalf("GET /header-only missing")
		}
		for status, resp := range op.Responses {
			if status != "default" || len(resp.Headers) > 0 {
				t.Errorf("GET /header-only documents %s %+v; setting a header sends no response", status, resp)
			}
		}
	})
}

func responseKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
