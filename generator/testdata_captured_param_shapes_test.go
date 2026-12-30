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
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_CapturedParamShapes guards the shapes of a call in a function
// literal that reads parameters of the function around it (#1086), on every
// router: none may lose a route that v0.5.21 documented.
//
// regL computes its path from a parameter OUTSIDE the literal and regLS does
// the same beside a literal whose own parameter shares the name `p`; both must
// keep /loc/a and /shl/b. The values the handlers read through a captured
// parameter (status, body, query and header names) are asserted by nothing
// here: they are documented as before.
func TestTestdata_CapturedParamShapes(t *testing.T) {
	cases := map[string]func() *spec.APISpecConfig{
		"chi": spec.DefaultChiConfig, "mux": spec.DefaultMuxConfig, "gin": spec.DefaultGinConfig,
		"echo": spec.DefaultEchoConfig, "fiber": spec.DefaultFiberConfig,
	}
	for fw, cfg := range cases {
		t.Run(fw, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, "captured_param_shapes_"+fw, cfg())
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			want := []string{"/loc/a", "/r1", "/r2", "/rh", "/rs", "/rt", "/rv", "/shl/b", "/{pre}/r3"}
			// A group made inside the literal keeps its prefix only on chi's
			// Route; on the others it is documented without it, as on v0.5.21
			// (a change-detector: it flips when that is fixed).
			if fw == "chi" {
				want = append(want, "/grp/in")
			} else {
				want = append(want, "/in")
			}
			var got []string
			for path, item := range out.Paths {
				if item.Get != nil {
					got = append(got, path)
				}
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("GET operations differ\n got  %v\n want %v", got, want)
			}
		})
	}
}

// TestTestdata_CapturedValueRoles: the values a handler reads through a
// parameter its literal captures are documented as before this fix: a name the
// literal declares itself is not the helper's parameter (z3), and a parameter
// whose address was taken is not the caller's argument, with or without a
// callback (z4). Only a router a literal mounts is bound through the call into
// its defining function.
func TestTestdata_CapturedValueRoles(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "captured_value_roles_gin", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	want := []string{"/ad", "/di", "/loc/a"}
	var got []string
	for path, item := range out.Paths {
		if item.Get != nil {
			got = append(got, path)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("GET operations differ\n got  %v\n want %v", got, want)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "Wrong") {
		t.Errorf("a body was taken from the caller's argument although the parameter's address was taken")
	}
}
