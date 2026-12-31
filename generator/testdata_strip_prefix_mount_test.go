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

	"github.com/ehabterra/apispec/spec"
)

// Routers a helper fills through a function variable and returns. One that is
// mounted, or only served, has complete paths and is not reported. One that is
// mounted from a field or a slice lacks a prefix that is not found, and is. So is
// one of another module, which can be mounted out of sight.
func TestTestdata_ReturnedRouterVarCall(t *testing.T) {
	gen := NewGenerator(spec.DefaultHTTPConfig())
	out, err := gen.GenerateFromDirectory("../testdata/returned_router_var_call")
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	have := operationsOf(out)
	if want := []string{"GET /listed", "GET /n/named", "GET /root", "GET /served", "GET /shared", "GET /stored", "GET /v/deep"}; !slices.Equal(have, want) {
		t.Errorf("operations %v, want %v", have, want)
	}
	var unknown []string
	for _, r := range gen.UnknownPrefixes() {
		unknown = append(unknown, r.Path)
	}
	slices.Sort(unknown)
	if want := []string{"/listed", "/shared", "/stored"}; !slices.Equal(unknown, want) {
		t.Errorf("reported as without prefix: %v, want %v", unknown, want)
	}
}

// Any serves a router behind http.StripPrefix at the prefix it strips. What is
// not a router, or is one that is not found, stays the route it is: here also the
// net/http mux, whose routes a configuration for one framework does not read.
func TestTestdata_StripPrefixMount(t *testing.T) {
	for _, tt := range []struct {
		name string
		cfg  *spec.APISpecConfig
		want []string
	}{
		{"gin", spec.DefaultGinConfig(), []string{
			"GET /api/v1/users", "GET /docs", "GET /files/{p}", "GET /first/users", "GET /inline/users", "GET /lost/{p}", "GET /named/users",
			"GET /one/users", "GET /outer/v/users", "GET /outer2/v/{p}", "GET /std/{p}", "GET /unknown/{p}", "GET /var/items", "POST /deep/orders",
		}},
		{"echo", spec.DefaultEchoConfig(), []string{
			"GET /api/v1/users", "GET /files/{wildcard}", "GET /inline/users", "GET /std/{wildcard}", "GET /var/items",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gen := NewGenerator(tt.cfg)
			out, err := gen.GenerateFromDirectory("../testdata/strip_prefix_mount_" + tt.name)
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			if have := operationsOf(out); !slices.Equal(have, tt.want) {
				t.Errorf("operations %v, want %v", have, tt.want)
			}
			if unknown := gen.UnknownPrefixes(); len(unknown) != 0 {
				t.Errorf("reported as without prefix: %v", unknown)
			}
		})
	}
}

// operationsOf lists the operations as "VERB /path", sorted.
func operationsOf(out *spec.OpenAPISpec) []string {
	var ops []string
	for path, item := range out.Paths {
		for _, verb := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"} {
			if operationFor(&item, verb) != nil {
				ops = append(ops, verb+" "+path)
			}
		}
	}
	slices.Sort(ops)
	return ops
}
