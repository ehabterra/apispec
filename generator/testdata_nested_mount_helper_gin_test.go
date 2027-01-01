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

// TestTestdata_NestedMountHelperGin pins the gin helper from issue #1248.
// The helper mounts with StripPrefix, and the inner prefix has to stay when
// the helper is called for two levels.
func TestTestdata_NestedMountHelperGin(t *testing.T) {
	out := loadTestdata(t, "nested_mount_helper_gin", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"/a/v/users",
		"/inline/v/users",
		"/once/users",
	}
	for _, p := range want {
		if opFor(out.Paths[p], "GET") == nil {
			t.Errorf("GET %s: expected operation, missing; documented %v", p, mapPathKeys(out.Paths))
		}
	}
	// /v/{p} is the inner engine's own mount route, documented before this
	// change as well. The dropped prefix was /a/users.
	if _, ok := out.Paths["/a/users"]; ok {
		t.Error("/a/users is documented, but the inner /v prefix was dropped")
	}
}
