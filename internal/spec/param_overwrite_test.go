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

package spec

import (
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// A value role follows a parameter to its caller's argument only while the
// function still holds that argument when it uses it (issue #662). Other roles
// keep following it through a reassignment: `h = withLogging(h)` still
// registers the caller's handler.
//
// Each helper is entered from handler and passes its v to enc, so the node
// under test is that enc call, parented by the call into the helper — the edge
// whose ParamArgMap binds v. Only the helper's own assignments decide:
// handler's `v := Receipt{}` shares the name and must not stop plain's hop.
func TestParamViaParentOverwrittenParam(t *testing.T) {
	src := `package main

type Receipt struct{}

type R struct{}

func (r *R) wrappedMethod(v any) {
	v = map[string]any{"data": v}
	enc(v)
}

func enc(x any) {}

func wrapped(v any) {
	v = map[string]any{"data": v}
	enc(v)
}

func plain(v any) { enc(v) }

func selfAssigned(v any) {
	v = v
	enc(v)
}

func aliased(v any) {
	out := v
	v = out
	enc(v)
}

func defaulted(v any) {
	if v == nil {
		v = 0
	}
	enc(v)
}

func handler() {
	v := Receipt{}
	wrapped(Receipt{})
	plain(v)
	selfAssigned(Receipt{})
	aliased(Receipt{})
	defaulted(Receipt{})
	(&R{}).wrappedMethod(Receipt{})
}
`
	meta := typedMeta(t, src)

	edgeOf := func(caller, callee string) *metadata.CallGraphEdge {
		t.Helper()
		for i := range meta.CallGraph {
			e := &meta.CallGraph[i]
			if meta.StringPool.GetString(e.Caller.Name) == caller && meta.StringPool.GetString(e.Callee.Name) == callee {
				return e
			}
		}
		t.Fatalf("no call %s → %s", caller, callee)
		return nil
	}

	cases := []struct {
		helper      string
		overwritten bool
	}{
		{"wrapped", true},       // the map it builds is what enc receives
		{"plain", false},        // never assigned; handler's own v is not plain's
		{"selfAssigned", false}, // `v = v` hands on v itself
		{"aliased", false},      // so does a detour through a local
		{"defaulted", true},     // the caller's value is one of two candidates
		{"wrappedMethod", true}, // a method's assignments live on its receiver's type
	}
	for _, tc := range cases {
		t.Run(tc.helper, func(t *testing.T) {
			into := edgeOf("handler", tc.helper)
			use := edgeOf(tc.helper, "enc")
			if len(into.ParamArgMap) == 0 || len(use.Args) == 0 {
				t.Fatalf("metadata did not bind %s's parameter: ParamArgMap=%v args=%d",
					tc.helper, into.ParamArgMap, len(use.Args))
			}
			if got := overwritesParam(use.Caller, "v"); got != tc.overwritten {
				t.Errorf("overwritesParam(%s, v) = %v, want %v", tc.helper, got, tc.overwritten)
			}

			node := &pathNode{edge: use, parent: &pathNode{edge: into}}
			if got, _ := paramViaParent(use.Args[0], node, true); (got == nil) != tc.overwritten {
				t.Errorf("value role: hop from %s's v = %v, want hop taken = %v", tc.helper, got, !tc.overwritten)
			}
			// Not a value role: the caller's argument either way.
			if got, at := paramViaParent(use.Args[0], node, false); got == nil || at == nil {
				t.Errorf("other roles: hop from %s's v not taken", tc.helper)
			}
		})
	}
}
