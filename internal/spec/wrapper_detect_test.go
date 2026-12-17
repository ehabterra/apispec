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
	"regexp"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// TestInnerVerbArgIndex pins which argument a pattern reads its verb from.
//
// MethodArgIndex cannot be read on its own: it defaults to 0, so for a pattern
// whose verb comes from the CALL name (chi's `r.Get(path, h)`) index 0 is the
// PATH. Reading it as the verb would derive a wrapper whose verb is its path
// parameter — every route registered through it would be documented under the
// wrong method (issue #235).
func TestInnerVerbArgIndex(t *testing.T) {
	tests := []struct {
		name    string
		pattern RoutePattern
		want    int
	}{
		{
			name:    "the verb is stated to be an argument",
			pattern: RoutePattern{MethodFromArg: true, MethodArgIndex: 1},
			want:    1,
		},
		{
			// chi's Method(verb, path, handler): no verb hint, but index 0 is
			// neither the path nor the handler, so it is the verb.
			name:    "an index that is neither path nor handler",
			pattern: RoutePattern{MethodArgIndex: 0, PathFromArg: true, PathArgIndex: 1, HandlerFromArg: true, HandlerArgIndex: 2},
			want:    0,
		},
		{
			// chi's Get(path, handler): the verb is the call name, and index 0 is
			// the path.
			name:    "the verb comes from the call name",
			pattern: RoutePattern{MethodFromCall: true, PathFromArg: true, PathArgIndex: 0, HandlerFromArg: true, HandlerArgIndex: 1},
			want:    -1,
		},
		{
			name:    "the default index collides with the path",
			pattern: RoutePattern{PathFromArg: true, PathArgIndex: 0, HandlerFromArg: true, HandlerArgIndex: 1},
			want:    -1,
		},
		{
			name:    "the verb comes from the path itself",
			pattern: RoutePattern{MethodFromPath: true, PathFromArg: true, PathArgIndex: 0},
			want:    -1,
		},
		{
			name:    "the verb comes from the handler name",
			pattern: RoutePattern{MethodFromHandler: true, HandlerFromArg: true, HandlerArgIndex: 1},
			want:    -1,
		},
		{
			// mux's `.Methods("GET")`: no handler to read a name from, so the
			// argument is what the pattern reads.
			name:    "a handler-name pattern without a handler",
			pattern: RoutePattern{MethodFromHandler: true},
			want:    0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := innerVerbArgIndex(tc.pattern); got != tc.want {
				t.Errorf("innerVerbArgIndex = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestRecvTypeRegexFor pins the receiver constraint a derived pattern carries: it
// has to match the receiver as metadata renders it, `pkg.*Router`, and it must be
// escaped — an unescaped module path would read its dots as wildcards and match
// unrelated packages.
func TestRecvTypeRegexFor(t *testing.T) {
	w := &wrapperMethod{pkg: "code.gitea.io/gitea/modules/web", recvType: "*Router", name: "Get"}
	re := regexp.MustCompile(recvTypeRegexFor(w))

	for _, match := range []string{
		"code.gitea.io/gitea/modules/web.*Router",
		"code.gitea.io/gitea/modules/web.Router",
	} {
		if !re.MatchString(match) {
			t.Errorf("%q should match its own type", match)
		}
	}
	for _, differ := range []string{
		"code.gitea.io/gitea/modules/web.Combo",
		"codexgitea.io/gitea/modules/web.Router", // a dot read as a wildcard
		"other/web.Router",
	} {
		if re.MatchString(differ) {
			t.Errorf("%q matched a pattern derived for a different type", differ)
		}
	}
}

// TestIdentsIn covers the expression walk the derivation rests on: it has to see
// the parameter inside the shapes a wrapper forwards through, without
// interpreting any of them.
func TestIdentsIn(t *testing.T) {
	m := wireNameMeta()
	ident := func(name string) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindIdent)
		a.SetName(name)
		return a
	}

	// r.getPattern(pattern) — the parameter is inside a call.
	call := metadata.NewCallArgument(m)
	call.SetKind(metadata.KindCall)
	fun := metadata.NewCallArgument(m)
	fun.SetKind(metadata.KindSelector)
	fun.X = ident("r")
	fun.Sel = ident("getPattern")
	call.Fun = fun
	call.Args = []*metadata.CallArgument{ident("pattern")}

	got := identsIn(call, wrapperExprDepth)
	if !contains(got, "pattern") {
		t.Errorf("identsIn(%v) missed the parameter inside the call", got)
	}

	// Depth is bounded, and nothing panics on an empty argument.
	if got := identsIn(call, 0); len(got) != 0 {
		t.Errorf("depth 0 returned %v, want nothing", got)
	}
	if got := identsIn(nil, wrapperExprDepth); got != nil {
		t.Errorf("nil argument returned %v", got)
	}
}

// TestGroupWrappersKeepsChainsApart: a method that takes one handler and one
// that takes a chain in the same place read a longer call differently. Sharing
// the first one's pattern documented `r.POST("/x", auth, create)` as auth.
func TestGroupWrappersKeepsChainsApart(t *testing.T) {
	single := RoutePattern{PathFromArg: true, HandlerFromArg: true, HandlerArgIndex: 1, MethodFromCall: true}
	chain := single
	chain.HandlerArgFromEnd = true

	found := map[string]DetectedWrapper{}
	for name, p := range map[string]RoutePattern{"DELETE": single, "GET": single, "POST": chain, "PUT": chain} {
		found["app.*Router."+name] = DetectedWrapper{RecvType: "app.*Router", Methods: []string{name}, Pattern: p, Complete: true}
	}
	fromEnd := map[string]bool{}
	for _, w := range groupWrappers(found) {
		fromEnd[w.Pattern.CallRegex] = w.Pattern.HandlerArgFromEnd
	}
	if want := map[string]bool{"^(DELETE|GET)$": false, "^(POST|PUT)$": true}; !reflect.DeepEqual(fromEnd, want) {
		t.Errorf("handler read from the end = %v, want %v", fromEnd, want)
	}
}

// TestGroupWrappersMergesMethods pins the grouping: a router's verb methods share
// one derived pattern rather than producing one line each, and the result is
// ordered — derived patterns reach the config, and config order reaches the
// output.
func TestGroupWrappersMergesMethods(t *testing.T) {
	roles := RoutePattern{PathFromArg: true, PathArgIndex: 0, HandlerFromArg: true, HandlerArgIndex: 1, MethodFromCall: true}
	other := RoutePattern{PathFromArg: true, PathArgIndex: 1, HandlerFromArg: true, HandlerArgIndex: 2, MethodFromArg: true}

	found := map[string]DetectedWrapper{
		"app.*Router.Get":     {RecvType: "app.*Router", Methods: []string{"Get"}, Pattern: roles, Complete: true},
		"app.*Router.Post":    {RecvType: "app.*Router", Methods: []string{"Post"}, Pattern: roles, Complete: true},
		"app.*Router.Methods": {RecvType: "app.*Router", Methods: []string{"Methods"}, Pattern: other, Complete: true},
	}

	got := groupWrappers(found)
	if len(got) != 2 {
		t.Fatalf("grouped into %d patterns, want 2 (the verb methods share roles)", len(got))
	}
	var verbs, registrar DetectedWrapper
	for _, w := range got {
		if w.Pattern.MethodFromCall {
			verbs = w
		} else {
			registrar = w
		}
	}
	if want := []string{"Get", "Post"}; !reflect.DeepEqual(verbs.Methods, want) {
		t.Errorf("verb methods = %v, want %v (sorted, merged)", verbs.Methods, want)
	}
	if verbs.Pattern.CallRegex != "^(Get|Post)$" {
		t.Errorf("call regex = %q, want ^(Get|Post)$", verbs.Pattern.CallRegex)
	}
	if registrar.Pattern.CallRegex != "^(Methods)$" {
		t.Errorf("registrar regex = %q, want ^(Methods)$", registrar.Pattern.CallRegex)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// wrapperGraph builds one in-module router type whose method forwards its own
// parameters into a framework registration — the shape the whole derivation turns
// on — plus the two shapes that must NOT be derived.
func wrapperGraph(t *testing.T) *metadata.Metadata {
	t.Helper()
	pool := metadata.NewStringPool()
	m := &metadata.Metadata{StringPool: pool, CurrentModulePath: "example.com/app"}

	ident := func(name, typ string) metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindIdent)
		a.SetName(name)
		if typ != "" {
			a.SetType(typ)
		}
		return *a
	}
	arg := func(name string) *metadata.CallArgument {
		a := ident(name, "")
		return &a
	}
	literal := func(value string) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindLiteral)
		a.SetValue(value)
		return a
	}
	sig := func(params ...metadata.CallArgument) metadata.CallArgument {
		s := metadata.NewCallArgument(m)
		s.SetKind(metadata.KindFuncType)
		for i := range params {
			s.Args = append(s.Args, &params[i])
		}
		return *s
	}
	call := func(name, pkg, recv string) metadata.Call {
		c := metadata.Call{Meta: m, Name: pool.Get(name), Pkg: pool.Get(pkg), Position: -1, Scope: -1, SignatureStr: -1, RecvType: -1}
		if recv != "" {
			c.RecvType = pool.Get(recv)
		}
		return c
	}

	m.Packages = map[string]*metadata.Package{
		"example.com/app": {Files: map[string]*metadata.File{
			"router.go": {Types: map[string]*metadata.Type{
				"Router": {Name: pool.Get("Router"), Methods: []metadata.Method{
					{Name: pool.Get("Get"), Signature: sig(ident("pattern", "string"), ident("h", ""))},
					{Name: pool.Get("Health"), Signature: sig()},
				}},
			}},
		}},
	}

	m.CallGraph = []metadata.CallGraphEdge{
		// The wrapper: both roles are its own parameters.
		{
			Caller: call("Get", "example.com/app", "*Router"),
			Callee: call("HandleFunc", "net/http", "*ServeMux"),
			Args:   []*metadata.CallArgument{arg("pattern"), arg("h")},
		},
		// A method that registers ONE route with literals: a registrar, not a way
		// of registering, so deriving a pattern from it would invent routes.
		{
			Caller: call("Health", "example.com/app", "*Router"),
			Callee: call("HandleFunc", "net/http", "*ServeMux"),
			Args:   []*metadata.CallArgument{literal(`"/health"`), arg("healthHandler")},
		},
		// A plain function: there is no type to scope a pattern to.
		{
			Caller: call("registerCRUD", "example.com/app", ""),
			Callee: call("HandleFunc", "net/http", "*ServeMux"),
			Args:   []*metadata.CallArgument{arg("base"), arg("h")},
		},
		// A dependency's method: describing it would not document this project.
		{
			Caller: call("Route", "github.com/vendor/kit", "*Kit"),
			Callee: call("HandleFunc", "net/http", "*ServeMux"),
			Args:   []*metadata.CallArgument{arg("pattern"), arg("h")},
		},
	}
	m.BuildCallGraphMaps()
	return m
}

// TestDetectRouterWrappers pins what is and is not a wrapper.
//
// The rule is one fact — a method of an in-module type that FORWARDS ITS OWN
// PARAMETERS into a framework registration — and each of the three rejected
// shapes here would, if accepted, invent routes rather than find them (issue
// #235).
func TestDetectRouterWrappers(t *testing.T) {
	meta := wrapperGraph(t)
	cfg := &APISpecConfig{Framework: FrameworkConfig{RoutePatterns: []RoutePattern{{
		CallRegex:       `^HandleFunc$`,
		RecvTypeRegex:   `^net/http\.\*?ServeMux$`,
		PathFromArg:     true,
		PathArgIndex:    0,
		HandlerFromArg:  true,
		HandlerArgIndex: 1,
	}}}}

	got := DetectRouterWrappers(meta, cfg)

	var applied []DetectedWrapper
	for _, w := range got {
		if w.Complete {
			applied = append(applied, w)
		}
	}
	if len(applied) != 1 {
		t.Fatalf("derived %d applicable wrappers, want 1: %+v", len(applied), got)
	}

	w := applied[0]
	if w.RecvType != "example.com/app.*Router" || !reflect.DeepEqual(w.Methods, []string{"Get"}) {
		t.Errorf("derived %s %v, want example.com/app.*Router [Get]", w.RecvType, w.Methods)
	}
	if !w.Pattern.PathFromArg || w.Pattern.PathArgIndex != 0 {
		t.Errorf("path role = (%v, %d), want the first parameter", w.Pattern.PathFromArg, w.Pattern.PathArgIndex)
	}
	if !w.Pattern.HandlerFromArg || w.Pattern.HandlerArgIndex != 1 {
		t.Errorf("handler role = (%v, %d), want the second parameter", w.Pattern.HandlerFromArg, w.Pattern.HandlerArgIndex)
	}
	// The method is named for its verb, so the verb is fixed by the call.
	if !w.Pattern.MethodFromCall {
		t.Error("a method named Get should take its verb from the call name")
	}

	// Nothing was derived for the rejected shapes.
	for _, w := range got {
		if w.Complete && (contains(w.Methods, "Health") || contains(w.Methods, "registerCRUD") || contains(w.Methods, "Route")) {
			t.Errorf("%s %v was derived; it registers a route rather than describing how to register", w.RecvType, w.Methods)
		}
	}

	// Guards.
	if got := DetectRouterWrappers(nil, cfg); got != nil {
		t.Errorf("nil metadata derived %v", got)
	}
	if got := DetectRouterWrappers(meta, &APISpecConfig{}); got != nil {
		t.Errorf("a config with no patterns derived %v", got)
	}
}

// TestSplitFQRecv covers the receiver split, whose failure mode would be a
// pattern scoped to the wrong package.
func TestSplitFQRecv(t *testing.T) {
	pkg, recv, ok := splitFQRecv("code.gitea.io/gitea/modules/web.*Router")
	if !ok || pkg != "code.gitea.io/gitea/modules/web" || recv != "*Router" {
		t.Errorf("splitFQRecv = (%q, %q, %v)", pkg, recv, ok)
	}
	for _, bad := range []string{"", "noDot", "trailing."} {
		if _, _, ok := splitFQRecv(bad); ok {
			t.Errorf("%q split into a package and receiver", bad)
		}
	}
}

// TestDetectValueWrappers covers the read/write twins of a router wrapper: the
// project's own context, through which handlers answer, decode and read
// parameters. A house router is rarely alone, and gitea documented 856 routes
// with zero components until these were derived (issue #235).
func TestDetectValueWrappers(t *testing.T) {
	pool := metadata.NewStringPool()
	m := &metadata.Metadata{StringPool: pool, CurrentModulePath: "example.com/app"}

	ident := func(name, typ string) metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindIdent)
		a.SetName(name)
		if typ != "" {
			a.SetType(typ)
		}
		return *a
	}
	arg := func(name string) *metadata.CallArgument { a := ident(name, ""); return &a }
	sig := func(params ...metadata.CallArgument) metadata.CallArgument {
		s := metadata.NewCallArgument(m)
		s.SetKind(metadata.KindFuncType)
		for i := range params {
			s.Args = append(s.Args, &params[i])
		}
		return *s
	}
	call := func(name, pkg, recv string) metadata.Call {
		c := metadata.Call{Meta: m, Name: pool.Get(name), Pkg: pool.Get(pkg), Position: -1, Scope: -1, SignatureStr: -1, RecvType: -1}
		if recv != "" {
			c.RecvType = pool.Get(recv)
		}
		return c
	}

	m.Packages = map[string]*metadata.Package{
		"example.com/app": {Files: map[string]*metadata.File{
			"ctx.go": {Types: map[string]*metadata.Type{
				"Ctx": {Name: pool.Get("Ctx"), Methods: []metadata.Method{
					{Name: pool.Get("JSON"), Signature: sig(ident("status", "int"), ident("body", "any"))},
					{Name: pool.Get("Bind"), Signature: sig(ident("dst", "any"))},
					{Name: pool.Get("Query"), Signature: sig(ident("name", "string"))},
				}},
			}},
		}},
	}
	m.CallGraph = []metadata.CallGraphEdge{
		// One responder, two roles: the status through one call, the body through
		// another. Both have to end up on the same derived pattern.
		{Caller: call("JSON", "example.com/app", "*Ctx"), Callee: call("WriteHeader", "net/http", "ResponseWriter"), Args: []*metadata.CallArgument{arg("status")}},
		{Caller: call("JSON", "example.com/app", "*Ctx"), Callee: call("Encode", "encoding/json", "*Encoder"), Args: []*metadata.CallArgument{arg("body")}},
		{Caller: call("Bind", "example.com/app", "*Ctx"), Callee: call("Decode", "encoding/json", "*Decoder"), Args: []*metadata.CallArgument{arg("dst")}},
		{Caller: call("Query", "example.com/app", "*Ctx"), Callee: call("Get", "net/url", "Values"), Args: []*metadata.CallArgument{arg("name")}},
	}
	m.BuildCallGraphMaps()

	cfg := &APISpecConfig{Framework: FrameworkConfig{
		ResponsePatterns: []ResponsePattern{
			{CallRegex: `^WriteHeader$`, StatusFromArg: true, StatusArgIndex: 0, TypeArgIndex: -1},
			{CallRegex: `^Encode$`, TypeFromArg: true, TypeArgIndex: 0},
		},
		RequestBodyPatterns: []RequestBodyPattern{{CallRegex: `^Decode$`, TypeFromArg: true, TypeArgIndex: 0, Deref: true}},
		ParamPatterns:       []ParamPattern{{CallRegex: `^Get$`, RecvType: "net/url.Values", ParamIn: "query", ParamArgIndex: 0}},
	}}

	byMethod := map[string]DetectedWrapper{}
	for _, w := range DetectRouterWrappers(m, cfg) {
		byMethod[w.Methods[0]] = w
	}

	resp, ok := byMethod["JSON"]
	if !ok || resp.Response == nil {
		t.Fatalf("no responder derived; have %v", byMethod)
	}
	if !resp.Response.StatusFromArg || resp.Response.StatusArgIndex != 0 {
		t.Errorf("status role = (%v, %d), want the first parameter", resp.Response.StatusFromArg, resp.Response.StatusArgIndex)
	}
	if !resp.Response.TypeFromArg || resp.Response.TypeArgIndex != 1 {
		t.Errorf("body role = (%v, %d), want the second parameter — merged from the other call",
			resp.Response.TypeFromArg, resp.Response.TypeArgIndex)
	}
	if !resp.Complete {
		t.Error("a responder with a body should be applicable")
	}

	if req, ok := byMethod["Bind"]; !ok || req.Request == nil || req.Request.TypeArgIndex != 0 {
		t.Errorf("decoder not derived from its own parameter: %+v", req)
	}
	if par, ok := byMethod["Query"]; !ok || par.Param == nil || par.Param.ParamIn != "query" || par.Param.ParamArgIndex != 0 {
		t.Errorf("parameter reader not derived, or lost its location: %+v", par)
	}
}

// TestEmbeddingRecvRegex pins the receiver constraint a derived value pattern
// carries.
//
// Go promotes an embedded type's methods, and a call is recorded against the type
// the CALLER used. gitea declares its responder on `context.Base` while every
// handler answers through `*Context` or `*APIContext`, which embed it — so a
// pattern scoped to the declaring type alone matched almost nothing, and the
// project came out with 894 routes and 8 components (issue #235).
func TestEmbeddingRecvRegex(t *testing.T) {
	pool := metadata.NewStringPool()
	m := &metadata.Metadata{StringPool: pool, CurrentModulePath: "example.com/app"}
	m.Packages = map[string]*metadata.Package{
		"example.com/app": {Files: map[string]*metadata.File{
			"ctx.go": {Types: map[string]*metadata.Type{
				"Base":    {Name: pool.Get("Base")},
				"Context": {Name: pool.Get("Context"), Embeds: []int{pool.Get("*Base")}},
				// Transitive: embeds the type that embeds Base.
				"APIContext": {Name: pool.Get("APIContext"), Embeds: []int{pool.Get("*Context")}},
				// Unrelated, and must not be swept in.
				"Renderer": {Name: pool.Get("Renderer"), Embeds: []int{pool.Get("*bytes.Buffer")}},
			}},
		}},
	}

	re := regexp.MustCompile(embeddingRecvRegex(m, &wrapperMethod{pkg: "example.com/app", recvType: "*Base", name: "JSON"}))

	for _, match := range []string{
		"example.com/app.*Base",
		"example.com/app.*Context",
		"example.com/app.*APIContext",
		"example.com/app.Context",
	} {
		if !re.MatchString(match) {
			t.Errorf("%q calls the promoted method but does not match the derived pattern", match)
		}
	}
	for _, differ := range []string{
		"example.com/app.*Renderer",
		"example.com/other.*Context",
	} {
		if re.MatchString(differ) {
			t.Errorf("%q matched, but it does not embed the declaring type", differ)
		}
	}

	// A package the metadata does not hold falls back to the declaring type alone
	// rather than to something wider.
	lone := embeddingRecvRegex(m, &wrapperMethod{pkg: "example.com/missing", recvType: "*Base"})
	if !regexp.MustCompile(lone).MatchString("example.com/missing.*Base") {
		t.Errorf("an unknown package lost its own type: %s", lone)
	}
}

// A decoder method that also rejects with a message it builds keeps its
// decoder role whichever call the derivation meets first.
//
//	func (c *Ctx) Bind(w http.ResponseWriter, r *http.Request, dst any) {
//		if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
//			http.Error(w, "bad "+r.URL.Path, http.StatusBadRequest)
//		}
//	}
//
// The rejection's body is declined — built from `r`, not `r` — and its status
// is a constant, so the response half resolves nothing. Recomputing the
// entry's completeness from that half alone cleared what the decode had
// established when the decode came first, and left it set when it came second:
// the request body was documented or dropped by call-graph order (CodeRabbit
// on #660).
func TestDerivedCompletionIsOrderIndependent(t *testing.T) {
	for _, decodeFirst := range []bool{true, false} {
		pool := metadata.NewStringPool()
		m := &metadata.Metadata{StringPool: pool, CurrentModulePath: "example.com/app"}
		ident := func(name string) *metadata.CallArgument {
			a := metadata.NewCallArgument(m)
			a.SetKind(metadata.KindIdent)
			a.SetName(name)
			return a
		}
		sig := metadata.NewCallArgument(m)
		sig.SetKind(metadata.KindFuncType)
		sig.Args = []*metadata.CallArgument{ident("w"), ident("r"), ident("dst")}
		call := func(name, pkg, recv string) metadata.Call {
			c := metadata.Call{Meta: m, Name: pool.Get(name), Pkg: pool.Get(pkg), Position: -1, Scope: -1, SignatureStr: -1, RecvType: -1}
			if recv != "" {
				c.RecvType = pool.Get(recv)
			}
			return c
		}
		m.Packages = map[string]*metadata.Package{
			"example.com/app": {Files: map[string]*metadata.File{
				"ctx.go": {Types: map[string]*metadata.Type{
					"Ctx": {Name: pool.Get("Ctx"), Methods: []metadata.Method{{Name: pool.Get("Bind"), Signature: *sig}}},
				}},
			}},
		}
		// `r.URL`: a value built from the parameter r, not r itself.
		built := metadata.NewCallArgument(m)
		built.SetKind(metadata.KindSelector)
		built.X, built.Sel = ident("r"), ident("URL")
		status := metadata.NewCallArgument(m)
		status.SetKind(metadata.KindLiteral)
		status.SetValue("400")

		decode := metadata.CallGraphEdge{Caller: call("Bind", "example.com/app", "*Ctx"), Callee: call("Decode", "encoding/json", "*Decoder"), Args: []*metadata.CallArgument{ident("dst")}}
		reject := metadata.CallGraphEdge{Caller: call("Bind", "example.com/app", "*Ctx"), Callee: call("Error", "net/http", ""), Args: []*metadata.CallArgument{ident("w"), built, status}}
		if decodeFirst {
			m.CallGraph = []metadata.CallGraphEdge{decode, reject}
		} else {
			m.CallGraph = []metadata.CallGraphEdge{reject, decode}
		}
		m.BuildCallGraphMaps()

		cfg := &APISpecConfig{Framework: FrameworkConfig{
			ResponsePatterns:    []ResponsePattern{{CallRegex: `^Error$`, StatusFromArg: true, StatusArgIndex: 2, TypeFromArg: true, TypeArgIndex: 1}},
			RequestBodyPatterns: []RequestBodyPattern{{CallRegex: `^Decode$`, TypeFromArg: true, TypeArgIndex: 0, Deref: true}},
		}}

		var bind *DetectedWrapper
		for _, w := range DetectRouterWrappers(m, cfg) {
			if w.Methods[0] == "Bind" {
				bind = &w
			}
		}
		switch {
		case bind == nil || bind.Request == nil:
			t.Errorf("decodeFirst=%v: no decoder derived; have %+v", decodeFirst, bind)
		case !bind.Complete:
			t.Errorf("decodeFirst=%v: the resolved decoder role was left unapplied by a response half that resolved nothing", decodeFirst)
		case bind.ResponseResolved():
			t.Errorf("decodeFirst=%v: a response with neither its status nor its body resolved counts as resolved: %+v", decodeFirst, bind.Response)
		}
	}
}

// A method that forwards to a responder whose body was declined inherits the
// declination, two layers down as one:
//
//	func (c *Ctx) Reject(w http.ResponseWriter, r *http.Request, code int) {
//		http.Error(w, "bad "+r.URL.Path, code)
//	}
//	func (c *Ctx) Deny(w http.ResponseWriter, r *http.Request, code int) {
//		c.Reject(w, r, code)
//	}
//
// Reject's status is the caller's and its body is one it makes, so it applies
// as a status-only responder. The pattern seeded from it carries no body role,
// and Deny, matching that pattern, read the missing role as "never located" and
// stayed unapplied (CodeRabbit on #660). An ordinary status-only responder —
// one whose body was never located rather than declined — stays unresolved,
// and so does a forwarder that fixes the status itself.
func TestDeclinedBodyCarriesAcrossWrapperLayers(t *testing.T) {
	pool := metadata.NewStringPool()
	m := &metadata.Metadata{StringPool: pool, CurrentModulePath: "example.com/app"}
	ident := func(name string) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindIdent)
		a.SetName(name)
		return a
	}
	literal := func(v string) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindLiteral)
		a.SetValue(v)
		return a
	}
	sig := func(params ...string) metadata.CallArgument {
		s := metadata.NewCallArgument(m)
		s.SetKind(metadata.KindFuncType)
		for _, p := range params {
			s.Args = append(s.Args, ident(p))
		}
		return *s
	}
	call := func(name, pkg, recv string) metadata.Call {
		c := metadata.Call{Meta: m, Name: pool.Get(name), Pkg: pool.Get(pkg), Position: -1, Scope: -1, SignatureStr: -1, RecvType: -1}
		if recv != "" {
			c.RecvType = pool.Get(recv)
		}
		return c
	}
	method := func(name string, params ...string) metadata.Method {
		return metadata.Method{Name: pool.Get(name), Signature: sig(params...)}
	}
	m.Packages = map[string]*metadata.Package{
		"example.com/app": {Files: map[string]*metadata.File{
			"ctx.go": {Types: map[string]*metadata.Type{
				"Ctx": {Name: pool.Get("Ctx"), Methods: []metadata.Method{
					method("Reject", "w", "r", "code"),
					method("Deny", "w", "r", "code"),
					method("Refuse", "w", "r"),
					method("Halt", "w", "code"),
					method("Stop", "w", "code"),
				}},
			}},
		}},
	}
	// `r.URL`: a value built from the parameter r, not r itself.
	built := metadata.NewCallArgument(m)
	built.SetKind(metadata.KindSelector)
	built.X, built.Sel = ident("r"), ident("URL")

	ctx := func(name string) metadata.Call { return call(name, "example.com/app", "*Ctx") }
	m.CallGraph = []metadata.CallGraphEdge{
		{Caller: ctx("Reject"), Callee: call("Error", "net/http", ""), Args: []*metadata.CallArgument{ident("w"), built, ident("code")}},
		{Caller: ctx("Deny"), Callee: ctx("Reject"), Args: []*metadata.CallArgument{ident("w"), ident("r"), ident("code")}},
		{Caller: ctx("Refuse"), Callee: ctx("Reject"), Args: []*metadata.CallArgument{ident("w"), ident("r"), literal("403")}},
		{Caller: ctx("Halt"), Callee: call("WriteHeader", "net/http", "ResponseWriter"), Args: []*metadata.CallArgument{ident("code")}},
		{Caller: ctx("Stop"), Callee: ctx("Halt"), Args: []*metadata.CallArgument{ident("w"), ident("code")}},
	}
	m.BuildCallGraphMaps()

	cfg := &APISpecConfig{Framework: FrameworkConfig{
		ResponsePatterns: []ResponsePattern{
			{CallRegex: `^Error$`, StatusFromArg: true, StatusArgIndex: 2, TypeFromArg: true, TypeArgIndex: 1},
			{CallRegex: `^WriteHeader$`, StatusFromArg: true, StatusArgIndex: 0},
		},
	}}

	got := map[string]DetectedWrapper{}
	for _, w := range DetectRouterWrappers(m, cfg) {
		got[w.Methods[0]] = w
	}
	for name, want := range map[string]bool{
		"Reject": true,  // status forwarded, body built: one layer
		"Deny":   true,  // forwards Reject: the declined body carries over
		"Refuse": false, // forwards Reject with a status of its own
		"Halt":   false, // status only, body never located
		"Stop":   false, // forwards Halt: nothing declined to inherit
	} {
		w, ok := got[name]
		if !ok {
			if want {
				t.Errorf("%s: not derived; have %v", name, got)
			}
			continue
		}
		if w.ResponseResolved() != want {
			t.Errorf("%s: ResponseResolved = %v, want %v (%+v, declined=%v)", name, !want, want, w.Response, w.bodyDeclined)
		}
		if want && (w.Response.TypeFromArg || !w.Response.StatusFromArg || w.Response.StatusArgIndex != 2) {
			t.Errorf("%s: want a status-only pattern reading argument 2, got %+v", name, w.Response)
		}
	}
}

// ctxMethodsMeta builds a module with one context type `*Ctx` carrying the given
// methods (name → parameter names) and the given call edges, for the
// value-wrapper derivation tests that need several layers of forwarding.
type ctxMethodsMeta struct {
	m    *metadata.Metadata
	pool *metadata.StringPool
}

func newCtxMethodsMeta() *ctxMethodsMeta {
	pool := metadata.NewStringPool()
	return &ctxMethodsMeta{pool: pool, m: &metadata.Metadata{StringPool: pool, CurrentModulePath: "example.com/app"}}
}

func (c *ctxMethodsMeta) ident(name string) *metadata.CallArgument {
	a := metadata.NewCallArgument(c.m)
	a.SetKind(metadata.KindIdent)
	a.SetName(name)
	return a
}

// built is `r.URL`: a value built from the parameter r, not r itself.
func (c *ctxMethodsMeta) built() *metadata.CallArgument {
	a := metadata.NewCallArgument(c.m)
	a.SetKind(metadata.KindSelector)
	a.X, a.Sel = c.ident("r"), c.ident("URL")
	return a
}

func (c *ctxMethodsMeta) call(name, pkg, recv string) metadata.Call {
	out := metadata.Call{Meta: c.m, Name: c.pool.Get(name), Pkg: c.pool.Get(pkg), Position: -1, Scope: -1, SignatureStr: -1, RecvType: -1}
	if recv != "" {
		out.RecvType = c.pool.Get(recv)
	}
	return out
}

func (c *ctxMethodsMeta) ctx(name string) metadata.Call {
	return c.call(name, "example.com/app", "*Ctx")
}

func (c *ctxMethodsMeta) args(names ...string) []*metadata.CallArgument {
	out := make([]*metadata.CallArgument, 0, len(names))
	for _, n := range names {
		out = append(out, c.ident(n))
	}
	return out
}

func (c *ctxMethodsMeta) build(methods [][]string, edges []metadata.CallGraphEdge) map[string]DetectedWrapper {
	var ms []metadata.Method
	for _, spec := range methods {
		sig := metadata.NewCallArgument(c.m)
		sig.SetKind(metadata.KindFuncType)
		sig.Args = c.args(spec[1:]...)
		ms = append(ms, metadata.Method{Name: c.pool.Get(spec[0]), Signature: *sig})
	}
	c.m.Packages = map[string]*metadata.Package{
		"example.com/app": {Files: map[string]*metadata.File{
			"ctx.go": {Types: map[string]*metadata.Type{"Ctx": {Name: c.pool.Get("Ctx"), Methods: ms}}},
		}},
	}
	c.m.CallGraph = edges
	c.m.BuildCallGraphMaps()
	cfg := &APISpecConfig{Framework: FrameworkConfig{
		ResponsePatterns: []ResponsePattern{
			{CallRegex: `^Error$`, StatusFromArg: true, StatusArgIndex: 2, TypeFromArg: true, TypeArgIndex: 1},
			{CallRegex: `^WriteHeader$`, StatusFromArg: true, StatusArgIndex: 0},
		},
		RequestBodyPatterns: []RequestBodyPattern{{CallRegex: `^Decode$`, TypeFromArg: true, TypeArgIndex: 0, Deref: true}},
	}}
	got := map[string]DetectedWrapper{}
	for _, w := range DetectRouterWrappers(c.m, cfg) {
		got[w.Methods[0]] = w
	}
	return got
}

// The transitive search runs until the derived roles stop changing, not until
// the set of methods stops growing:
//
//	func (c *Ctx) Deny(w http.ResponseWriter, r *http.Request, code int) {
//		w.WriteHeader(code)       // round 1: Deny exists, body never located
//		c.Reject(w, r, code)      // round 2: Reject's declined body resolves Deny
//	}
//	func (c *Ctx) Forward(w http.ResponseWriter, r *http.Request, code int) {
//		c.Deny(w, r, code)        // round 3: needs Deny as a seed
//	}
//
// Round two resolves a method that already existed, so the method count stays
// put; stopping on that count left Deny out of the seeds and Forward
// underived, with rounds to spare (CodeRabbit on #660).
func TestValueWrapperRoundsRunUntilRolesSettle(t *testing.T) {
	c := newCtxMethodsMeta()
	got := c.build(
		[][]string{{"Reject", "w", "r", "code"}, {"Deny", "w", "r", "code"}, {"Forward", "w", "r", "code"}},
		[]metadata.CallGraphEdge{
			{Caller: c.ctx("Reject"), Callee: c.call("Error", "net/http", ""), Args: []*metadata.CallArgument{c.ident("w"), c.built(), c.ident("code")}},
			{Caller: c.ctx("Deny"), Callee: c.call("WriteHeader", "net/http", "ResponseWriter"), Args: c.args("code")},
			{Caller: c.ctx("Deny"), Callee: c.ctx("Reject"), Args: c.args("w", "r", "code")},
			{Caller: c.ctx("Forward"), Callee: c.ctx("Deny"), Args: c.args("w", "r", "code")},
		},
	)
	for _, name := range []string{"Reject", "Deny", "Forward"} {
		if w, ok := got[name]; !ok || !w.ResponseResolved() {
			t.Errorf("%s: want a resolved status-only responder, got %+v (derived: %v)", name, w.Response, ok)
		}
	}
}

// A method carrying several roles seeds every one of them:
//
//	func (c *Ctx) Bind(w http.ResponseWriter, r *http.Request, dst any, code int) {
//		if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
//			http.Error(w, "bad "+r.URL.Path, code)
//		}
//	}
//	func (c *Ctx) Forward(w http.ResponseWriter, r *http.Request, dst any, code int) {
//		c.Bind(w, r, dst, code)
//	}
//
// Bind resolves its decoder and its (status-only) response in the same round.
// Seeded as its response alone, Bind left Forward a responder that never
// decodes, and no later round could put the request body back (CodeRabbit on
// #660).
func TestValueWrapperSeedsEveryResolvedRole(t *testing.T) {
	c := newCtxMethodsMeta()
	got := c.build(
		[][]string{{"Bind", "w", "r", "dst", "code"}, {"Forward", "w", "r", "dst", "code"}},
		[]metadata.CallGraphEdge{
			{Caller: c.ctx("Bind"), Callee: c.call("Decode", "encoding/json", "*Decoder"), Args: c.args("dst")},
			{Caller: c.ctx("Bind"), Callee: c.call("Error", "net/http", ""), Args: []*metadata.CallArgument{c.ident("w"), c.built(), c.ident("code")}},
			{Caller: c.ctx("Forward"), Callee: c.ctx("Bind"), Args: c.args("w", "r", "dst", "code")},
		},
	)
	for _, name := range []string{"Bind", "Forward"} {
		w, ok := got[name]
		switch {
		case !ok:
			t.Errorf("%s: not derived; have %v", name, got)
		case w.Request == nil || w.Request.TypeArgIndex != 2:
			t.Errorf("%s: want a request body read from argument 2, got %+v", name, w.Request)
		case !w.ResponseResolved() || w.Response.StatusArgIndex != 3:
			t.Errorf("%s: want a status-only response reading argument 3, got %+v", name, w.Response)
		}
	}
}

// TestDeriveWrapperRejectsLiteralPath pins that a wrapper whose path expression
// writes fixed text around the parameter is reported incomplete (issue #630).
//
// The derived pattern records only WHICH parameter feeds the path, so applying
// it would document each caller's argument alone and drop the text. The
// receiver-helper and plain-forwarding shapes carry no literal and still derive.
// The inner pattern is built the way a gin/echo registration reads (verb from
// the call, path then handler), so the check is not tied to one framework.
func TestDeriveWrapperRejectsLiteralPath(t *testing.T) {
	meta := wrapperGraph(t)
	m := meta
	lit := func(v string) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindLiteral)
		a.SetValue(v)
		return a
	}
	id := func(name string) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindIdent)
		a.SetName(name)
		return a
	}
	sel := func(x, name string) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindSelector)
		a.X = id(x)
		a.Sel = id(name)
		return a
	}
	call := func(fun *metadata.CallArgument, args ...*metadata.CallArgument) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindCall)
		a.Fun = fun
		a.Args = args
		return a
	}
	binary := func(x, y *metadata.CallArgument) *metadata.CallArgument {
		a := metadata.NewCallArgument(m)
		a.SetKind(metadata.KindBinary)
		a.SetValue("+")
		a.X, a.Fun = x, y
		return a
	}

	tests := []struct {
		name string
		path *metadata.CallArgument
		want bool
		// verbPath marks an inner pattern that reads its verb from the path.
		verbPath bool
	}{
		{"plain forward", id("pattern"), true, false},
		{"receiver helper", call(sel("r", "pattern"), id("pattern")), true, false},
		{"join literal first", call(sel("path", "Join"), lit(`"/fixed"`), id("pattern")), false, false},
		{"literal prefix concat", binary(lit(`"/v2"`), id("pattern")), false, false},
		{"literal suffix concat", binary(id("pattern"), lit(`"/"`)), false, false},
		// An identity format writes no text; one that adds text still does.
		{"identity sprintf", call(sel("fmt", "Sprintf"), lit(`"%s"`), id("pattern")), true, false},
		{"sprintf joining two values", call(sel("fmt", "Sprintf"), lit(`"%s%s"`), id("base"), id("pattern")), false, false},
		// The exemption is the Sprintf format position only: a bare "%s" operand is text.
		{"bare verb concat suffix", binary(id("pattern"), lit(`"%s"`)), false, false},
		{"bare verb concat prefix", binary(lit(`"%v"`), id("pattern")), false, false},
		{"bare verb as non-format arg", call(sel("path", "Join"), lit(`"%s"`), id("pattern")), false, false},
		{"sprintf adding text", call(sel("fmt", "Sprintf"), lit(`"/v2%s"`), id("pattern")), false, false},
		// `mux.HandleFunc("GET "+pattern, h)`: the literal is the verb carrier.
		{"verb prefix, verb read from path", binary(lit(`"GET "`), id("pattern")), true, true},
		{"verb prefix, verb not read from path", binary(lit(`"GET "`), id("pattern")), false, false},
		{"path text beside verb prefix", binary(lit(`"GET /x"`), id("pattern")), false, true},
	}
	// A gin/echo-style inner pattern: verb from the call, path 0, handler 1.
	inner := RoutePattern{CallRegex: `^GET$`, PathFromArg: true, PathArgIndex: 0, HandlerFromArg: true, HandlerArgIndex: 1, MethodFromCall: true}
	cp := NewContextProvider(meta)
	idx := newParamIndex(meta)
	w := &wrapperMethod{pkg: "example.com/app", recvType: "*Router", name: "Get"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			edge := &metadata.CallGraphEdge{
				Caller: meta.CallGraph[0].Caller,
				Callee: meta.CallGraph[0].Callee,
				Args:   []*metadata.CallArgument{tt.path, id("h")},
			}
			inner := inner
			inner.MethodFromPath = tt.verbPath
			got := deriveWrapper(cp, idx, w, []routePart{{newDerivedMatcher(cp, inner), edge}})
			if got.Complete != tt.want {
				t.Errorf("Complete = %v, want %v", got.Complete, tt.want)
			}
		})
	}
}
