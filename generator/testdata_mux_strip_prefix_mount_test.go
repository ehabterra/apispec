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
)

// TestTestdata_MuxStripPrefixMount covers issue #696: a gorilla/mux router
// mounted through `PathPrefix(p).Handler(http.StripPrefix(p, sub))` is served
// under the stripped prefix, and its routes were documented at sub's bare
// paths. mux itself never strips, so the unstripped `.Handler(sub)` must keep
// sub's own paths: prefixing those would document a path nothing serves.
func TestTestdata_MuxStripPrefixMount(t *testing.T) {
	// nil config: framework detection merges mux with net/http, as the CLI does.
	out := loadTestdataWithFixtureConfig(t, "mux_strip_prefix_mount", nil)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for _, tc := range []struct {
		path, shape string
	}{
		{"/strip/s", "router behind an inline StripPrefix"},
		{"/v/vv", "StripPrefix assigned to a local first"},
		{"/h/hh", "router passed into a helper that does the stripped mount"},
		{"/api/docs/dd", "stripped mount under a prefixed subrouter"},
		{"/a/b/s", "stripped mount inside a router that is itself served stripped"},
		{"/a/x/c/t", "stripped mount under a subrouter inside a stripped router"},
		{"/d/dd2", "wrapper local overwritten before the call takes the second wrapper"},
		{"/k/ka", "wrapper local kept when the branch is not taken"},
		{"/kb/kb2", "wrapper local assigned on the branch"},
		{"/p", "unstripped PathPrefix(...).Handler(sub) keeps sub's own path"},
	} {
		item, ok := out.Paths[tc.path]
		if !ok {
			t.Errorf("%s missing (%s); have %v", tc.path, tc.shape, mapPathKeys(out.Paths))
			continue
		}
		if opFor(item, "GET") == nil {
			t.Errorf("GET %s missing (%s)", tc.path, tc.shape)
		}
	}

	for _, wrong := range []struct {
		path, why string
	}{
		{"/s", "stripped mount documented without its prefix (#696)"},
		{"/vv", "variable-held StripPrefix dropped its prefix"},
		{"/hh", "helper's stripped mount dropped its prefix"},
		{"/dd", "stripped mount under a subrouter dropped its prefix"},
		{"/api/docs/api/docs/dd", "strip prefix joined to the enclosing prefix instead of replacing it"},
		{"/docs/dd", "strip prefix taken from PathPrefix instead of the wrapper"},
		{"/b/s", "inner strip prefix replaced the outer stripped prefix"},
		{"/a/b/a/b/s", "outer stripped prefix composed twice"},
		{"/a/x/x/c/t", "inner strip prefix joined to the subrouter prefix it spells out"},
		{"/x/c/t", "inner strip prefix dropped the outer stripped prefix"},
		{"/t", "nested stripped mount documented without any prefix"},
		{"/plain/p", "unstripped mux mount prefixed: mux does not strip"},
		{"/k/kb2", "branch wrapper's router documented under the other wrapper's prefix"},
		{"/k/{wildcard}", "one of two routers documented as a handler of the prefix"},
		{"/kb/ka", "unconditional wrapper's router documented under the branch prefix"},
		{"/old/dd2", "overwritten wrapper's prefix kept"},
		{"/dd2", "overwritten-local stripped mount dropped its prefix"},
		{"/static/", "a stripped FileServer is no router mount"},
	} {
		if _, ok := out.Paths[wrong.path]; ok {
			t.Errorf("%s emitted: %s; have %v", wrong.path, wrong.why, mapPathKeys(out.Paths))
		}
	}
}
