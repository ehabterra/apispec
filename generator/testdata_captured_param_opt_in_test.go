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

// TestTestdata_CapturedParamOptIn locks in when a registration a literal makes
// on its function's router parameter is placed under that parameter (#1133).
// A function that is also used as a value (an argument of an ordinary call, a
// struct field, a literal's call), called by such a function, called through an
// interface, or handed a router read from a field is placed under the router it
// is run on.
func TestTestdata_CapturedParamOptIn(t *testing.T) {
	unknown := []string{
		"/inline", "/var", "/field", "/lit", "/helper", "/chained", "/inner",
		"/leaf", "/iface", "/generic", "/fromfield", "/fromcopy",
	}
	for _, tc := range []struct {
		name string
		cfg  func() *spec.APISpecConfig
		want []string
		not  []string
	}{
		{
			"gin", spec.DefaultGinConfig,
			[]string{
				"/ctl/called", "/embedded", "/b/z/z", "/top", "/a/inline", "/s/field", "/w/lit",
				"/b/chained", "/b/fromcopy", "/b/fromfield", "/b/generic", "/b/helper", "/b/iface",
				"/b/inner", "/b/leaf", "/b/var",
			},
			unknown,
		},
		{
			"chi", spec.DefaultChiConfig,
			[]string{
				"/c/cb", "/grp", "/v/conv", "/x/called", "/m/method", "/f/one", "/b/z/z", "/top",
				"/p/generic", // a callback and a value
				"/inline",    // run on the root router
				"/b/var", "/b/field", "/b/lit", "/b/helper", "/b/chained", "/b/inner",
				"/b/leaf", "/b/iface", "/b/generic", "/b/fromfield", "/b/fromcopy",
			},
			unknown[1:],
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := NewGenerator(tc.cfg()).GenerateFromDirectory("../testdata/captured_param_opt_in_" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			have := mapPathKeys(out.Paths)
			slices.Sort(have)
			want := slices.Sorted(slices.Values(tc.want))
			if !slices.Equal(have, want) {
				t.Fatalf("paths\n have %v\n want %v", have, want)
			}
			for _, p := range tc.want {
				if out.Paths[p].Get == nil {
					t.Errorf("GET %s is not documented", p)
				}
			}
			for _, p := range tc.not {
				if _, ok := out.Paths[p]; ok {
					t.Errorf("%s is documented at the root", p)
				}
			}
		})
	}
}
