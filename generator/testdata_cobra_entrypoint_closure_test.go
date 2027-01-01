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

	"github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_CobraEntrypointClosure covers #1086 as navidrome has it: the
// command's Run literal reaches the mount only through a closure that a
// function returns and another runs. Gate 2 of the entrypoint roots followed
// call edges only, so the command "registered no routes", was never rooted and
// the whole document was empty, with nothing reported. Following a closure to
// the function that wrote it (as the route-reach hint already does) roots the
// command; the callback fix then puts the routes under /api.
func TestTestdata_CobraEntrypointClosure(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "cobra_entrypoint_closure", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	want := []string{"GET /api/ping", "POST /api/items"}
	slices.Sort(want)
	if got := operationSet(out); !slices.Equal(got, want) {
		t.Errorf("operations differ\n got  %v\n want %v", got, want)
	}
}
