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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ChiWithVariable pins chi's `With` held in a variable (issue
// #1169): `a := r.With(auth); a.Get("/x", h)` was documented as public, with no
// word, though only the chained form `r.With(auth).Get(...)` was read.
//
// Every route registered directly on the variable, or on a helper's parameter
// it is passed to, carries the middleware, and no registration on the outer
// router does, before or after. What is registered below a Route, Group or Mount
// made on it does not, and the router is reported unless the routes below carry
// the middleware another way. `With` adds no path.
func TestTestdata_ChiWithVariable(t *testing.T) {
	cfg := spec.DefaultChiConfig()
	cfg.SecuritySchemes = map[string]spec.SecurityScheme{"basicAuth": {Type: "http", Scheme: "basic"}}
	cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
		FunctionNameRegex: "^admin$",
		Schemes:           []spec.SecurityRequirement{{"basicAuth": {}}},
	})
	g := NewGenerator(cfg)
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "chi_with_variable"))
	if err != nil || out == nil || out.Paths == nil {
		t.Fatalf("GenerateFromDirectory: %v", err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	secured := []string{
		"/named", "/var", "/assigned", "/chain", "/multi", "/derived", "/derived_chained", "/chained",
		"/helper", "/captured", // handed on, captured
		"/fn/func/in", "/srv/method/in", "/lit/in", "/grouped", // in a function, method and literals
		"/shadowed", "/sp/shadow_param/in", // the block's own `r`
		// G: a variable is its declaration, never its name.
		"/g1/g_litparam/guard", "/g2/g_two/guard", "/g_method_x/guard",
		// I: the middleware of the argument, with a helper's own, per call.
		"/i_direct", "/i_deep", "/m_cap/guard",
		// K: already guarded another way, or the same either way.
		"/k2/k_covered",
		// O: every invocation guarded, or the only one.
		"/o_both_guarded", "/o_single_guarded",
	}
	both := []string{"/i_param2", "/m_cap/both"}
	open := []string{
		"/public", "/after_named", "/logonly", "/helper_open",
		"/fn/func/out", "/srv/method/out", "/lit/out", "/grouped_out", "/after_shadow",
		"/sp/shadow_param/out",
		"/g1/g_litparam/open", "/g2/g_two/open", "/g_method/open",
		"/i_top_open",
		// A variable written more than once is not guessed (see maybe, H).
		"/maybe", "/h1/h_before/open", "/h1/h_before/later", "/h_early/guard", "/h_early/open", "/h_cond",
		// One operation reached with a guarded and an open router.
		"/j_same",
		// O: the same, whichever branch comes first, through a field, a local,
		// and a router written more than once.
		"/o_field_guard_first", "/o_field_open_first", "/o_local", "/o_written",
		// Below a Route, Group or Mount on a router from With: not guarded, the
		// router is reported (a callback also registers on captured routers).
		"/sub/x", "/grp", "/mnt/x", "/i_group", "/i_route/x", "/i_param2_sub/x", "/i1/i_param_sub/x",
		"/l_outer/inside", "/l_outer/outside", "/m_cap/open", "/n_multi",
		"/k1/k_login",
	}
	for _, path := range secured {
		item, ok := out.Paths[path]
		if !ok || item.Get == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if !hasSecurityScheme(item.Get.Security, "bearerAuth") {
			t.Errorf("GET %s: expected bearerAuth from the With middleware, got none", path)
		}
		if hasSecurityScheme(item.Get.Security, "basicAuth") {
			t.Errorf("GET %s: basicAuth belongs to the admin routes only", path)
		}
	}
	for _, path := range both {
		item, ok := out.Paths[path]
		if !ok || item.Get == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if !hasSecurityScheme(item.Get.Security, "bearerAuth") || !hasSecurityScheme(item.Get.Security, "basicAuth") {
			t.Errorf("GET %s: expected the argument's bearerAuth and the helper's own basicAuth", path)
		}
	}
	for _, path := range open {
		item, ok := out.Paths[path]
		if !ok || item.Get == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if item.Get.Security != nil {
			t.Errorf("GET %s: expected no security (never guessed, never an outer route), got %v", path, *item.Get.Security)
		}
	}

	// What is not told apart must not be silent: each variable that may carry
	// authentication is named with its position, and so is the operation reached
	// through both a guarded and an open router. A write that is not
	// authentication (K), and one the route is guarded by anyway, are not.
	var undecided []string
	for _, v := range g.engine.GetUndecidedRouters() {
		undecided = append(undecided, v.FunctionName)
	}
	if len(undecided) != 11 {
		t.Errorf("undecided router variables = %v, want 11: the routers written more than once or mounted below", undecided)
	}
	for _, name := range undecided {
		if name == "login" {
			t.Errorf("login only adds a rate limit and must not be reported: %v", undecided)
		}
	}
	mixed := g.engine.GetMixedOperations()
	want := map[string]bool{"GET /j_same": true, "GET /o_field_guard_first": true, "GET /o_field_open_first": true, "GET /o_local": true, "GET /o_written": true}
	if len(mixed) != len(want) {
		t.Errorf("mixed operations = %v, want %d: %v", mixed, len(want), want)
	}
	for _, m := range mixed {
		if !want[m.FunctionName] {
			t.Errorf("unexpected mixed operation %q", m.FunctionName)
		}
	}
}
