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

import "testing"

func TestMergeScopedSecurity(t *testing.T) {
	a := SecurityRequirement{"A": {}}
	ab := SecurityRequirement{"A": {}, "B": {}}
	merge := func(x, y []SecurityRequirement) *RouteInfo {
		r := &RouteInfo{Security: x, scoped: true}
		r.mergeScopedSecurity(&RouteInfo{Security: y, scoped: true})
		return r
	}
	// A guard both invocations carry stays: {A} against {A, B}.
	if r := merge([]SecurityRequirement{a}, []SecurityRequirement{ab}); !r.mixed || len(r.Security) != 1 || len(r.Security[0]) != 1 {
		t.Errorf("{A} against {A,B}: mixed=%v security=%v, want {A} kept and reported", r.mixed, r.Security)
	}
	if r := merge([]SecurityRequirement{ab}, []SecurityRequirement{a}); len(r.Security) != 1 || len(r.Security[0]) != 1 {
		t.Errorf("{A,B} against {A}: security=%v, want {A}", r.Security)
	}
	// Equal security is left alone.
	if r := merge([]SecurityRequirement{a}, []SecurityRequirement{a}); r.mixed {
		t.Error("equal security was marked mixed")
	}
	// A public override is not turned into inherited security, in either order.
	pub := []SecurityRequirement{}
	for _, r := range []*RouteInfo{merge([]SecurityRequirement{a}, pub), merge(pub, []SecurityRequirement{a})} {
		if r.Security == nil || len(r.Security) != 0 || !r.mixed {
			t.Errorf("guarded against public: security=%#v mixed=%v, want explicit [] and reported", r.Security, r.mixed)
		}
	}
	// Inherited (nil) against guarded is open, not public.
	if r := merge([]SecurityRequirement{a}, nil); !r.mixed || r.Security != nil {
		t.Errorf("guarded against open: %#v", r.Security)
	}
	// Different credential shapes of one scheme are not picked between.
	x := &RouteInfo{Security: []SecurityRequirement{a}, scoped: true, SecuritySchemeShapes: map[string][]apiKeyShape{"A": {{}}}}
	y := &RouteInfo{Security: []SecurityRequirement{a}, scoped: true, SecuritySchemeShapes: map[string][]apiKeyShape{"A": {{In: "query"}}}}
	x.mergeScopedSecurity(y)
	if !x.mixed || x.SecuritySchemeShapes != nil {
		t.Errorf("different shapes: mixed=%v shapes=%v, want reported with none picked", x.mixed, x.SecuritySchemeShapes)
	}
}
