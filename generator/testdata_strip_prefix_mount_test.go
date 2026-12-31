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
// mounted from a field or a slice lacks a prefix that is not found, and is.
func TestTestdata_ReturnedRouterVarCall(t *testing.T) {
	gen := NewGenerator(spec.DefaultHTTPConfig())
	out, err := gen.GenerateFromDirectory("../testdata/returned_router_var_call")
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	have := mapPathKeys(out.Paths)
	slices.Sort(have)
	if want := []string{"/listed", "/n/named", "/root", "/served", "/stored", "/v/deep"}; !slices.Equal(have, want) {
		t.Errorf("paths %v, want %v", have, want)
	}
	var unknown []string
	for _, r := range gen.UnknownPrefixes() {
		unknown = append(unknown, r.Path)
	}
	slices.Sort(unknown)
	if want := []string{"/listed", "/stored"}; !slices.Equal(unknown, want) {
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
			"/api/v1/users", "/deep/orders", "/docs", "/files/{p}", "/inline/users", "/lost/{p}", "/std/{p}", "/var/items",
		}},
		{"echo", spec.DefaultEchoConfig(), []string{
			"/api/v1/users", "/files/{wildcard}", "/inline/users", "/std/{wildcard}", "/var/items",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gen := NewGenerator(tt.cfg)
			out, err := gen.GenerateFromDirectory("../testdata/strip_prefix_mount_" + tt.name)
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			have := mapPathKeys(out.Paths)
			slices.Sort(have)
			if !slices.Equal(have, tt.want) {
				t.Errorf("paths %v, want %v", have, tt.want)
			}
			if unknown := gen.UnknownPrefixes(); len(unknown) != 0 {
				t.Errorf("reported as without prefix: %v", unknown)
			}
		})
	}
}
