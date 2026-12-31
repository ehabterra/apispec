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
	"slices"
	"testing"
)

func TestWithoutWider(t *testing.T) {
	key, cookie, basic := credential{apiKeyShape: apiKeyShape{In: "header", Name: "X"}}, credential{apiKeyShape: apiKeyShape{In: "cookie", Name: "s"}}, credential{scheme: "basic"}
	got := withoutWider(ways{{key, basic}, {basic}, {cookie}, {basic}, {basic, cookie}})
	want := ways{{basic}, {cookie}}
	if len(got) != len(want) || !slices.Equal(got[0], want[0]) || !slices.Equal(got[1], want[1]) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAuthorizationScheme(t *testing.T) {
	for _, c := range []struct {
		words []string
		want  string
	}{
		{[]string{"Bearer "}, "bearer"},
		{[]string{"bearer"}, "bearer"},
		{[]string{"Bearer %s"}, "bearer"},
		{[]string{"Basic "}, "basic"},
		{[]string{"x", "Bearer "}, "bearer"},
		// A middleware that takes both has two answers, and which one a client
		// must send is not said here.
		{[]string{"Bearer ", "Basic "}, ""},
		{[]string{"BearerToken"}, ""},
		{nil, ""},
	} {
		got, ok := authorizationScheme(c.words)
		if ok != (c.want != "") || ok && got.scheme != c.want {
			t.Errorf("%q: %q, %v, want %q", c.words, got.scheme, ok, c.want)
		}
	}
}

// Two credentials whose names only differ in punctuation, and one that takes a
// name the routes already use, still get a name each, the same in any order.
func TestNameInferredSchemes(t *testing.T) {
	one := credential{apiKeyShape: apiKeyShape{In: "query", Name: "api_key"}}
	two := credential{apiKeyShape: apiKeyShape{In: "query", Name: "api-key"}}
	bearer := credential{scheme: "bearer"}
	inferred := map[string]credential{one.key(): one, two.key(): two, bearer.key(): bearer}
	name := func(order ...credential) (map[string]SecurityScheme, []*RouteInfo) {
		routes := []*RouteInfo{{Security: []SecurityRequirement{{"bearerAuth": {"read"}}}}}
		for _, c := range order {
			routes = append(routes, &RouteInfo{Security: []SecurityRequirement{{c.key(): {}}}})
		}
		return nameInferredSchemes(routes, &APISpecConfig{}, inferred, nil), routes
	}
	defs, routes := name(one, two, bearer)
	for _, n := range []string{"apiKeyAuthQueryApiKey", "apiKeyAuthQueryApiKey2", "bearerAuth2"} {
		if _, ok := defs[n]; !ok {
			t.Errorf("no scheme %q in %v", n, defs)
		}
	}
	if scopes := routes[0].Security[0]["bearerAuth"]; !slices.Equal(scopes, []string{"read"}) {
		t.Errorf("a requirement that was there changed: %v", routes[0].Security)
	}
	for i, c := range []credential{one, two, bearer} {
		for n := range routes[i+1].Security[0] {
			if !c.documentedBy(defs[n]) {
				t.Errorf("%+v is named %q, which is %+v", c, n, defs[n])
			}
		}
	}
	again, _ := name(bearer, two, one)
	for n, def := range defs {
		if again[n] != def {
			t.Errorf("%q is %+v in one order and %+v in the other", n, def, again[n])
		}
	}
}

// Another pass has given a name to a credential that reads alike.
func TestNameInferredSchemesTaken(t *testing.T) {
	c := credential{apiKeyShape: apiKeyShape{In: "query", Name: "api-key"}}
	made := map[string]SecurityScheme{
		"apiKeyAuthQueryApiKey": {Type: "apiKey", In: "query", Name: "api_key"},
		"apiKeyAuth":            {Type: "apiKey", In: "header", Name: "X"},
	}
	routes := []*RouteInfo{{Security: []SecurityRequirement{{c.key(): {}}}}}
	defs := nameInferredSchemes(routes, &APISpecConfig{}, map[string]credential{c.key(): c}, made)
	if len(defs) != 1 || defs["apiKeyAuthQueryApiKey2"].Name != "api-key" {
		t.Errorf("got %v", defs)
	}
	if _, ok := routes[0].Security[0]["apiKeyAuthQueryApiKey2"]; !ok {
		t.Errorf("the route has %v", routes[0].Security)
	}
}

// A preset's scheme that the project defines as something else is not the
// preset's any more.
func TestExistingSchemeOverridden(t *testing.T) {
	bearer := SecurityScheme{Type: "http", Scheme: "bearer"}
	cfg := &APISpecConfig{presetSchemes: map[string]SecurityScheme{"bearerAuth": bearer}}
	c := credential{scheme: "bearer"}
	if got := existingScheme(c, cfg, nil); got != "bearerAuth" {
		t.Errorf("preset: %q", got)
	}
	// So is one that a configured lookup made its own.
	if got := existingScheme(c, cfg, map[string]SecurityScheme{"bearerAuth": {Type: "apiKey", In: "query", Name: "key"}}); got != "" {
		t.Errorf("specialized: %q", got)
	}
	cfg.SecuritySchemes = map[string]SecurityScheme{"bearerAuth": {Type: "http", Scheme: "basic"}}
	if got := existingScheme(c, cfg, nil); got != "" {
		t.Errorf("overridden: %q", got)
	}
}

func TestBothRequired(t *testing.T) {
	a := []SecurityRequirement{{"basic": {}}, {"cookie": {}}}
	b := []SecurityRequirement{{"key": {}}}
	got := bothRequired(a, b)
	if len(got) != 2 || len(got[0]) != 2 || len(got[1]) != 2 {
		t.Errorf("both: %v", got)
	}
	if got[0]["key"] == nil || got[0]["basic"] == nil {
		t.Errorf("a scheme without scopes needs an empty list, not null: %v", got)
	}
	if got := bothRequired(nil, b); len(got) != 1 || len(got[0]) != 1 {
		t.Errorf("one: %v", got)
	}
}

// An inferred credential that gets the name of a scheme the operation requires
// already keeps the scopes of that one, in whatever order the two are read.
func TestNameInferredSchemesKeepsScopes(t *testing.T) {
	bearer := credential{scheme: "bearer"}
	cfg := &APISpecConfig{SecuritySchemes: map[string]SecurityScheme{"tokenAuth": {Type: "http", Scheme: "bearer"}}}
	for range 50 {
		routes := []*RouteInfo{
			{Security: []SecurityRequirement{{"tokenAuth": {"admin"}, bearer.key(): {}}}},
			{Security: []SecurityRequirement{{bearer.key(): nil}}},
		}
		nameInferredSchemes(routes, cfg, map[string]credential{bearer.key(): bearer}, nil)
		if got := routes[0].Security[0]; len(got) != 1 || !slices.Equal(got["tokenAuth"], []string{"admin"}) {
			t.Fatalf("security = %v, want tokenAuth with admin", got)
		}
		if got := routes[1].Security[0]["tokenAuth"]; got == nil || len(got) != 0 {
			t.Fatalf("scopes = %#v, want an empty list", got)
		}
	}
}
