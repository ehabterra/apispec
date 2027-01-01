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

// TestTestdata_MethodRewrittenParams checks that nothing is left out of an
// operation when the program rewrites r.Method: a POST reaches the DELETE arm.
func TestTestdata_MethodRewrittenParams(t *testing.T) {
	out := loadTestdata(t, "method_rewritten_params", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	post := out.Paths["/items"].Post
	if post == nil {
		t.Fatal("POST /items is not documented")
	}
	if len(post.Parameters) != 1 || post.Parameters[0].Name != "X-Rewritten" {
		t.Errorf("POST /items parameters = %+v, want X-Rewritten", post.Parameters)
	}
}
