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

// routeGap is a set of served routes that are not documented, and why.
type routeGap struct {
	issue  int // 0: none filed
	reason string
	routes []string // as missedRoutes writes them
}

// knownRouteGaps is every difference TestTestdata_ValidOpenAPIDocument accepts.
// Remove a route once it is documented; the test says when.
var knownRouteGaps = map[string][]routeGap{
	"captured_param_shapes_gin": {
		{1238, "the prefix of a group made inside a literal, and a receiver field, are read through a parameter the literal captures; only the router a literal mounts is bound (same as v0.5.21)", []string{
			"GET /grp/in", "GET /pre/r3",
		}},
	},
	"captured_group_gin": {
		{1061, "on purpose: the captured group is written again before the literal runs, or in a loop", []string{
			"GET /cp2/copied", "GET /df2/stale", "GET /loop/n/n/x", "GET /re2/stale",
		}},
	},
	"captured_param_opt_in_gin": {
		{1133, "left out on purpose: the router these literals get is not known from any call", []string{
			"GET /a/inline", "GET /b/chained", "GET /b/fromcopy", "GET /b/fromfield",
			"GET /b/generic", "GET /b/helper", "GET /b/iface", "GET /b/inner", "GET /b/leaf",
			"GET /b/var", "GET /s/field", "GET /w/lit",
		}},
	},
	"chained_group_variable": {
		{0, "a prefix from a call becomes a placeholder; the run shows its value (pinned)", []string{
			"GET /dyn/q11/a",
		}},
		{1215, "a chain that starts with a project function loses the second prefix (pinned)", []string{
			"GET /p15/q15/a",
		}},
	},
	"chained_helper_first": {
		{1215, "a chain that starts with a project function loses the second prefix (pinned)", []string{
			"GET /m/w/s/a", "GET /n/w/s/b", "GET /o/q/b", "GET /v1/n/a", "GET /v1/q/a",
		}},
	},
	"dynamic_prefix_name_collision": {
		{687, "a prefix from a method returning base+arg becomes a placeholder, which drops the literal part too", []string{
			"GET /a/folders/import/{}", "GET /b/items/{}", "GET /c/inner/leaf", "GET /d/things/{}",
			"GET /e/{}/x", "GET /f/{}/y", "GET /g/g2/g3/deep",
		}},
	},
	"copied_group_cut_gin": {
		{1199, "a router copied from a variable that is written again, or from one slot of a call's results, is not given a second path (on purpose)", []string{
			"GET /h1", "GET /x1", "GET /second/h2", "GET /second/x2",
		}},
	},
	"forwarded_helper_reinvoked": {
		{676, "a router group held in a struct field loses its prefix (pinned on purpose)", []string{
			"GET /cd/c3", "GET /cd/c4", "GET /cd/m1", "GET /cd/m2", "GET /td/t3", "GET /td/t4",
			"GET /ud/b1", "GET /ud/b2", "GET /ud/b3", "GET /ud/g3/x", "GET /ud/g4/x", "GET /ud/na/n1",
			"GET /ud/na/n2", "GET /ud/nb/n1", "GET /ud/nb/n2", "GET /ud/o1/z", "GET /ud/o2/z",
			"GET /ud/u1", "GET /ud/u2",
		}},
	},
	"forwarded_param_binding": {
		{676, "a router group held in a struct field loses its prefix", []string{
			"GET /pd/p2",
		}},
		{1199, "a parameter replaced under an if before it is forwarded: no prefix is chosen (pinned)", []string{
			"GET /sa/swapin",
		}},
	},
	"func_variable_router_gin": {
		{999, "the variable is a field, or the router reaches it through another function or an interface", []string{
			"GET /mo/iface", "GET /ru/handed", "GET /srv/field",
		}},
	},
	"gin_chained_registration": {
		{0, "on purpose: Static is documented as GET only, gin also serves HEAD", []string{
			"HEAD /asset", "HEAD /files/{}", "HEAD /tree/{}",
		}},
	},
	"group_prefix_method_call": {
		{0, "truth: the prefix is a run-time value and one run shows one; we document a placeholder", []string{
			"GET /a/p", "GET /f",
		}},
	},
	"local_func_var_gin": {
		{999, "on purpose: which function or router the variable holds at the call is not known", []string{
			"GET /fld/field", "GET /old/moved", "GET /ptr/b", "GET /v1/x",
		}},
	},
	"mount_prefix_param_sites_gin": {
		{0, "truth: the run had an empty environment variable; we document a placeholder segment", []string{
			"GET /k/more", "GET /k/own", "GET /rt/also", "GET /rt/own",
		}},
		{1199, "a parameter replaced under an if loses the prefix", []string{
			"GET /st/c/smore",
		}},
	},
	"package_var_group": {
		{582, "on purpose: the package variable is written more than once, so no prefix is chosen", []string{
			"GET /api/recur", "GET /b/ambig", "GET /pb/paren", "GET /reassigned/inited",
			"GET /t2/twice", "GET /tuple-reassigned/tuple-inited",
		}},
		{676, "a router group held in a struct field loses its prefix", []string{
			"GET /fld/at-field", "GET /fld/field",
		}},
	},
	"returned_group": {
		{1199, "a helper returning one of two groups: no prefix is chosen (pinned)", []string{
			"GET /alt/pick", "GET /second/reassigned",
		}},
	},
	"reused_group_auth_gin": {
		{1199, "a group a helper makes from a group replaced under an if keeps one of its two paths", []string{
			"GET /team/private/files/list",
		}},
	},
	"reused_group_var_gin": {
		{676, "a router group held in a struct field loses its prefix (pinned on purpose)", []string{
			"GET /field1/x", "GET /field2/y",
		}},
	},
	"route_helper_literal_gin": {
		{999, "on purpose: a helper that registers on two groups from outside is reported, and one handed on as a value is not followed", []string{
			"GET /left/b1/list", "GET /left/b2/list", "GET /right/b1/list", "GET /right/b2/list", "GET /value",
		}},
	},
	"router_security_receiver_gin": {
		{676, "a router group held in a struct field loses its prefix", []string{
			"GET /ac/c/adm", "GET /ad/d/adm", "GET /pc/c/pub", "GET /pd/d/pub",
		}},
		{0, "a copy of a parameter that is reassigned later loses the prefix (pinned)", []string{
			"GET /am/m/loc",
		}},
	},
	"static_routes_gin": {
		{0, "on purpose: Static is documented as GET only, gin also serves HEAD", []string{
			"HEAD /assets/{}", "HEAD /docs/{}", "HEAD /favicon.ico", "HEAD /manifest.json",
			"HEAD /media/{}", "HEAD /uploads/{}", "HEAD /v1/assets/{}", "HEAD /v1/docs/{}",
			"HEAD /v1/favicon.ico",
		}},
	},
	"nested_mount_helper_gin": {
		{0, "on purpose: the mount is documented as the routes of the router behind it", []string{
			"ANY /a/{}", "ANY /inline/{}", "ANY /once/{}",
		}},
		{0, "gin prints the routes of a mounted engine without the prefix they are served under", []string{
			"ANY /v/{}", "GET /users",
		}},
	},
	"strip_prefix_handler_param_gin": {
		{0, "on purpose: the mount is documented as the routes of the router behind it", []string{
			"ANY /a/{}", "ANY /both/{}", "ANY /direct/{}", "ANY /hop/{}", "ANY /lstrip/{}",
			"ANY /m-router/{}", "ANY /mwin/{}", "ANY /mwout/{}", "ANY /ornil/{}", "ANY /stacked/{}",
			"ANY /uvar-h/{}", "ANY /uvar/{}", "ANY /vialocal/{}",
		}},
		{0, "gin prints the routes of a mounted engine without the prefix they are served under", []string{
			"ANY /v/{}", "ANY /vh/{}", "ANY /vl/{}", "ANY /vmw/{}",
			"GET /or-nil", "GET /users", "GET /via-local",
		}},
		{0, "on purpose: ambiguous return (router or FileServer) stays the outer route rather than guessing a mount", []string{
			"GET /maybe-inner",
		}},
	},
	"strip_prefix_mount_gin": {
		{0, "on purpose: the mount is documented as the routes of the router behind it", []string{
			"ANY /api/v1/{}", "ANY /deep/{}", "ANY /first/{}", "ANY /inline/{}", "ANY /named/{}",
			"ANY /outer/{}", "ANY /outer2/{}", "ANY /std/{}", "ANY /var/{}",
		}},
		{0, "gin prints the routes of a mounted engine without the prefix they are served under", []string{
			"ANY /v/{}", "GET /items", "GET /users", "POST /orders",
		}},
	},
	"subsumed_prefix_registrations": {
		{0, "one call site with prefixes /a and /a/b: the shorter route is dropped as an echo (pinned as wrong)", []string{
			"GET /a/items",
		}},
	},
	"var_group_plain_gin": {
		{1191, "a group name two variables share is not read (pinned on purpose)", []string{
			"GET /v/as/as-x", "GET /v/inner/x", "GET /v/outer/y", "GET /v/prm/x", "GET /v/ret/x", "GET /v/rets/x",
			"GET /v/tv/sx", "GET /v/tv/vx", "GET /v/vc/W/vcx", "GET /v/vg/S/vgx", "GET /v/vl/vl-x",
			"GET /v/vp/P/vpx",
		}},
	},
}
