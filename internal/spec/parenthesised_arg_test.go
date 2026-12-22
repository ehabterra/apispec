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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// A parenthesised expression is the value inside it. Go's AST records the
// parentheses as their own node (metadata.KindParen), and before issue #884
// the spec layer looked at the outer kind: the argument renderer answered ""
// and the handler and path resolvers did not peel, so `e.POST(p, (h))` inside
// a plain function dropped the route entirely (a method worked only because
// wrapper detection already looked through parentheses).

func TestCallArgToStringParenthesisedArgument(t *testing.T) {
	meta := wireNameMeta()
	provider := NewContextProvider(meta)

	lit := func() *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(metadata.KindLiteral)
		a.SetValue(`"/items"`)
		return a
	}
	ident := func() *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(metadata.KindIdent)
		a.SetName("h")
		a.SetPkg("main")
		a.SetType("*main.Handler")
		return a
	}
	emptyParen := func() *metadata.CallArgument {
		p := metadata.NewCallArgument(meta)
		p.SetKind(metadata.KindParen)
		return p
	}

	for _, tc := range []struct {
		name string
		arg  *metadata.CallArgument
		want string
	}{
		{"literal in parentheses", parenOf(meta, lit()), "/items"},
		{"nested parentheses", parenOf(meta, parenOf(meta, parenOf(meta, lit()))), "/items"},
		{"ident in parentheses", parenOf(meta, ident()), provider.GetArgumentInfo(ident())},
		{"parenthesis with no operand", emptyParen(), ""},
		{"self-referential parenthesis terminates", func() *metadata.CallArgument {
			p := metadata.NewCallArgument(meta)
			p.SetKind(metadata.KindParen)
			p.X = p
			return p
		}(), ""},
		{"nil argument", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := provider.GetArgumentInfo(tc.arg); got != tc.want {
				t.Errorf("GetArgumentInfo = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHandlerArgValuePeelsParentheses(t *testing.T) {
	meta := wrapperMeta(t)
	paren := func(inner *metadata.CallArgument) *metadata.CallArgument {
		return parenOf(meta, inner)
	}
	emptyParen := func() *metadata.CallArgument {
		p := metadata.NewCallArgument(meta)
		p.SetKind(metadata.KindParen)
		return p
	}

	for _, tc := range []struct {
		name    string
		arg     *metadata.CallArgument
		want    string
		sameArg bool
	}{
		{"parenthesised ident", paren(wrapperIdent(meta, "getItem")), "getItem", false},
		{"nested parentheses", paren(paren(wrapperIdent(meta, "getItem"))), "getItem", false},
		{"conversion of a parenthesised ident", wrapperConversion(meta, paren(wrapperIdent(meta, "getItem"))), "getItem", false},
		{"parenthesised conversion", paren(wrapperConversion(meta, wrapperIdent(meta, "getItem"))), "getItem", false},
		{"parentheses around a nested conversion", paren(paren(wrapperConversion(meta, paren(wrapperIdent(meta, "getItem"))))), "getItem", false},
		{
			"parenthesised middleware call",
			paren(wrapperCall(meta, "withLogging", wrapperConversion(meta, wrapperIdent(meta, "getItem")))),
			"getItem", false,
		},
		{
			"middleware given a parenthesised conversion",
			wrapperCall(meta, "withTiming", paren(wrapperConversion(meta, paren(wrapperIdent(meta, "createItem"))))),
			"createItem", false,
		},
		{
			"middleware given a parenthesised wrapper call",
			wrapperCall(meta, "withTiming", paren(wrapperCall(meta, "withLogging", paren(wrapperIdent(meta, "getItem"))))),
			"getItem", false,
		},
		{"empty parenthesis stays as it is", emptyParen(), "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := handlerArgValue(tc.arg)
			if tc.sameArg {
				if got != tc.arg {
					t.Errorf("expected the argument to stay as it is, got %q (kind %v)", got.GetName(), got.GetKind())
				}
				return
			}
			if got == nil || got.GetName() != tc.want {
				t.Errorf("resolved to %v, want %q", got, tc.want)
			}
		})
	}
}

// TestHandlerArgValueParenthesesTerminate keeps the peel bounded: a deep
// nesting and a hand-built self-referential parenthesis must return, not spin.
func TestHandlerArgValueParenthesesTerminate(t *testing.T) {
	meta := wrapperMeta(t)
	deep := wrapperIdent(meta, "getItem")
	for i := 0; i < 32; i++ {
		deep = parenOf(meta, deep)
	}
	if got := handlerArgValue(deep); got == nil {
		t.Fatal("deeply nested parentheses returned nil")
	}

	cyclic := metadata.NewCallArgument(meta)
	cyclic.SetKind(metadata.KindParen)
	cyclic.X = cyclic
	if got := handlerArgValue(cyclic); got == nil {
		t.Fatal("cyclic parentheses returned nil")
	}
}

func TestPassedNameUnwrapsParentheses(t *testing.T) {
	meta := wrapperMeta(t)
	paren := func(inner *metadata.CallArgument) *metadata.CallArgument {
		return parenOf(meta, inner)
	}
	h := wrapperIdent(meta, "h")
	emptyParen := metadata.NewCallArgument(meta)
	emptyParen.SetKind(metadata.KindParen)
	lit := metadata.NewCallArgument(meta)
	lit.SetKind(metadata.KindLiteral)
	lit.SetValue(`"/x"`)

	for _, tc := range []struct {
		name string
		arg  *metadata.CallArgument
		want *metadata.CallArgument
	}{
		{"nil", nil, nil},
		{"plain ident", h, h},
		{"parenthesised ident", paren(h), h},
		{"nested parentheses", paren(paren(h)), h},
		{"conversion of a parenthesised ident", wrapperConversion(meta, paren(h)), h},
		{"parenthesised conversion", paren(wrapperConversion(meta, paren(h))), h},
		{"parenthesised literal", paren(lit), nil},
		{"empty parenthesis", emptyParen, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := passedName(tc.arg); got != tc.want {
				t.Errorf("passedName = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNamesParamUnwrapsParentheses(t *testing.T) {
	meta := wrapperMeta(t)
	h := wrapperIdent(meta, "h")
	if !namesParam(parenOf(meta, h), metadata.Call{}) {
		t.Error("a parenthesised ident must name the parameter")
	}
	if !namesParam(parenOf(meta, parenOf(meta, h)), metadata.Call{}) {
		t.Error("a doubly parenthesised ident must name the parameter")
	}
	lit := metadata.NewCallArgument(meta)
	lit.SetKind(metadata.KindLiteral)
	lit.SetValue(`"/x"`)
	if namesParam(parenOf(meta, lit), metadata.Call{}) {
		t.Error("a parenthesised literal names no parameter")
	}
	local := wrapperIdent(meta, "h")
	local.Local = true
	if namesParam(parenOf(meta, local), metadata.Call{}) {
		t.Error("a parenthesised local with no recorded write is not the parameter")
	}
}

// parenPathSrc declares a router interface so the path resolution can be
// observed without a framework's declarations.
const parenPathSrc = `package main

type H func()

type Engine interface {
	POST(p string, h H)
}

func h() {}

func callerParen(e Engine, p string, h H)    { e.POST(p, h) }
func bodyParen(e Engine, p string, h H)      { e.POST((p), h) }
func bothParen(e Engine, p string, h H)      { e.POST((p), ((h))) }
func concat(e Engine, a, b string, h H)      { e.POST(a+"/tail", h) }
func parenConcat(e Engine, a, b string, h H) { e.POST((a + b), h) }
func castPath(e Engine, p string, h H)       { e.POST(string(p), h) }
func parenCast(e Engine, p string, h H)      { e.POST((string(p)), h) }
func direct(e Engine, h H)                   { e.POST(("/direct"), h) }
func nested(e Engine, h H)                   { e.POST((("/nested")), h) }

func main() {
	var e Engine
	callerParen(e, ("/from-call"), h)
	bodyParen(e, "/from-body", h)
	bothParen(e, ("/from-both"), h)
	concat(e, "/a", "/b", h)
	parenConcat(e, "/x", "/y", h)
	castPath(e, "/cast", h)
	parenCast(e, "/paren-cast", h)
	direct(e, h)
	nested(e, h)
}
`

// TestResolvePathArgUnwrapsParentheses covers a parenthesised path argument,
// in the helper's body and at its call site, alone and inside a conversion or
// a concatenation (issue #884).
func TestResolvePathArgUnwrapsParentheses(t *testing.T) {
	meta := typedMeta(t, parenPathSrc)
	b := NewBasePatternMatcher(&APISpecConfig{}, NewContextProvider(meta))

	edge := func(caller, callee string) *metadata.CallGraphEdge {
		t.Helper()
		for i := range meta.CallGraph {
			e := &meta.CallGraph[i]
			if getString(meta, e.Caller.Name) == caller && getString(meta, e.Callee.Name) == callee {
				return e
			}
		}
		t.Fatalf("no %s -> %s edge", caller, callee)
		return nil
	}
	// A route node reached through the helper's call site: the binding lives
	// on its parent frame.
	fromCall := func(helper string) TrackerNodeInterface {
		return &fakeNode{
			edge:   edge(helper, "POST"),
			parent: &fakeNode{edge: edge("main", helper)},
		}
	}

	for _, tc := range []struct {
		name string
		arg  *metadata.CallArgument
		node TrackerNodeInterface
		want string
	}{
		{"path param with a parenthesised call-site literal", edge("callerParen", "POST").Args[0], fromCall("callerParen"), "/from-call"},
		{"parenthesised path param", edge("bodyParen", "POST").Args[0], fromCall("bodyParen"), "/from-body"},
		{"parenthesised path param and call-site literal", edge("bothParen", "POST").Args[0], fromCall("bothParen"), "/from-both"},
		{"concatenation", edge("concat", "POST").Args[0], fromCall("concat"), "/a/tail"},
		{"parenthesised concatenation", edge("parenConcat", "POST").Args[0], fromCall("parenConcat"), "/x/y"},
		{"conversion", edge("castPath", "POST").Args[0], fromCall("castPath"), "/cast"},
		{"parenthesised conversion", edge("parenCast", "POST").Args[0], fromCall("parenCast"), "/paren-cast"},
		{"parenthesised literal", edge("direct", "POST").Args[0], &fakeNode{edge: edge("direct", "POST")}, "/direct"},
		{"nested parenthesised literal", edge("nested", "POST").Args[0], &fakeNode{edge: edge("nested", "POST")}, "/nested"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, dyn := b.resolvePathArg(tc.arg, tc.node)
			if got != tc.want {
				t.Errorf("resolvePathArg = %q (dynamic %v), want %q", got, dyn, tc.want)
			}
			if len(dyn) != 0 {
				t.Errorf("resolvePathArg produced dynamic names %v, want none", dyn)
			}
		})
	}
}

// parenArgsSrc is a self-contained router: the methods are an interface, so
// they have no body, as an external framework's have none to the analysis.
const parenArgsSrc = `package main

type H func(*Ctx)

type Engine interface {
	POST(p string, h H)
	GET(p string, hs ...H)
}

type Ctx struct{}

func (c *Ctx) JSON(code int, v any) {}

type OK struct{ OK bool }

func create(c *Ctx) { c.JSON(201, OK{}) }
func mw(c *Ctx)     {}

type API struct{}

func (a *API) handle(c *Ctx) { c.JSON(200, OK{}) }

func produce() H {
	return func(c *Ctx) { c.JSON(200, OK{}) }
}

func wrap(h H) H {
	return func(c *Ctx) { h(c) }
}

func control(e Engine, p string, h H)     { e.POST(p, h) }
func paren(e Engine, p string, h H)       { e.POST(p, (h)) }
func nested(e Engine, p string, h H)      { e.POST(p, ((h))) }
func convInner(e Engine, p string, h H)   { e.POST(p, H((h))) }
func parenConv(e Engine, p string, h H)   { e.POST(p, (H(h))) }
func both(e Engine, p string, h H)        { e.POST(p, ((H)((h)))) }
func parenPath(e Engine, p string, h H)   { e.POST((p), h) }
func parenBoth(e Engine, p string, h H)   { e.POST((p), (h)) }
func callParen(e Engine, p string, h H)   { e.POST(p, h) }
func reg(e Engine, p string, h H)         { e.POST(p, (wrap(h))) }

func (a *API) Register(e Engine, p string, h H) { e.POST(p, (h)) }

func main() {
	var e Engine
	control(e, "/control", create)
	paren(e, "/paren", create)
	nested(e, "/nested", create)
	convInner(e, "/conv-inner", create)
	parenConv(e, "/paren-conv", create)
	both(e, "/both", create)
	parenPath(e, "/paren-path", create)
	parenBoth(e, "/paren-both", (create))
	callParen(e, ("/call-paren"), (create))
	reg(e, "/paren-wrap-param", create)

	a := &API{}
	a.Register(e, "/method", create)

	e.POST("/direct-paren", (create))
	e.POST(("/direct-path"), create)
	e.POST("/direct-conv", H((create)))
	e.POST("/direct-paren-conv", (H(create)))
	e.POST("/direct-nested", ((create)))

	closure := func(c *Ctx) { c.JSON(200, OK{}) }
	e.GET("/closure", (closure))

	api := &API{}
	e.GET("/selector", (api.handle))
	e.GET("/factory", (produce()))
	e.GET("/mw", (mw), (create))
	e.POST("/paren-wrap", (wrap(create)))
}
`

// TestParenthesisedArgumentsDocumented runs the extractor over a helper-shaped
// registration in every parenthesised form (issue #884): each route keeps its
// path, its concrete handler, and the handler's responses.
func TestParenthesisedArgumentsDocumented(t *testing.T) {
	cfg := &APISpecConfig{Framework: FrameworkConfig{
		RoutePatterns: []RoutePattern{{
			CallRegex:         `^(POST|GET)$`,
			MethodFromCall:    true,
			PathFromArg:       true,
			HandlerFromArg:    true,
			PathArgIndex:      0,
			HandlerArgIndex:   1,
			HandlerArgFromEnd: true,
		}},
		ResponsePatterns: []ResponsePattern{{
			CallRegex:      `^JSON$`,
			StatusArgIndex: 0,
			TypeArgIndex:   1,
			StatusFromArg:  true,
			TypeFromArg:    true,
		}},
	}}
	meta := typedMeta(t, parenArgsSrc)
	tree := NewLazyTree(meta, metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	},
		WithTerminalRouteMatcher(TerminalRouteMatcher(cfg, meta)),
		WithResponseCallMatcher(ResponseCallMatcher(cfg, meta)))

	routes := NewExtractor(tree, cfg).ExtractRoutes()
	byPath := map[string]*RouteInfo{}
	for _, r := range routes {
		if r.Method == "POST" || r.Method == "GET" {
			byPath[r.Path] = r
		}
	}

	for _, tc := range []struct {
		path    string
		method  string
		handler string
		status  string
	}{
		{"control", "POST", "create", "201"},
		{"paren", "POST", "create", "201"},
		{"nested", "POST", "create", "201"},
		{"conv-inner", "POST", "create", "201"},
		{"paren-conv", "POST", "create", "201"},
		{"both", "POST", "create", "201"},
		{"paren-path", "POST", "create", "201"},
		{"paren-both", "POST", "create", "201"},
		{"call-paren", "POST", "create", "201"},
		{"paren-wrap", "POST", "create", "201"},
		// A wrapper around a parameter names the wrapper, as the unparenthesised
		// `wrap(h)` does; the handler handed down is create, and its 201 is
		// reached only when the parenthesised call's argument is marked.
		{"paren-wrap-param", "POST", "wrap", "201"},
		{"method", "POST", "create", "201"},
		{"direct-paren", "POST", "create", "201"},
		{"direct-path", "POST", "create", "201"},
		{"direct-conv", "POST", "create", "201"},
		{"direct-paren-conv", "POST", "create", "201"},
		{"direct-nested", "POST", "create", "201"},
		{"closure", "GET", "closure", "200"},
		{"selector", "GET", "handle", "200"},
		{"factory", "GET", "produce", "200"},
		{"mw", "GET", "create", "201"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := byPath["/"+tc.path]
			if r == nil {
				paths := make([]string, 0, len(byPath))
				for p := range byPath {
					paths = append(paths, p)
				}
				t.Fatalf("route /%s missing; documented: %v", tc.path, paths)
			}
			if r.Method != tc.method {
				t.Errorf("method = %q, want %q", r.Method, tc.method)
			}
			if !strings.HasSuffix(r.Handler, tc.handler) {
				t.Errorf("handler = %q, want it to end in %q", r.Handler, tc.handler)
			}
			if len(r.Response) != 1 || r.Response[tc.status] == nil {
				t.Errorf("responses = %v, want the handler's %s alone", r.Response, tc.status)
			} else if body := r.Response[tc.status].BodyType; !strings.HasSuffix(body, "OK") {
				t.Errorf("response body type = %q, want the handler's OK", body)
			}
		})
	}
}

// parenReceiverSrc carries a router that builds groups, so the prefix a group
// carries can be observed through a parenthesised receiver.
const parenReceiverSrc = `package main

type R interface {
	Group(p string) R
	GET(p string, h func())
}

func h() {}

func main() {
	var r R
	g := r.Group("/v1")
	(g).GET("/a", h)
	(r.Group("/v2")).GET("/b", h)
}
`

// TestParenthesisedReceiverKeepsPrefix covers the receiver side of the same
// gap (issue #884): `(g).GET(…)` and `(r.Group("/v2")).GET(…)` are the bare
// receiver's calls, so each route keeps its group prefix.
func TestParenthesisedReceiverKeepsPrefix(t *testing.T) {
	cfg := &APISpecConfig{Framework: FrameworkConfig{
		RoutePatterns: []RoutePattern{{
			CallRegex:       `^GET$`,
			MethodFromCall:  true,
			PathFromArg:     true,
			HandlerFromArg:  true,
			PathArgIndex:    0,
			HandlerArgIndex: 1,
		}},
		MountPatterns: []MountPattern{{
			CallRegex:      `^Group$`,
			IsMount:        true,
			PathFromArg:    true,
			PathArgIndex:   0,
			RouterArgIndex: -1,
		}},
	}}
	meta := typedMeta(t, parenReceiverSrc)
	tree := NewLazyTree(meta, metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	},
		WithTerminalRouteMatcher(TerminalRouteMatcher(cfg, meta)),
		WithResponseCallMatcher(ResponseCallMatcher(cfg, meta)))

	got := map[string]bool{}
	for _, r := range NewExtractor(tree, cfg).ExtractRoutes() {
		got[joinPaths(r.MountPath, r.Path)] = true
	}
	for _, want := range []string{"/v1/a", "/v2/b"} {
		if !got[want] {
			t.Errorf("route %s missing; documented %v", want, got)
		}
	}
	if len(got) != 2 {
		t.Errorf("documented %v, want exactly /v1/a and /v2/b", got)
	}
}

// TestExtractMiddlewareUnwrapsParentheses covers parenthesised middleware
// arguments: `e.GET("/x", (mw), (h))` and a wrapping `(mw(h))` name the
// middleware inside the parentheses (issue #884).
func TestExtractMiddlewareUnwrapsParentheses(t *testing.T) {
	meta := wrapperMeta(t)
	lit := metadata.NewCallArgument(meta)
	lit.SetKind(metadata.KindLiteral)
	lit.SetValue(`"/x"`)
	handler := wrapperIdent(meta, "createItem")
	mw := wrapperIdent(meta, "withLogging")

	route := NewSecurityPatternMatcher(SecurityPattern{
		CallRegex:             `^GET$`,
		Scope:                 SecurityScopeRoute,
		MiddlewareArgIndex:    1,
		MiddlewareVariadic:    true,
		MiddlewareExcludeLast: true,
	}, &APISpecConfig{}, NewContextProvider(meta))
	refs := route.ExtractMiddlewareFromEdge(&metadata.CallGraphEdge{Args: []*metadata.CallArgument{
		lit, parenOf(meta, mw), parenOf(meta, handler),
	}})
	if len(refs) != 1 || refs[0].FunctionName != "withLogging" {
		t.Errorf("route middleware refs = %+v, want withLogging alone", refs)
	}

	wrapper := NewSecurityPatternMatcher(SecurityPattern{
		CallRegex:       `^Handle$`,
		Scope:           SecurityScopeWrapper,
		HandlerArgIndex: 1,
	}, &APISpecConfig{}, NewContextProvider(meta))
	wrapped := parenOf(meta, wrapperCall(meta, "withLogging", parenOf(meta, handler)))
	refs = wrapper.ExtractMiddlewareFromEdge(&metadata.CallGraphEdge{Args: []*metadata.CallArgument{lit, wrapped}})
	if len(refs) != 1 || refs[0].FunctionName != "withLogging" {
		t.Errorf("wrapper middleware refs = %+v, want withLogging alone", refs)
	}
}
