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

// TestDirectChainedInvocationArgLinksOuterCall checks that an argument that
// calls the result of another call, factory()(7), links to the outer
// invocation, in the argument list and in the parameter map copy (CodeRabbit
// review on PR #1159). Both calls share call.Pos().
func TestDirectChainedInvocationArgLinksOuterCall(t *testing.T) {
	meta := metadataFor(t, `package p

func factory() func(int) int {
	return func(n int) int { return n }
}

func reg(x int) {}

func main() {
	reg(factory()(7))
}
`)
	var reg *CallGraphEdge
	var calls []*CallGraphEdge
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		switch meta.StringPool.GetString(e.Callee.Name) {
		case "reg":
			reg = e
		case "factory":
			calls = append(calls, e)
		}
	}
	if reg == nil {
		t.Fatal("reg edge missing")
	}
	for _, c := range calls {
		t.Logf("factory-named edge calleePos=%s pos=%s args=%d", meta.StringPool.GetString(c.Callee.Position), meta.StringPool.GetString(c.Position), len(c.Args))
	}
	got := reg.Args[0].Edge
	t.Logf("arg edge calleePos: %s args=%v", meta.StringPool.GetString(got.Callee.Position), func() int {
		if got == nil {
			return -1
		}
		return len(got.Args)
	}())
	if got == nil || len(got.Args) != 1 {
		t.Errorf("reg's argument should link to the outer invocation factory()(7), which has one argument")
	}
	if x := reg.ParamArgMap["x"]; x.Edge == nil || len(x.Edge.Args) != 1 {
		t.Errorf("reg's parameter x should link to the outer invocation factory()(7)")
	}
}
