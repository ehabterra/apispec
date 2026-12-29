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
	want = append(want, wrong...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("operations differ\n got  %v\n want %v", got, want)
	}

	// mountEach: the callback's own parameter shares the name of the helper's.
	// The router mounted is the callback's argument, which is not known here,
	// so nothing may be documented under /each; the helper's `sub` must not
	// be taken for it (that was /each/stray).
	for _, op := range got {
		if strings.Contains(op, "/each") {
			t.Errorf("%s: the router mounted under /each is the callback's own parameter; it is not the helper's", op)
		}
	}
}
