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

package metadata

import "testing"

// TestConstIntIsProvedByTheTypeChecker: an argument carries an integer value
// only when go/types proved it a constant, whatever it is called; a variable
// holding the same number, or a constant spelled like another, does not
// borrow one.
func TestConstIntIsProvedByTheTypeChecker(t *testing.T) {
	meta := metadataFor(t, `package p

const denied = 401
const StatusUnauthorized = 200

func use(a ...int) {}

func main() {
	code := 401
	use(denied, StatusUnauthorized, code, 7)
}
`)
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		if meta.StringPool.GetString(edge.Callee.Name) != "use" {
			continue
		}
		// A bare literal is read from its text, as before.
		wants := []int{401, 200, 0, 0}
		for j, w := range wants {
			a := edge.Args[j]
			if got, _ := meta.ConstStatusOf(a); got != w {
				t.Errorf("arg %d (%s): got %d, want %d", j, a.GetName(), got, w)
			}
		}
		return
	}
	t.Fatal("no use call found")
}
