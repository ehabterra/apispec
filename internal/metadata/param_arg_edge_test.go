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

import (
	"maps"
	"testing"
)

// TestParamArgCarriesCallEdge checks that a call passed inline is linked to
// its own edge in the callee's parameter map as it is in the argument list
// (issue #760). The parameter map holds copies of the arguments, taken
// before the walk linked the calls inside them, so `reg(dirAt(gt))` read
// through reg's parameter had no edge to follow into dirAt.
//
// A literal and a variable passed alongside have no call to link.
func TestParamArgCarriesCallEdge(t *testing.T) {
	meta := metadataFor(t, `package p

type Mux struct{}

func (m *Mux) Group(p string) *Mux { return m }

func dirAt(parent *Mux, at string) *Mux { return parent.Group(at) }

func reg(g *Mux, path string, alt *Mux) {}

func main() {
	gt := &Mux{}
	reg(dirAt(gt, "/c"), "/x", gt)
}
`)
	var reg, dirAt *CallGraphEdge
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		switch meta.StringPool.GetString(e.Callee.Name) {
		case "reg":
			reg = e
		case "dirAt":
			dirAt = e
		}
	}
	if reg == nil || dirAt == nil {
		t.Fatalf("edges missing: reg %v, dirAt %v", reg != nil, dirAt != nil)
	}
	g, ok := reg.ParamArgMap["g"]
	if !ok {
		t.Fatalf("reg has no argument for g: %v", reg.ParamArgMap)
	}
	if g.Edge == nil {
		t.Fatal("reg's argument for g has no edge; want dirAt's")
	}
	if g.Edge.Position != dirAt.Position || g.Edge.Callee.Name != dirAt.Callee.Name {
		t.Errorf("reg's argument for g is linked to %s, want dirAt's edge",
			meta.StringPool.GetString(g.Edge.Callee.Name))
	}
	if inArgs := reg.Args[0].Edge; inArgs != g.Edge {
		t.Errorf("parameter and argument list link different edges: %p vs %p", g.Edge, inArgs)
	}
	for _, name := range []string{"path", "alt"} {
		if a := reg.ParamArgMap[name]; a.Edge != nil {
			t.Errorf("reg's argument for %s is linked to an edge; it holds no call", name)
		}
	}
}

// TestParamArgOfMethodExpression checks that a method called as an expression
// binds its parameters past the receiver it is given first, as the same call
// on a value does.
func TestParamArgOfMethodExpression(t *testing.T) {
	meta := metadataFor(t, `package p

type box struct{}

func (box) put(a string, rest ...string) {}

func asValue() { box{}.put("one", "two", "three") }

func asExpr() { box.put(box{}, "one", "two", "three") }

func asPointerExpr() { (*box).put(&box{}, "one") }

func bare() { box.put(box{}, "one") }
`)
	want := map[string]map[string]string{
		"asValue":       {"a": `"one"`, "rest": `"two"`},
		"asExpr":        {"a": `"one"`, "rest": `"two"`},
		"asPointerExpr": {"a": `"one"`},
		"bare":          {"a": `"one"`},
	}
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		caller := meta.StringPool.GetString(e.Caller.Name)
		bindings, ok := want[caller]
		if !ok || meta.StringPool.GetString(e.Callee.Name) != "put" {
			continue
		}
		delete(want, caller)
		got := map[string]string{}
		for name, arg := range e.ParamArgMap {
			got[name] = arg.GetValue()
		}
		if !maps.Equal(got, bindings) {
			t.Errorf("%s binds %v, want %v", caller, got, bindings)
		}
	}
	if len(want) != 0 {
		t.Errorf("no put call recorded in %v", want)
	}
}
