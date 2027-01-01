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
	"fmt"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// methodGuardSource serves a POST through a middleware, wired by a function
// variable, that reads q as guard says.
const methodGuardSource = `package main

import (
	"net/http"
	"net/url"
)

var _ url.URL

const lower = "post"

func mw(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		%s
		next.ServeHTTP(w, r)
	})
}

func h(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }

func main() {
	mux := http.NewServeMux()
	wrap := mw
	mux.Handle("POST /x", wrap(h))
	_ = http.ListenAndServe(":8080", mux)
}
`

func assertGuardedQuery(t *testing.T, name, guard string, documented bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		out := generateSource(t, "", fmt.Sprintf(methodGuardSource, guard), spec.DefaultHTTPConfig())
		op := opFor(pathItem(t, out, "/x"), "POST")
		if op == nil {
			t.Fatal("POST /x is not documented")
		}
		if got := len(op.Parameters) > 0; got != documented {
			t.Errorf("query parameter documented: %v, want %v", got, documented)
		}
	})
}

// A parameter is left out only for a verb that cannot reach its read: not when
// the request is rewritten whole, nor on a verb spelled unlike the request's.
func TestMethodGuardWritesAndSpelling(t *testing.T) {
	const read = `_ = r.URL.Query().Get("q")`
	assertGuardedQuery(t, "guarded", `if r.Method == "GET" { `+read+` }`, false)
	assertGuardedQuery(t, "whole write", `*r = http.Request{Method: "GET", URL: r.URL}
		if r.Method == "GET" { `+read+` }`, true)
	assertGuardedQuery(t, "lower case else", `if r.Method == "post" { } else { `+read+` }`, true)
	assertGuardedQuery(t, "lower case constant", `if r.Method == "GET" { }; if r.Method != lower { `+read+` }`, true)
	// A test of any other request, or of one the function may have replaced,
	// says nothing about the request served.
	const seed = `other, _ := http.NewRequest("GET", "/", nil); `
	assertGuardedQuery(t, "another request", seed+`if other.Method == "GET" { `+read+` }`, true)
	assertGuardedQuery(t, "rebound", `served := r; r = r.Clone(r.Context())
		if r.Method == "GET" { served.URL.Query().Get("q") }`, true)
	assertGuardedQuery(t, "literal in an arm", `var keep func()
		if r.Method == "GET" { keep = func() { `+read+` } }
		if keep != nil { keep() }`, true)
	assertGuardedQuery(t, "method set by a range", `for r.Method = range map[string]bool{"GET": true} { }
		if r.Method == "GET" { `+read+` }`, true)
	// The helper tests one request and reads the URL of another.
	assertGuardedQuery(t, "a part of another request", seed+`read := func(q *http.Request, u *url.URL) {
			if q.Method == "GET" { _ = u.Query().Get("q") }
		}
		read(other, r.URL)`, true)
}
