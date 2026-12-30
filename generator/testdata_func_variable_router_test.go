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
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_FuncVariableRouter locks in that a function held in a variable
// (`pf := setup; pf(r.Group("/pf"))`) documents its routes under the group it is
// given, where that is known (#999). A handler's call through a variable is still followed.
func TestTestdata_FuncVariableRouter(t *testing.T) {
	wants := map[string][]string{
		"gin": {
			"/ctl/direct", "/get", "/ou/inner", "/pf/plain", "/re/second", "/rn/renamed", "/ty/typed",
			// Really /srv/field, /ru/handed and /mo/iface. Their group is read
			// from a field, or goes through a function value or an interface, so
			// the prefix is not known: documented without it, and reported.
			"/field", "/handed", "/iface",
		},
		"chi": {"/ctl/direct", "/get", "/pf/nested", "/pf/plain"},
	}
	reported := map[string][]string{"gin": {"/field", "/handed", "/iface"}}
	for name, cfg := range map[string]func() *spec.APISpecConfig{
		"gin": spec.DefaultGinConfig,
		"chi": spec.DefaultChiConfig,
	} {
		t.Run(name, func(t *testing.T) {
			gen := NewGenerator(cfg())
			out, err := gen.GenerateFromDirectory("../testdata/func_variable_router_" + name)
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			have := mapPathKeys(out.Paths)
			slices.Sort(have)
			if want := slices.Sorted(slices.Values(wants[name])); !slices.Equal(have, want) {
				t.Fatalf("paths\n have %v\n want %v", have, want)
			}
			var unknown []string
			for _, r := range gen.UnknownPrefixes() {
				unknown = append(unknown, r.Path)
			}
			slices.Sort(unknown)
			if !slices.Equal(unknown, reported[name]) {
				t.Errorf("reported as without prefix: %v, want %v", unknown, reported[name])
			}
			if op := opFor(pathItem(t, out, "/ctl/direct"), "GET"); op == nil {
				t.Error("GET /ctl/direct is not documented")
			}
			if op := opFor(pathItem(t, out, "/get"), "GET"); op == nil || !responseRefsType(op.Responses, "Out") {
				t.Errorf("GET /get: want the response of the function the variable holds, got %+v", op)
			}
		})
	}
}
