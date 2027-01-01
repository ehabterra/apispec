// Copyright 2027 Ehab Terra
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
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ChiWithVariable pins the guards of chi routers from With that are
// held in variables, handed to helpers, mounted or written more than once (issues
// #1169 to #1172). The guards are those a request to the running program meets,
// but for two routes that it registers twice, with and without a guard:
//
//   - /j_same is open, because the last registration counts
//   - /o_written has a guard that depends on a flag, and is reported
func TestTestdata_ChiWithVariable(t *testing.T) {
	guard := func(name, scheme string) spec.SecurityMapping {
		return spec.SecurityMapping{FunctionNameRegex: "^" + name + "$", Schemes: []spec.SecurityRequirement{{scheme: {}}}}
	}
	cases := map[string]map[string]string{ // fixture -> schemes, all of them needed -> paths
		"chi_with_variable": {
			"bearerAuth": `/assigned /captured /chain /chained /derived /derived_chained /fn/func/in /g1/g_litparam/guard
				/g2/g_two/guard /g_method_x/guard /grouped /grp /h1/h_before/later /h_cond /h_early/guard
				/helper /i_deep /i_direct /i_group /i_route/x /j_same /k2/k_covered /l_outer/inside /lit/in
				/m_cap/guard /maybe /mnt/x /multi /n_multi /named /o_both_guarded /o_field_guard_first /o_local
				/o_single_guarded /shadowed /sp/shadow_param/in /srv/method/in /sub/x /var`,
			"basicAuth bearerAuth": `/i1/i_param /i1/i_param_sub/x /i_param2 /i_param2_sub/x /m_cap/both`,
			"": `/after_named /after_shadow /fn/func/out /g1/g_litparam/open /g2/g_two/open /g_method/open
				/grouped_out /h1/h_before/open /h_early/open /helper_open /i_top_open /k1/k_login
				/l_outer/outside /lit/out /logonly /m_cap/open /o_field_open_first /o_written /public
				/sp/shadow_param/out /srv/method/out`,
		},
		"chi_with_variable_cycles": {
			"bearerAuth":           `/a_loop /c_alias`,
			"basicAuth bearerAuth": `/a_ten /a_twice /b_each /d_both /e_ladder /e_ladder2`,
			"":                     `/c_copy`,
		},
	}
	for fixture, want := range cases {
		t.Run(fixture, func(t *testing.T) {
			cfg := spec.DefaultChiConfig()
			cfg.SecuritySchemes = map[string]spec.SecurityScheme{
				"basicAuth": {Type: "http", Scheme: "basic"}, "bearerAuth": {Type: "http", Scheme: "bearer"},
			}
			cfg.SecurityMappings = []spec.SecurityMapping{guard("auth", "bearerAuth"), guard("admin", "basicAuth")}
			out, err := NewGenerator(cfg).GenerateFromDirectory(filepath.Join("..", "testdata", fixture))
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			operations := map[string][]string{}
			guards := map[string]string{}
			for schemes, paths := range want {
				for _, path := range strings.Fields(paths) {
					operations[path], guards[path] = []string{"GET"}, schemes
				}
			}
			assertExactOperations(t, out, operations)
			for path, item := range out.Paths {
				// Every scheme of one requirement is needed; one of several is enough.
				var got []string
				if item.Get != nil && item.Get.Security != nil {
					for _, requirement := range *item.Get.Security {
						got = append(got, strings.Join(slices.Sorted(maps.Keys(requirement)), " "))
					}
				}
				if s := strings.Join(got, " or "); s != guards[path] || len(got) > 1 {
					t.Errorf("GET %s: guarded by %q, want %q", path, s, guards[path])
				}
			}
		})
	}
}
