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

package spec

import (
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// A group made from another stands for both, so a chain of conditional groups
// leaves one place for a route, not one per combination; groups that are not
// made from each other all stay, and a cycle never leaves none.
func TestOutermost(t *testing.T) {
	a, b, c := &metadata.AssignmentLink{}, &metadata.AssignmentLink{}, &metadata.AssignmentLink{}
	type links = []*metadata.AssignmentLink
	for _, tc := range []struct {
		name     string
		madeFrom map[*metadata.AssignmentLink][]*metadata.AssignmentLink
		want     links
	}{
		{"unrelated", nil, links{a, b, c}},
		{"a chain", map[*metadata.AssignmentLink][]*metadata.AssignmentLink{b: {a}, c: {a, b}}, links{c}},
		{"two made from one", map[*metadata.AssignmentLink][]*metadata.AssignmentLink{b: {a}, c: {a}}, links{b, c}},
		{"a loop", map[*metadata.AssignmentLink][]*metadata.AssignmentLink{a: {b, c}, b: {a, c}, c: {a, b}}, links{c}},
	} {
		in := links{a, b, c}
		if got := outermost(in, tc.madeFrom); !slices.Equal(got, tc.want) {
			t.Errorf("%s: kept %d links, want %d", tc.name, len(got), len(tc.want))
		}
		if !slices.Equal(in, links{a, b, c}) {
			t.Errorf("%s: the argument was changed", tc.name)
		}
	}
}
