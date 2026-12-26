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

// Only a call that names the path and the handler registers a route by itself. A
// file server has no handler to name.
func TestRegistersRoute(t *testing.T) {
	meta := exSweepMeta()
	cp := NewContextProvider(meta)
	cfg := &APISpecConfig{}

	get := NewRoutePatternMatcher(RoutePattern{CallRegex: `^GET$`, PathFromArg: true, HandlerFromArg: true, HandlerArgIndex: 1}, cfg, cp)
	file := NewRoutePatternMatcher(RoutePattern{CallRegex: `^StaticFile$`, PathFromArg: true, HandlerArgIndex: -1, FileServer: true}, cfg, cp)
	path := NewRoutePatternMatcher(RoutePattern{CallRegex: `^Path$`, PathFromArg: true}, cfg, cp)
	handlerFunc := NewRoutePatternMatcher(RoutePattern{CallRegex: `^HandlerFunc$`, HandlerFromArg: true}, cfg, cp)

	lit, h := sweepLit(meta, `"/x"`), sweepIdent(meta, "h")
	getCall := sweepEdge(meta, "main", "app", "GET", "app", "", "", lit, h)
	for _, tc := range []struct {
		name      string
		got, want bool
	}{
		{"a path and a handler", get.RegistersRoute(getCall), true},
		{"no handler", get.RegistersRoute(sweepEdge(meta, "main", "app", "GET", "app", "", "", lit)), false},
		{"no arguments", get.RegistersRoute(sweepEdge(meta, "main", "app", "GET", "app", "", "")), false},
		{"another call", get.RegistersRoute(sweepEdge(meta, "main", "app", "Use", "app", "", "", lit, h)), false},
		{"no call", get.RegistersRoute(nil), false},
		{"a file server", file.RegistersRoute(sweepEdge(meta, "main", "app", "StaticFile", "app", "", "", lit, lit)), true},
		{"mux Path", path.RegistersRoute(sweepEdge(meta, "main", "app", "Path", "app", "", "", lit)), false},
		{"mux HandlerFunc", handlerFunc.RegistersRoute(sweepEdge(meta, "main", "app", "HandlerFunc", "app", "", "", h)), false},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: RegistersRoute = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}

func TestStartsNextRegistration(t *testing.T) {
	meta := exSweepMeta()
	cp := NewContextProvider(meta)
	cfg := &APISpecConfig{}
	e := &Extractor{
		routeMatchers: []RoutePatternMatcher{
			NewRoutePatternMatcher(RoutePattern{CallRegex: `^(GET|POST)$`, PathFromArg: true, HandlerFromArg: true, HandlerArgIndex: 1}, cfg, cp),
			NewRoutePatternMatcher(RoutePattern{CallRegex: `^Path$`, PathFromArg: true}, cfg, cp),
			NewRoutePatternMatcher(RoutePattern{CallRegex: `^HandlerFunc$`, HandlerFromArg: true}, cfg, cp),
		},
		mountMatchers: []MountPatternMatcher{
			NewMountPatternMatcher(MountPattern{CallRegex: `^Group$`, PathFromArg: true, IsMount: true}, cfg, cp),
		},
	}

	lit, h := sweepLit(meta, `"/x"`), sweepIdent(meta, "h")
	call := func(caller, name, pos string, on *TrackerNode, args ...*metadata.CallArgument) *TrackerNode {
		edge := sweepEdge(meta, caller, "app", name, "app", "", pos, args...)
		if on != nil {
			edge.ChainParent = on.CallGraphEdge
		}
		return sweepNode(edge)
	}
	first := call("main", "GET", "main.go:1:2", nil, lit, h)
	part := call("main", "Path", "main.go:2:2", nil, lit)

	// ch := app.GET("/x", h); ch.POST("/x", h)
	held := call("main", "GET", "main.go:3:2", nil, lit, h)
	held.CalleeRecvVarName = "ch"
	onHeld := func(caller string) *TrackerNode {
		n := call(caller, "POST", "main.go:4:2", nil, lit, h)
		n.CalleeVarName = "ch"
		return n
	}
	// app.GET("/x", h).Use(h).POST("/x", h), and with the Use on ch
	use := call("main", "Use", "main.go:1:20", first, h)
	useHeld := call("main", "Use", "main.go:4:2", nil, h)
	useHeld.CalleeVarName = "ch"
	// r.mux.With().POST("/x", h) in the function GET is
	with := call("GET", "With", "router.go:5:8", nil)

	for _, tc := range []struct {
		name              string
		route, node, next *TrackerNode
		want              bool
	}{
		{"a route chained on a route", first, first, call("main", "POST", "main.go:1:20", first, lit, h), true},
		{"a route chained on a call on a route", first, use, call("main", "POST", "main.go:1:30", use, lit, h), true},
		{"a route on a variable holding the result", held, held, onHeld("main"), true},
		{"a route chained on a call on that variable", held, useHeld, call("main", "POST", "main.go:4:20", useHeld, lit, h), true},
		{"a variable of that name in another function", held, held, onHeld("other"), false},
		{"a separate route in the same function", first, first, call("main", "POST", "main.go:3:2", nil, lit, h), false},
		{"a group chained on a route", first, first, call("main", "Group", "main.go:1:20", first, lit), true},
		{"a call that registers nothing", first, first, use, false},
		{"a registration inside the called function", first, first, call("GET", "POST", "router.go:5:2", nil, lit, h), false},
		{"a registration chained inside the called function", first, with, call("GET", "POST", "router.go:5:15", with, lit, h), false},
		{"the handler of a route begun by Path", part, part, call("main", "HandlerFunc", "main.go:2:20", part, h), false},
		{"a route after an incomplete one", part, part, call("main", "GET", "main.go:2:20", part, lit, h), false},
	} {
		if got := e.startsNextRegistration(&RouteInfo{Node: tc.route}, tc.node, tc.next); got != tc.want {
			t.Errorf("%s: startsNextRegistration = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// NotChained limits a security pattern to a call made on a router itself.
func TestSecurityPatternNotChained(t *testing.T) {
	meta := exSweepMeta()
	cp := NewContextProvider(meta)
	cfg := &APISpecConfig{}

	alone := sweepEdge(meta, "main", "app", "Use", "app", "", "")
	chained := sweepEdge(meta, "main", "app", "Use", "app", "", "")
	chained.ChainParent = sweepEdge(meta, "main", "app", "GET", "app", "", "")

	limited := NewSecurityPatternMatcher(SecurityPattern{CallRegex: `^Use$`, NotChained: true}, cfg, cp)
	if !limited.MatchEdge(alone) || limited.MatchEdge(chained) {
		t.Error("NotChained should match the call on a router and not the chained one")
	}
	open := NewSecurityPatternMatcher(SecurityPattern{CallRegex: `^Use$`}, cfg, cp)
	if !open.MatchEdge(alone) || !open.MatchEdge(chained) {
		t.Error("without NotChained both calls should match")
	}
}
