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
	"testing"
)

// TestTestdata_CapturedGroupScoped locks in what a literal that reads a router
// keeps when the router scopes by nesting (#1061). The router `m` has no group,
// so placing the literal's calls on it would give them no prefix at all: a call
// in a literal handed to `m.Group`, or in one that is called inside it, is
// `/api/...` because it sits there, and putting it at the router's own place
// would document `/users` for `/api/v1/users`.
//
// The stored literal called inside the groups is not documented while nothing
// expands a literal held in a local (#1027); the set is exact so that it can
// only appear under its whole prefix.
func TestTestdata_CapturedGroupScoped(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "captured_group_scoped", houseRouterConfig("captured_group_scoped"))
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	have := mapPathKeys(out.Paths)
	slices.Sort(have)
	want := []string{"/direct/d", "/plain"}
	if !slices.Equal(have, want) {
		t.Fatalf("paths\n have %v\n want %v", have, want)
	}
}
