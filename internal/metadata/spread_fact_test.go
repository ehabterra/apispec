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

package metadata

import "testing"

// A spread final argument is recorded on the call's edge and on a call nested
// as an argument, and an ordinary one is not: `reg(append(base, h...)...)` and
// `reg(append(base, h))` have the same argument list otherwise, and differ in
// which value the slice ends with (issue #612).
func TestCallSpreadIsRecorded(t *testing.T) {
	meta := metadataFor(t, `package p

func reg(h ...any) {}

func spread(base []any, h ...any) { reg(append(base, h...)...) }
func plain(base []any, h ...any)  { reg(append(base, h)) }
`)
	got := map[string]bool{}
	nested := map[string]bool{}
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if meta.StringPool.GetString(e.Callee.Name) != "reg" {
			continue
		}
		caller := meta.StringPool.GetString(e.Caller.Name)
		got[caller] = e.Spread
		if len(e.Args) != 1 || e.Args[0].GetKind() != KindCall {
			t.Fatalf("%s: reg's argument is not the append call: %+v", caller, e.Args)
		}
		nested[caller] = e.Args[0].Spread
	}
	want := map[string][2]bool{"spread": {true, true}, "plain": {false, false}}
	for caller, w := range want {
		if got[caller] != w[0] {
			t.Errorf("%s: edge Spread = %v, want %v", caller, got[caller], w[0])
		}
		if nested[caller] != w[1] {
			t.Errorf("%s: append argument Spread = %v, want %v", caller, nested[caller], w[1])
		}
	}
}
