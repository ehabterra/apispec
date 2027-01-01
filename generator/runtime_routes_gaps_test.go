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
	"dynamic_prefix_name_collision": {
		{0, "truth: the run had an empty environment variable; we document a placeholder segment", []string{
			"GET /a/folders/import/{}", "GET /b/items/{}", "GET /c/inner/leaf", "GET /d/things/{}",
			"GET /e/{}/x", "GET /f/{}/y", "GET /g/g2/g3/deep",
		}},
	},
	"gin_chained_registration": {
		{0, "on purpose: Static is documented as GET only, gin also serves HEAD", []string{
			"HEAD /asset", "HEAD /files/{}", "HEAD /tree/{}",
		}},
	},
	"local_func_var_gin": {
		{999, "on purpose: which function or router the variable holds at the call is not known", []string{
			"GET /fld/field", "GET /old/moved", "GET /v1/x",
		}},
	},
	"mount_prefix_param_sites_gin": {
		{0, "truth: the run had an empty environment variable; we document a placeholder segment", []string{
			"GET /k/more", "GET /k/own", "GET /rt/also", "GET /rt/own",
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
	"static_routes_gin": {
		{0, "on purpose: Static is documented as GET only, gin also serves HEAD", []string{
			"HEAD /assets/{}", "HEAD /docs/{}", "HEAD /favicon.ico", "HEAD /manifest.json",
			"HEAD /media/{}", "HEAD /uploads/{}", "HEAD /v1/assets/{}", "HEAD /v1/docs/{}",
			"HEAD /v1/favicon.ico",
		}},
	},
	"router_wiring_gin": {
		{0, "on purpose: the mount is documented as the routes of the router behind it", []string{"ANY /stripped/{}", "GET /users"}},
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
}
