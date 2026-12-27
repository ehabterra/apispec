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

// TestFieldChainRepeatedMethodKeepsBothCalls checks that a repeated method
// name stays two edges when a field selection sits between the calls,
// b.Step("a").Field.Sub("b").Step("c") (CodeRabbit review on PR #1159).
func TestFieldChainRepeatedMethodKeepsBothCalls(t *testing.T) {
	meta := metadataFor(t, `package p

type B struct{ Field *B }

func (b *B) Step(s string) *B { return b }
func (b *B) Sub(s string) *B  { return b }

func reg(x *B) {}

func main() {
	b := &B{}
	reg(b.Step("a").Field.Sub("b").Step("c"))
}
`)
	steps := 0
	for i := range meta.CallGraph {
		if meta.StringPool.GetString(meta.CallGraph[i].Callee.Name) == "Step" {
			steps++
		}
	}
	if steps != 2 {
		t.Errorf("Step edges = %d, want 2", steps)
	}
}
