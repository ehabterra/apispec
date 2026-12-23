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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// reassignedEdge builds a registration edge whose caller holds the given
// writes to `mw`, none of them placed: the read point is unknown too.
func reassignedEdge(writes ...metadata.Assignment) (*metadata.CallGraphEdge, *metadata.Metadata) {
	meta := newTestMeta()
	sp := meta.StringPool
	fn := &metadata.Function{
		Name:          sp.Get("setup"),
		Pkg:           sp.Get("app"),
		AssignmentMap: map[string][]metadata.Assignment{"mw": writes},
	}
	meta.Packages = map[string]*metadata.Package{"app": {Files: map[string]*metadata.File{
		"main.go": {Functions: map[string]*metadata.Function{"setup": fn}},
	}}}
	edge := &metadata.CallGraphEdge{
		Caller: metadata.Call{Meta: meta, Name: sp.Get("setup"), Pkg: sp.Get("app"), RecvType: -1},
	}
	return edge, meta
}

func calleeWrite(fn string) metadata.Assignment {
	return metadata.Assignment{CalleeFunc: fn, CalleePkg: "app"}
}

// A single write whose place is unknown keeps the answer it always had, and
// several are undecided: nothing says which of them the call sees (#977).
func TestResolveMiddlewareIdentRef_UnplacedWrites(t *testing.T) {
	edge, meta := reassignedEdge(calleeWrite("jwtAuth"))
	ref, ok := resolveMiddlewareIdentRef(edge, mkIdent(meta, "mw", ""), meta, nil)
	if !ok || ref.FunctionName != "jwtAuth" || ref.Alts != nil {
		t.Fatalf("lone unplaced write = %+v ok=%v, want jwtAuth", ref, ok)
	}

	edge, meta = reassignedEdge(calleeWrite("jwtAuth"), calleeWrite("rateLimit"))
	ref, ok = resolveMiddlewareIdentRef(edge, mkIdent(meta, "mw", ""), meta, nil)
	if !ok || ref.Alts == nil || !ref.Alts.Undecided {
		t.Fatalf("several unplaced writes = %+v ok=%v, want an undecided variable", ref, ok)
	}
	if ref.FunctionName != "mw" || len(ref.Alts.Refs) != 2 {
		t.Errorf("variable ref = %+v, want mw with both candidates", ref)
	}
}

// middlewareWriteRef counts a plain function as a value and refuses a copy of
// a local, which holds another value it cannot read.
func TestMiddlewareWriteRef_Values(t *testing.T) {
	meta := newTestMeta()
	arg := mkIdent(meta, "mw", "")

	plain := metadata.Assignment{Value: *mkIdent(meta, "jwtFunc", "")}
	if ref, ok := middlewareWriteRef(&plain, arg); !ok || ref.FunctionName != "jwtFunc" {
		t.Errorf("plain function = %+v ok=%v", ref, ok)
	}

	local := mkIdent(meta, "other", "")
	local.Local = true
	if _, ok := middlewareWriteRef(&metadata.Assignment{Value: *local}, arg); ok {
		t.Error("a copy of a local must not read as a value")
	}
	if _, ok := middlewareWriteRef(&metadata.Assignment{Value: *mkSelector(meta, mkIdent(meta, "a", ""), mkIdent(meta, "b", ""))}, arg); !ok {
		t.Error("a selector reads as a value")
	}
}

// Writes at known places: an unplaced read point cannot decide, and a body that
// jumps or takes the variable's address never does.
func TestWritesAt_Undecided(t *testing.T) {
	meta := newTestMeta()
	writes := []metadata.Assignment{calleeWrite("a"), calleeWrite("b")}
	set := &handlerValueSet{meta: meta}

	if _, decided, placed := set.writesAt(writes, readPoint{}, "mw", calleeBody{}); decided || placed {
		t.Errorf("unplaced read: decided=%v placed=%v", decided, placed)
	}
}
