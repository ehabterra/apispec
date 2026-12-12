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

func fixedMethodEdge(m *metadata.Metadata, call string) *metadata.CallGraphEdge {
	fs := metadata.NewCallArgument(m)
	fs.SetKind(metadata.KindIdent)
	fs.SetName("fsys")
	return &metadata.CallGraphEdge{
		Callee: metadata.Call{
			Name: m.StringPool.Get(call),
			Pkg:  m.StringPool.Get("github.com/julienschmidt/httprouter"),
			Meta: m,
		},
		Position: m.StringPool.Get("main.go:10:2"),
		Args:     []*metadata.CallArgument{verbArg(m, "/static/*filepath"), fs},
	}
}

// TestFixedMethodPattern pins RoutePattern.Method at the matcher (issue #784):
// a registrar that names its verb nowhere (httprouter's ServeFiles) fixes it in
// config. The verb is explicit (golden rule #8), the file-system argument is
// never taken for a handler, and the fixed verb outranks a verb source the
// same pattern also sets.
func TestFixedMethodPattern(t *testing.T) {
	m := wireNameMeta()
	cp := NewContextProvider(m)
	var base RoutePattern
	for _, p := range DefaultHttprouterConfig().Framework.RoutePatterns {
		if p.CallRegex == `^ServeFiles$` {
			base = p
		}
	}
	if base.Method == "" {
		t.Fatal("httprouter has no fixed-verb ServeFiles pattern")
	}

	t.Run("fixed verb is explicit and handlerless", func(t *testing.T) {
		matcher := NewRoutePatternMatcher(base, &APISpecConfig{}, cp)
		route := NewRouteInfo()
		node := &TrackerNode{key: "sf", CallGraphEdge: fixedMethodEdge(m, "ServeFiles")}
		if !matcher.ExtractRoute(node, route) {
			t.Fatal("want a route")
		}
		if route.Method != "GET" || !route.MethodExplicit {
			t.Errorf("want explicit GET, got %q explicit=%v", route.Method, route.MethodExplicit)
		}
		if route.Path != "/static/*filepath" || route.Handler != "" || route.Function != "" || !route.HandlerNone {
			t.Errorf("want path read and no handler, got %+v", route)
		}
		if !route.FileServer {
			t.Error("ServeFiles must be marked a file server")
		}
		if !route.IsValid() {
			t.Error("a handlerless fixed-verb route must be valid")
		}
	})

	t.Run("fixed verb outranks the call name", func(t *testing.T) {
		p := base
		p.MethodFromCall = true
		matcher := NewRoutePatternMatcher(p, &APISpecConfig{}, cp)
		route := NewRouteInfo()
		node := &TrackerNode{key: "sf", CallGraphEdge: fixedMethodEdge(m, "ServeFiles")}
		matcher.ExtractRoute(node, route)
		if route.Method != "GET" {
			t.Errorf("want the fixed GET, got %q", route.Method)
		}
	})

	t.Run("handlerless without fileServer is not a file server", func(t *testing.T) {
		p := base
		p.FileServer = false
		matcher := NewRoutePatternMatcher(p, &APISpecConfig{}, cp)
		route := NewRouteInfo()
		node := &TrackerNode{key: "sf", CallGraphEdge: fixedMethodEdge(m, "ServeFiles")}
		matcher.ExtractRoute(node, route)
		if !route.HandlerNone || route.FileServer {
			t.Errorf("want handlerless but not a file server, got %+v", route)
		}
	})

	t.Run("no fixed verb means no valid handlerless route", func(t *testing.T) {
		p := base
		p.Method = ""
		matcher := NewRoutePatternMatcher(p, &APISpecConfig{}, cp)
		route := NewRouteInfo()
		node := &TrackerNode{key: "sf", CallGraphEdge: fixedMethodEdge(m, "ServeFiles")}
		matcher.ExtractRoute(node, route)
		if route.IsValid() {
			t.Errorf("a route with no verb source and no handler must stay invalid: %+v", route)
		}
	})

	t.Run("explicit verb is not dispatch split", func(t *testing.T) {
		m2 := &metadata.Metadata{StringPool: metadata.NewStringPool()}
		m2.Packages = map[string]*metadata.Package{
			"pkg": {Files: map[string]*metadata.File{
				"h.go": {Functions: map[string]*metadata.Function{
					"h": {
						Position: m2.StringPool.Get("h.go:1:1"),
						MethodDispatch: []metadata.MethodBranch{
							{Methods: []string{"GET"}, StartLine: 2, EndLine: 3},
							{Methods: []string{"POST"}, StartLine: 4, EndLine: 6},
						},
					},
				}},
			}},
		}
		route := &RouteInfo{Path: "/x", Method: "GET", MethodExplicit: true, Function: "pkg.h", Package: "pkg", Metadata: m2}
		if got := splitMethodDispatchRoutes([]*RouteInfo{route}); len(got) != 1 {
			t.Errorf("fixed-verb route must not split, got %d", len(got))
		}
	})
}
