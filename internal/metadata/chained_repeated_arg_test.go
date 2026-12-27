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

// TestChainedRepeatedMethodArgLinksOuterCall checks that an inline chained
// argument whose calls repeat one method name links to the outermost call of
// the chain, in the argument list and in the parameter map copy (CodeRabbit
// review on PR #1159). Every call of b.Step("a").Step("b") shares call.Pos(),
// so looking the argument up by that position finds the first Step.
func TestChainedRepeatedMethodArgLinksOuterCall(t *testing.T) {
	meta := metadataFor(t, `package p

type B struct{}

func (b *B) Step(s string) *B { return b }

func reg(x *B) {}

func main() {
	b := &B{}
	reg(b.Step("a").Step("b"))
}
`)
	var reg *CallGraphEdge
	var steps []*CallGraphEdge
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		switch meta.StringPool.GetString(e.Callee.Name) {
		case "reg":
			reg = e
		case "Step":
			steps = append(steps, e)
		}
	}
	if reg == nil || len(steps) != 2 {
		t.Fatalf("edges missing: reg %v, Step edges %d", reg != nil, len(steps))
	}
	var outer *CallGraphEdge
	for _, s := range steps {
		if s.Callee.Position != s.Position {
			outer = s
		}
	}
	if outer == nil {
		t.Fatal("no chained Step edge keyed by its selector position")
	}
	if got := reg.Args[0].Edge; got == nil || got.Callee.Position != outer.Callee.Position {
		t.Errorf("reg's argument links to %s, want the outer Step of the chain", describeEdge(meta, got))
	}
	x, ok := reg.ParamArgMap["x"]
	if !ok {
		t.Fatalf("reg has no argument for x: %v", reg.ParamArgMap)
	}
	if x.Edge == nil || x.Edge.Callee.Position != outer.Callee.Position {
		t.Errorf("reg's parameter x links to %s, want the outer Step of the chain", describeEdge(meta, x.Edge))
	}
}

func describeEdge(meta *Metadata, e *CallGraphEdge) string {
	if e == nil {
		return "<nil>"
	}
	return meta.StringPool.GetString(e.Callee.Name) + "@" + meta.StringPool.GetString(e.Callee.Position)
}
