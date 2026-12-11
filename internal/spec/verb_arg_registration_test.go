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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// ginRoutePattern returns the default gin route pattern whose call regex is re.
func ginRoutePattern(t *testing.T, re string) RoutePattern {
	t.Helper()
	for _, p := range DefaultGinConfig().Framework.RoutePatterns {
		if p.CallRegex == re {
			return p
		}
	}
	t.Fatalf("no gin route pattern %q", re)
	return RoutePattern{}
}

// TestGinHandleReadsVerbFromArgument pins gin's Handle(method, path, h...)
// pattern at the matcher (issue #766): the verb is argument 0 and the path
// argument 1. A known value naming no verb OpenAPI can hold is no route at all —
// not the POST default — while a value the analysis cannot know keeps the
// default.
func TestGinHandleReadsVerbFromArgument(t *testing.T) {
	m := wireNameMeta()
	cp := NewContextProvider(m)
	matcher := NewRoutePatternMatcher(ginRoutePattern(t, `^Handle$`), &APISpecConfig{}, cp)

	unknown := metadata.NewCallArgument(m)
	unknown.SetKind(metadata.KindIdent)
	unknown.SetName("verb")

	tests := []struct {
		name       string
		verb       *metadata.CallArgument
		wantRoute  bool
		wantMethod string
		explicit   bool
	}{
		{"standard verb", verbArg(m, "GET"), true, "GET", true},
		{"lower-case verb", verbArg(m, "delete"), true, "DELETE", true},
		{"non-standard verb is no operation", verbArg(m, "PROPFIND"), false, "", false},
		{"list of non-standard verbs is no operation", verbArg(m, "PROPFIND,MKCOL"), false, "", false},
		{"unknown value keeps the default", unknown, true, "POST", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := metadata.NewCallArgument(m)
			handler.SetKind(metadata.KindIdent)
			handler.SetName("list")
			edge := &metadata.CallGraphEdge{
				Callee: metadata.Call{
					Name: m.StringPool.Get("Handle"),
					Pkg:  m.StringPool.Get("github.com/gin-gonic/gin"),
					Meta: m,
				},
				Position: m.StringPool.Get("main.go:10:2"),
				Args:     []*metadata.CallArgument{tc.verb, verbArg(m, "/dav/*path"), handler},
			}
			node := &TrackerNode{key: "handle", CallGraphEdge: edge}

			route := NewRouteInfo()
			got := matcher.ExtractRoute(node, route)
			if got != tc.wantRoute {
				t.Fatalf("ExtractRoute = %v, want %v (method %q)", got, tc.wantRoute, route.Method)
			}
			if !tc.wantRoute {
				return
			}
			if route.Method != tc.wantMethod || route.MethodExplicit != tc.explicit {
				t.Errorf("method = %q explicit=%v, want %q explicit=%v",
					route.Method, route.MethodExplicit, tc.wantMethod, tc.explicit)
			}
			if route.Path != "/dav/*path" {
				t.Errorf("path = %q, want it from argument 1", route.Path)
			}
		})
	}
}

// TestUnservableVerbGateScope pins where the gate applies: only to a pattern
// that reads verb, path and handler from one call's arguments. A verb from the
// call name, the handler name or the path is never judged by it, and neither
// is an argument that is the path itself (the implicit MethodArgIndex 0).
func TestUnservableVerbGateScope(t *testing.T) {
	m := wireNameMeta()
	cp := NewContextProvider(m)
	edge := &metadata.CallGraphEdge{
		Args: []*metadata.CallArgument{verbArg(m, "PROPFIND"), verbArg(m, "/x"), verbArg(m, "h")},
	}
	node := &TrackerNode{key: "gate", CallGraphEdge: edge}

	tests := []struct {
		name string
		p    RoutePattern
		want bool
	}{
		{"verb argument", RoutePattern{PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2}, true},
		{"verb list argument", RoutePattern{MethodFromArg: true, PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2}, true},
		{"verb from call name", RoutePattern{MethodFromCall: true, PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2}, false},
		{"verb from handler name", RoutePattern{MethodFromHandler: true, PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2}, false},
		{"verb from path", RoutePattern{MethodFromPath: true, PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2}, false},
		{"argument 0 is the path", RoutePattern{PathFromArg: true, HandlerFromArg: true, PathArgIndex: 0, HandlerArgIndex: 2}, false},
		{"no verb argument", RoutePattern{PathFromArg: true, HandlerFromArg: true, MethodArgIndex: -1, PathArgIndex: 1, HandlerArgIndex: 2}, false},
		{"chain verb modifier (no path, no handler)", RoutePattern{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := NewRoutePatternMatcher(tc.p, &APISpecConfig{}, cp)
			if got := r.namesOnlyUnservableVerbs(edge, node); got != tc.want {
				t.Errorf("namesOnlyUnservableVerbs = %v, want %v", got, tc.want)
			}
		})
	}
	r := NewRoutePatternMatcher(tests[0].p, &APISpecConfig{}, cp)
	mixed := &metadata.CallGraphEdge{
		Args: []*metadata.CallArgument{verbArg(m, "GET,PROPFIND"), verbArg(m, "/x"), verbArg(m, "h")},
	}
	if r.namesOnlyUnservableVerbs(mixed, &TrackerNode{key: "mixed", CallGraphEdge: mixed}) {
		t.Error("a list naming a real verb is left to verbsFromArg, not withdrawn")
	}
	if r.namesOnlyUnservableVerbs(nil, node) {
		t.Error("nil edge must not be judged")
	}
}
