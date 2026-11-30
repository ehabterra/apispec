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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_DynamicPrefixNameCollision_Frameworks pins issue #687 on the
// other frameworks' mount shapes (golden rule 5). On chi, Route reaches the
// mount handler twice; renaming before the re-visit guard used to add a
// phantom segment (`/{path3}/{path2}/item/{path}`).
func TestTestdata_DynamicPrefixNameCollision_Frameworks(t *testing.T) {
	cases := []struct {
		name string
		cfg  *spec.APISpecConfig
		want []string
	}{
		{"chi", spec.DefaultChiConfig(), []string{
			"/{path}/import/{wildcard}",
			"/{path2}/item/{path}",
			"/{path2}/{path}/y",
			"/e/{path}/{path2}",
		}},
		{"mux", spec.DefaultMuxConfig(), []string{
			// Receiver-style Path("/{path}") under an unresolved prefix: the route
			// keeps {path}, the prefix is the one renamed.
			"/{path2}/{path}",
			// Late-resolved Path() (k, m): the verb comes first, so the route's
			// own {path} resolves after the prefix was joined.
			"/{path2}/zz/{path}",
			// Change-detector, not intent: a verb-first chain under an unresolved
			// prefix also emits a phantom POST at the bare placeholder (it is on
			// main too). Drop this when that is fixed.
			"/{path}",
			"/{path2}/item/{path}",
			"/{path2}/{path}/y",
			"/e/{path}/{path2}",
		}},
		{"echo", spec.DefaultEchoConfig(), []string{
			"/{path2}/item/{path}",
			"/{path2}/{path}/y",
			"/e/{path}/{path2}",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := loadTestdata(t, "dynamic_prefix_name_collision_"+tc.name, tc.cfg)
			noDanglingRefs(t, out)
			if len(out.Paths) != len(tc.want) {
				t.Errorf("paths = %v, want %v", mapPathKeys(out.Paths), tc.want)
			}
			for _, p := range tc.want {
				if !hasPath(out, p) {
					t.Errorf("missing %s; have %v", p, mapPathKeys(out.Paths))
				}
			}
		})
	}
}
