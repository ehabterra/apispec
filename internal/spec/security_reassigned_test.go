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
	"reflect"
	"strconv"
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

// placedWrite is a write of a callee at a line of a.go.
func placedWrite(meta *metadata.Metadata, fn string, line int) metadata.Assignment {
	w := calleeWrite(fn)
	w.Position = meta.StringPool.Get("a.go:" + strconv.Itoa(line) + ":2")
	return w
}

// writesAt decides nothing it cannot: an unplaced read, an address handed out,
// a body that jumps, and an incoming value (a parameter's, a package
// variable's) that no write settles. With no block index the writes cannot be
// told apart by branch, so only the pinned case decides: a goto or an address
// must keep it from doing so. The branch rules are covered by the gin fixture.
func TestWritesAt_Undecided(t *testing.T) {
	meta := newTestMeta()
	writes := []metadata.Assignment{placedWrite(meta, "a", 3), placedWrite(meta, "b", 5)}
	set := &handlerValueSet{meta: meta}
	at := readPoint{pos: codePos{file: "a.go", line: 9, col: 2}}
	local := mkIdent(meta, "mw", "")
	local.Local = true
	param := mkIdent(meta, "mw", "")
	withParam := calleeBody{params: []*metadata.CallArgument{param}}

	cases := []struct {
		name        string
		at          readPoint
		ident       *metadata.CallArgument
		body        calleeBody
		wantDecided bool
		wantPlaced  bool
	}{
		{"unplaced read", readPoint{}, local, calleeBody{}, false, false},
		{"both writes certainly run", at, local, calleeBody{}, true, true},
		{"goto", at, local, calleeBody{vars: &metadata.InterfaceVars{Jumps: true}}, false, false},
		{"local address taken", at, local, calleeBody{locals: map[string]metadata.LocalDecl{"mw": {Addressed: true}}}, false, false},
		{"parameter address taken", at, param, calleeBody{params: withParam.params, addressed: []string{"mw"}}, false, false},
		{"package variable, nothing settles it", readPoint{pos: codePos{file: "a.go", line: 4, col: 2}}, mkIdent(meta, "mw", ""), calleeBody{}, false, false},
	}
	for _, tc := range cases {
		_, decided, placed := set.writesAt(writes, tc.at, tc.ident, tc.body)
		if decided != tc.wantDecided || placed != tc.wantPlaced {
			t.Errorf("%s: decided=%v placed=%v, want %v %v", tc.name, decided, placed, tc.wantDecided, tc.wantPlaced)
		}
	}
}

// Alternatives, scopes and credential shapes are sets: the same security in a
// different order agrees, a different one does not.
func TestSecurityOfNormalized(t *testing.T) {
	a := securityOf{
		reqs:   []SecurityRequirement{{"bearerAuth": {"r", "w"}}, {"apiKeyAuth": {}}},
		shapes: map[string][]apiKeyShape{"apiKeyAuth": {{In: "header", Name: "X"}, {In: "query", Name: "k"}}},
	}
	b := securityOf{
		reqs:   []SecurityRequirement{{"apiKeyAuth": {}}, {"bearerAuth": {"w", "r"}}},
		shapes: map[string][]apiKeyShape{"apiKeyAuth": {{In: "query", Name: "k"}, {In: "header", Name: "X"}}},
	}
	if !reflect.DeepEqual(a.normalized(), b.normalized()) {
		t.Errorf("same security in another order differs:\n%+v\n%+v", a.normalized(), b.normalized())
	}
	if a.reqs[0]["bearerAuth"][0] != "r" {
		t.Error("normalizing changed the original")
	}
	b.public = true
	if reflect.DeepEqual(a.normalized(), b.normalized()) {
		t.Error("a different public flag must not agree")
	}
	b.public = false
	b.reqs[1]["bearerAuth"] = []string{"r"}
	if reflect.DeepEqual(a.normalized(), b.normalized()) {
		t.Error("different scopes must not agree")
	}
}

// closureEdge is a registration inside a function literal, whose own record
// does not exist: the declaration around it is its ParentFunction, with the
// given parameter names and writes to `mw`.
func closureEdge(params []string, writes ...metadata.Assignment) (*metadata.CallGraphEdge, *metadata.Metadata) {
	edge, meta := reassignedEdge(writes...)
	sp := meta.StringPool
	fn := meta.Packages["app"].Files["main.go"].Functions["setup"]
	for _, name := range params {
		fn.Signature.Args = append(fn.Signature.Args, mkIdent(meta, name, ""))
	}
	edge.ParentFunction = &metadata.Call{Meta: meta, Name: sp.Get("setup"), Pkg: sp.Get("app"), RecvType: -1}
	edge.Caller = metadata.Call{Meta: meta, Name: sp.Get("FuncLit:main.go:9:2"), Pkg: sp.Get("app"), RecvType: -1}
	return edge, meta
}

// A variable read in a function literal is the one of the declaration around
// it, whose record holds the literal's writes too.
func TestResolveMiddlewareIdentRef_Closure(t *testing.T) {
	edge, meta := closureEdge(nil, calleeWrite("jwtAuth"))
	ref, ok := resolveMiddlewareIdentRef(edge, mkIdent(meta, "mw", ""), meta, nil)
	if !ok || ref.FunctionName != "jwtAuth" {
		t.Fatalf("closure read = %+v ok=%v, want the enclosing variable's write", ref, ok)
	}
}

// A parameter of the literal itself is not a variable of the declaration around
// it: not found, as before. When the declaration has a parameter of that name
// too and shadows it, the facts cannot say which one the read names, so the
// variable is undecided whatever the write above says, with the write kept as a
// candidate; without the shadowing the write settles the parameter.
func TestResolveMiddlewareIdentRef_ClosureParameter(t *testing.T) {
	edge, meta := closureEdge(nil, calleeWrite("jwtAuth"))
	param := mkIdent(meta, "mw", "")
	param.Param = true
	if ref, ok := resolveMiddlewareIdentRef(edge, param, meta, nil); !ok || !ref.Opaque || ref.Alts != nil || ref.FunctionName != "mw" {
		t.Errorf("the literal's own parameter = %+v ok=%v, want its own ref, marked Param", ref, ok)
	}

	// One write: decided, if the parameter is not shadowed.
	edge, meta = closureEdge([]string{"mw"}, calleeWrite("jwtAuth"))
	param = mkIdent(meta, "mw", "")
	param.Param = true
	if ref, ok := resolveMiddlewareIdentRef(edge, param, meta, nil); !ok || ref.Alts != nil || ref.FunctionName != "jwtAuth" {
		t.Errorf("an unshadowed parameter = %+v ok=%v, want the write", ref, ok)
	}

	// Shadowed, but nothing writes the name: nothing to settle, the parameter
	// keeps its own ref and so its mappings.
	edge, meta = closureEdge([]string{"mw"})
	meta.Packages["app"].Files["main.go"].Functions["setup"].ShadowedParams = []string{"mw"}
	param = mkIdent(meta, "mw", "")
	param.Param = true
	if ref, ok := resolveMiddlewareIdentRef(edge, param, meta, nil); !ok || !ref.Opaque || ref.Alts != nil {
		t.Errorf("a shadowed, unwritten parameter = %+v ok=%v, want its own ref, marked Param", ref, ok)
	}

	// The same, shadowed by a literal's parameter: undecided, write kept.
	edge, meta = closureEdge([]string{"mw"}, calleeWrite("jwtAuth"))
	meta.Packages["app"].Files["main.go"].Functions["setup"].ShadowedParams = []string{"mw"}
	param = mkIdent(meta, "mw", "")
	param.Param = true
	ref, ok := resolveMiddlewareIdentRef(edge, param, meta, nil)
	if !ok || ref.Alts == nil || !ref.Alts.Undecided || len(ref.Alts.Refs) != 1 || ref.Alts.Refs[0].FunctionName != "jwtAuth" {
		t.Errorf("a shadowed parameter = %+v ok=%v, want undecided with jwtAuth as a candidate", ref, ok)
	}
}

// Two requirements that differ only in the order of their scopes are one
// alternative, and scopes that hold the separator of a joined key stay distinct
// whichever order they are listed in.
func TestSecurityOfNormalizedDuplicatesAndCollisions(t *testing.T) {
	dup := securityOf{reqs: []SecurityRequirement{{"A": {"read", "write"}}, {"A": {"write", "read"}}}}
	one := securityOf{reqs: []SecurityRequirement{{"A": {"read", "write"}}}}
	if !reflect.DeepEqual(dup.normalized(), one.normalized()) {
		t.Errorf("duplicates after sorting scopes stayed two:\n%+v\n%+v", dup.normalized(), one.normalized())
	}
	p, q := SecurityRequirement{"A": {"c", "a,b"}}, SecurityRequirement{"A": {"a", "b,c"}}
	pq := securityOf{reqs: []SecurityRequirement{p, q}}
	qp := securityOf{reqs: []SecurityRequirement{q, p}}
	if !reflect.DeepEqual(pq.normalized(), qp.normalized()) {
		t.Errorf("the same pair in another order differs:\n%+v\n%+v", pq.normalized(), qp.normalized())
	}
	if n := pq.normalized(); len(n.reqs) != 2 {
		t.Errorf("distinct requirements merged: %+v", n.reqs)
	}
}
