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
	"regexp"
	"testing"
)

// TestDefaultHttprouterConfig pins the httprouter preset's shape (issue #378):
// every registration and security pattern is scoped to httprouter's Router,
// the verb methods match httprouter's capitalised spelling only, Handle and
// its adapters read the verb from argument 0, and path parameters come from
// Params.ByName rather than r.PathValue, which httprouter never fills.
func TestDefaultHttprouterConfig(t *testing.T) {
	cfg := DefaultHttprouterConfig()
	recv := regexp.MustCompile(httprouterRouterRecv)
	for _, r := range []string{"github.com/julienschmidt/httprouter.*Router", "github.com/julienschmidt/httprouter.Router"} {
		if !recv.MatchString(r) {
			t.Errorf("router receiver regex does not match %q", r)
		}
	}
	if recv.MatchString("github.com/ehabterra/apispec/testdata/httprouter.fakeRouter") {
		t.Error("router receiver regex matches a project type")
	}

	matching := func(call string) []RoutePattern {
		var out []RoutePattern
		for _, p := range cfg.Framework.RoutePatterns {
			if regexp.MustCompile(p.CallRegex).MatchString(call) {
				out = append(out, p)
			}
		}
		return out
	}
	for _, call := range []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD"} {
		ps := matching(call)
		if len(ps) != 1 || !ps[0].MethodFromCall || ps[0].PathArgIndex != 0 || ps[0].HandlerArgIndex != 1 {
			t.Errorf("%s: want one verb-from-call pattern (path 0, handler 1), got %+v", call, ps)
		}
	}
	for _, call := range []string{"Handle", "Handler", "HandlerFunc"} {
		ps := matching(call)
		if len(ps) != 1 || !ps[0].MethodFromArg || ps[0].MethodArgIndex != 0 || ps[0].PathArgIndex != 1 || ps[0].HandlerArgIndex != 2 {
			t.Errorf("%s: want one verb-from-arg pattern (method 0, path 1, handler 2), got %+v", call, ps)
		}
	}
	for _, call := range []string{"Get", "Lookup", "ServeFiles", "HandleFunc", "Handlers"} {
		if ps := matching(call); len(ps) != 0 {
			t.Errorf("%s: want no route pattern, got %+v", call, ps)
		}
	}
	for _, p := range cfg.Framework.RoutePatterns {
		if p.RecvTypeRegex != httprouterRouterRecv {
			t.Errorf("route pattern %q is not scoped to the router: %q", p.CallRegex, p.RecvTypeRegex)
		}
	}
	for _, p := range cfg.Framework.SecurityPatterns {
		if p.RecvTypeRegex != httprouterRouterRecv || p.Scope != SecurityScopeWrapper {
			t.Errorf("security pattern %q: want a router-scoped wrapper, got %+v", p.CallRegex, p)
		}
	}

	var byName, pathValue bool
	for _, p := range cfg.Framework.ParamPatterns {
		switch p.CallRegex {
		case "^ByName$":
			byName = p.ParamIn == "path" && p.ParamArgIndex == 0 &&
				regexp.MustCompile(p.RecvTypeRegex).MatchString("github.com/julienschmidt/httprouter.Params")
		case "^PathValue$":
			pathValue = true
		}
	}
	if !byName {
		t.Error("want a ByName path-parameter pattern on httprouter.Params")
	}
	if pathValue {
		t.Error("PathValue must not be a path-parameter source: httprouter never sets it")
	}
	// An empty writer list silently disables the whole response side.
	if len(cfg.Framework.ResponseContext.WriterTypeRegexes) == 0 {
		t.Error("WriterTypeRegexes is empty")
	}
	if len(cfg.Framework.ResponsePatterns) != len(DefaultHTTPConfig().Framework.ResponsePatterns) {
		t.Error("httprouter handlers answer like net/http handlers: the response patterns should be net/http's")
	}

	if got := DefaultConfigForFramework("httprouter"); len(got.Framework.RoutePatterns) == 0 ||
		got.Framework.RoutePatterns[0].RecvTypeRegex != httprouterRouterRecv {
		t.Error(`DefaultConfigForFramework("httprouter") does not return the httprouter config`)
	}
}

// TestDefaultHTTPConfigKeepsPathValue guards the split that let httprouter
// share net/http's request parameter reads: ServeMux does fill PathValue, so
// its own config must still read it.
func TestDefaultHTTPConfigKeepsPathValue(t *testing.T) {
	for _, p := range DefaultHTTPConfig().Framework.ParamPatterns {
		if p.CallRegex == "^PathValue$" && p.ParamIn == "path" {
			return
		}
	}
	t.Error("DefaultHTTPConfig lost its PathValue path-parameter pattern")
}
