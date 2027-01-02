// Copyright 2027 Ehab Terra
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
	"reflect"
	"testing"
)

// A reading that is left out of the document later must not remove the other.
func TestPreferKnownHandlerKeepsWhatAnUndocumentableOneWouldReplace(t *testing.T) {
	for name, known := range map[string]*RouteInfo{
		"listed":   {Listed: true},
		"group":    {GroupUnknown: true},
		"variable": {VariableUnknown: true},
		"verbs":    {VerbsUnknown: true},
	} {
		known.Path, known.Method, known.Function = "/x", "GET", "list"
		other := &RouteInfo{Path: "/x", Method: "GET", HandlerVariable: true}
		if got := preferKnownHandler([]*RouteInfo{known, other}); len(got) != 2 {
			t.Errorf("%s: %d routes left, want both", name, len(got))
		}
	}
}

// Nil says nothing of security and an empty list says public.
func TestAddGuards(t *testing.T) {
	a, b := []SecurityRequirement{{"A": {}}}, []SecurityRequirement{{"B": {}}}
	public := []SecurityRequirement{}
	for name, tc := range map[string]struct{ have, other, want []SecurityRequirement }{
		"nothing said takes the other": {nil, a, a},
		"nothing said takes public":    {nil, public, public},
		"public stays":                 {public, a, public},
		"public adds nothing":          {a, public, a},
		"both are asked":               {a, b, []SecurityRequirement{{"A": {}, "B": {}}}},
		"one guard twice is one":       {a, a, a},
	} {
		r := &RouteInfo{Security: tc.have}
		addGuards(r, &RouteInfo{Security: tc.other})
		if !reflect.DeepEqual(r.Security, tc.want) {
			t.Errorf("%s: %v, want %v", name, r.Security, tc.want)
		}
	}
}
