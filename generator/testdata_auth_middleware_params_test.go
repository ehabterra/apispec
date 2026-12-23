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

const paramsFixture = "auth_middleware_params_gin"

func paramsConfig(pkgRegex string) *spec.APISpecConfig {
	cfg := spec.DefaultGinConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
		PkgRegex: pkgRegex, Schemes: []spec.SecurityRequirement{{"bearerAuth": {}}},
	})
	return cfg
}

// A middleware passed into a setup function, as a parameter nothing writes to,
// keeps the mappings that applied to it: one on the package that spells it
// (here the project's own) decides it, as does one on the package of the
// constructor at the call site for the direct route. The parameter is not the
// package function it is spelled like, so that function's body is no evidence.
func TestTestdata_AuthMiddlewareParamsKeepMappings(t *testing.T) {
	out, _, _ := generateReassignedRefs(t, paramsFixture, paramsConfig(`^auth-middleware-params-gin$`))
	checkReassigned(t, out, []reassignedCase{
		{"/param-route", "GET", true},
		{"/g/param-use", "GET", true},
		{"/method-param", "GET", true},
		{"/field", "GET", true},
		{"/param-direct", "GET", true},
		{"/inner-shadow-open", "GET", true},
		{"/direct", "GET", false},
	})
	out, _, _ = generateReassignedRefs(t, paramsFixture, paramsConfig(`^auth-middleware-params-gin/auth$`))
	checkReassigned(t, out, []reassignedCase{
		{"/direct", "GET", true},
		{"/param-route", "GET", false},
		{"/g/param-use", "GET", false},
		{"/method-param", "GET", false},
		{"/field", "GET", false},
		{"/param-direct", "GET", false},
		{"/inner-shadow-open", "GET", false},
	})
}

// With no mapping at all the parameter named like a function that reads a
// credential is not that function: it has no security of its own.
func TestTestdata_AuthMiddlewareParamNamedLikeFunction(t *testing.T) {
	out, unresolved, _ := generateReassignedRefs(t, paramsFixture, spec.DefaultGinConfig())
	checkReassigned(t, out, []reassignedCase{
		{"/param-direct", "GET", false},
		{"/inner-shadow-open", "GET", false},
	})
	for _, r := range unresolved {
		if r.FunctionName == "jwtGuard" {
			t.Errorf("the parameter was reported as the function's auth: %v", r)
		}
	}
}
