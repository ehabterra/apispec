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

// shadowed writes only locals that share v's name: an inner block's own v,
// a branch's var and a closure's parameter.
func shadowed(v any, ok bool) {
	{
		v := 0
		v = 1
		_ = v
	}
	if ok {
		var v = 2
		_ = v
	}
	f := func(v any) { v = 3; _ = v }
	f(nil)
	enc(v)
}

// shadowedThenWrapped shadows v and also overwrites it.
func shadowedThenWrapped(v any) {
	{
		v := 0
		_ = v
	}
	v = map[string]any{"data": v}
	enc(v)
}

func afterUse(v any) {
	enc(v)
	v = map[string]any{"data": v}
	_ = v
}

func looped(v any) {
	for i := 0; i < 2; i++ {
		enc(v)
		v = map[string]any{"data": v}
	}
}

func shadowUsed(v any) {
	if true {
		v := map[string]any{"data": v}
		enc(v)
	}
}

func handler() {
	v := Receipt{}
	wrapped(Receipt{})
	plain(v)
	selfAssigned(Receipt{})
	aliased(Receipt{})
	defaulted(Receipt{})
	(&R{}).wrappedMethod(Receipt{})
	shadowed(Receipt{}, true)
	shadowedThenWrapped(Receipt{})
	afterUse(Receipt{})
	looped(Receipt{})
	shadowUsed(Receipt{})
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

	// local marks a helper whose enc reads a local named v rather than the
	// parameter: no write to the parameter, yet the caller's argument is not
	// what enc receives.
	cases := []struct {
		helper      string
		overwritten bool
		local       bool
	}{
		{"wrapped", true, false},             // the map it builds is what enc receives
		{"plain", false, false},              // never assigned; handler's own v is not plain's
		{"selfAssigned", false, false},       // `v = v` hands on v itself
		{"aliased", false, false},            // so does a detour through a local
		{"defaulted", true, false},           // the caller's value is one of two candidates
		{"wrappedMethod", true, false},       // a method's assignments live on its receiver's type
		{"shadowed", false, false},           // every write is to another variable named v
		{"shadowedThenWrapped", true, false}, // a shadow does not hide a write to v itself
		{"afterUse", false, false},           // written below enc, outside any loop: never reaches it
		{"looped", true, false},              // below enc, but the loop carries it back
		{"shadowUsed", false, true},          // enc reads the shadow, the map built from v
	}
	for _, tc := range cases {
		t.Run(tc.helper, func(t *testing.T) {
			into := edgeOf("handler", tc.helper)
			use := edgeOf(tc.helper, "enc")
			if len(into.ParamArgMap) == 0 || len(use.Args) == 0 {
				t.Fatalf("metadata did not bind %s's parameter: ParamArgMap=%v args=%d",
					tc.helper, into.ParamArgMap, len(use.Args))
			}
			if got := overwritesParam(use.Caller, "v", callPoint(use).pos); got != tc.overwritten {
				t.Errorf("overwritesParam(%s, v) = %v, want %v", tc.helper, got, tc.overwritten)
			}

			node := &pathNode{edge: use, parent: &pathNode{edge: into}}
			if use.Args[0].Local != tc.local {
				t.Errorf("%s: enc's v Local = %v, want %v", tc.helper, use.Args[0].Local, tc.local)
			}
			declined := tc.overwritten || tc.local
			if got, _ := paramViaParent(use.Args[0], node, true); (got == nil) != declined {
				t.Errorf("value role: hop from %s's v = %v, want hop taken = %v", tc.helper, got, !declined)
			}
			// Not a value role: the caller's argument either way, the same
			// reading those roles give `h = withLogging(h)`.
			if got, at := paramViaParent(use.Args[0], node, false); got == nil || at == nil {
				t.Errorf("other roles: hop from %s's v not taken", tc.helper)
			}
		})
	}
}
