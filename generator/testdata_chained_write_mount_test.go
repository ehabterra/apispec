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

func TestTestdata_ChainedWriteMount(t *testing.T) {
	out := loadTestdata(t, "chained_write_mount_chi", spec.DefaultChiConfig())
	noDanglingRefs(t, out)

	want := []string{
		"/deep/users",
		"/first/users",
		"/main/users",
		"/second/orders",
		"/setup-first/users",
		"/setup-second/orders",
		"/setup/users",
	}
	if got := slices.Sorted(maps.Keys(out.Paths)); !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	for _, path := range want {
		if opFor(out.Paths[path], "GET") == nil {
			t.Errorf("GET %s missing", path)
		}
	}
}
