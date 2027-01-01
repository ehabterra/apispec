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
	"maps"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_CapturedGroupAlias covers routes a function literal registers on
// a plain copy of a group: they carry the group's prefix, as gin serves them.
func TestTestdata_CapturedGroupAlias(t *testing.T) {
	out := loadTestdata(t, "captured_group_alias", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{"/api/a/x", "/api/b/x", "/api/chain/x", "/api/direct", "/api/stored", "/api/var/x"}
	if got := slices.Sorted(maps.Keys(out.Paths)); !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	for _, p := range want {
		if out.Paths[p].Get == nil {
			t.Errorf("GET %s is not documented", p)
		}
	}
}
