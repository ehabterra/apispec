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
// (`pf := setup; pf(r.Group("/pf"))`) registers nothing when it is handed a
// router: the call binds none of its parameters, and following it documented
// /x for the real /pf/x. A handler's call through a variable is still followed.
func TestTestdata_FuncVariableRouter(t *testing.T) {
	for name, cfg := range map[string]func() *spec.APISpecConfig{
		"gin": spec.DefaultGinConfig,
		"chi": spec.DefaultChiConfig,
	} {
		t.Run(name, func(t *testing.T) {
			out, err := NewGenerator(cfg()).GenerateFromDirectory("../testdata/func_variable_router_" + name)
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			have := mapPathKeys(out.Paths)
			slices.Sort(have)
			if want := []string{"/ctl/direct", "/get"}; !slices.Equal(have, want) {
				t.Fatalf("paths\n have %v\n want %v", have, want)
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
