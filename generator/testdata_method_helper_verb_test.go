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

package generator

import (
	"maps"
	"slices"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// helperRoutes maps "VERB /path" to the component its 200 answers with, ""
// where the body is not pinned. "In>Item" pins the request body too, and
// ">Item" pins that there is none.
type helperRoutes map[string]string

// assertHelperRoutes checks a fixture documents exactly want: nothing missing,
// no phantom POST beside the registered verb, no placeholder path, and the body
// of the handler each route was registered with rather than a neighbour's.
// It returns the operations by route.
func assertHelperRoutes(t *testing.T, out *spec.OpenAPISpec, want helperRoutes) map[string]*intspec.Operation {
	t.Helper()
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	got := map[string]*intspec.Operation{}
	for path, item := range out.Paths {
		for verb, op := range map[string]*intspec.Operation{
			"GET": item.Get, "POST": item.Post, "PUT": item.Put, "DELETE": item.Delete,
			"PATCH": item.Patch, "OPTIONS": item.Options, "HEAD": item.Head,
		} {
			if op != nil {
				got[verb+" "+path] = op
			}
		}
	}
	for _, route := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[route]; !ok {
			t.Errorf("unexpected route %s", route)
		}
	}
	for _, route := range slices.Sorted(maps.Keys(want)) {
		op := got[route]
		if op == nil {
			t.Errorf("route %s missing", route)
			continue
		}
		in, body, pinned := strings.Cut(want[route], ">")
		if !pinned {
			in, body = "", in
		}
		switch {
		case pinned && in == "" && op.RequestBody != nil:
			t.Errorf("%s reads a request body (%q), want none", route, requestComponent(op))
		case in != "" && requestComponent(op) != in:
			t.Errorf("%s reads request body %q, want %q", route, requestComponent(op), in)
		}
		if body == "" {
			continue
		}
		media, ok := op.Responses["200"].Content["application/json"]
		if !ok || media.Schema == nil {
			t.Errorf("%s documents no 200 body, want %s", route, body)
			continue
		}
		if !strings.HasSuffix(media.Schema.Ref, "_"+body) {
			t.Errorf("%s answers %q, want a ref to %s", route, media.Schema.Ref, body)
		}
	}
	return got
}

// assertUndescribed checks that routes whose handler is picked at run time take
// nothing from the handler their helper was called with: create has a doc
// comment and answers Item, so a summary or a 200 here is create's.
func assertUndescribed(t *testing.T, ops map[string]*intspec.Operation, routes ...string) {
	t.Helper()
	for _, route := range routes {
		op := ops[route]
		if op == nil {
			t.Errorf("route %s missing", route)
			continue
		}
		if op.Summary != "" {
			t.Errorf("%s is described as %q, want no summary", route, op.Summary)
		}
		if _, ok := op.Responses["200"]; ok {
			t.Errorf("%s answers 200, want no known response", route)
		}
	}
}

// requestComponent names the component an operation's JSON request body refers
// to, without its package, or "" when it reads none.
func requestComponent(op *intspec.Operation) string {
	if op.RequestBody == nil {
		return ""
	}
	media, ok := op.RequestBody.Content["application/json"]
	if !ok || media.Schema == nil {
		return ""
	}
	return media.Schema.Ref[strings.LastIndex(media.Schema.Ref, "_")+1:]
}

// TestTestdata_MethodHelperVerb covers methods of a project type that register
// the path and handler they are handed under a verb of their own (issue #850):
//
//	func (s *srv) one(p string, f http.HandlerFunc) { s.r.Get(p, f) }
//
// Each was documented as POST, and one registering several routes kept the
// first alone, with another's response on it.
func TestTestdata_MethodHelperVerb(t *testing.T) {
	t.Run("chi", func(t *testing.T) {
		out := loadTestdata(t, "method_helper_verb_chi", spec.DefaultChiConfig())
		ops := assertHelperRoutes(t, out, helperRoutes{
			// One route: the verb is the call's name or an argument, at any
			// number of wrappers' distance.
			"GET /one": "Item", "GET /one/again": "Got",
			"PUT /constant": "Item", "PATCH /project": "Item",
			"GET /outer": "Item", "GET /promoted": "Item", "GET /embedded": "Item",
			"DELETE /kit/remove": "Item",
			"PUT /same":          "Item",

			// Several routes, each under its own verb, path and handler.
			"GET /two": "Item", "GET /two/get": "Got",
			"GET /two/again": "Item", "GET /two/again/get": "Got",
			"DELETE /own": "Item", "GET /own/own": "Got",
			"GET /m": "Out", "GET /m/get": "Got",
			"GET /pair": "Got", "DELETE /pair": "Item",
			"GET /branch": "Item", "POST /branch": "Item",
			"GET /nested": "Item", "GET /nested/sub/leaf": "Got",
			"GET /helper": "Item", "GET /kit/ready": "Extra",
			"GET /method": "Item", "GET /kit/health": "Extra",
			"PUT /kit/pair": "Item", "GET /kit/pair/extra": "Extra",

			// The handler reaches chi through two functions, for a method and
			// a plain function alike.
			"GET /stacked": "Item", "GET /stacked/get": "Got",
			"GET /plain/stacked": "Item", "GET /plain/stacked/get": "Got",

			// Verb methods over one helper that registers two routes: each
			// route reads and answers as the handler of its own call site.
			"GET /slashed/a": ">Got", "GET /slashed/a/": ">Got",
			"POST /slashed/b": "In>Item", "POST /slashed/b/": "In>Item",
			"GET /crossed/a": ">Got", "OPTIONS /crossed/a": ">",
			"POST /crossed/b": "In>Item", "OPTIONS /crossed/b": ">",
			// Not the function create its parameter is named after.
			"POST /crossed/other": ">Item", "OPTIONS /crossed/other": ">",
			"GET /crossed/produced": ">Out", "OPTIONS /crossed/produced": ">",
			"PUT /crossed/value": ">Out", "OPTIONS /crossed/value": ">",
			"PUT /crossed/converted": "In>Item", "OPTIONS /crossed/converted": ">",
			// Wrapped in a middleware on the way, or where it is registered.
			"PATCH /crossed/wrapped": ">Item", "OPTIONS /crossed/wrapped": ">",
			"DELETE /crossed/inside": ">Item", "OPTIONS /crossed/inside": ">",
			"PATCH /crossed/wrapped/create": "In>Item", "OPTIONS /crossed/wrapped/create": ">",
			"DELETE /crossed/inside/create": "In>Item", "OPTIONS /crossed/inside/create": ">",
			// Converted or wrapped in the registration that binds it: the
			// handler of the call site, never A, the one ServeHTTP there is.
			"POST /adapted/convert": "In>Item", "OPTIONS /adapted/convert": ">",
			"POST /adapted/convert/get": ">Got", "OPTIONS /adapted/convert/get": ">",
			"POST /adapted/convert-in": "In>Item", "OPTIONS /adapted/convert-in": ">",
			"POST /adapted/convert-in/get": ">Got", "OPTIONS /adapted/convert-in/get": ">",
			"POST /adapted/wrap": "In>Item", "OPTIONS /adapted/wrap": ">",
			"POST /adapted/wrap/get": ">Got", "OPTIONS /adapted/wrap/get": ">",
			"POST /adapted/twice": "In>Item", "OPTIONS /adapted/twice": ">",
			"POST /adapted/twice/get": ">Got", "OPTIONS /adapted/twice/get": ">",
			"POST /direct/wrapped": "In>Item", "POST /direct/wrapped/get": ">Got",
			"POST /plain/convert": "In>Item", "OPTIONS /plain/convert": ">",
			"POST /plain/convert/get": ">Got", "OPTIONS /plain/convert/get": ">",
			"POST /plain/wrap": "In>Item", "OPTIONS /plain/wrap": ">",
			"POST /plain/wrap/get": ">Got", "OPTIONS /plain/wrap/get": ">",
			// An adapter of two arguments, one converted.
			"POST /plain/tagged": "In>Item",
			// Of two handlers neither is taken for the route's, and the call stays.
			"POST /plain/either": "",
			// A closure of the caller's is followed to its verbs.
			"GET /plain/wrap/closure": ">Got", "DELETE /plain/wrap/closure": ">",
			// The function a middleware is given can be a method, one of
			// another package, or a literal.
			"POST /direct/method": "In>Item", "POST /direct/package": "Extra>Extra",
			"POST /direct/literal": "In>Got",
			// A handler picked at run time, in a variable named like the
			// function create, whose bodies are not the route's.
			"POST /plain/wrap/chosen": ">", "OPTIONS /plain/wrap/chosen": ">",
			// Nor are they when it is converted.
			"POST /adapted/chosen": ">", "OPTIONS /adapted/chosen": ">",
			// A variable named like the parameter holds another handler.
			"POST /adapted/replaced": ">", "PUT /adapted/replaced": ">",
			"POST /adapted/replaced/one": ">", "POST /adapted/replaced/late": ">",
			"POST /adapted/replaced/var": ">", "PUT /adapted/replaced/var": ">",
			"POST /adapted/replaced/each": ">",
			// KNOWN GAP: an http.Handler nothing can be read from answers as
			// A, the one type with a ServeHTTP. Pin ">" when it does not.
			"POST /adapted/replaced/value": ">Out",
			// Unless it was made from the parameter.
			"POST /adapted/rewrapped": "In>Item", "POST /adapted/asserted": "In>Item",
			"POST /adapted/rewrapped/twice": "In>Item", "PUT /adapted/rewrapped/twice": "In>Item",
			"POST /adapted/rewrapped/var": "In>Item", "PUT /adapted/rewrapped/var": "In>Item",
			"POST /adapted/rewrapped/value": "In>Item",
			"POST /plain/asserted":          "In>Item",
			// A literal's parameter named like a function holds another one
			// too.
			"POST /literal/wrap": ">", "OPTIONS /literal/wrap": ">",
			"POST /kit/both": "In>Item", "PUT /kit/both": "In>Item",

			// A verb read at run time falls to the default, as in a plain
			// function, and adds nothing beside a verb that is known.
			"POST /runtime": "Item", "POST /plain/runtime": "Item",
			"PUT /mixed": "Item",

			// The registration decides the verb, not the method's name.
			"POST /named": "Item", "DELETE /delete": "Item",

			// Shapes that always resolved.
			"GET /methods": "Item", "POST /methods": "Item",
			"GET /every": "", "PUT /every": "", "GET /every/one": "Item",
			"GET /suffixed/a": "Item",
			"GET /plain/one":  "Item",
			"GET /plain/two":  "Item", "GET /plain/two/get": "Got",
		})
		// A wrapped parameter is described by the function its caller passed.
		for route, want := range map[string]string{
			"POST /plain/wrap":   "create reads a request body as well.",
			"POST /plain/tagged": "create reads a request body as well.",
			"POST /plain/either": "either serves one of the two, and which is not known.",
		} {
			if op := ops[route]; op == nil || op.Summary != want {
				t.Errorf("%s: want the summary %q, got %+v", route, want, op)
			}
		}
		assertUndescribed(t, ops, "POST /adapted/replaced", "PUT /adapted/replaced",
			"POST /adapted/replaced/one", "POST /adapted/replaced/late",
			"POST /adapted/replaced/var", "PUT /adapted/replaced/var",
			"POST /adapted/replaced/each",
			"POST /plain/wrap/chosen", "POST /adapted/chosen", "POST /literal/wrap")
	})

	t.Run("gin", func(t *testing.T) {
		out := loadTestdata(t, "method_helper_verb_gin", spec.DefaultGinConfig())
		ops := assertHelperRoutes(t, out, helperRoutes{
			"GET /add": "Item", "GET /add/{id}": "Got",
			"PUT /chain": "Item", // the last of the chain, not the middleware
			"GET /outer": "Item",
			"GET /two":   "Item", "GET /two/get": "Got",
			"PATCH /attach": "Item", "GET /attach/get": "Got",
			"GET /listed": "Item", "PUT /listed": "Item",
			"GET /pair": "Got", "DELETE /pair": "Item",
			"GET /branch": "Item", "POST /branch": "Item",
			"POST /named": "Item", "DELETE /delete": "Item",
			"PATCH /methods": "Item",
			"GET /every":     "", "PUT /every": "",
			"DELETE /kit/remove": "Item",
			"PUT /kit/pair":      "Item", "GET /kit/pair/extra": "Extra",
			"GET /plain/two": "Item", "GET /plain/two/get": "Got",

			// A group held in a variable keeps its prefix and the handler.
			"GET /v1/grouped": "Item",
			// The chain reaches gin through two calls, as a slice or with a
			// middleware put in front of the caller's handler.
			"GET /crossed/a": ">Got", "OPTIONS /crossed/a": ">",
			"GET /crossed/b": ">Item", "OPTIONS /crossed/b": ">",
			"POST /crossed/c": "In>Item", "OPTIONS /crossed/c": ">",
			"PUT /crossed/d": "In>Item", "OPTIONS /crossed/d": ">",
			// A slice of its own, named like the variadic parameter, is not
			// what the caller passed, handed on or registered as it is.
			"DELETE /crossed/replaced": ">", "OPTIONS /crossed/replaced": ">",
			"PATCH /crossed/replaced/on": ">", "OPTIONS /crossed/replaced/on": ">",
			// One that extends the parameter is.
			"DELETE /crossed/extended": "In>Item", "OPTIONS /crossed/extended": ">",
			"PATCH /crossed/extended/on": "In>Item", "OPTIONS /crossed/extended/on": ">",
			// One handler or a chain that ends in it, at the same argument.
			"GET /mixed/one": "In>Item", "POST /mixed/chain": "In>Item",
			"PUT /mixed/sealed": "In>Item", "PUT /mixed/tail": "In>Item",
			// /webdav registers PROPFIND alone, which no operation can hold.
		})
		assertUndescribed(t, ops, "DELETE /crossed/replaced", "PATCH /crossed/replaced/on")
		// The bodies follow the whole chain; the summary is the one handler's
		// the route was read to have, and the middleware has one of its own.
		for _, route := range []string{"GET /mixed/one", "POST /mixed/chain", "PUT /mixed/sealed", "PUT /mixed/tail"} {
			if op := ops[route]; op != nil && op.Summary != "create reads a request body as well." {
				t.Errorf("%s is described as %q, want create's comment", route, op.Summary)
			}
		}
	})

	t.Run("net/http", func(t *testing.T) {
		out := loadTestdata(t, "method_helper_verb_nethttp", spec.DefaultHTTPConfig())
		assertHelperRoutes(t, out, helperRoutes{
			"GET /one": "Item", "GET /one/{id}": "Got",
			"PUT /local": "Item", "GET /constant": "Item", "GET /outer": "Item",
			"GET /two": "Item", "GET /two/get": "Got",
			"GET /m": "Out", "GET /m/get": "Got",
			"GET /pair": "Got", "DELETE /pair": "Item",
			"GET /branch": "Item", "POST /branch": "Item",
			// The caller writes the verb, or the handler dispatches on it.
			"PATCH /whole/{rest}": "Item",
			"GET /dispatch":       "", "PUT /dispatch": "",
			"POST /named": "Item", "DELETE /delete": "Item",
			// /trace serves TRACE alone, which no operation here holds.
			"GET /crossed/a": ">Got", "OPTIONS /crossed/a": ">",
			"POST /crossed/b": "In>Item", "OPTIONS /crossed/b": ">",
			// Converted or wrapped on the way to the mux.
			"POST /adapted/convert": "In>Item", "OPTIONS /adapted/convert": ">",
			"POST /adapted/convert/get": ">Got", "OPTIONS /adapted/convert/get": ">",
			"POST /adapted/convert-in": "In>Item", "OPTIONS /adapted/convert-in": ">",
			"POST /adapted/convert-in/get": ">Got", "OPTIONS /adapted/convert-in/get": ">",
			"POST /adapted/wrap": "In>Item", "OPTIONS /adapted/wrap": ">",
			"POST /adapted/wrap/get": ">Got", "OPTIONS /adapted/wrap/get": ">",
			"POST /adapted/wrap-func": "In>Item", "OPTIONS /adapted/wrap-func": ">",
			"POST /adapted/wrap-func/get": ">Got", "OPTIONS /adapted/wrap-func/get": ">",
			"POST /adapted/wrap-on": "In>Item", "OPTIONS /adapted/wrap-on": ">",
			"POST /adapted/wrap-on/get": ">Got", "OPTIONS /adapted/wrap-on/get": ">",
			"POST /adapted/each": "In>Item", "POST /plain/each": "In>Item",
			"POST /direct/wrapped": "In>Item", "POST /direct/wrapped/get": ">Got",
			"GET /plain/two": "Item", "GET /plain/two/get": "Got",
		})
	})

	t.Run("mux", func(t *testing.T) {
		out := loadTestdata(t, "method_helper_verb_mux", spec.DefaultMuxConfig())
		assertHelperRoutes(t, out, helperRoutes{
			"DELETE /one": "Item", "PUT /lead": "Item", "DELETE /outer": "Item",
			"PATCH /reg":  "Item",
			"DELETE /two": "Item", "GET /two/get": "Got",
			"DELETE /pair": "Item", "GET /pair": "Got",
			"PUT /v1/under": "Item",
			"GET /get":      "Item",

			// The handler of the call site, converted or wrapped on the way to
			// a registration whose verb is a link after it, in a helper and in
			// main itself; never A, the one ServeHTTP there is.
			"POST /crossed/b": "In>Item", "OPTIONS /crossed/b": ">",
			"POST /crossed/b/get": ">Got", "OPTIONS /crossed/b/get": ">",
			"POST /crossed/wrap-on": "In>Item", "OPTIONS /crossed/wrap-on": ">",
			"POST /crossed/wrap-on/get": ">Got", "OPTIONS /crossed/wrap-on/get": ">",
			"POST /crossed/convert": "In>Item", "OPTIONS /crossed/convert": ">",
			"POST /crossed/convert/get": ">Got", "OPTIONS /crossed/convert/get": ">",
			"POST /crossed/convert-in": "In>Item", "OPTIONS /crossed/convert-in": ">",
			"POST /crossed/convert-in/get": ">Got", "OPTIONS /crossed/convert-in/get": ">",
			"POST /crossed/wrap": "In>Item", "OPTIONS /crossed/wrap": ">",
			"POST /crossed/wrap/get": ">Got", "OPTIONS /crossed/wrap/get": ">",
			"POST /crossed/wrap-func": "In>Item", "OPTIONS /crossed/wrap-func": ">",
			"POST /crossed/wrap-func/get": ">Got", "OPTIONS /crossed/wrap-func/get": ">",
			"GET /value": ">Out", "POST /direct/converted": "In>Item",
			"POST /direct/wrapped": "In>Item", "POST /direct/wrapped/get": ">Got",
			"POST /direct/wrapped-func": "In>Item", "POST /direct/wrapped-func/get": ">Got",
			"POST /direct/lead": "In>Item",
		})
	})
}
