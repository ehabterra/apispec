// Copyright 2027 Ehab Terra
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

import "testing"

// A later start has to see what an earlier one found, without walking it again.
func TestReachIndexAddedLater(t *testing.T) {
	id := func(n int32) planKey { return planKey{key: n} }
	// 1 -> 2 -> 3 (match), 1 -> 4; later 5 -> 6 -> 2 and 7 -> 4; 6 <-> 5.
	children := map[int32][]int32{1: {2, 4}, 2: {3}, 5: {6}, 6: {2, 5}, 7: {4}}
	asked := map[int32]int{}
	index := newReachIndex(
		func(p planKey) (out []planKey) {
			asked[p.key]++
			for _, c := range children[p.key] {
				out = append(out, id(c))
			}
			return out
		},
		func(p planKey) bool { return p.key == 3 },
	)
	index.add([]planKey{id(1)})
	index.add([]planKey{id(5), id(7)})
	for n, want := range map[int32]bool{1: true, 2: true, 3: true, 4: false, 5: true, 6: true, 7: false} {
		if index.reach[id(n)] != want {
			t.Errorf("reach[%d] = %v, want %v", n, !want, want)
		}
	}
	for n, times := range asked {
		if times != 1 {
			t.Errorf("children of %d asked %d times", n, times)
		}
	}
}
