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
	"fmt"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// TestMountStripWrapper covers the stripped-mount matcher (issue #696): a mount
// pattern with StripWrappers matches only a router reached through one of the
// wrappers, and takes its path from the wrapper's prefix argument, never from
// the matched call.
func TestMountStripWrapper(t *testing.T) {
	meta := exSweepMeta()
	const muxRouter = "*github.com/gorilla/mux.Router"

	typedIdent := func(name, typ string) *metadata.CallArgument {
		a := sweepIdent(meta, name)
		a.SetType(typ)
		return a
	}
	// wrapperCall models pkg.fn(prefix, inner), the cross-package call shape:
	// the function's name and package live on the selector's .Sel.
	wrapperCall := func(pkg, fn, prefix string, inner *metadata.CallArgument) *metadata.CallArgument {
		sel := sweepIdent(meta, fn)
		sel.SetPkg(pkg)
		fun := metadata.NewCallArgument(meta)
		fun.SetKind(metadata.KindSelector)
		fun.Sel = sel
		c := metadata.NewCallArgument(meta)
		c.SetKind(metadata.KindCall)
		c.SetType("net/http.Handler")
		c.Fun = fun
		c.Args = []*metadata.CallArgument{sweepLit(meta, `"`+prefix+`"`), inner}
		return c
	}
	strip := func(prefix string, inner *metadata.CallArgument) *metadata.CallArgument {
		return wrapperCall("net/http", "StripPrefix", prefix, inner)
	}
	// Every Handler call sits at main.go:20:2, below an `if` arm at lines 10-12.
	// A local's wrapper is resolved only from assignments that dominate the
	// call, so the edges carry positions and main carries its block facts.
	const file = "main.go"
	meta.Packages = map[string]*metadata.Package{
		"app": {Files: map[string]*metadata.File{
			file: {Functions: map[string]*metadata.Function{
				"main": {
					Position: meta.StringPool.Get(file + ":1:1"),
					EndLine:  30,
					Blocks: []metadata.Block{{
						Kind:      metadata.BlockIf,
						StartLine: 10, StartCol: 2,
						EndLine: 12, EndCol: 3,
						Group: 1,
					}},
				},
			}},
		}},
	}
	handlerEdge := func(arg *metadata.CallArgument) *metadata.CallGraphEdge {
		return sweepEdge(meta, "main", "app", "Handler", "github.com/gorilla/mux", "*Route", file+":20:2", arg)
	}
	assignAt := func(line int, v *metadata.CallArgument) metadata.Assignment {
		return metadata.Assignment{Value: *v, Position: meta.StringPool.Get(fmt.Sprintf("%s:%d:2", file, line))}
	}

	pattern := MountPattern{
		CallRegex:          `^Handler$`,
		RouterFromArg:      true,
		RouterArgIndex:     0,
		IsMount:            true,
		RecvTypeRegex:      `^github\.com/gorilla/mux\.\*?Route$`,
		RouterArgTypeRegex: mountableRouterTypeRegex,
		StripWrappers:      stdlibStripWrappers(),
	}
	m := NewMountPatternMatcher(pattern, &APISpecConfig{}, NewContextProvider(meta))

	viaLocal := handlerEdge(typedIdent("sh", "net/http.Handler"))
	viaLocal.AssignmentMap = map[string][]metadata.Assignment{
		"sh": {assignAt(5, strip("/v", typedIdent("vr", muxRouter)))},
	}
	plainLocal := handlerEdge(typedIdent("h", "net/http.Handler"))
	plainLocal.AssignmentMap = map[string][]metadata.Assignment{
		"h": {assignAt(5, typedIdent("other", muxRouter))},
	}
	// `kw := StripPrefix("/k", ka); if … { kw = StripPrefix("/kb", kb) }`: the
	// branch's wrapper reaches the call only when the branch ran.
	branchLocal := handlerEdge(typedIdent("kw", "net/http.Handler"))
	branchLocal.AssignmentMap = map[string][]metadata.Assignment{
		"kw": {
			assignAt(5, strip("/k", typedIdent("ka", muxRouter))),
			assignAt(11, strip("/kb", typedIdent("kb", muxRouter))),
		},
	}
	// `dw := StripPrefix("/old", u); dw = StripPrefix("/d", dr2)`: both run, the
	// second last.
	overwrittenLocal := handlerEdge(typedIdent("dw", "net/http.Handler"))
	overwrittenLocal.AssignmentMap = map[string][]metadata.Assignment{
		"dw": {
			assignAt(5, strip("/old", typedIdent("u", muxRouter))),
			assignAt(14, strip("/d", typedIdent("dr2", muxRouter))),
		},
	}
	// A write below the call is not the value the call was handed.
	belowLocal := handlerEdge(typedIdent("bw", "net/http.Handler"))
	belowLocal.AssignmentMap = map[string][]metadata.Assignment{
		"bw": {assignAt(25, strip("/b", typedIdent("br", muxRouter)))},
	}

	for _, tc := range []struct {
		name       string
		edge       *metadata.CallGraphEdge
		wantMount  bool
		wantPath   string
		wantRouter string
	}{
		{"inline StripPrefix around a router", handlerEdge(strip("/strip", typedIdent("strip", muxRouter))), true, "/strip", "strip"},
		{"StripPrefix held in a local", viaLocal, true, "/v", "vr"},
		{"local overwritten before the call takes the last wrapper", overwrittenLocal, true, "/d", "dr2"},
		{"local reassigned on a branch is no mount", branchLocal, false, "", ""},
		{"local assigned below the call is no mount", belowLocal, false, "", ""},
		{"strip prefix wins over any enclosing path", handlerEdge(strip("/api/docs", typedIdent("dr", muxRouter))), true, "/api/docs", "dr"},
		{"unstripped router is no mount: mux does not strip", handlerEdge(typedIdent("plain", muxRouter)), false, "", ""},
		{"local holding a bare router is no mount", plainLocal, false, "", ""},
		{"stripped non-router is no mount", handlerEdge(strip("/static/", typedIdent("fs", "net/http.Handler"))), false, "", ""},
		{"same name in another package is no strip wrapper", handlerEdge(wrapperCall("example.com/web", "StripPrefix", "/x", typedIdent("x", muxRouter))), false, "", ""},
		{"another net/http wrapper is no strip wrapper", handlerEdge(wrapperCall("net/http", "TimeoutHandler", "/x", typedIdent("x", muxRouter))), false, "", ""},
		{"untyped local with no assignment", handlerEdge(sweepIdent(meta, "u")), false, "", ""},
		{"middleware outside the strip wrapper", handlerEdge(wrapperCall("app", "logMW", "/unused", strip("/mo", typedIdent("mo", muxRouter)))), true, "/mo", "mo"},
		{"middleware inside the strip wrapper", handlerEdge(strip("/mi", wrapperCall("app", "logMW", "/unused", typedIdent("mi", muxRouter)))), true, "/mi", "mi"},
		{"middleware around an unstripped router is no mount", handlerEdge(wrapperCall("app", "logMW", "/unused", typedIdent("mp", muxRouter))), false, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := sweepNode(tc.edge)
			if got := m.MatchNode(node); got != tc.wantMount {
				t.Fatalf("MatchNode = %v, want %v", got, tc.wantMount)
			}
			if !tc.wantMount {
				return
			}
			info := m.ExtractMount(node)
			if info.Path != tc.wantPath {
				t.Errorf("mount path = %q, want %q (the wrapper's prefix)", info.Path, tc.wantPath)
			}
			if info.RouterArg == nil || info.RouterArg.GetName() != tc.wantRouter {
				t.Errorf("router arg = %v, want the wrapped router %q", info.RouterArg, tc.wantRouter)
			}
		})
	}

	// A pattern may list StripWrappers without RouterArgTypeRegex. With no
	// router types the stacked-strip rule still holds: one mount path cannot
	// carry two prefixes.
	t.Run("untyped pattern declines stacked strips", func(t *testing.T) {
		untyped := pattern
		untyped.RouterArgTypeRegex = ""
		um := NewMountPatternMatcher(untyped, &APISpecConfig{}, NewContextProvider(meta))
		logMW := func(inner *metadata.CallArgument) *metadata.CallArgument {
			return wrapperCall("app", "logMW", "/unused", inner)
		}
		if um.MatchNode(sweepNode(handlerEdge(logMW(strip("/a", strip("/b", sweepIdent(meta, "sub"))))))) {
			t.Error("stacked strips behind a middleware must not match")
		}
		if um.MatchNode(sweepNode(handlerEdge(strip("/a", strip("/b", sweepIdent(meta, "sub")))))) {
			t.Error("stacked strips must not match")
		}
		node := sweepNode(handlerEdge(logMW(strip("/one", logMW(sweepIdent(meta, "sub"))))))
		if !um.MatchNode(node) {
			t.Fatal("a single strip behind middleware must still match")
		}
		if info := um.ExtractMount(node); info.Path != "/one" {
			t.Errorf("mount path = %q, want /one", info.Path)
		}
	})

	t.Run("missing router argument", func(t *testing.T) {
		if m.MatchNode(sweepNode(handlerEdge(nil))) {
			t.Error("a nil router argument must not match")
		}
		edge := sweepEdge(meta, "main", "app", "Handler", "github.com/gorilla/mux", "*Route", "")
		if m.MatchNode(sweepNode(edge)) {
			t.Error("an edge with no router argument must not match")
		}
	})

	t.Run("wrapper with too few arguments", func(t *testing.T) {
		short := strip("/x", typedIdent("x", muxRouter))
		short.Args = short.Args[:1]
		if m.MatchNode(sweepNode(handlerEdge(short))) {
			t.Error("a wrapper missing its handler argument must not match")
		}
	})

	t.Run("ExtractMount on a non-match is empty", func(t *testing.T) {
		info := m.ExtractMount(sweepNode(handlerEdge(typedIdent("plain", muxRouter))))
		if info.Path != "" || info.RouterArg != nil {
			t.Errorf("got path %q router %v, want neither", info.Path, info.RouterArg)
		}
	})
}

// TestWrapperSite pins where a stripped mount's prefix is resolved (#730): a
// wrapper held in a local is read at its own call edge, found among the
// mounting function's calls by position, because the prefix is evaluated when
// the wrapper is built. Anything else stays at the mount node.
func TestWrapperSite(t *testing.T) {
	meta := exSweepMeta()
	pattern := MountPattern{RouterFromArg: true, RouterArgIndex: 0, IsMount: true, StripWrappers: stdlibStripWrappers()}
	m := NewMountPatternMatcher(pattern, &APISpecConfig{}, NewContextProvider(meta))

	const wrapperPos = "main.go:5:7"
	wrapper := metadata.NewCallArgument(meta)
	wrapper.SetKind(metadata.KindCall)
	wrapper.SetPosition(wrapperPos)

	mount := sweepEdge(meta, "main", "app", "Handle", "net/http", "*ServeMux", "", sweepIdent(meta, "h"))
	inline := sweepEdge(meta, "main", "app", "Handle", "net/http", "*ServeMux", "", wrapper)
	wrapperEdge := sweepEdge(meta, "main", "app", "StripPrefix", "net/http", "", "")
	wrapperEdge.Position = meta.StringPool.Get(wrapperPos)
	// The same function's base ID at another instance: its calls are not the
	// mount's.
	otherInstance := sweepEdge(meta, "main", "app", "StripPrefix", "net/http", "", "")
	otherInstance.Caller.Position = meta.StringPool.Get("main.go:40:1")
	otherInstance.Position = meta.StringPool.Get(wrapperPos)
	meta.Callers = map[string][]*metadata.CallGraphEdge{
		mount.Caller.BaseID(): {otherInstance, mount, wrapperEdge},
	}

	node := sweepNode(mount)
	t.Run("local wrapper is read at its own edge", func(t *testing.T) {
		got := m.wrapperSite(node, mount, wrapper)
		if got.GetEdge() != wrapperEdge {
			t.Fatalf("site edge = %v, want the StripPrefix edge", got.GetEdge())
		}
		if _, ok := got.(edgeAtNode); !ok {
			t.Errorf("site = %T, want the mount node read at the wrapper edge", got)
		}
	})
	t.Run("inline wrapper stays at the mount", func(t *testing.T) {
		if got := m.wrapperSite(sweepNode(inline), inline, wrapper); got.GetEdge() != inline {
			t.Errorf("site edge = %v, want the mount edge", got.GetEdge())
		}
	})
	t.Run("no wrapper call stays at the mount", func(t *testing.T) {
		if got := m.wrapperSite(node, mount, nil); got != TrackerNodeInterface(node) {
			t.Errorf("site = %v, want the mount node", got)
		}
	})
	t.Run("wrapper with no recorded edge stays at the mount", func(t *testing.T) {
		unrecorded := metadata.NewCallArgument(meta)
		unrecorded.SetKind(metadata.KindCall)
		unrecorded.SetPosition("main.go:9:7")
		if got := m.wrapperSite(node, mount, unrecorded); got != TrackerNodeInterface(node) {
			t.Errorf("site = %v, want the mount node", got)
		}
	})
}

// TestCalleePkgOf pins where a call's package is read from: the selector's
// .Sel for a cross-package call, the ident for a same-package one (the
// package-shaped callee of golden rule 10).
func TestCalleePkgOf(t *testing.T) {
	meta := exSweepMeta()
	if got := calleePkgOf(nil); got != "" {
		t.Errorf("nil fun = %q, want empty", got)
	}
	ident := sweepIdent(meta, "local")
	ident.SetPkg("app")
	if got := calleePkgOf(ident); got != "app" {
		t.Errorf("ident = %q, want app", got)
	}
	sel := sweepIdent(meta, "StripPrefix")
	sel.SetPkg("net/http")
	fun := metadata.NewCallArgument(meta)
	fun.SetKind(metadata.KindSelector)
	fun.Sel = sel
	if got := calleePkgOf(fun); got != "net/http" {
		t.Errorf("selector = %q, want net/http", got)
	}
	// A selector whose .Sel carries no package falls back to its own.
	bare := metadata.NewCallArgument(meta)
	bare.SetKind(metadata.KindSelector)
	bare.Sel = sweepIdent(meta, "Do")
	bare.SetPkg("app")
	if got := calleePkgOf(bare); got != "app" {
		t.Errorf("selector without Sel pkg = %q, want app", got)
	}
}

// TestNetHTTPHandleMount covers ServeMux.Handle as a mount (issue #730), on the
// net/http config and on the stdlib view merged into every other framework.
// ServeMux never strips what it matched, so `Handle(p, sub)` is no mount and,
// its argument being a router, no route either: sub serves its own paths. A
// middleware around sub changes neither. Only `Handle(p, http.StripPrefix(s,
// sub))` mounts sub, under s, and the route pattern declines that call outright
// rather than leaning on the mount's priority.
func TestNetHTTPHandleMount(t *testing.T) {
	meta := exSweepMeta()
	const serveMux = "*net/http.ServeMux"

	typedIdent := func(name, typ string) *metadata.CallArgument {
		a := sweepIdent(meta, name)
		a.SetType(typ)
		return a
	}
	strip := func(prefix string, inner *metadata.CallArgument) *metadata.CallArgument {
		sel := sweepIdent(meta, "StripPrefix")
		sel.SetPkg("net/http")
		fun := metadata.NewCallArgument(meta)
		fun.SetKind(metadata.KindSelector)
		fun.Sel = sel
		c := metadata.NewCallArgument(meta)
		c.SetKind(metadata.KindCall)
		c.SetType("net/http.Handler")
		c.Fun = fun
		c.Args = []*metadata.CallArgument{sweepLit(meta, `"`+prefix+`"`), inner}
		return c
	}
	const file = "main.go"
	meta.Packages = map[string]*metadata.Package{
		"app": {Files: map[string]*metadata.File{
			file: {Functions: map[string]*metadata.Function{
				"main": {Position: meta.StringPool.Get(file + ":1:1"), EndLine: 30},
			}},
		}},
	}
	handleEdge := func(path string, arg *metadata.CallArgument) *metadata.CallGraphEdge {
		return sweepEdge(meta, "main", "app", "Handle", "net/http", "*ServeMux", file+":20:2", sweepLit(meta, `"`+path+`"`), arg)
	}
	// logMW(inner) is a middleware call: its type is the result's, not inner's.
	logMW := func(inner *metadata.CallArgument) *metadata.CallArgument {
		c := metadata.NewCallArgument(meta)
		c.SetKind(metadata.KindCall)
		c.SetType("net/http.Handler")
		c.Fun = sweepIdent(meta, "logMW")
		c.Args = []*metadata.CallArgument{inner}
		return c
	}
	mwLocal := handleEdge("/ml/", typedIdent("mlh", "net/http.Handler"))
	mwLocal.AssignmentMap = map[string][]metadata.Assignment{
		"mlh": {{Value: *logMW(typedIdent("ml", serveMux)), Position: meta.StringPool.Get(file + ":6:2")}},
	}
	viaLocal := handleEdge("/v/", typedIdent("vw", "net/http.Handler"))
	viaLocal.AssignmentMap = map[string][]metadata.Assignment{
		"vw": {{Value: *strip("/v", typedIdent("vm", serveMux)), Position: meta.StringPool.Get(file + ":5:2")}},
	}
	// mw(args...) is any other call around a handler: TimeoutHandler(h, d,
	// msg), or a combinator over two handlers.
	mw := func(name string, args ...*metadata.CallArgument) *metadata.CallArgument {
		c := metadata.NewCallArgument(meta)
		c.SetKind(metadata.KindCall)
		c.SetType("net/http.Handler")
		c.Fun = sweepIdent(meta, name)
		c.Args = args
		return c
	}
	assign := func(line int, v *metadata.CallArgument) metadata.Assignment {
		return metadata.Assignment{Value: *v, Position: meta.StringPool.Get(fmt.Sprintf("%s:%d:2", file, line))}
	}
	// Issue #734: middleware on either side of the strip wrapper.
	wrappedLocal := handleEdge("/lh/", typedIdent("h", "net/http.Handler"))
	wrappedLocal.AssignmentMap = map[string][]metadata.Assignment{
		"h": {assign(5, logMW(strip("/lh", typedIdent("lh", serveMux))))},
	}
	innerLocal := handleEdge("/li/", strip("/li", typedIdent("lw", "net/http.Handler")))
	innerLocal.AssignmentMap = map[string][]metadata.Assignment{
		"lw": {assign(5, logMW(typedIdent("li", serveMux)))},
	}
	// `h := StripPrefix("/rh", rh); h = logMW(h)`: the h inside the second
	// value was built at its assignment, not at the call, and is not read again
	// at the call (handlerWalk) — the boundary, kept as a route.
	reassigned := handleEdge("/rh/", typedIdent("rw", "net/http.Handler"))
	reassigned.AssignmentMap = map[string][]metadata.Assignment{
		"rw": {
			assign(5, strip("/rh", typedIdent("rh", serveMux))),
			assign(6, logMW(typedIdent("rw", "net/http.Handler"))),
		},
	}
	// `stripped := StripPrefix("/sl", sl); sh := logMW(stripped)`: the
	// stripped inside sh's value is read where sh was assigned.
	strippedLocal := handleEdge("/sl/", typedIdent("sh", "net/http.Handler"))
	strippedLocal.AssignmentMap = map[string][]metadata.Assignment{
		"stripped": {assign(5, strip("/sl", typedIdent("sl", serveMux)))},
		"sh":       {assign(6, logMW(typedIdent("stripped", "net/http.Handler")))},
	}
	// The same, with stripped written only after sh was built: what sh holds
	// is not the strip, so it stays a route.
	strippedLater := handleEdge("/sz/", typedIdent("sh", "net/http.Handler"))
	strippedLater.AssignmentMap = map[string][]metadata.Assignment{
		"sh":       {assign(5, logMW(typedIdent("stripped", "net/http.Handler")))},
		"stripped": {assign(6, strip("/sz", typedIdent("sz", serveMux)))},
	}
	// `s := StripPrefix("/al", al); alias := s; ah := logMW(alias)`: the alias
	// is followed to the strip it holds.
	aliasLocal := handleEdge("/al/", typedIdent("ah", "net/http.Handler"))
	aliasLocal.AssignmentMap = map[string][]metadata.Assignment{
		"s":     {assign(5, strip("/al", typedIdent("al", serveMux)))},
		"alias": {assign(6, typedIdent("s", "net/http.Handler"))},
		"ah":    {assign(7, logMW(typedIdent("alias", "net/http.Handler")))},
	}
	// `s := StripPrefix("/wa", wa); h := logMW(s); s = StripPrefix("/wb", wb)`:
	// h holds /wa, but the tracker binds s to its last write, so the mount
	// stays unread (localAt) rather than pairing /wa with wb's routes.
	strippedRewritten := handleEdge("/wa/", typedIdent("wh", "net/http.Handler"))
	strippedRewritten.AssignmentMap = map[string][]metadata.Assignment{
		"s":  {assign(5, strip("/wa", typedIdent("wa", serveMux))), assign(7, strip("/wb", typedIdent("wb", serveMux)))},
		"wh": {assign(6, logMW(typedIdent("s", "net/http.Handler")))},
	}
	// `var nh http.Handler = newMux(StripPrefix("/wrong", wm))`: the local holds
	// a router built by a call, not a wrapper around one.
	built := mw("newMux", strip("/wrong", typedIdent("wm", serveMux)))
	built.SetType(serveMux)
	routerLocal := handleEdge("/nh/", logMW(typedIdent("nh", "net/http.Handler")))
	routerLocal.AssignmentMap = map[string][]metadata.Assignment{
		"nh": {assign(5, built)},
	}

	cases := []struct {
		name       string
		edge       *metadata.CallGraphEdge
		wantMount  bool
		wantRoute  bool
		wantPath   string
		wantRouter string
	}{
		{"bare sub-mux is no mount and no route", handleEdge("/full/", typedIdent("full", serveMux)), false, false, "", ""},
		{"bare chi router is no mount and no route", handleEdge("/c/", typedIdent("c", "*github.com/go-chi/chi/v5.Mux")), false, false, "", ""},
		{"middleware around a bare sub-mux is no mount and no route", handleEdge("/mw/", logMW(typedIdent("mw", serveMux))), false, false, "", ""},
		{"middleware around a sub-mux held in a local is no mount and no route", mwLocal, false, false, "", ""},
		{"middleware around a handler is a route", handleEdge("GET /wrapped", logMW(typedIdent("h", "net/http.HandlerFunc"))), false, true, "", ""},
		{"inline StripPrefix around a sub-mux", handleEdge("/api/", strip("/api", typedIdent("api", serveMux))), true, false, "/api", "api"},
		{"StripPrefix held in a local", viaLocal, true, false, "/v", "vm"},
		{"method pattern takes the wrapper's prefix", handleEdge("GET /m/", strip("/m", typedIdent("mm", serveMux))), true, false, "/m", "mm"},
		{"stripped non-router is a route", handleEdge("/static/", strip("/static/", typedIdent("fs", "net/http.Handler"))), false, true, "", ""},
		{"handler value is a route", handleEdge("GET /status", typedIdent("status", "*app.statusHandler")), false, true, "", ""},
		{"middleware outside the strip wrapper", handleEdge("/api/", logMW(strip("/api", typedIdent("api", serveMux)))), true, false, "/api", "api"},
		{"middleware inside the strip wrapper", handleEdge("/in/", strip("/in", logMW(typedIdent("in", serveMux)))), true, false, "/in", "in"},
		{"middleware on both sides of the strip wrapper", handleEdge("/both/", logMW(logMW(strip("/both", logMW(typedIdent("both", serveMux)))))), true, false, "/both", "both"},
		{"wrapped strip held in a local", wrappedLocal, true, false, "/lh", "lh"},
		{"middleware inside the strip held in a local", innerLocal, true, false, "/li", "li"},
		{"multi-argument middleware around the strip wrapper", handleEdge("/to/", mw("TimeoutHandler", strip("/to", typedIdent("to", serveMux)), sweepLit(meta, "1"), sweepLit(meta, `"t"`))), true, false, "/to", "to"},
		{"middleware around a stripped non-router is a route", handleEdge("/static/", logMW(strip("/static", typedIdent("fs", "net/http.Handler")))), false, true, "", ""},
		{"two strip wrappers side by side are no mount and no route", handleEdge("/ab/", mw("either", strip("/a", typedIdent("a", serveMux)), strip("/b", typedIdent("b", serveMux)))), false, false, "", ""},
		{"two routers inside one strip are no mount and no route", handleEdge("/two/", strip("/two", mw("either", typedIdent("x", serveMux), typedIdent("y", serveMux)))), false, false, "", ""},
		{"stacked strips are no mount and no route", handleEdge("/n/", strip("/n", strip("/m", typedIdent("nm", serveMux)))), false, false, "", ""},
		{"wrapper reassigned through itself stays a route", reassigned, false, true, "", ""},
		{"strip held in a local wrapped in another local", strippedLocal, true, false, "/sl", "sl"},
		{"strip local written after the value reading it stays a route", strippedLater, false, true, "", ""},
		{"router beside the strip wrapper is no mount and no route", handleEdge("/ar/", mw("either", strip("/a", typedIdent("a", serveMux)), typedIdent("b", serveMux))), false, false, "", ""},
		{"two strips inside one middleware beside a third are no mount and no route", handleEdge("/abc/", mw("either", mw("either", strip("/a", typedIdent("a", serveMux)), strip("/b", typedIdent("b", serveMux))), strip("/c", typedIdent("c", serveMux)))), false, false, "", ""},
		{"strip local followed through an alias", aliasLocal, true, false, "/al", "al"},
		{"strip local rewritten after the value reading it stays a route", strippedRewritten, false, true, "", ""},
		{"local holding a router built from a strip is no mount and no route", routerLocal, false, false, "", ""},
	}
	for _, cfg := range []struct {
		name string
		cfg  *APISpecConfig
	}{
		{"net/http", DefaultHTTPConfig()},
		{"stdlib view", HTTPSecondaryConfig()},
	} {
		var mount *MountPatternMatcherImpl
		for _, p := range cfg.cfg.Framework.MountPatterns {
			if p.CallRegex == `^Handle$` {
				mount = NewMountPatternMatcher(p, cfg.cfg, NewContextProvider(meta))
			}
		}
		var route *RoutePatternMatcherImpl
		for _, p := range cfg.cfg.Framework.RoutePatterns {
			if p.CallRegex == `^Handle$` {
				route = NewRoutePatternMatcher(p, cfg.cfg, NewContextProvider(meta))
			}
		}
		if mount == nil || route == nil {
			t.Fatalf("%s: no ^Handle$ mount and route pattern", cfg.name)
		}
		for _, tc := range cases {
			t.Run(cfg.name+"/"+tc.name, func(t *testing.T) {
				node := sweepNode(tc.edge)
				if got := mount.MatchNode(node); got != tc.wantMount {
					t.Fatalf("mount MatchNode = %v, want %v", got, tc.wantMount)
				}
				if got := route.MatchNode(node); got != tc.wantRoute {
					t.Errorf("route MatchNode = %v, want %v", got, tc.wantRoute)
				}
				if !tc.wantMount {
					return
				}
				info := mount.ExtractMount(node)
				if info.Path != tc.wantPath {
					t.Errorf("mount path = %q, want %q (the wrapper's prefix)", info.Path, tc.wantPath)
				}
				if info.RouterArg == nil || info.RouterArg.GetName() != tc.wantRouter {
					t.Errorf("router arg = %v, want the wrapped router %q", info.RouterArg, tc.wantRouter)
				}
			})
		}
	}
}
