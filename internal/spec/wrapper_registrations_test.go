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
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

const (
	regApp = "example.com/app"
	regLib = "example.com/lib"
)

// registrarMeta builds the call graph of one router type, `app.*Srv`, whose
// methods take (p, h, m) and register on `lib.*Router`.
type registrarMeta struct {
	m *metadata.Metadata
}

func newRegistrarMeta() *registrarMeta {
	return &registrarMeta{m: &metadata.Metadata{StringPool: metadata.NewStringPool(), CurrentModulePath: regApp}}
}

func (r *registrarMeta) id(name string) *metadata.CallArgument {
	a := metadata.NewCallArgument(r.m)
	a.SetKind(metadata.KindIdent)
	a.SetName(name)
	return a
}

func (r *registrarMeta) lit(value string) *metadata.CallArgument {
	a := metadata.NewCallArgument(r.m)
	a.SetKind(metadata.KindLiteral)
	a.SetValue(value)
	return a
}

func (r *registrarMeta) plus(x, y *metadata.CallArgument) *metadata.CallArgument {
	a := metadata.NewCallArgument(r.m)
	a.SetKind(metadata.KindBinary)
	a.SetValue("+")
	a.X, a.Fun = x, y
	return a
}

func (r *registrarMeta) fn(name, pkg, recv string) metadata.Call {
	pool := r.m.StringPool
	c := metadata.Call{Meta: r.m, Name: pool.Get(name), Pkg: pool.Get(pkg), Position: -1, Scope: -1, SignatureStr: -1, RecvType: -1}
	if recv != "" {
		c.RecvType = pool.Get(recv)
	}
	return c
}

// lib is a call the Srv method caller makes on the framework's router.
func (r *registrarMeta) lib(caller, callee string, args ...*metadata.CallArgument) metadata.CallGraphEdge {
	return metadata.CallGraphEdge{Caller: r.fn(caller, regApp, "*Srv"), Callee: r.fn(callee, regLib, "*Router"), Args: args}
}

// own is a call the Srv method caller makes on another Srv method.
func (r *registrarMeta) own(caller, callee string, args ...*metadata.CallArgument) metadata.CallGraphEdge {
	return metadata.CallGraphEdge{Caller: r.fn(caller, regApp, "*Srv"), Callee: r.fn(callee, regApp, "*Srv"), Args: args}
}

// registrarConfig has one pattern per place a verb can be read from.
func registrarConfig() *APISpecConfig {
	const recv = `^example\.com/lib\.\*?Router$`
	route := func(p RoutePattern) RoutePattern {
		p.PathFromArg, p.HandlerFromArg, p.RecvTypeRegex = true, true, recv
		p.HandlerArgIndex = p.PathArgIndex + 1
		return p
	}
	return &APISpecConfig{Framework: FrameworkConfig{
		RoutePatterns: []RoutePattern{
			route(RoutePattern{CallRegex: `^(GET|POST|DELETE)$`, MethodFromCall: true}),
			route(RoutePattern{CallRegex: `^Method$`, MethodFromArg: true, PathArgIndex: 1}),
			route(RoutePattern{CallRegex: `^Any$`, MethodFromHandler: true, MethodArgIndex: -1}),
			route(RoutePattern{CallRegex: `^Pattern$`, MethodFromPath: true, MethodArgIndex: -1}),
			route(RoutePattern{CallRegex: `^Purge$`, Method: "delete"}),
			// gorilla/mux's shape: one registration, several links.
			route(RoutePattern{CallRegex: `^HandleFunc$`}),
			{CallRegex: `^Methods$`, MethodFromHandler: true, RecvTypeRegex: recv},
		},
		MountPatterns: []MountPattern{{CallRegex: `^Mount$`, IsMount: true, RecvTypeRegex: recv}},
	}}
}

// detect derives from the given calls, in the given order. Every method in them
// takes (p, h, m) and holds the assignments given for it.
func (r *registrarMeta) detect(edges []metadata.CallGraphEdge, assigns map[string]map[string][]metadata.Assignment) map[string]DetectedWrapper {
	pool := r.m.StringPool
	var methods []metadata.Method
	seen := map[string]bool{}
	for i := range edges {
		name := pool.GetString(edges[i].Caller.Name)
		if edges[i].Caller.RecvType < 0 || seen[name] {
			continue
		}
		seen[name] = true
		sig := metadata.NewCallArgument(r.m)
		sig.SetKind(metadata.KindFuncType)
		sig.Args = []*metadata.CallArgument{r.id("p"), r.id("h"), r.id("m")}
		methods = append(methods, metadata.Method{Name: pool.Get(name), Signature: *sig, AssignmentMap: assigns[name]})
	}
	r.m.Packages = map[string]*metadata.Package{regApp: {Files: map[string]*metadata.File{
		"srv.go": {Types: map[string]*metadata.Type{"Srv": {Name: pool.Get("Srv"), Methods: methods}}},
	}}}
	r.m.CallGraph = slices.Clone(edges)
	r.m.BuildCallGraphMaps()

	out := map[string]DetectedWrapper{}
	for _, w := range DetectRouterWrappers(r.m, registrarConfig()) {
		for _, name := range w.Methods {
			if w.Mount == nil {
				out[name] = w
			}
		}
	}
	return out
}

// TestDerivedVerb pins where a derived pattern's verb comes from: the
// registration it stands for, read the way that registration itself is, and
// the method's own name only where the registration states none (issue #850).
func TestDerivedVerb(t *testing.T) {
	r := newRegistrarMeta()
	p, h, m := r.id("p"), r.id("h"), r.id("m")

	tests := []struct {
		name string
		// method is the wrapper's name; "add" names no verb.
		method  string
		edge    func(method string) metadata.CallGraphEdge
		assigns map[string][]metadata.Assignment

		want     RoutePattern // verb roles only
		complete bool
	}{
		{
			name: "the call is named for it", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "DELETE", p, h) },
			want: RoutePattern{Method: "DELETE"}, complete: true,
		},
		{
			name: "a literal argument", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Method", r.lit(`"PUT"`), p, h) },
			want: RoutePattern{Method: "PUT"}, complete: true,
		},
		{
			name: "fixed by the pattern", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Purge", p, h) },
			want: RoutePattern{Method: "DELETE"}, complete: true,
		},
		{
			name: "written in front of the path", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Pattern", r.plus(r.lit(`"GET "`), p), h) },
			want: RoutePattern{Method: "GET"}, complete: true,
		},
		{
			name: "written in front of it through a local", method: "add",
			edge:    func(w string) metadata.CallGraphEdge { return r.lib(w, "Pattern", r.id("full"), h) },
			assigns: map[string][]metadata.Assignment{"full": {{Value: *r.plus(r.lit(`"GET "`), p)}}},
			want:    RoutePattern{Method: "GET"}, complete: true,
		},
		{
			name: "one of two texts", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Pattern", r.id("full"), h) },
			assigns: map[string][]metadata.Assignment{"full": {
				{Value: *r.plus(r.lit(`"GET "`), p)}, {Value: *r.plus(r.lit(`"POST "`), p)},
			}},
		},
		{
			// Assigned once, but the path may also arrive as the caller wrote it.
			name: "a text put in front on some path", method: "add",
			edge:    func(w string) metadata.CallGraphEdge { return r.lib(w, "Pattern", p, h) },
			assigns: map[string][]metadata.Assignment{"p": {{Value: *r.plus(r.lit(`"GET "`), p)}}},
		},
		{
			name: "left to the caller's path", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Pattern", p, h) },
			want: RoutePattern{MethodFromPath: true}, complete: true,
		},
		{
			name: "forwarded", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Method", m, p, h) },
			want: RoutePattern{MethodFromArg: true, MethodArgIndex: 2}, complete: true,
		},
		{
			// `Method(verbFor(p), p, h)`: the caller names a path, not a verb.
			name: "computed from the path", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Method", r.plus(p, p), p, h) },
		},
		{
			name: "chosen at run time", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Method", r.id("v"), p, h) },
		},
		{
			name: "several at once", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Method", r.lit(`"GET,POST"`), p, h) },
		},
		{
			name: "one no operation holds", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Method", r.lit(`"PROPFIND"`), p, h) },
		},
		{
			name: "none, so every verb", method: "add",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Any", p, h) }, complete: true,
		},
		{
			name: "the method is named for the same verb", method: "Delete",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "DELETE", p, h) },
			want: RoutePattern{MethodFromCall: true}, complete: true,
		},
		{
			name: "the method is named for another verb", method: "Get",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "POST", p, h) },
			want: RoutePattern{Method: "POST"}, complete: true,
		},
		{
			// The mapping a call's name is read by has no TRACE.
			name: "the method is named for a verb no name is read as", method: "Trace",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Pattern", r.plus(r.lit(`"TRACE "`), p), h) },
			want: RoutePattern{Method: "TRACE"}, complete: true,
		},
		{
			name: "only the method's name states one", method: "Get",
			edge: func(w string) metadata.CallGraphEdge { return r.lib(w, "Any", p, h) },
			want: RoutePattern{MethodFromCall: true}, complete: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := r.detect([]metadata.CallGraphEdge{tt.edge(tt.method)},
				map[string]map[string][]metadata.Assignment{tt.method: tt.assigns})[tt.method]
			if !ok {
				t.Fatal("nothing derived")
			}
			if got.Complete != tt.complete {
				t.Fatalf("Complete = %v, want %v (%+v)", got.Complete, tt.complete, got.Pattern)
			}
			if !tt.complete {
				return
			}
			verb := RoutePattern{
				Method: got.Pattern.Method, MethodFromCall: got.Pattern.MethodFromCall,
				MethodFromArg: got.Pattern.MethodFromArg, MethodArgIndex: got.Pattern.MethodArgIndex,
				MethodFromPath: got.Pattern.MethodFromPath,
			}
			if !reflect.DeepEqual(verb, tt.want) {
				t.Errorf("verb roles = %+v, want %+v", verb, tt.want)
			}
		})
	}
}

// TestSeveralRegistrations pins that a method is applied as a pattern only when
// everything it registers is one route, whichever order the call graph lists
// its calls in (issue #850). Every case runs in both orders.
func TestSeveralRegistrations(t *testing.T) {
	r := newRegistrarMeta()
	p, h, m := r.id("p"), r.id("h"), r.id("m")
	sub := func() *metadata.CallArgument { return r.plus(p, r.lit(`"/sub"`)) }

	plain := func(name string, e metadata.CallGraphEdge) metadata.CallGraphEdge {
		e.Caller = r.fn(name, regApp, "")
		return e
	}
	inClosure := func(method string, e metadata.CallGraphEdge) metadata.CallGraphEdge {
		parent := e.Caller
		e.Caller = r.fn("FuncLit:srv.go:9:2", regApp, "")
		parent.Name = r.m.StringPool.Get(method)
		e.ParentFunction = &parent
		return e
	}
	chained := func(head, link metadata.CallGraphEdge) []metadata.CallGraphEdge {
		link.ChainParent = &head
		return []metadata.CallGraphEdge{head, link}
	}

	tests := []struct {
		name  string
		edges []metadata.CallGraphEdge
		// verbs maps each applied method to its verb; a method left out must
		// not be applied.
		verbs map[string]string
	}{
		{
			name:  "a second path",
			edges: []metadata.CallGraphEdge{r.lib("add", "GET", p, h), r.lib("add", "GET", sub(), r.id("get"))},
		},
		{
			name:  "two verbs on one path",
			edges: []metadata.CallGraphEdge{r.lib("add", "GET", p, h), r.lib("add", "DELETE", p, h)},
		},
		{
			name:  "two handlers on one path",
			edges: []metadata.CallGraphEdge{r.lib("add", "GET", p, h), r.lib("add", "GET", p, m)},
		},
		{
			name:  "one route on both branches",
			edges: []metadata.CallGraphEdge{r.lib("add", "GET", p, h), r.lib("add", "Method", r.lit(`"GET"`), p, h)},
			verbs: map[string]string{"add": "GET"},
		},
		{
			// A registrar splitting a list of verbs: the element is unreadable
			// and the caller's argument is not.
			name:  "an unreadable verb beside the caller's",
			edges: []metadata.CallGraphEdge{r.lib("add", "Method", r.id("v"), p, h), r.lib("add", "Method", m, p, h)},
			verbs: map[string]string{"add": "arg"},
		},
		{
			// The second route is found through another wrapper, and the method
			// calling add must not inherit half of it.
			name: "a second route through a wrapper",
			edges: []metadata.CallGraphEdge{
				r.lib("add", "GET", p, h), r.own("add", "one", sub(), r.id("get")),
				r.lib("one", "GET", p, h), r.own("outer", "add", p, h),
			},
			verbs: map[string]string{"one": "GET"},
		},
		{
			name: "a second route through a plain function",
			edges: []metadata.CallGraphEdge{
				r.lib("add", "GET", p, h),
				{Caller: r.fn("add", regApp, "*Srv"), Callee: r.fn("health", regApp, "")},
				plain("health", r.lib("", "GET", r.lit(`"/health"`), r.id("ok"))),
			},
		},
		{
			name: "a call that registers nothing",
			edges: []metadata.CallGraphEdge{
				r.lib("add", "GET", p, h),
				{Caller: r.fn("add", regApp, "*Srv"), Callee: r.fn("log", regApp, "")},
				{Caller: r.fn("log", regApp, ""), Callee: r.fn("Println", "fmt", "")},
			},
			verbs: map[string]string{"add": "GET"},
		},
		{
			name:  "a route inside a closure",
			edges: []metadata.CallGraphEdge{r.lib("add", "GET", p, h), inClosure("add", r.lib("add", "GET", r.lit(`"/leaf"`), r.id("get")))},
		},
		{
			name:  "a mount beside the route",
			edges: []metadata.CallGraphEdge{r.lib("add", "GET", p, h), r.lib("add", "Mount", sub(), r.id("router"))},
		},
		{
			name: "wrappers of a wrapper",
			edges: []metadata.CallGraphEdge{
				r.own("w5", "w4", p, h), r.own("w4", "w3", p, h), r.own("w3", "w2", p, h),
				r.own("w2", "w1", p, h), r.lib("w1", "DELETE", p, h),
			},
			verbs: map[string]string{"w1": "DELETE", "w2": "DELETE", "w3": "DELETE", "w4": "DELETE", "w5": "DELETE"},
		},
		{
			name:  "a method handing its route to itself",
			edges: []metadata.CallGraphEdge{r.lib("add", "GET", p, h), r.own("add", "add", p, h)},
			verbs: map[string]string{"add": "GET"},
		},
		{
			name:  "a method registering more through itself",
			edges: []metadata.CallGraphEdge{r.lib("add", "GET", p, h), r.own("add", "add", sub(), h)},
		},
		{
			name: "methods calling each other",
			edges: []metadata.CallGraphEdge{
				r.lib("a", "GET", p, h), r.own("a", "b", p, h),
				r.lib("b", "GET", p, h), r.own("b", "a", p, h),
				r.own("c", "a", p, h),
			},
		},
		{
			name:  "one registration spread over a chain",
			edges: chained(r.lib("add", "HandleFunc", p, h), r.lib("add", "Methods", r.lit(`"DELETE"`))),
			verbs: map[string]string{"add": "DELETE"},
		},
		{
			name:  "a chain naming several verbs",
			edges: chained(r.lib("add", "HandleFunc", p, h), r.lib("add", "Methods", r.lit(`"DELETE"`), r.lit(`"PUT"`))),
		},
		{
			name:  "a chain of two registrations",
			edges: chained(r.lib("add", "GET", p, h), r.lib("add", "POST", p, h)),
		},
	}
	for _, tt := range tests {
		for _, order := range []string{"as written", "reversed"} {
			t.Run(tt.name+"/"+order, func(t *testing.T) {
				edges := slices.Clone(tt.edges)
				if order == "reversed" {
					slices.Reverse(edges)
				}
				got := map[string]string{}
				for name, w := range r.detect(edges, nil) {
					switch {
					case !w.Complete:
					case w.Pattern.MethodFromArg:
						got[name] = "arg"
					default:
						got[name] = w.Pattern.Method
					}
				}
				want := tt.verbs
				if want == nil {
					want = map[string]string{}
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("applied = %v, want %v", got, want)
				}
			})
		}
	}
}

// TestGroupWrappersKeepsVerbsApart: methods that share a key share a pattern, so
// every role that can differ has to be in it. A fixed GET merged with a fixed
// DELETE would document both under whichever came first.
func TestGroupWrappersKeepsVerbsApart(t *testing.T) {
	base := RoutePattern{PathFromArg: true, HandlerFromArg: true, HandlerArgIndex: 1}
	get, del, fromPath := base, base, base
	get.Method, del.Method, fromPath.MethodFromPath = "GET", "DELETE", true

	keys := map[string]bool{}
	found := map[string]DetectedWrapper{}
	for name, p := range map[string]RoutePattern{"none": base, "fetch": get, "read": get, "drop": del, "handle": fromPath} {
		keys[rolesKey(p)] = true
		found["app.Srv."+name] = DetectedWrapper{RecvType: "app.*Srv", Methods: []string{name}, Pattern: p, Complete: true}
	}
	if len(keys) != 4 {
		t.Errorf("%d keys for four different verb roles", len(keys))
	}
	verbs := map[string]string{}
	for _, w := range groupWrappers(found) {
		verbs[w.Pattern.CallRegex] = w.Pattern.Method
	}
	want := map[string]string{"^(fetch|read)$": "GET", "^(drop)$": "DELETE", "^(none)$": "", "^(handle)$": ""}
	if !reflect.DeepEqual(verbs, want) {
		t.Errorf("grouped %v, want %v", verbs, want)
	}
}
