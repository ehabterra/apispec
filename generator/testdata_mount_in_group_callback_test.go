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
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_MountInGroupCallback covers a helper that mounts a router it is
// handed inside a Group callback (#1086). The router and the prefix are
// parameters of the helper, captured by the literal, and no edge calls the
// literal, so the call that binds them is the one into the helper. Before, the
// four routers mounted through a callback were missing from the document with
// nothing reported; the one mounted without a callback was right.
//
// The expected set is what the program serves (checked with httptest against
// the fixture's own router): ping and items under every prefix.
func TestTestdata_MountInGroupCallback(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "mount_in_group_callback", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	got := operationSet(out)

	// /ready is the root router's own route.
	want := []string{"GET /ready"}
	for _, p := range []string{"one", "two", "plain", "param", "direct"} {
		want = append(want, "GET /"+p+"/ping", "POST /"+p+"/items")
	}
	// Not what the program serves, and the same on v0.5.21: `stray` is a router
	// the helper is handed and never mounts, found at the root.
	wrong := []string{"GET /stray"}
	// shadowMount: the callback's own parameter shadows the helper's `prefix`,
	// two literal levels below the helper, so the prefix is unknown here. It is
	// shown as the placeholder it is; the helper's "/helper" is not it (the
	// program serves /from-each).
	want = append(want, "GET /{prefix}/ping", "POST /{prefix}/items", "GET /shadow-status", "GET /shadow-body")
	want = append(want, wrong...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("operations differ\n got  %v\n want %v", got, want)
	}

	// mountEach: the callback's own parameter shares the name of the helper's.
	// The router mounted is the callback's argument, which is not known here,
	// so nothing may be documented under /each; the helper's `sub` must not
	// be taken for it (that was /each/stray).
	raw, _ := json.Marshal(out)
	for _, bad := range []string{"418", "Wrong"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("document contains %q: a status or schema taken from the helper's argument for a parameter the literal shadows", bad)
		}
	}
	for _, op := range got {
		if strings.Contains(op, "/helper") {
			t.Errorf("%s: /helper is the helper's argument; the literal's own parameter of the same name is what is mounted", op)
		}
		if strings.Contains(op, "/each") {
			t.Errorf("%s: the router mounted under /each is the callback's own parameter; it is not the helper's", op)
		}
	}
}
