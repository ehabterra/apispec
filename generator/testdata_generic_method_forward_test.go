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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_GenericMethodForward guards a run that never ended: in a method
// that passes its own type parameter on, `T` is bound to `T`, and following the
// binding looped (#1165). The body behind /via is not known yet, because the
// type given to Box is not carried through the methods (#1150).
func TestTestdata_GenericMethodForward(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "generic_method_forward", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	for name, schema := range out.Components.Schemas {
		if name != "generic-method-forward_T" && strings.Contains(schema.Description, "unresolved type") {
			t.Errorf("component %s is unresolved: %s", name, schema.Description)
		}
	}

	for _, path := range []string{"/via", "/direct"} {
		op := opFor(out.Paths[path], "POST")
		if op == nil {
			t.Fatalf("POST %s missing", path)
		}
		if _, ok := op.Responses["204"]; !ok {
			t.Errorf("POST %s responses = %v, want 204", path, op.Responses)
		}
	}
	body := opFor(out.Paths["/direct"], "POST").RequestBody
	if body == nil {
		t.Fatal("POST /direct has no request body")
	}
	const want = "#/components/schemas/generic-method-forward_Item"
	if got := body.Content["application/json"].Schema; got == nil || got.Ref != want {
		t.Errorf("POST /direct body = %+v, want %s", got, want)
	}
}
