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

// TestTestdata_NestedMountHelper pins a mount helper called for two levels
// (issue #1248). The helper writes r.Mount once, so the inner call carried
// the same call edge as the outer one and its prefix was dropped.
func TestTestdata_NestedMountHelper(t *testing.T) {
	out := loadTestdata(t, "nested_mount_helper", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"/a/v/users",      // the reported helper, called for two levels
		"/inline/v/users", // the same mounts written at the call site
		"/once/users",     // the helper called once
		"/deep/b/c/users", // the helper called for three levels
	}
	for _, p := range want {
		if opFor(out.Paths[p], "GET") == nil {
			t.Errorf("GET %s: expected operation, missing; documented %v", p, mapPathKeys(out.Paths))
		}
	}
	for _, p := range []string{"/a/users", "/v/users", "/inline/users", "/deep/users", "/deep/b/users"} {
		if _, ok := out.Paths[p]; ok {
			t.Errorf("%s is documented, but that path drops a mount prefix", p)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("expected %d paths, got %d: %v", len(want), len(out.Paths), mapPathKeys(out.Paths))
	}
}
