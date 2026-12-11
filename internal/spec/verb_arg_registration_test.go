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

// TestUndeclaredVerbArgumentKeepsDefault pins the custom-pattern side of the
// gate end to end: `Register("routeName", "/x", h)` configured with only path
// and handler indexes leaves MethodArgIndex at its zero value, so argument 0 is
// read for a verb by the implicit fallback. It names none, and the route keeps
// the POST default instead of being withdrawn as an unservable verb.
func TestUndeclaredVerbArgumentKeepsDefault(t *testing.T) {
	m := wireNameMeta()
	cp := NewContextProvider(m)
	matcher := NewRoutePatternMatcher(RoutePattern{
		CallRegex: `^Register$`, PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2,
	}, &APISpecConfig{}, cp)

	handler := metadata.NewCallArgument(m)
	handler.SetKind(metadata.KindIdent)
	handler.SetName("list")
	edge := &metadata.CallGraphEdge{
		Callee: metadata.Call{
			Name: m.StringPool.Get("Register"),
			Pkg:  m.StringPool.Get("example.com/app"),
			Meta: m,
		},
		Position: m.StringPool.Get("main.go:10:2"),
		Args:     []*metadata.CallArgument{verbArg(m, "routeName"), verbArg(m, "/x"), handler},
	}
	route := NewRouteInfo()
	if !matcher.ExtractRoute(&TrackerNode{key: "register", CallGraphEdge: edge}, route) {
		t.Fatal("ExtractRoute = false: a route name in argument 0 must not withdraw the route")
	}
	if route.Method != "POST" || route.MethodExplicit {
		t.Errorf("method = %q explicit=%v, want the POST default", route.Method, route.MethodExplicit)
	}
	if route.Path != "/x" {
		t.Errorf("path = %q, want /x", route.Path)
	}
}

// TestUnservableVerbGateScope pins where the gate applies: only to a pattern
// that declares its verb argument (MethodFromArg) and reads verb, path and
// handler from one call's arguments. A verb from the call name, the handler
// name or the path is never judged by it, and neither is the implicit
// MethodArgIndex 0 of a pattern that never said argument 0 is a verb — a
// custom `Register("routeName", "/x", h)` keeps its POST default.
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
		{"declared verb argument", RoutePattern{MethodFromArg: true, PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2}, true},
		{"implicit argument 0 (route name)", RoutePattern{PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2}, false},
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
