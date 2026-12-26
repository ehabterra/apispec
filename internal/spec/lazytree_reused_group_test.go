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
	prefixed := func(rels ...*metadata.AssignmentLink) func(*metadata.AssignmentLink) bool {
		return func(rel *metadata.AssignmentLink) bool { return slices.Contains(rels, rel) }
	}
	for _, tc := range []struct {
		name     string
		madeFrom groupOrigins
		prefixed links
		want     links
	}{
		{"unrelated", nil, nil, links{a, b, c}},
		{"a chain", groupOrigins{b: {a}, c: {a, b}}, nil, links{c}},
		{"two made from one", groupOrigins{b: {a}, c: {a}}, nil, links{b, c}},
		{"a loop", groupOrigins{a: {b, c}, b: {a, c}, c: {a, b}}, nil, links{c}},
		{"a new prefix", groupOrigins{b: {a}, c: {b}}, links{b, c}, links{a, b, c}},
		{"a new prefix, then none", groupOrigins{b: {a}, c: {a, b}}, links{b}, links{c}},
		{"none, then a new prefix", groupOrigins{b: {a}, c: {a, b}}, links{c}, links{b, c}},
	} {
		in := links{a, b, c}
		if got := outermost(in, tc.madeFrom, prefixed(tc.prefixed...)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: kept %d links, want %d", tc.name, len(got), len(tc.want))
		}
		if !slices.Equal(in, links{a, b, c}) {
			t.Errorf("%s: the argument was changed", tc.name)
		}
	}
}
