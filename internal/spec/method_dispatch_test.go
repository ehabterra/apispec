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
	"sort"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

func TestFileOfPosition(t *testing.T) {
	cases := map[string]string{
		"/a/b/x.go:10:5":  "/a/b/x.go",
		"x.go:1:2":        "x.go",
		`C:\a\x.go:10:20`: `C:\a\x.go`, // Windows drive colon preserved
		"nocolon":         "nocolon",
		"only:1":          "only", // one colon: strips the trailing segment
	}
	for in, want := range cases {
		if got := fileOfPosition(in); got != want {
			t.Errorf("fileOfPosition(%q) = %q, want %q", in, got, want)
		}
	}
}

// wholeFileScope is the handler scope a declaration with no recorded EndLine
// gets: every position in its file counts as inside it.
func wholeFileScope(file string) handlerScope {
	return handlerScope{file: file, start: codePos{file: file, line: 1, col: 1}}
}

// resp is a small helper to build a positioned response.
func resp(status int, file string, line int) *ResponseInfo {
	return &ResponseInfo{StatusCode: status, BodyType: "T", File: file, Line: line}
}

func TestSplitRouteByMethodBranches_Scoping(t *testing.T) {
	const handlerFile = "handler.go"
	branches := []metadata.MethodBranch{
		{Methods: []string{"GET"}, StartLine: 10, EndLine: 12},
		{Methods: []string{"POST"}, StartLine: 13, EndLine: 18},
	}
	route := &RouteInfo{
		Path:     "/users",
		Method:   "POST",
		Function: "pkg.usersHandler",
		Package:  "pkg",
		Response: map[string]*ResponseInfo{
			"200": resp(200, handlerFile, 11), // inside GET branch
			"201": resp(201, handlerFile, 15), // inside POST branch
			"405": resp(405, handlerFile, 20), // inside handler, no branch (default arm) -> dropped
			"500": resp(500, "helper.go", 3),  // other file (shared helper) -> all methods
		},
		requestReads: []*RequestInfo{{BodyType: "CreateReq", File: handlerFile, Line: 14}}, // POST branch
	}

	got := splitRouteByMethodBranches(route, branches, wholeFileScope(handlerFile))
	if len(got) != 2 {
		t.Fatalf("want 2 method routes, got %d", len(got))
	}
	byMethod := map[string]*RouteInfo{}
	for _, r := range got {
		byMethod[r.Method] = r
	}

	get, post := byMethod["GET"], byMethod["POST"]
	if get == nil || post == nil {
		t.Fatalf("missing method route(s): %+v", byMethod)
	}

	statuses := func(r *RouteInfo) []string {
		var s []string
		for slot := range r.Response {
			s = append(s, slot)
		}
		sort.Strings(s)
		return s
	}

	// GET: its own 200 + the shared 500; NOT the POST 201, NOT the default 405.
	if want := []string{"200", "500"}; !equalStrs(statuses(get), want) {
		t.Errorf("GET statuses = %v, want %v", statuses(get), want)
	}
	if get.Request != nil {
		t.Errorf("GET should have no request body (Decode is in POST branch), got %+v", get.Request)
	}
	// POST: its own 201 + shared 500 + the request body; NOT GET's 200, NOT 405.
	if want := []string{"201", "500"}; !equalStrs(statuses(post), want) {
		t.Errorf("POST statuses = %v, want %v", statuses(post), want)
	}
	if post.Request == nil {
		t.Errorf("POST should carry the request body")
	}
	// operationId suffixes keep the split unique.
	if get.OperationIDSuffix != "GET" || post.OperationIDSuffix != "POST" {
		t.Errorf("operationId suffixes = %q/%q, want GET/POST", get.OperationIDSuffix, post.OperationIDSuffix)
	}
}

func TestSplitRouteByMethodBranches_MultiMethodBranch(t *testing.T) {
	branches := []metadata.MethodBranch{
		{Methods: []string{"GET", "HEAD"}, StartLine: 5, EndLine: 6},
	}
	route := &RouteInfo{
		Method:   "POST",
		Function: "pkg.ping",
		Response: map[string]*ResponseInfo{"200": resp(200, "h.go", 6)},
	}
	got := splitRouteByMethodBranches(route, branches, wholeFileScope("h.go"))
	if len(got) != 2 {
		t.Fatalf("want GET+HEAD = 2 routes, got %d", len(got))
	}
	for _, r := range got {
		if r.Method != "GET" && r.Method != "HEAD" {
			t.Errorf("unexpected method %q", r.Method)
		}
		if _, ok := r.Response["200"]; !ok {
			t.Errorf("%s missing the shared 200 response", r.Method)
		}
	}
}

// TestSplitRouteByMethodBranches_ScopesHeaders covers the headers of one
// status slot both arms send (issue #363): a header set on GET's arm stays
// GET's, one set ahead of the switch is both methods', and one whose writes
// were reached outside the handler goes with every method. The shared
// response is copied, not changed.
func TestSplitRouteByMethodBranches_ScopesHeaders(t *testing.T) {
	branches := []metadata.MethodBranch{
		{Methods: []string{"GET"}, StartLine: 5, EndLine: 7},
		{Methods: []string{"POST"}, StartLine: 8, EndLine: 9},
		// The default arm: inside the dispatch, answering neither verb.
		{StartLine: 10, EndLine: 11, Excludes: []string{"GET", "POST"}},
	}
	shared := &ResponseInfo{
		StatusCode: 200, BodyType: "T",
		EntrySites: []codePos{{file: "h.go", line: 6}, {file: "h.go", line: 9}, {file: "h.go", line: 11}},
		Headers: map[string]ResponseHeaderWrite{
			"X-Default": {Name: "X-Default", origins: []headerSetAt{{top: codePos{file: "h.go", line: 11}}}},
			"X-Get":     {Name: "X-Get", origins: []headerSetAt{{top: codePos{file: "h.go", line: 6}}}},
			"X-Both":    {Name: "X-Both", origins: []headerSetAt{{top: codePos{file: "h.go", line: 3}}}},
			"X-Mixed":   {Name: "X-Mixed", origins: []headerSetAt{{top: codePos{file: "h.go", line: 6}}, {top: codePos{file: "h.go", line: 3}}}},
			"X-Helper":  {Name: "X-Helper", origins: []headerSetAt{{top: codePos{file: "other.go", line: 6}}}},
		},
	}
	route := &RouteInfo{Function: "pkg.items", Response: map[string]*ResponseInfo{"200": shared}}
	got := splitRouteByMethodBranches(route, branches, handlerScope{
		file: "h.go", start: codePos{file: "h.go", line: 1, col: 1}, end: codePos{file: "h.go", line: 12},
	})
	if len(got) != 2 {
		t.Fatalf("split into %d routes, want GET and POST only", len(got))
	}
	want := map[string][]string{
		"GET":  {"X-Both", "X-Get", "X-Helper", "X-Mixed"},
		"POST": {"X-Both", "X-Helper", "X-Mixed"},
	}
	for _, r := range got {
		var names []string
		for k := range r.Response["200"].Headers {
			names = append(names, k)
		}
		sort.Strings(names)
		if !equalStrs(names, want[r.Method]) {
			t.Errorf("%s headers = %v, want %v", r.Method, names, want[r.Method])
		}
	}
	if len(shared.Headers) != 5 {
		t.Errorf("the shared response was changed: %v", shared.Headers)
	}
}

// TestSplitRouteByMethodBranches_ScopesConnection pins where a route's upgrade
// goes when its handler dispatches on r.Method (issue #371): to the verb whose
// arm makes it, to every verb when it is made ahead of the switch or in a
// helper with no site in the handler, and to no verb from the default arm the
// named verbs never reach. A site in another verb's arm decides against a
// method even when a deeper site, in a closure declared above the switch,
// lies in no arm. Each upgrade's chain is judged on its own, so one made ahead
// of the switch still reaches POST when the GET arm makes another.
func TestSplitRouteByMethodBranches_ScopesConnection(t *testing.T) {
	branches := []metadata.MethodBranch{
		{Methods: []string{"GET"}, StartLine: 5, EndLine: 7},
		{Methods: []string{"POST"}, StartLine: 8, EndLine: 9},
		{StartLine: 10, EndLine: 11, Excludes: []string{"GET", "POST"}},
	}
	scope := handlerScope{file: "h.go", start: codePos{file: "h.go", line: 1, col: 1}, end: codePos{file: "h.go", line: 12}}
	at := func(file string, line int) codePos { return codePos{file: file, line: line} }
	cases := []struct {
		name   string
		chains [][]codePos
		want   []string
	}{
		{"get arm", [][]codePos{{at("h.go", 6)}}, []string{"GET"}},
		{"get arm through a helper", [][]codePos{{at("h.go", 6), at("ws.go", 20)}}, []string{"GET"}},
		{"closure above the switch, called in get arm", [][]codePos{{at("h.go", 6), at("h.go", 3)}}, []string{"GET"}},
		{"ahead of the switch", [][]codePos{{at("h.go", 3)}}, []string{"GET", "POST"}},
		{"helper with no handler site", [][]codePos{{at("ws.go", 20)}}, []string{"GET", "POST"}},
		{"default arm", [][]codePos{{at("h.go", 11)}}, nil},
		{"each arm", [][]codePos{{at("h.go", 6)}, {at("h.go", 9)}}, []string{"GET", "POST"}},
		{"ahead of the switch and in get arm", [][]codePos{{at("h.go", 3), at("ws.go", 20)}, {at("h.go", 6)}}, []string{"GET", "POST"}},
		{"get arm and default arm", [][]codePos{{at("h.go", 6)}, {at("h.go", 11)}}, []string{"GET"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			route := &RouteInfo{Function: "pkg.items", Connection: ConnectionWebSocket, ConnectionSites: c.chains}
			var got []string
			for _, r := range splitRouteByMethodBranches(route, branches, scope) {
				if r.Connection == ConnectionWebSocket {
					got = append(got, r.Method)
				} else if r.ConnectionSites != nil {
					t.Errorf("%s dropped the upgrade but kept its sites %v", r.Method, r.ConnectionSites)
				}
			}
			if !equalStrs(got, c.want) {
				t.Errorf("upgrading verbs = %v, want %v", got, c.want)
			}
			if route.Connection != ConnectionWebSocket {
				t.Error("the shared route lost its connection")
			}
		})
	}
}

// TestScopeRouteToDispatchArm_ConnectionWithoutNamedArm pins the upgrade of a
// route whose explicit verb no arm names (issue #371): `if r.Method == GET {
// upgrade; return }` registered for POST too. POST never enters the GET arm,
// so an upgrade made only there is dropped, while bodies keep the no-arm
// fallback and the shared route is left as it was.
func TestScopeRouteToDispatchArm_ConnectionWithoutNamedArm(t *testing.T) {
	scope := handlerScope{file: "h.go", start: codePos{file: "h.go", line: 1, col: 1}, end: codePos{file: "h.go", line: 12}}
	at := func(file string, line int) codePos { return codePos{file: file, line: line} }
	guard := []metadata.MethodBranch{{Methods: []string{"GET"}, StartLine: 2, EndLine: 6}}
	guardElse := []metadata.MethodBranch{
		{Methods: []string{"GET"}, StartLine: 2, EndLine: 4},
		{StartLine: 5, EndLine: 8, Excludes: []string{"GET"}},
	}
	cases := []struct {
		name     string
		branches []metadata.MethodBranch
		chains   [][]codePos
		want     bool
	}{
		{"get guard", guard, [][]codePos{{at("h.go", 3)}}, false},
		{"get guard through a helper", guard, [][]codePos{{at("h.go", 3), at("ws.go", 20)}}, false},
		{"ahead of the guard", guard, [][]codePos{{at("h.go", 1)}}, true},
		{"helper with no handler site", guard, [][]codePos{{at("ws.go", 20)}}, true},
		{"get guard and after it", guard, [][]codePos{{at("h.go", 3)}, {at("h.go", 9)}}, true},
		{"else arm post reaches", guardElse, [][]codePos{{at("h.go", 6)}}, true},
		{"get arm with an else", guardElse, [][]codePos{{at("h.go", 3)}}, false},
		{"no chains", guard, nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			created := resp(201, "h.go", 9)
			route := &RouteInfo{
				Function: "pkg.items", Method: "POST", MethodExplicit: true,
				Connection: ConnectionWebSocket, ConnectionSites: c.chains,
				Response: map[string]*ResponseInfo{"201": created},
			}
			got := scopeRouteToDispatchArm(route, c.branches, scope)
			if (got.Connection == ConnectionWebSocket) != c.want {
				t.Errorf("upgrades = %v, want %v", got.Connection == ConnectionWebSocket, c.want)
			}
			if got.Connection == "" && got.ConnectionSites != nil {
				t.Errorf("dropped the upgrade but kept its sites %v", got.ConnectionSites)
			}
			if got.Response["201"] != created || got.Method != "POST" {
				t.Errorf("bodies or method changed: %s %v", got.Method, got.Response)
			}
			if c.want && got != route {
				t.Error("a kept route was copied")
			}
			if route.Connection != ConnectionWebSocket {
				t.Error("the shared route lost its connection")
			}
		})
	}
}

// TestSplitRouteByMethodBranches_OpenArmsAndExamples covers the two things a
// header's writes decide per method (issue #363): a write in a verb-less arm
// counts for every verb that arm does not exclude, and an example is what the
// writes kept for a method agree on — GET's `read` and POST's `write` are both
// the example of their own operation, and disagree only within one.
func TestSplitRouteByMethodBranches_OpenArmsAndExamples(t *testing.T) {
	branches := []metadata.MethodBranch{
		{Methods: []string{"GET"}, StartLine: 5, EndLine: 7},
		{Methods: []string{"POST"}, StartLine: 8, EndLine: 9},
		// `else if r.URL.Path == "/a"` after both verbs' arms: neither reaches it.
		{StartLine: 10, EndLine: 11, Excludes: []string{"GET", "POST"}},
		// A path test ahead of the verbs' arms: both reach it.
		{StartLine: 12, EndLine: 13},
		// One that only GET's arm above took first.
		{StartLine: 14, EndLine: 15, Excludes: []string{"GET"}},
	}
	at := func(line int, ex string) headerSetAt {
		return headerSetAt{top: codePos{file: "h.go", line: line}, example: ex}
	}
	shared := &ResponseInfo{
		StatusCode: 200, BodyType: "T",
		EntrySites: []codePos{{file: "h.go", line: 6}, {file: "h.go", line: 9}},
		Headers: map[string]ResponseHeaderWrite{
			"X-Mode":    {Name: "X-Mode", origins: []headerSetAt{at(6, "read"), at(9, "write")}},
			"X-Clash":   {Name: "X-Clash", origins: []headerSetAt{at(6, "a"), at(6, "b"), at(9, "c")}},
			"X-Closed":  {Name: "X-Closed", origins: []headerSetAt{at(10, "1")}},
			"X-Open":    {Name: "X-Open", origins: []headerSetAt{at(12, "1")}},
			"X-NotGet":  {Name: "X-NotGet", origins: []headerSetAt{at(14, "1")}},
			"X-Runtime": {Name: "X-Runtime", origins: []headerSetAt{at(6, ""), at(9, "x")}},
		},
	}
	for k, h := range shared.Headers {
		h.Example = originsExample(h.origins) // as addResponseHeader leaves it
		shared.Headers[k] = h
	}
	route := &RouteInfo{Function: "pkg.items", Response: map[string]*ResponseInfo{"200": shared}}
	got := splitRouteByMethodBranches(route, branches, handlerScope{
		file: "h.go", start: codePos{file: "h.go", line: 1, col: 1}, end: codePos{file: "h.go", line: 16},
	})
	want := map[string]map[string]string{
		"GET":  {"X-Mode": "read", "X-Clash": "", "X-Open": "1", "X-Runtime": ""},
		"POST": {"X-Mode": "write", "X-Clash": "c", "X-Open": "1", "X-NotGet": "1", "X-Runtime": "x"},
	}
	for _, r := range got {
		hs := r.Response["200"].Headers
		if len(hs) != len(want[r.Method]) {
			t.Errorf("%s headers = %v, want %v", r.Method, hs, want[r.Method])
		}
		for name, ex := range want[r.Method] {
			h, ok := hs[name]
			if !ok || h.Example != ex {
				t.Errorf("%s %s = %+v (present %v), want example %q", r.Method, name, h, ok, ex)
			}
		}
	}
	if shared.Headers["X-Mode"].Example != "" || len(shared.Headers["X-Mode"].origins) != 2 {
		t.Errorf("the shared response was changed: %+v", shared.Headers["X-Mode"])
	}
}

// TestSplitMethodDispatchRoutes_SplitsDispatchHandler drives the full split
// path via real (hand-built) metadata: a handler whose Function carries a
// MethodDispatch is expanded into one route per method with scoped responses.
func TestSplitMethodDispatchRoutes_SplitsDispatchHandler(t *testing.T) {
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	meta.Packages = map[string]*metadata.Package{
		"pkg": {Files: map[string]*metadata.File{
			"h.go": {Functions: map[string]*metadata.Function{
				"usersHandler": {
					Position: meta.StringPool.Get("h.go:1:1"),
					MethodDispatch: []metadata.MethodBranch{
						{Methods: []string{"GET"}, StartLine: 2, EndLine: 3},
						{Methods: []string{"POST"}, StartLine: 4, EndLine: 6},
					},
				},
			}},
		}},
	}
	route := &RouteInfo{
		Path: "/users", Method: "POST",
		Function: "pkg.usersHandler", Package: "pkg",
		Metadata: meta,
		Response: map[string]*ResponseInfo{
			"200": resp(200, "h.go", 2), // GET branch
			"201": resp(201, "h.go", 5), // POST branch
		},
	}
	got := splitMethodDispatchRoutes([]*RouteInfo{route})
	if len(got) != 2 {
		t.Fatalf("want 2 routes after split, got %d", len(got))
	}
	byMethod := map[string]*RouteInfo{}
	for _, r := range got {
		byMethod[r.Method] = r
	}
	if byMethod["GET"] == nil || byMethod["POST"] == nil {
		t.Fatalf("want GET and POST routes, got %v", byMethod)
	}
	if _, ok := byMethod["GET"].Response["200"]; !ok {
		t.Errorf("GET should own the 200 response")
	}
	if _, ok := byMethod["POST"].Response["201"]; !ok {
		t.Errorf("POST should own the 201 response")
	}
	if _, ok := byMethod["GET"].Response["201"]; ok {
		t.Errorf("GET should not carry the POST-branch 201")
	}
}

// TestSplitMethodDispatchRoutes_SkipsExplicitMethod verifies that a route
// registered with a concrete verb (MethodExplicit) is NOT split even when its
// handler happens to branch on r.Method — the router only routes that one verb
// to the handler.
func TestSplitMethodDispatchRoutes_SkipsExplicitMethod(t *testing.T) {
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	meta.Packages = map[string]*metadata.Package{
		"pkg": {Files: map[string]*metadata.File{
			"h.go": {Functions: map[string]*metadata.Function{
				"h": {
					Position: meta.StringPool.Get("h.go:1:1"),
					MethodDispatch: []metadata.MethodBranch{
						{Methods: []string{"GET"}, StartLine: 2, EndLine: 3},
						{Methods: []string{"POST"}, StartLine: 4, EndLine: 6},
					},
				},
			}},
		}},
	}
	route := &RouteInfo{
		Path: "/x", Method: "GET", MethodExplicit: true, // e.g. router.GET("/x", h)
		Function: "pkg.h", Package: "pkg", Metadata: meta,
	}
	got := splitMethodDispatchRoutes([]*RouteInfo{route})
	if len(got) != 1 || got[0].Method != "GET" {
		t.Errorf("explicit-method route must not split; got %d routes %+v", len(got), got)
	}
}

// splitMethodDispatchRoutes must pass through routes whose handler has no
// dispatch (or no resolvable metadata) unchanged.
func TestSplitMethodDispatchRoutes_PassThrough(t *testing.T) {
	routes := []*RouteInfo{
		{Path: "/a", Method: "GET", Function: "pkg.plain"}, // nil Metadata -> not dispatch
	}
	got := splitMethodDispatchRoutes(routes)
	if len(got) != 1 || got[0] != routes[0] {
		t.Errorf("non-dispatch route should pass through unchanged, got %+v", got)
	}
}

func equalStrs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestSplitMethodDispatchRoutes_ClosureHandler drives the split for a handler
// that is a function literal. Its dispatch is recorded under the closure's
// identity rather than on a Function, because a literal has no Function record
// and the enclosing declaration's MethodDispatch mixes in every other literal's
// arms (issue #382).
func TestSplitMethodDispatchRoutes_ClosureHandler(t *testing.T) {
	const file = "main.go"
	const key = "pkg.FuncLit:main.go:10:30"
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	meta.LitDispatch = map[string]metadata.DispatchScope{
		key: {
			File: meta.StringPool.Get(file),
			Body: metadata.Block{
				Kind: metadata.BlockFuncLit,
				// The literal's body opens on the SAME line as the
				// registration call that carries it.
				StartLine: 10, StartCol: 70,
				EndLine: 20, EndCol: 3,
			},
			Branches: []metadata.MethodBranch{
				{Methods: []string{"GET"}, StartLine: 12, EndLine: 13},
				{Methods: []string{"POST"}, StartLine: 14, EndLine: 16},
			},
		},
	}
	route := &RouteInfo{
		Path: "/users", Method: "POST",
		Function: key, Package: "pkg", Metadata: meta,
		Response: map[string]*ResponseInfo{
			"200": {StatusCode: 200, BodyType: "User", File: file, Line: 12},
			"201": {StatusCode: 201, File: file, Line: 15},
			// The default arm's 405: inside the literal, in no arm.
			"405": {StatusCode: 405, File: file, Line: 18},
			// A second closure further down the same file: outside THIS
			// literal, so it is not one of its arms' bodies either.
			"418": {StatusCode: 418, BodyType: "Teapot", File: file, Line: 30},
		},
	}

	got := splitMethodDispatchRoutes([]*RouteInfo{route})
	byMethod := map[string]*RouteInfo{}
	for _, r := range got {
		byMethod[r.Method] = r
	}
	if len(got) != 2 || byMethod["GET"] == nil || byMethod["POST"] == nil {
		t.Fatalf("want a GET and a POST route, got %d: %v", len(got), byMethod)
	}
	if _, ok := byMethod["GET"].Response["200"]; !ok {
		t.Error("GET should own the 200 written in its arm")
	}
	if _, ok := byMethod["GET"].Response["201"]; ok {
		t.Error("GET must not carry the POST arm's 201")
	}
	for _, m := range []string{"GET", "POST"} {
		if _, ok := byMethod[m].Response["405"]; ok {
			t.Errorf("%s must not carry the default arm's 405", m)
		}
		// Outside the literal with no chain to place it: shared, as for any
		// body whose arm cannot be determined.
		if _, ok := byMethod[m].Response["418"]; !ok {
			t.Errorf("%s should keep the body written outside the literal", m)
		}
	}
}

// A response written in a CALLEE is attributed by the call site in the arm that
// reached it — the statement's own position is in another function and says
// nothing about the verb (issue #382).
func TestSplitRouteByMethodBranches_AttributesByChain(t *testing.T) {
	const file = "main.go"
	scope := handlerScope{
		file:  file,
		start: codePos{file: file, line: 10, col: 70},
		end:   codePos{file: file, line: 20, col: 3},
	}
	branches := []metadata.MethodBranch{
		{Methods: []string{"GET"}, StartLine: 12, EndLine: 13},
		{Methods: []string{"POST"}, StartLine: 14, EndLine: 16},
	}
	// Both bodies are written in handlers.go, one frame down; the arm is only
	// visible in EntrySites.
	route := &RouteInfo{
		Path: "/users", Method: "POST",
		Response: map[string]*ResponseInfo{
			"200": {StatusCode: 200, BodyType: "User", File: "handlers.go", Line: 5,
				EntrySites: []codePos{{file: file, line: 13, col: 4}, {file: "handlers.go", line: 5, col: 2}}},
			"201": {StatusCode: 201, File: "handlers.go", Line: 12,
				EntrySites: []codePos{{file: file, line: 15, col: 4}, {file: "handlers.go", line: 12, col: 2}}},
		},
		requestReads: []*RequestInfo{{BodyType: "CreateReq", File: "handlers.go", Line: 10,
			EntrySites: []codePos{{file: file, line: 15, col: 4}, {file: "handlers.go", line: 10, col: 2}}}},
	}
	got := splitRouteByMethodBranches(route, branches, scope)
	byMethod := map[string]*RouteInfo{}
	for _, r := range got {
		byMethod[r.Method] = r
	}
	get, post := byMethod["GET"], byMethod["POST"]
	if get == nil || post == nil {
		t.Fatalf("want GET and POST, got %v", byMethod)
	}
	if _, ok := get.Response["200"]; !ok {
		t.Error("the 200 was reached from the GET arm, so GET should own it")
	}
	if _, ok := get.Response["201"]; ok {
		t.Error("the 201 was reached from the POST arm; GET must not carry it")
	}
	if get.Request != nil {
		t.Error("the request body was decoded under the POST arm; GET must not carry it")
	}
	if post.Request == nil {
		t.Error("POST should carry the request body decoded in its arm")
	}
}

// A registration that named its verb is not split — the router sends it that
// verb only — but the other arms' bodies are dead for it and must not be
// documented on it.
func TestSplitMethodDispatchRoutes_ExplicitMethodScopedToArm(t *testing.T) {
	const file = "h.go"
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	meta.Packages = map[string]*metadata.Package{
		"pkg": {Files: map[string]*metadata.File{
			file: {Functions: map[string]*metadata.Function{
				"h": {
					Position: meta.StringPool.Get(file + ":1:1"),
					EndLine:  10,
					MethodDispatch: []metadata.MethodBranch{
						{Methods: []string{"GET"}, StartLine: 2, EndLine: 3},
						{Methods: []string{"POST"}, StartLine: 4, EndLine: 6},
					},
				},
			}},
		}},
	}
	route := &RouteInfo{
		Path: "/x", Method: "GET", MethodExplicit: true, // e.g. router.GET("/x", h)
		Function: "pkg.h", Package: "pkg", Metadata: meta,
		Response: map[string]*ResponseInfo{
			"200": {StatusCode: 200, BodyType: "User", File: file, Line: 2},
			"201": {StatusCode: 201, File: file, Line: 5},
		},
		requestReads: []*RequestInfo{{BodyType: "CreateReq", File: file, Line: 5}},
	}
	got := splitMethodDispatchRoutes([]*RouteInfo{route})
	if len(got) != 1 || got[0].Method != "GET" {
		t.Fatalf("explicit-method route must not split; got %d routes %+v", len(got), got)
	}
	if got[0].OperationIDSuffix != "" {
		t.Errorf("a route that did not split must keep its operationId, got suffix %q", got[0].OperationIDSuffix)
	}
	if _, ok := got[0].Response["200"]; !ok {
		t.Error("GET should keep the 200 written in the GET arm")
	}
	if _, ok := got[0].Response["201"]; ok {
		t.Error("GET must not document the POST arm's 201")
	}
	if got[0].Request != nil {
		t.Error("GET must not document the POST arm's request body")
	}

	// A verb the switch does not name says nothing about this route: nothing is
	// scoped away rather than everything (golden rule #7).
	route.Method = "PATCH"
	got = splitMethodDispatchRoutes([]*RouteInfo{route})
	if len(got) != 1 || got[0] != route {
		t.Fatalf("a verb with no arm must pass the route through untouched, got %+v", got)
	}
}

func TestHandlerScopeContains(t *testing.T) {
	scope := handlerScope{
		file:  "main.go",
		start: codePos{file: "main.go", line: 10, col: 70},
		end:   codePos{file: "main.go", line: 20, col: 3},
	}
	cases := []struct {
		name string
		pos  codePos
		want bool
	}{
		// The registration call shares the literal's opening line but is
		// written before it — a line-only test would call this inside.
		{"registration call on the opening line", codePos{file: "main.go", line: 10, col: 2}, false},
		{"inside the body", codePos{file: "main.go", line: 15, col: 4}, true},
		{"on the closing line, before the brace", codePos{file: "main.go", line: 20, col: 2}, true},
		{"after the closing brace", codePos{file: "main.go", line: 20, col: 40}, false},
		{"below the literal", codePos{file: "main.go", line: 30, col: 2}, false},
		{"another file", codePos{file: "other.go", line: 15, col: 4}, false},
		{"no position", codePos{}, false},
	}
	for _, c := range cases {
		if got := scope.contains(c.pos); got != c.want {
			t.Errorf("%s: contains(%+v) = %v, want %v", c.name, c.pos, got, c.want)
		}
	}
	// A declaration with no recorded EndLine falls back to its whole file, the
	// behaviour before ranges existed.
	whole := wholeFileScope("main.go")
	if !whole.contains(codePos{file: "main.go", line: 900, col: 1}) {
		t.Error("a scope with no end line must cover its whole file")
	}
}

func TestParsePosition(t *testing.T) {
	cases := []struct {
		in   string
		file string
		line int
		col  int
	}{
		{"/a/b/x.go:10:5", "/a/b/x.go", 10, 5},
		{`C:\a\x.go:10:20`, `C:\a\x.go`, 10, 20},
		{"nocolon", "nocolon", 0, 0},
	}
	for _, c := range cases {
		file, line, col := parsePosition(c.in)
		if file != c.file || line != c.line || col != c.col {
			t.Errorf("parsePosition(%q) = %q,%d,%d; want %q,%d,%d",
				c.in, file, line, col, c.file, c.line, c.col)
		}
	}
}

// TestSplitMethodDispatchRoutes_MethodHandler drives the split for a handler
// that is a METHOD. Methods are not in file.Functions, and their record carries
// no line range, so the dispatch travels on the declaration as a DispatchScope
// (issue #427).
func TestSplitMethodDispatchRoutes_MethodHandler(t *testing.T) {
	const file = "h.go"
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	dispatch := &metadata.DispatchScope{
		File: meta.StringPool.Get(file),
		Body: metadata.Block{
			StartLine: 10, StartCol: 50,
			EndLine: 20, EndCol: 2,
		},
		Branches: []metadata.MethodBranch{
			{Methods: []string{"GET"}, StartLine: 12, EndLine: 13},
			{Methods: []string{"POST"}, StartLine: 14, EndLine: 16},
		},
	}
	meta.Packages = map[string]*metadata.Package{
		"pkg": {Files: map[string]*metadata.File{
			file: {Types: map[string]*metadata.Type{
				"H": {
					Name: meta.StringPool.Get("H"),
					Methods: []metadata.Method{
						{
							Name:     meta.StringPool.Get("Users"),
							Receiver: meta.StringPool.Get("H"),
							Position: meta.StringPool.Get(file + ":10:1"),
							Dispatch: dispatch,
						},
						{
							Name:     meta.StringPool.Get("Plain"),
							Receiver: meta.StringPool.Get("H"),
							Position: meta.StringPool.Get(file + ":30:1"),
						},
					},
				},
			}},
		}},
	}

	route := &RouteInfo{
		Path: "/users", Method: "POST",
		// The value-receiver render: the package is separated by TypeSep, which
		// the resolution has to normalise before it can split off the receiver.
		Function: "pkg" + TypeSep + "H.Users", Package: "pkg", Metadata: meta,
		Response: map[string]*ResponseInfo{
			"200": {StatusCode: 200, BodyType: "User", File: file, Line: 12},
			"201": {StatusCode: 201, File: file, Line: 15},
			"405": {StatusCode: 405, File: file, Line: 18}, // default arm
		},
	}

	got := splitMethodDispatchRoutes([]*RouteInfo{route})
	byMethod := map[string]*RouteInfo{}
	for _, r := range got {
		byMethod[r.Method] = r
	}
	if len(got) != 2 || byMethod["GET"] == nil || byMethod["POST"] == nil {
		t.Fatalf("want a GET and a POST route, got %d: %v", len(got), byMethod)
	}
	if _, ok := byMethod["GET"].Response["200"]; !ok {
		t.Error("GET should own the 200 written in its arm")
	}
	if _, ok := byMethod["POST"].Response["201"]; !ok {
		t.Error("POST should own the 201 written in its arm")
	}
	if _, ok := byMethod["GET"].Response["201"]; ok {
		t.Error("GET must not carry the POST arm's 201")
	}
	for _, m := range []string{"GET", "POST"} {
		if _, ok := byMethod[m].Response["405"]; ok {
			t.Errorf("%s must not carry the default arm's 405", m)
		}
	}

	// A method that does not dispatch leaves its route alone.
	plain := &RouteInfo{
		Path: "/plain", Method: "POST",
		Function: "pkg.H.Plain", Package: "pkg", Metadata: meta,
	}
	if got := splitMethodDispatchRoutes([]*RouteInfo{plain}); len(got) != 1 || got[0] != plain {
		t.Errorf("a non-dispatching method handler must pass through unchanged, got %+v", got)
	}
}

// A recorded scope naming no verb is not a dispatch: the route passes through
// rather than being "split" into zero operations.
func TestDispatchScopeOfEmptyBranches(t *testing.T) {
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	branches, scope := dispatchScopeOf(meta, metadata.DispatchScope{File: meta.StringPool.Get("h.go")})
	if branches != nil || scope.file != "" {
		t.Errorf("an armless scope must answer as no dispatch, got %v / %+v", branches, scope)
	}
}

func TestApplyUpgradeMethod(t *testing.T) {
	routes := []*RouteInfo{
		{Path: "/default", Method: "POST", MethodGuessed: true, Connection: ConnectionWebSocket},
		{Path: "/named", Method: "PUT", MethodGuessed: true, Connection: ConnectionWebSocket},
		{Path: "/explicit", Method: "POST", MethodExplicit: true, Connection: ConnectionWebSocket},
		{Path: "/arm", Method: "POST", Connection: ConnectionWebSocket},
		{Path: "/plain", Method: "POST", MethodGuessed: true},
		{Path: "/sse", Method: "POST", MethodGuessed: true, Connection: ConnectionKind("sse")},
	}
	applyUpgradeMethod(routes)
	want := []string{"GET", "GET", "POST", "POST", "POST", "POST"}
	for i, r := range routes {
		if r.Method != want[i] {
			t.Errorf("%s: method = %s, want %s", r.Path, r.Method, want[i])
		}
	}
}

// An arm is its body: what stands beside it on its first or last line is not in
// it (`if err := bind(); get { … }; bind()`).
func TestLineRangeHoldsByColumn(t *testing.T) {
	arm := lineRange{start: 3, end: 3, startCol: 20, endCol: 30}
	for _, tc := range []struct {
		line, col     int
		holds, before bool
	}{
		{3, 5, false, false},  // the init or the condition
		{3, 25, true, false},  // the body
		{3, 34, false, true},  // a statement after the closing brace
		{2, 25, false, false}, // another line
		{4, 1, false, true},
	} {
		p := codePos{file: "h.go", line: tc.line, col: tc.col}
		if arm.holds(p) != tc.holds || arm.before(p) != tc.before {
			t.Errorf("%d:%d: holds %v before %v, want %v %v", tc.line, tc.col, arm.holds(p), arm.before(p), tc.holds, tc.before)
		}
	}
}
