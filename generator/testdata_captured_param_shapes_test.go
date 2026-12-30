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

// TestTestdata_CapturedParamShapes guards the shapes of a call in a function
// literal that reads parameters of the function around it (#1086), on every
// router: none may lose a route that v0.5.21 documented.
//
// regL computes its path from a parameter OUTSIDE the literal and regLS does
// the same beside a literal whose own parameter shares the name `p`; both must
// keep /loc/a and /shl/b. The status (regS), the query and header parameters
// (reg2, regH) and the body type (reg1) the literal's call reads are bound
// through the call into the helper.
func TestTestdata_CapturedParamShapes(t *testing.T) {
	cases := map[string]func() *spec.APISpecConfig{
		"chi": spec.DefaultChiConfig, "mux": spec.DefaultMuxConfig, "gin": spec.DefaultGinConfig,
		"echo": spec.DefaultEchoConfig, "fiber": spec.DefaultFiberConfig,
	}
	for fw, cfg := range cases {
		t.Run(fw, func(t *testing.T) {
			out := loadTestdataWithFixtureConfig(t, "captured_param_shapes_"+fw, cfg())
			noDanglingRefs(t, out)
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
			if op := out.Paths["/rs"].Get; op != nil {
				if _, ok := op.Responses["204"]; !ok {
					t.Errorf("/rs: the status the literal writes is not read: %v", op.Responses)
				}
			}
			// gorilla/mux reads the query through the request URL, which no pattern
			// of its own names; the parameter is not asserted there.
			if op := out.Paths["/r2"].Get; fw != "mux" && op != nil && len(op.Parameters) == 0 {
				t.Errorf("/r2: the query parameter the literal reads is missing")
			}
		})
	}
}
