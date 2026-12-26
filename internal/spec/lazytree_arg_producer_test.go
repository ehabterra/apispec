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
	"reflect"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// TestLazyTreeCallArgumentIsItsOwnProducer covers issue #407's binding: a value
// created in an argument list — RegisterRouter(v1.Group("/mod")) — has no
// assignment for the ident path to trace, so the call itself is the producer.
//
// The claim that matters is not just that a key is produced but *which* key:
// the callee's receiver edges have to land under the node the group call
// materializes as, or they attach to a key no node ever has and the routes
// disappear instead of merely losing their prefix. So the resolved key is
// compared against the producing edge's own callee ID.
func TestLazyTreeCallArgumentIsItsOwnProducer(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{StringPool: pool}
	pkg := pool.Get("example")

	call := func(name, position string) metadata.Call {
		return metadata.Call{
			Meta: meta, Name: pool.Get(name), Pkg: pkg, Position: pool.Get(position),
			RecvType: -1, Scope: -1, SignatureStr: -1,
		}
	}
	// `v1.Group("/mod")` written straight into RegisterRouter's argument list.
	groupArg := metadata.CallArgument{
		Meta: meta, Kind: pool.Get(metadata.KindCall), Position: pool.Get("6"),
		Name: -1, Value: -1, Raw: -1, Pkg: -1, Type: -1,
		Fun: &metadata.CallArgument{
			Meta: meta, Kind: pool.Get(metadata.KindIdent), Name: pool.Get("Group"),
			Pkg: pkg, Value: -1, Raw: -1, Type: -1, Position: -1,
		},
	}

	meta.CallGraph = []metadata.CallGraphEdge{
		// The group call, which is also the argument below.
		{Caller: call("main", "5"), Callee: call("Group", "6")},
		// RegisterRouter(v1.Group("/mod")) — parameter rg bound to the call.
		{
			Caller:      call("main", "7"),
			Callee:      call("RegisterRouter", "8"),
			ParamArgMap: map[string]metadata.CallArgument{"rg": groupArg},
		},
		// rg.POST("/login", ...) inside RegisterRouter's body.
		{Caller: call("RegisterRouter", "8"), Callee: call("POST", "9"), CalleeVarName: "rg"},
	}
	meta.BuildCallGraphMaps()

	tree := &LazyTree{meta: meta}
	tree.buildRelations()

	producer := meta.CallGraph[0].Callee.ID()
	if got := groupArg.ID(); got != producer {
		t.Fatalf("argument resolves to %q, but the group call materializes as %q — "+
			"registrations would hang under a key no node has", got, producer)
	}
	kids := tree.receiverChildren[producer]
	if len(kids) != 1 || kids[0] != &meta.CallGraph[2] {
		t.Fatalf("the callee's registration did not become a child of the group call: %v", kids)
	}
	// Removed from RegisterRouter's body at THIS call site, so it is not also
	// walked there without the group prefix — and at this call site only
	// (issue #546): a binding is a fact about one call.
	site := strings.TrimPrefix(meta.CallGraph[1].Callee.ID(), "*")
	if !tree.boundAt[site][&meta.CallGraph[2]] {
		t.Error("the registration was left in RegisterRouter's body at the binding call site, so it is also walked without the group prefix")
	}
	if tree.claimed[&meta.CallGraph[2]] {
		t.Error("the registration was claimed for EVERY call site of RegisterRouter, including ones whose own binding fails")
	}
}

// A second call site of the same helper whose binding FAILS keeps the helper's
// calls on its parameter in the helper's body. A global claim took them out
// for every caller, so the failed site had them on no path at all — how
// `h := w.Header(); declare(h)` lost a declaration another handler's
// `declare(w.Header())` had bound (issue #546).
func TestLazyTreeBindingIsPerCallSite(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{StringPool: pool}
	pkg := pool.Get("example")
	call := func(name, position string) metadata.Call {
		return metadata.Call{
			Meta: meta, Name: pool.Get(name), Pkg: pkg, Position: pool.Get(position),
			RecvType: -1, Scope: -1, SignatureStr: -1,
		}
	}
	producerArg := metadata.CallArgument{
		Meta: meta, Kind: pool.Get(metadata.KindCall), Position: pool.Get("2"),
		Name: -1, Value: -1, Raw: -1, Pkg: -1, Type: -1,
		Fun: &metadata.CallArgument{
			Meta: meta, Kind: pool.Get(metadata.KindIdent), Name: pool.Get("Header"),
			Pkg: pkg, Value: -1, Raw: -1, Type: -1, Position: -1,
		},
	}
	// An ident with no producer anywhere: this call site's binding fails.
	unbound := metadata.CallArgument{
		Meta: meta, Kind: pool.Get(metadata.KindIdent), Name: pool.Get("local"),
		Pkg: pkg, Value: -1, Raw: -1, Type: -1, Position: -1,
	}
	meta.CallGraph = []metadata.CallGraphEdge{
		{Caller: call("a", "1"), Callee: call("Header", "2")},
		{Caller: call("a", "1"), Callee: call("declare", "3"), ParamArgMap: map[string]metadata.CallArgument{"h": producerArg}},
		{Caller: call("b", "4"), Callee: call("declare", "5"), ParamArgMap: map[string]metadata.CallArgument{"h": unbound}},
		{Caller: call("declare", "6"), Callee: call("Set", "7"), CalleeVarName: "h"},
	}
	meta.BuildCallGraphMaps()

	tree := &LazyTree{meta: meta}
	tree.buildRelations()
	set := &meta.CallGraph[3]

	bound := strings.TrimPrefix(meta.CallGraph[1].Callee.ID(), "*")
	failed := strings.TrimPrefix(meta.CallGraph[2].Callee.ID(), "*")
	if !tree.boundAt[bound][set] {
		t.Error("the call site that bound h did not take h.Set out of declare's body there")
	}
	if tree.boundAt[failed][set] {
		t.Error("the call site whose binding failed lost h.Set too — it would be on no path")
	}
	if tree.claimed[set] {
		t.Error("h.Set was claimed globally")
	}
}

// TestArgProducerIDsVariableFromOwnAssignment covers the variable form of a
// mounted router (issue #611): `api := APIRoutes(); r.Mount("/api/v1", api)`.
//
// The origin trace follows `api` into APIRoutes and comes back with that
// function's own local (`m`), a name the caller's scope does not have, so the
// lookup keyed on it found no producer and the argument had no children — the
// routes stayed at the root while the inline form `r.Mount("/api/v1",
// APIRoutes())` was prefixed. The variable's own assignment in the caller is the
// producer then. A trace that resolves keeps its answer, and a variable the
// trace leaves untouched gets no second lookup.
func TestArgProducerIDsVariableFromOwnAssignment(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{StringPool: pool}
	const pkg = "example.com/app"
	const routerType = "*example.com/app.Router"

	edge := &metadata.CallGraphEdge{
		Caller: metadata.Call{Meta: meta, Name: pool.Get("main"), Pkg: pool.Get(pkg), Position: -1, RecvType: -1, Scope: -1, SignatureStr: -1},
		Callee: metadata.Call{Meta: meta, Name: pool.Get("Mount"), Pkg: pool.Get(pkg), Position: -1, RecvType: pool.Get("*Router"), Scope: -1, SignatureStr: -1},
	}
	variable := func(name string) *LazyNode {
		a := metadata.NewCallArgument(meta)
		a.SetKind(metadata.KindIdent)
		a.SetName(name)
		a.SetType(routerType)
		a.SetPkg(pkg)
		return &LazyNode{edge: edge, arg: a, argType: ArgTypeVariable, isArgument: true}
	}

	const ownProducer = "example.com/app.APIRoutes@main.go:10:9"
	const tracedProducer = "example.com/app.Group@main.go:20:7"
	const crossProducer = "example.com/app/routes.APIRoutes@main.go:40:9"
	tree := &LazyTree{
		meta: meta,
		assignIndex: map[assignmentKey]string{
			{Name: "api", Pkg: pkg, Type: routerType, Container: "main"}:   ownProducer,
			{Name: "grp", Pkg: pkg, Type: routerType, Container: "main"}:   tracedProducer,
			{Name: "alias", Pkg: pkg, Type: routerType, Container: "main"}: "example.com/app.Other@main.go:30:1",
			{Name: "svc", Pkg: pkg, Type: routerType, Container: "main"}:   crossProducer,
		},
		traceCache: map[string][3]string{
			// Traced into the producing function: a name foreign to main.
			"api\x00main\x00" + pkg: {"m", pkg, "APIRoutes"},
			// Traced to another variable of main that has a producer.
			"alias\x00main\x00" + pkg: {"grp", pkg, "main"},
			// Traced into a factory in another package whose local has the
			// SAME name: the name alone would look like an untraced variable.
			"svc\x00main\x00" + pkg: {"svc", "example.com/app/routes", "APIRoutes"},
			// Not traced anywhere, and assigned from nothing.
			"loose\x00main\x00" + pkg: {"loose", pkg, "main"},
		},
	}

	cases := []struct {
		name string
		want []string
	}{
		{"api", []string{ownProducer}},      // the fallback
		{"alias", []string{tracedProducer}}, // the trace wins when it resolves
		{"svc", []string{crossProducer}},    // same name, foreign package: still the fallback
		{"loose", nil},                      // nothing to fall back to
	}
	for _, tc := range cases {
		n := variable(tc.name)
		n.tree = tree
		if got := n.argProducerIDs(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: producers = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestArgProducerKeyPromotedMethodMatchesNode covers issue #635: when a call
// argument's rendering disagrees with the edge at the same site, the producer
// key has to be the node's, or the callee's registrations bind to a key no node
// has and lose the prefix. The shape is the one #635 met — the edge carrying the
// receiver's type (Engine.Group) for a promoted method. Metadata no longer
// records that shape (#643 names the declaring type), so the edge is built by
// hand to keep the rule pinned.
func TestArgProducerKeyPromotedMethodMatchesNode(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{StringPool: pool}
	const pkg = "example.com/gin"

	groupCall := metadata.Call{
		Meta: meta, Name: pool.Get("Group"), Pkg: pool.Get(pkg), Position: pool.Get("6"),
		RecvType: pool.Get("*Engine"), Scope: -1, SignatureStr: -1,
	}
	// The argument as the metadata renders it: without the receiver type.
	declaring := metadata.NewCallArgument(meta)
	declaring.SetKind(metadata.KindIdent)
	declaring.SetName("Group")
	declaring.SetPkg(pkg)
	groupArg := metadata.CallArgument{
		Meta: meta, Kind: pool.Get(metadata.KindCall), Position: pool.Get("6"),
		Name: -1, Value: -1, Raw: -1, Pkg: -1, Type: -1, Fun: declaring,
	}
	caller := metadata.Call{Meta: meta, Name: pool.Get("main"), Pkg: pool.Get(pkg), Position: -1, RecvType: -1, Scope: -1, SignatureStr: -1}
	meta.CallGraph = []metadata.CallGraphEdge{{Caller: caller, Callee: groupCall}}
	meta.BuildCallGraphMaps()

	tree := &LazyTree{meta: meta}
	tree.buildRelations()

	node := strings.TrimPrefix(meta.CallGraph[0].Callee.ID(), "*")
	if groupArg.ID() == node {
		t.Fatalf("test shape lost: argument ID %q already equals the node key", groupArg.ID())
	}
	got, ok := tree.argProducerKey(groupArg, &meta.CallGraph[0], nil)
	if !ok || got != node {
		t.Errorf("producer key = %q (ok=%v), want the node key %q", got, ok, node)
	}
}

// TestLazyTreeArgProducerAmbiguousSite pins the honest fallback: one call site
// carrying edges with different callee keys (a generic-instantiation copy)
// must not be resolved by picking whichever edge came last. The argument's own
// ID is kept, and wins outright when it already matches one of the edges.
func TestLazyTreeArgProducerAmbiguousSite(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{StringPool: pool}
	pkg := pool.Get("example")
	call := func(name, position string, recv int) metadata.Call {
		return metadata.Call{
			Meta: meta, Name: pool.Get(name), Pkg: pkg, Position: pool.Get(position),
			RecvType: recv, Scope: -1, SignatureStr: -1,
		}
	}
	groupArg := metadata.CallArgument{
		Meta: meta, Kind: pool.Get(metadata.KindCall), Position: pool.Get("6"),
		Name: -1, Value: -1, Raw: -1, Pkg: -1, Type: -1,
		Fun: &metadata.CallArgument{
			Meta: meta, Kind: pool.Get(metadata.KindIdent), Name: pool.Get("Group"),
			Pkg: pkg, Value: -1, Raw: -1, Type: -1, Position: -1,
		},
	}
	own := groupArg.ID()

	build := func(recvs ...string) *LazyTree {
		meta.CallGraph = nil
		for _, r := range recvs {
			meta.CallGraph = append(meta.CallGraph, metadata.CallGraphEdge{
				Caller: call("main", "5", -1), Callee: call("Group", "6", pool.Get(r)),
			})
		}
		meta.BuildCallGraphMaps()
		tree := &LazyTree{meta: meta}
		tree.buildRelations()
		return tree
	}

	// Two edges, neither equal to the argument's own ID: no guess.
	tree := build("*example.A", "*example.B")
	if a, b := meta.CallGraph[0].Callee.ID(), meta.CallGraph[1].Callee.ID(); a == b || a == own || b == own {
		t.Fatalf("setup: want three distinct keys, got %q %q %q", a, b, own)
	}
	if got, _ := tree.argProducerKey(groupArg, &meta.CallGraph[0], nil); got != own {
		t.Errorf("ambiguous site resolved to %q, want the argument's own ID %q", got, own)
	}
}

// TestAppendArgProducersDescendsNestedCalls covers issue #734's variable form:
// `h := logMW(http.StripPrefix("/api", api))` stores api two calls in, and the
// step-through has to reach api's producer through both, or api's routes never
// hang under the node of h and the mount loses its prefix.
func TestAppendArgProducersDescendsNestedCalls(t *testing.T) {
	meta := exSweepMeta()
	call := func(name, pkg string, args ...*metadata.CallArgument) *metadata.CallArgument {
		fun := sweepIdent(meta, name)
		fun.SetPkg(pkg)
		c := metadata.NewCallArgument(meta)
		c.SetKind(metadata.KindCall)
		c.Fun = fun
		c.Args = args
		return c
	}
	scope := recvKey{pkg: "app", fn: "main"}
	byVar := map[recvKey][]string{
		{name: "api", pkg: "app", fn: "main"}:   {"net/http.NewServeMux@api"},
		{name: "other", pkg: "app", fn: "else"}: {"net/http.NewServeMux@other"},
	}
	held := func(k recvKey) []string { return byVar[k] }
	strip := call("StripPrefix", "net/http", sweepLit(meta, `"/api"`), sweepIdent(meta, "api"))
	got := appendArgProducers(nil, []*metadata.CallArgument{call("logMW", "app", strip), nil}, scope, held)
	want := []string{"app.logMW", "net/http.StripPrefix", "net/http.NewServeMux@api"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("producers = %v, want %v", got, want)
	}

	// A local of another function, a literal and an unnamed call add nothing.
	got = appendArgProducers([]string{"kept"}, []*metadata.CallArgument{
		sweepIdent(meta, "other"), sweepLit(meta, "1"), call("", ""),
	}, scope, held)
	if !reflect.DeepEqual(got, []string{"kept"}) {
		t.Errorf("producers = %v, want only the ids passed in", got)
	}
}

// TestWithArgProducersFollowsLocals covers the local form of issue #734:
// `stripped := http.StripPrefix("/api", api); h := logMW(stripped)` records
// stripped's producer under logMW and api's under StripPrefix, so the producers
// of h must be followed through both to reach api. A local wrapped through
// itself records a producer as its own argument; that must end, not loop.
func TestWithArgProducersFollowsLocals(t *testing.T) {
	tree := &LazyTree{producerArgs: map[string][]string{
		"app.logMW@6":            {"net/http.StripPrefix@5", "app.logMW@6"},
		"net/http.StripPrefix@5": {"net/http.NewServeMux@3"},
	}}
	got := tree.withArgProducers("app.logMW@6")
	want := []string{"app.logMW@6", "net/http.StripPrefix@5", "app.logMW@6", "net/http.NewServeMux@3"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("withArgProducers = %v, want %v (direct arguments as recorded, then the ones below them)", got, want)
	}
	if got := tree.withArgProducers("app.other@9"); !reflect.DeepEqual(got, []string{"app.other@9"}) {
		t.Errorf("withArgProducers without arguments = %v, want the producer alone", got)
	}
}

// TestExternalProducerEdge covers issue #895 at the tracker layer: a route's
// variable argument carries the producing call itself when that call is outside
// the analysed packages (so matchers see fiber's websocket.New), while an
// in-module producer — whose body already supplies the subtree — a variable
// outside a registration's arguments, and a link whose call belongs to an
// earlier write than the one it holds add nothing.
func TestExternalProducerEdge(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: pool,
		Packages:   map[string]*metadata.Package{"example.com/app": {}},
	}
	call := func(pkg, name, pos string) metadata.Call {
		return metadata.Call{
			Meta: meta, Name: pool.Get(name), Pkg: pool.Get(pkg), Position: pool.Get(pos),
			RecvType: -1, Scope: -1, SignatureStr: -1,
		}
	}
	edgeAt := func(pkg, name, pos string) *metadata.CallGraphEdge {
		return &metadata.CallGraphEdge{
			Caller:   call("example.com/app", "main", "1"),
			Callee:   call(pkg, name, pos),
			Position: pool.Get(pos),
		}
	}
	// write is an assignment whose value is a call or a conversion at pos.
	write := func(kind, pos string) *metadata.Assignment {
		v := metadata.NewCallArgument(meta)
		v.SetKind(kind)
		v.SetPosition(pos)
		return &metadata.Assignment{Value: *v}
	}
	extEdge := edgeAt("github.com/gofiber/contrib/websocket", "New", "11")
	ownEdge := edgeAt("example.com/app", "makeHandler", "13")
	// `h := http.TimeoutHandler(…)` at 15, then `h = http.HandlerFunc(two)` at
	// 16: the link holds the second write and the first write's call.
	staleEdge := edgeAt("net/http", "TimeoutHandler", "15")
	extKey := strings.TrimPrefix(extEdge.Callee.ID(), "*")
	ownKey := strings.TrimPrefix(ownEdge.Callee.ID(), "*")
	staleKey := strings.TrimPrefix(staleEdge.Callee.ID(), "*")
	bareKey := "github.com/gofiber/contrib/websocket.New@bare"

	routeArg := sweepIdent(meta, "wsHandler")
	otherArg := sweepIdent(meta, "db")
	tree := &LazyTree{
		meta:      meta,
		routeArgs: map[*metadata.CallArgument]bool{routeArg: true},
		producerLink: map[string]*metadata.AssignmentLink{
			extKey:   {Edge: extEdge, Assignment: write(metadata.KindCall, "11")},
			ownKey:   {Edge: ownEdge, Assignment: write(metadata.KindCall, "13")},
			staleKey: {Edge: staleEdge, Assignment: write(metadata.KindTypeConversion, "16")},
			bareKey:  {Edge: extEdge},
		},
	}

	onRoute := &LazyNode{tree: tree, arg: routeArg, isArgument: true}
	if got := onRoute.externalProducerEdge(extKey); got != extEdge {
		t.Errorf("external producer on route argument = %v, want %v", got, extEdge)
	}
	if got := onRoute.externalProducerEdge(ownKey); got != nil {
		t.Errorf("in-module producer on route argument = %v, want nil (its body is the subtree)", got)
	}
	if got := onRoute.externalProducerEdge("missing"); got != nil {
		t.Errorf("unknown producer = %v, want nil", got)
	}
	if got := onRoute.externalProducerEdge(staleKey); got != nil {
		t.Errorf("call of an earlier write = %v, want nil (the write the link holds is a conversion)", got)
	}
	if got := onRoute.externalProducerEdge(bareKey); got != nil {
		t.Errorf("link without a write = %v, want nil", got)
	}

	offRoute := &LazyNode{tree: tree, arg: otherArg, isArgument: true}
	if got := offRoute.externalProducerEdge(extKey); got != nil {
		t.Errorf("external producer outside route arguments = %v, want nil", got)
	}
	callNode := &LazyNode{tree: tree, arg: routeArg, isArgument: false}
	if got := callNode.externalProducerEdge(extKey); got != nil {
		t.Errorf("external producer on a call node = %v, want nil", got)
	}
}
