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

// TestTestdata_DynamicPrefixNameCollision_Frameworks pins issue #687 on the
// other frameworks' mount shapes (golden rule 5). On chi, Route reaches the
// mount handler twice; renaming before the re-visit guard used to add a
// phantom segment (`/{path3}/{path2}/item/{path}`). The nested cases pin #690:
// that re-visit is told apart by the mount call, so a nested mount whose prefix
// renders the same text as its parent's still joins, without doubling a
// prefix that really is a re-visit.
func TestTestdata_DynamicPrefixNameCollision_Frameworks(t *testing.T) {
	cases := []struct {
		name string
		cfg  *spec.APISpecConfig
		want []string
	}{
		{"chi", spec.DefaultChiConfig(), []string{
			"/{path}/a/import/{wildcard}",
			"/{path2}/a/item/{path}",
			"/{path2}/f/{path}/y",
			"/e/{path}/{path2}/x",
			// Nested prefixes are one segment each, unresolved or literal (#690).
			"/{path}/c/{path2}/inner/leaf",
			"/{path}/g/{path2}/g2/{path3}/g3/deep",
			"/v1/v1/twice",
			"/api/v1/v1/tail",
			// A sub-router Mounted under an unresolved prefix, itself Mounted
			// under one: two segments, not the outer one alone.
			"/{path}/outer/{path2}/inner/mounted",
		}},
		{"mux", spec.DefaultMuxConfig(), []string{
			// Receiver-style Path("/{path}") under an unresolved prefix: the route
			// keeps {path}, the prefix is the one renamed.
			"/{path2}/g/{path}",
			"/{path2}/k/{path}",
			// Late-resolved Path() (k, m): the verb comes first, so the route's
			// own {path} resolves after the prefix was joined.
			"/{path2}/m/zz/{path}",
			// Verb-first chains on a resolved prefix and the root router (#691).
			"/n/x",
			"/root",
			// Verb passed as a helper parameter: the head cannot resolve it, so the
			// continuation still documents the route rather than dropping the chain.
			"/paramverb",
			"/{path2}/a/item/{path}",
			"/{path2}/f/{path}/y",
			"/e/{path}/{path2}/x",
			// Nested prefixes are one segment each, unresolved or literal (#690).
			"/{path}/c/{path2}/inner/leaf",
			"/{path}/g/{path2}/g2/{path3}/g3/deep",
			"/v1/v1/twice",
			"/api/v1/v1/tail",
		}},
		{"echo", spec.DefaultEchoConfig(), []string{
			"/{path2}/a/item/{path}",
			"/{path2}/f/{path}/y",
			"/e/{path}/{path2}/x",
			// Nested prefixes are one segment each, unresolved or literal (#690).
			"/{path}/c/{path2}/inner/leaf",
			"/{path}/g/{path2}/g2/{path3}/g3/deep",
			"/v1/v1/twice",
			"/api/v1/v1/tail",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := loadTestdata(t, "dynamic_prefix_name_collision_"+tc.name, tc.cfg)
			noDanglingRefs(t, out)
			assertPlaceholderParams(t, out)
			if len(out.Paths) != len(tc.want) {
				t.Errorf("paths = %v, want %v", mapPathKeys(out.Paths), tc.want)
			}
			for _, p := range tc.want {
				if !hasPath(out, p) {
					t.Errorf("missing %s; have %v", p, mapPathKeys(out.Paths))
				}
			}
		})
	}
}

// TestTestdata_MuxVerbFirstChain_NoPhantomPost pins issue #691. In
// `k.Methods("DELETE").Path("/x").HandlerFunc(h)` the tracker also reaches
// Path and HandlerFunc as registrations of their own, minus the verb that heads
// the chain; they took the POST default and documented an operation nobody
// registered. Each chain must produce exactly the verb it names, at the path it
// names, on an unresolved prefix, a resolved prefix and the root router alike.
func TestTestdata_MuxVerbFirstChain_NoPhantomPost(t *testing.T) {
	out := loadTestdata(t, "dynamic_prefix_name_collision_mux", spec.DefaultMuxConfig())

	if hasPath(out, "/{path}") {
		t.Errorf("phantom operation at the bare placeholder /{path}; have %v", mapPathKeys(out.Paths))
	}
	for _, p := range []string{"/n", "/k", "/{path2}", "/x"} {
		if hasPath(out, p) {
			t.Errorf("phantom operation at the bare prefix %s; have %v", p, mapPathKeys(out.Paths))
		}
	}

	// Exactly one verb per verb-first route, and POST only where it was written.
	if it := out.Paths["/{path2}/k/{path}"]; it.Delete == nil || it.Post != nil {
		t.Errorf("/{path2}/k/{path}: want the DELETE only, got %+v", it)
	}
	if it := out.Paths["/{path2}/m/zz/{path}"]; it.Post == nil || it.Delete != nil || it.Get != nil {
		t.Errorf("/{path2}/m/zz/{path}: want the POST only, got %+v", it)
	}
	if it := out.Paths["/n/x"]; it.Put == nil || it.Post != nil {
		t.Errorf("/n/x: want the PUT only, got %+v", it)
	}
	if it := out.Paths["/root"]; it.Patch == nil || it.Post != nil {
		t.Errorf("/root: want the PATCH only, got %+v", it)
	}

	// The verb reaches the head as a helper parameter and resolves through the
	// caller's argument (issue #694): the GET it names, and no POST beside it.
	if it := out.Paths["/paramverb"]; it.Get == nil || it.Post != nil {
		t.Errorf("/paramverb: want the caller's GET only, got %+v", it)
	}

	// A chain with no Path() has no path of its own: no operation, as before.
	posts := 0
	for _, it := range out.Paths {
		if it.Post != nil {
			posts++
		}
	}
	// Case m is the only POST written.
	if posts != 1 {
		t.Errorf("POST operations = %d, want 1 (case m); have %v", posts, mapPathKeys(out.Paths))
	}
}
