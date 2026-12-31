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
	"path/filepath"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ChainedRouterVariable locks in issue #1184 (and #1070): a
// subrouter or group made by a chain of calls in ONE statement and kept in a
// variable.
//
//	s := r.PathPrefix("/p").Subrouter().PathPrefix("/q").Subrouter()
//
// Every call of the chain names s as its variable, but s holds the LAST one.
// Taking the first kept only the first prefix, so the route was documented at
// /p/a while the router served /p/q/a. Nothing was reported, which is why the
// WHOLE path set is asserted: a wrong path is as much a failure as a missing
// one. The shapes that were already right (the chain in main, with no variable,
// one variable per link) are in the same list so a change that trades one for
// the other fails here.
func TestTestdata_ChainedRouterVariable(t *testing.T) {
	cases := []struct {
		fixture string
		cfg     *spec.APISpecConfig
		want    []string
		// wrong lists operations the tool documents although the program has no
		// such route; they are asserted so the test flips when they go away.
		wrong []string
	}{
		{"chained_subrouter_variable", spec.DefaultMuxConfig(), []string{
			"/p1/q1/a",     // two links in a variable
			"/p2/q2/s2/a",  // three links
			"/p3/q3/a",     // StrictSlash between the links
			"/p4/q4/a",     // the variable passed to a helper
			"/p5/q5/a",     // the router is a struct field
			"/p6/q6/a",     // a builder returning the router
			"/p7/q7/a",     // one variable written twice
			"/p8/q8/b",     //
			"/p9/q9/a",     // two variables
			"/p10/q10/b",   //
			"/{pfx}/q11/a", // a call in the first link's argument stays a placeholder
			"/p12/q12/a",   // no variable
			"/p13/q13/a",   // one variable per link
			"/p14/q14/a",   // passed around a cycle
			"/p16/q16/a",   // returned from the function that chains it
			"/pm/qm/a",     // the same chain in main
		}, []string{
			"/p18/a", // a project function first: served at /p18/q18/a, see #1215
		}},
		{"chained_group_variable", spec.DefaultGinConfig(), []string{
			"/p1/q1/a", "/p2/q2/s2/a", "/p4/q4/a", "/p5/q5/a", "/p6/q6/a",
			"/p7/q7/a", "/p8/q8/b", "/p9/q9/a", "/p10/q10/b", "/{pfx}/q11/a",
			"/p12/q12/a", "/p13/q13/a", "/p14/q14/a", "/p16/q16/a", "/m/p17/q17/a", "/n/p17/q17/b",
			"/p20/a", "/v18/a", "/v19/a", "/pm/qm/a",
		}, []string{
			"/p15/a", // wrap(...) is a function of the project: served at /p15/q15/a, see #1215
		}},
		{"chained_group_variable_echo", spec.DefaultEchoConfig(), []string{
			"/p1/q1/a", "/p2/q2/a", "/p3/q3/s3/a", "/pm/qm/a",
		}, nil},
		{"chained_group_variable_fiber", spec.DefaultFiberConfig(), []string{
			"/p1/q1/a", "/p2/q2/a", "/p3/q3/s3/a", "/pm/qm/a",
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			got := mapPathKeys(out.Paths)
			slices.Sort(got)
			want := slices.Concat(tc.want, tc.wrong)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("paths differ\n got  %v\n want %v", got, want)
			}
			for path, item := range out.Paths {
				if opFor(item, "GET") == nil {
					t.Errorf("%s: GET missing", path)
				}
			}
		})
	}
}

// TestTestdata_ChainedHelperFirst is a change detector for a chain that STARTS
// with a project function: `guarded(r).Group("/q")`. The metadata cannot tell
// a library call that returns the receiver's router (`other().With(mw)`) from
// one that makes a new group, so such chains keep v0.5.21's link, the helper's
// own call. The documented paths below are therefore short of the real
// /v1/q/a, /v1/n/a, /o/q/b, /m/w/s/a and /n/w/s/b, and the guard stays on the
// route it reaches. The test flips when #1215 (a config-driven check of whether
// a library call creates a router) lands.
func TestTestdata_ChainedHelperFirst(t *testing.T) {
	cfg := spec.DefaultGinConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings,
		spec.SecurityMapping{FunctionNameRegex: `^auth$`, Schemes: []spec.SecurityRequirement{{"bearerAuth": {}}}})
	g := NewGenerator(cfg)
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "chained_helper_first"))
	if err != nil || out == nil {
		t.Fatalf("GenerateFromDirectory: %v", err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	run := copiedRun{out: out}
	want := map[string]string{
		"/v1/a":  "bearerAuth", // really /v1/q/a and /v1/n/a, guarded
		"/o/b":   "",           // really /o/q/b
		"/m/w/a": "",           // really /m/w/s/a
		"/n/w/b": "",           // really /n/w/s/b
		"/open":  "",
	}
	got := mapPathKeys(out.Paths)
	slices.Sort(got)
	var wantPaths []string
	for p := range want {
		wantPaths = append(wantPaths, p)
	}
	slices.Sort(wantPaths)
	if !slices.Equal(got, wantPaths) {
		t.Fatalf("paths differ\n got  %v\n want %v", got, wantPaths)
	}
	for p, sec := range want {
		if s := run.security(t, p); s != sec {
			t.Errorf("%s: security %q, want %q", p, s, sec)
		}
	}
}

// TestTestdata_ChainedLibraryHandler locks in a library chain keeping what its
// first call was given: `lib.New(h).Build()` holds the handler h, so the route
// it is registered with documents h's response. With the link made to the last
// call of the chain the first call's arguments were no longer read and the
// operation had none.
func TestTestdata_ChainedLibraryHandler(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "chained_library_handler", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	for _, p := range []string{"/a", "/b", "/c", "/g"} {
		item, ok := out.Paths[p]
		if !ok {
			t.Errorf("%s missing; have %v", p, mapPathKeys(out.Paths))
			continue
		}
		op := opFor(item, "GET")
		if op == nil || len(op.Responses["200"].Content) == 0 {
			t.Errorf("GET %s: no 200 response body; the handler the library chain was given is lost", p)
		}
	}
	if op := opFor(out.Paths["/g"], "GET"); op != nil && func() bool { _, ok := op.Responses["418"]; return !ok }() {
		t.Errorf("GET /g: the 418 of the handler the chain starts with is lost")
	}
}

// TestTestdata_ChainedMethodsSubrouter locks in the exact operation set of a
// subrouter narrowed by Methods and kept in a variable. A second, bare copy of
// the registration used to be found as well, with no prefix and the POST
// default: `POST /a` next to the right `GET /semp/a`. Two things made it: the
// chain's later calls were also listed as calls of the function itself, and
// from the third link on a call carried the root variable's name, so it was
// claimed as a call on that variable.
func TestTestdata_ChainedMethodsSubrouter(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "chained_methods_subrouter", spec.DefaultMuxConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	want := []string{
		"GET /semp/a", "POST /semp/post",
		"GET /d/a", "POST /d/p",
		"GET /two/a", "GET /pp/a", "GET /par/q/a",
		"GET /m/a", "POST /m/post",
	}
	var got []string
	for path, item := range out.Paths {
		for _, m := range []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"} {
			if opFor(item, m) != nil {
				got = append(got, m+" "+path)
			}
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("operations differ\n got  %v\n want %v", got, want)
	}
}

// operationSet lists "VERB /path" for every operation of the spec, sorted.
func operationSet(out *spec.OpenAPISpec) []string {
	var got []string
	for path, item := range out.Paths {
		for _, m := range []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"} {
			if opFor(item, m) != nil {
				got = append(got, m+" "+path)
			}
		}
	}
	slices.Sort(got)
	return got
}

// TestTestdata_ChainedMultiRoute puts several routes with different verbs on
// every chained router a variable keeps. One registration per router hid a
// defect the second showed: the verb-only call of `Methods("POST").Subrouter()`
// was treated as a route and completed by only the last registration.
func TestTestdata_ChainedMultiRoute(t *testing.T) {
	cases := []struct {
		fixture string
		cfg     *spec.APISpecConfig
		want    []string
		// wrong lists operations the tool documents although the program has no
		// such route; they are asserted so the test flips when they go away.
		wrong []string
	}{
		{"chained_multi_route_mux", spec.DefaultMuxConfig(), []string{
			"POST /a/x", "POST /a/y",
			"POST /b/x",
			"GET /c/x", "GET /c/y",
			"POST /e/x", "PUT /e2/y",
			"GET /f/x", "GET /f/y", "GET /f/w",
			"GET /n1", "GET /n2",
			"GET /m/x", "GET /m/y",
			"POST /sib",
			"POST /g/x", "POST /g/y",
		}, []string{
			// leaf(g), where g is passed to a helper: two wrong operations, as many
			// as v0.5.21 has, now beside the right /c/x and /c/y
			"POST /x", "POST /y",
			// the sub-router takes only POST, so gorilla never serves these two;
			// v0.5.21 documents them too
			"PUT /b/y", "GET /b/z",
		}},
		{"chained_multi_route_gin", spec.DefaultGinConfig(), []string{
			"GET /a/q/x", "POST /a/q/y", "PUT /a/q/z",
			"GET /c/q/x", "DELETE /c/q/y",
			"GET /e/q/x", "POST /e2/q/y",
			"GET /f/q/x", "POST /f/q/y",
			"GET /g/q/x", "POST /g/q/y",
			"POST /sib",
		}, nil},
		{"chained_multi_route_echo", spec.DefaultEchoConfig(), []string{
			"GET /a/q/x", "POST /a/q/y", "PUT /a/q/z",
			"GET /c/q/x", "DELETE /c/q/y",
			"GET /e/q/x", "POST /e2/q/y",
			"GET /g/q/x", "POST /g/q/y",
			"POST /sib",
		}, nil},
		{"chained_multi_route_fiber", spec.DefaultFiberConfig(), []string{
			"GET /a/q/x", "POST /a/q/y", "PUT /a/q/z",
			"GET /c/q/x", "DELETE /c/q/y",
			"GET /e/q/x", "POST /e2/q/y",
			"GET /g/q/x", "POST /g/q/y",
			"POST /sib",
		}, nil},
		// chi's With returns the receiver's router, so no prefix is involved: a
		// control that the routes registered on the variable all survive.
		{"chained_multi_route_chi", spec.DefaultChiConfig(), []string{
			"GET /x", "POST /y", "PUT /z", "GET /c1", "DELETE /c2",
			"POST /sib", "GET /m1", "POST /m2",
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			got := operationSet(out)
			want := slices.Concat(tc.want, tc.wrong)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("operations differ\n got  %v\n want %v", got, want)
			}
		})
	}
}
