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

// TestTestdata_MutualMountHelper checks that two routers mounting each other
// through one helper finish, and that a nested mount through that helper
// still keeps both prefixes (issue #1248).
func TestTestdata_MutualMountHelper(t *testing.T) {
	out := loadTestdata(t, "mutual_mount_helper", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	if opFor(out.Paths["/nest/v/users"], "GET") == nil {
		t.Errorf("GET /nest/v/users: expected operation, missing; documented %v", mapPathKeys(out.Paths))
	}
	if _, ok := out.Paths["/nest/users"]; ok {
		t.Error("/nest/users is documented, but the inner /v prefix was dropped")
	}
	// The mutual mounts have to be walked, and the walk has to return.
	for _, p := range []string{"/root/x/y/a", "/root/x/y/x/b"} {
		if opFor(out.Paths[p], "GET") == nil {
			t.Errorf("GET %s: expected operation, missing; documented %v", p, mapPathKeys(out.Paths))
		}
	}
}
