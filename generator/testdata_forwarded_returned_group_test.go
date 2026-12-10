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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ForwardedReturnedGroup locks in issue #680: a helper returning
// a group made on its parameter, called with a parameter its caller was
// itself handed,
//
//	func api(parent *gin.RouterGroup) *gin.RouterGroup { return parent.Group("/api") }
//	func mountPub(pub *gin.RouterGroup) { g := api(pub); RegA(g) }
//
// documents the routes registered on the result under both prefixes. Read at
// mountPub's own scope, the forwarded binding that moved api's Group under
// pub gave the returned group no place, and the routes fell back to the
// helper's call node: /list and /other, with neither prefix.
//
// The one-caller, inline, two-level and shared-group shapes resolve. Issue
// #702: a forwarding function called with two different groups (mountTwo)
// read its parameter where every call site must agree, so the local holding
// api's result had no place and the route fell back to the helper's call,
// documented as bare /two. It is now placed once per invocation, each under
// its own caller's group, and a function called twice with the same group
// still documents its route once.
//
// A route re-homed under api's Group call reads its path parameter from the
// enclosing function's invocation, not from Group's binding of a parameter
// that merely shares the name (mountName's relativePath): that read
// documented /na/api/api for every caller, and a single caller's /n1/api/api.
func TestTestdata_ForwardedReturnedGroup(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "forwarded_returned_group", spec.DefaultGinConfig())
	checkForwardedReturnedGroup(t, out, []string{
		"/pub/api/list",
		"/adm/api/other",
		"/inl/api/il",
		"/o/api/deep",
		"/sh/api/s1",
		"/sh/api/s2",
		"/ctl/api/list",
		"/x/api/list",
		"/ta/api/two",
		"/tb/api/two",
		"/va/api/vtwo",
		"/vb/api/vtwo",
		"/oa/api/odeep",
		"/ob/api/odeep",
		"/ca/api/chain",
		"/cb/api/chain",
		"/same/api/once",
		"/na/api/nx",
		"/nb/api/ny",
		"/ka/api/kx",
		"/kb/api/ky",
		"/n1/api/n1x",
	}, append([]string{
		"/n1/api/api",
		"/chain", "/api/chain", "/ca/chain", "/cb/chain", "/cb/ca/api/chain",
		"/list", "/other", "/il", "/deep", "/api/list", "/api/other",
		"/pub/api/other", "/adm/api/list", "/pub/list", "/adm/other",
		"/inl/il", "/o/deep", "/s1", "/s2",
	}, perInvocationAbsent...))
}

// TestTestdata_ForwardedReturnedGroupEcho is the echo form of issue #680.
func TestTestdata_ForwardedReturnedGroupEcho(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "forwarded_returned_group_echo", spec.DefaultEchoConfig())
	checkForwardedReturnedGroup(t, out, []string{
		"/pub/api/list",
		"/adm/api/other",
		"/inl/api/il",
		"/ta/api/two",
		"/tb/api/two",
		"/va/api/vtwo",
		"/vb/api/vtwo",
		"/same/api/once",
		"/na/api/nx",
		"/nb/api/ny",
		"/ka/api/kx",
		"/kb/api/ky",
	}, append([]string{
		"/list", "/other", "/il", "/api/list", "/api/other",
		"/pub/api/other", "/adm/api/list",
	}, perInvocationAbsent...))
}

// TestTestdata_ForwardedReturnedGroupChi is the chi form of issue #680: the
// helper mounts the router it returns on its forwarded parameter. The
// forwarded binding moved the Mount under each caller's router without
// recording which call site moved it, so no Mount copy could name its
// invocation and the caller's routes stayed unprefixed.
//
// Issue #703: two forwarding functions handing the helper the same router
// (mountS1(sh), mountS2(sh)) both moved its Mount under sh, and the copy
// there, claimed by two call sites, carried neither's routes: /s1 and /s2.
// It runs in either invocation, and both mount on sh, so it carries both.
// Different routers (mountD1, mountD2) keep each route under its own caller's
// prefix, and a call site whose router does not resolve (mountU2) keeps only
// the helper's own /api rather than borrowing the other site's /su. The same
// helper called twice from main with one router (/dv) had the same gap: its
// routes lost /dv.
func TestTestdata_ForwardedReturnedGroupChi(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "forwarded_returned_group_chi", spec.DefaultChiConfig())
	checkForwardedReturnedGroup(t, out, []string{
		"/pub/api/list",
		"/adm/api/other",
		"/o/api/deep",
		"/ta/api/two",
		"/tb/api/two",
		"/ctl/api/list",
		"/x/api/list",
		"/sh/api/s1",
		"/sh/api/s2",
		"/da/api/d1",
		"/db/api/d2",
		"/su/api/u1",
		"/api/u2",
		"/dv/api/dv1",
		"/dv/api/dv2",
	}, []string{
		"/list", "/other", "/deep", "/two", "/api/list", "/api/other",
		"/pub/api/other", "/adm/api/list", "/ta/api/list",
		"/s1", "/s2", "/api/s1", "/api/s2", "/sh/s1", "/sh/s2",
		"/sh/api/api/s1", "/sh/api/api/s2",
		"/d1", "/d2", "/api/d1", "/api/d2", "/da/api/d2", "/db/api/d1",
		"/u1", "/api/u1", "/u2", "/su/api/u2", "/su/u2",
		"/dv1", "/dv2", "/api/dv1", "/api/dv2", "/dv/dv1", "/dv/dv2",
	})
}

// perInvocationAbsent are the paths issue #702's shapes must not document: the
// route without a prefix, with only one of its two, or under another caller's.
var perInvocationAbsent = []string{
	"/two", "/api/two", "/ta/two", "/tb/two", "/tb/ta/api/two", "/ta/tb/api/two",
	"/vtwo", "/api/vtwo", "/va/vtwo", "/vb/vtwo", "/vb/va/api/vtwo", "/va/vb/api/vtwo",
	"/odeep", "/api/odeep", "/oa/odeep", "/ob/odeep", "/ob/oa/api/odeep", "/oa/ob/api/odeep",
	"/once", "/api/once", "/same/once", "/same/same/api/once",
	"/na/api/api", "/nb/api/api", "/ka/api/api", "/kb/api/api", "/api/api",
	"/nx", "/ny", "/kx", "/ky", "/na/api/ny", "/nb/api/nx", "/ka/api/ky", "/kb/api/kx",
}

func checkForwardedReturnedGroup(t *testing.T, out *spec.OpenAPISpec, want, absent []string) {
	t.Helper()
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	assertExactGetPaths(t, out, want)
	for _, bad := range absent {
		if _, ok := out.Paths[bad]; ok {
			t.Errorf("path %q documented: a route without its own caller's prefix, or under another caller's", bad)
		}
	}
	for path, item := range out.Paths {
		if strings.Contains(path, "{") {
			t.Errorf("path %q carries a placeholder", path)
		}
		if op := item.Get; op != nil && len(op.Responses) == 0 {
			t.Errorf("GET %s: no responses — the handler did not travel with the route", path)
		}
	}
}
