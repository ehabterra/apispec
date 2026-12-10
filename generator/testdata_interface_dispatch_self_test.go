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
	"reflect"
	"sort"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_InterfaceDispatchSelf locks in a method that re-enters itself
// through an interface it implements, by way of a helper:
//
//	func (r Relay) Send(w, code, again) { if again { forward(r.next, w); return }; w.WriteHeader(code) }
//	func forward(h Hop, w) { h.Send(w, 203, false) }
//
// The interface call is the inner invocation's entry, so its WriteHeader
// reads 203 there, and the outer direct call's 201 stays the other response.
// Rejecting a parent whose frame was entered further up must not reject an
// interface call that dispatches into that frame: doing so read the outer
// 201 for both and lost 203 (and 205 on the pointer-receiver form).
//
// /direct is a change detector: there the interface call is made from the
// very method it dispatches back into, which madeFromSameFrame treats as a
// call merely made from the frame, so 202 is not documented. Expect
// [201 202] once that test recognises interface dispatch.
func TestTestdata_InterfaceDispatchSelf(t *testing.T) {
	out := loadTestdata(t, "interface_dispatch_self", intspec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	for path, want := range map[string][]string{
		"/via-helper":  {"201", "203"},
		"/via-pointer": {"201", "205"},
		"/direct":      {"201"},
	} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		got := statusKeys(op)
		sort.Strings(got)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("GET %s statuses = %v, want %v", path, got, want)
		}
	}
}
