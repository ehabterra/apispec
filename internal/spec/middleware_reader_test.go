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
	"strconv"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// copyBody builds a function whose variables carry the given writes, and a
// reader for a call in it. The writes are placed (lines of a.go) in one
// declaration with no branch, so what is read is decided by source order alone:
// the branch rules are the fixtures' (generator/testdata_auth_copied_mw_test.go).
func copyBody(vars map[string][]metadata.Assignment, blocks ...metadata.Block) (*middlewareReader, *metadata.Metadata) {
	meta := newTestMeta()
	sp := meta.StringPool
	fn := &metadata.Function{Name: sp.Get("setup"), Pkg: sp.Get("app"), AssignmentMap: vars}
	meta.Packages = map[string]*metadata.Package{"app": {Files: map[string]*metadata.File{
		"a.go": {Functions: map[string]*metadata.Function{"setup": fn}},
	}}}
	edge := &metadata.CallGraphEdge{Caller: metadata.Call{Meta: meta, Name: sp.Get("setup"), Pkg: sp.Get("app"), RecvType: -1}}
	entries := make([]indexedBlock, len(blocks))
	for i, b := range blocks {
		entries[i] = indexedBlock{Block: b, declStart: 1, declEnd: 1000}
	}
	flow := &blockIndex{byFile: map[string][]indexedBlock{"a.go": entries}, decls: map[string][]declSpan{"a.go": {{start: 1, end: 1000}}}}
	return &middlewareReader{
		edge: edge, meta: meta, flow: flow, body: enclosingBody(meta, edge),
		open: map[readKey]bool{},
	}, meta
}

func writeAt(meta *metadata.Metadata, line int, a metadata.Assignment) metadata.Assignment {
	a.Position = meta.StringPool.Get("a.go:" + strconv.Itoa(line) + ":2")
	a.Decl = false
	return a
}

// copyOfVar is `dst = src` at a line: a write whose value is a local.
func copyOfVar(meta *metadata.Metadata, line int, src string) metadata.Assignment {
	v := mkIdent(meta, src, "")
	v.Local = true
	return writeAt(meta, line, metadata.Assignment{Value: *v})
}

func calleeAt(meta *metadata.Metadata, line int, fn string) metadata.Assignment {
	return writeAt(meta, line, metadata.Assignment{CalleeFunc: fn, CalleePkg: "app"})
}

func localIdent(meta *metadata.Metadata, name string) *metadata.CallArgument {
	v := mkIdent(meta, name, "")
	v.Local = true
	return v
}

// refNames lists what a variable may hold, whatever way it is carried.
func refNames(ref MiddlewareRef) []string {
	if ref.Alts == nil {
		return []string{ref.FunctionName}
	}
	var out []string
	for _, r := range ref.Alts.Refs {
		out = append(out, r.FunctionName)
	}
	return out
}

// A copy is what its source held where it was made: a write to the source
// after the copy is not part of it.
func TestMiddlewareReader_Snapshot(t *testing.T) {
	var meta *metadata.Metadata
	r, meta := copyBody(nil)
	r.body.assigns = map[string][]metadata.Assignment{
		"src": {calleeAt(meta, 3, "jwtAuth"), calleeAt(meta, 6, "rateLimit")},
		"cp":  {copyOfVar(meta, 4, "src")},
	}
	at := readPoint{pos: codePos{file: "a.go", line: 9, col: 2}}
	ref, ok := r.read(localIdent(meta, "cp"), at, true)
	if !ok || ref.Alts == nil || ref.Alts.Undecided || !ref.Alts.Copy {
		t.Fatalf("cp = %+v ok=%v, want a settled copy", ref, ok)
	}
	if got := refNames(ref); len(got) != 1 || got[0] != "jwtAuth" {
		t.Errorf("cp holds %v, want jwtAuth: the write to src after the copy is not part of it", got)
	}
	// The source itself is the later value.
	r2, _ := copyBody(nil)
	r2.body.assigns = r.body.assigns
	r2.meta = meta
	if ref, _ := r2.read(localIdent(meta, "src"), at, true); ref.FunctionName != "rateLimit" {
		t.Errorf("src = %+v, want rateLimit", ref)
	}
}

// `a, b = b, a` reads both before it writes either, so each ends with the
// other's value, and neither sees its own new one.
func TestMiddlewareReader_Swap(t *testing.T) {
	r, meta := copyBody(nil)
	r.body.assigns = map[string][]metadata.Assignment{
		"a": {calleeAt(meta, 3, "jwtAuth"), copyOfVar(meta, 4, "b")},
		"b": {calleeAt(meta, 3, "rateLimit"), copyOfVar(meta, 4, "a")},
	}
	at := readPoint{pos: codePos{file: "a.go", line: 9, col: 2}}
	for name, want := range map[string]string{"a": "rateLimit", "b": "jwtAuth"} {
		ref, ok := r.read(localIdent(meta, name), at, true)
		if got := refNames(ref); !ok || len(got) != 1 || got[0] != want {
			t.Errorf("%s = %v ok=%v, want %s", name, got, ok, want)
		}
	}
}

// Each is the other's value: reading one comes back to itself, which ends the
// read and leaves the variable unreadable, not an endless walk.
func TestMiddlewareReader_Cycle(t *testing.T) {
	// The two copies sit in one loop, so each reaches the other's read.
	loop := metadata.Block{Kind: metadata.BlockLoop, StartLine: 4, StartCol: 1, EndLine: 7, EndCol: 80}
	r, meta := copyBody(nil, loop)
	r.body.assigns = map[string][]metadata.Assignment{
		"a": {calleeAt(meta, 3, "rateLimit"), copyOfVar(meta, 5, "b")},
		"b": {calleeAt(meta, 3, "rateLimit"), copyOfVar(meta, 6, "a")},
	}
	at := readPoint{pos: codePos{file: "a.go", line: 9, col: 2}}
	ref, ok := r.read(localIdent(meta, "a"), at, true)
	if !ok || ref.Alts == nil || !ref.Alts.Unreadable || !ref.Alts.Undecided {
		t.Fatalf("a = %+v ok=%v, want an undecided, unreadable variable", ref, ok)
	}
	// Ended by the cycle, not by running out of reads.
	if r.steps >= maxMiddlewareReads {
		t.Errorf("read %d values before stopping, want the cycle to end it early", r.steps)
	}
}

// What one resolution reads is bounded by the values it reads in total: a long
// chain of copies ends, unreadable, instead of costing the walk.
func TestMiddlewareReader_StepLimit(t *testing.T) {
	chain := func(n int) MiddlewareRef {
		r, meta := copyBody(nil)
		r.body.assigns = map[string][]metadata.Assignment{"v0": {calleeAt(meta, 2, "jwtAuth")}}
		for i := 1; i <= n; i++ {
			r.body.assigns["v"+strconv.Itoa(i)] = []metadata.Assignment{copyOfVar(meta, 2+i, "v"+strconv.Itoa(i-1))}
		}
		at := readPoint{pos: codePos{file: "a.go", line: 500, col: 2}}
		ref, ok := r.read(localIdent(meta, "v"+strconv.Itoa(n)), at, true)
		if !ok {
			t.Fatalf("chain of %d: not read", n)
		}
		return ref
	}
	if ref := chain(10); ref.Alts == nil || ref.Alts.Unreadable || refNames(ref)[0] != "jwtAuth" {
		t.Errorf("a chain of 10 copies = %+v, want jwtAuth", ref)
	}
	if ref := chain(maxMiddlewareReads + 5); ref.Alts == nil || !ref.Alts.Unreadable {
		t.Errorf("a chain past the limit = %+v, want unreadable", ref)
	}
}

// A conversion and parentheses carry the value they hold, and a conversion
// recorded as a call (`gin.HandlerFunc(f)` names HandlerFunc) is no callee.
func TestMiddlewareWriteRef_ConversionAndParen(t *testing.T) {
	meta := newTestMeta()
	arg := mkIdent(meta, "mw", "")
	conv := metadata.NewCallArgument(meta)
	conv.SetKind(metadata.KindTypeConversion)
	conv.Fun = mkSelector(meta, mkIdent(meta, "gin", ""), mkIdent(meta, "HandlerFunc", ""))
	conv.Args = []*metadata.CallArgument{mkIdentPkg(meta, "jwtFunc", "app")}
	w := metadata.Assignment{Value: *conv, CalleeFunc: "HandlerFunc", CalleePkg: "gin"}
	ref, ok := middlewareWriteRef(&w, arg)
	if !ok || ref.FunctionName != "jwtFunc" {
		t.Errorf("T(f) = %+v ok=%v, want the function it converts", ref, ok)
	}
	// A conversion of a local is a copy, read by the reader.
	conv.Args = []*metadata.CallArgument{localIdent(meta, "src")}
	w.Value = *conv
	if _, ok := middlewareWriteRef(&w, arg); ok {
		t.Error("T(local) must be left to the reader")
	}
	if src := copiedVariable(&w.Value); src == nil || src.GetName() != "src" {
		t.Errorf("copiedVariable(T(src)) = %v, want src", src)
	}
}

// A list reads its elements before the statement that writes it writes anything
// else: in `list, mw := []T{mw}, rateLimit()` it holds the mw from above.
func TestMiddlewareReader_ListElementBeforeItsStatement(t *testing.T) {
	r, meta := copyBody(nil)
	el := localIdent(meta, "mw")
	el.SetPosition("a.go:5:20") // past the start of the statement, at 5:2
	list := metadata.NewCallArgument(meta)
	list.SetKind(metadata.KindCompositeLit)
	list.Args = []*metadata.CallArgument{el}
	r.body.assigns = map[string][]metadata.Assignment{
		"mw":   {calleeAt(meta, 3, "jwtAuth"), calleeAt(meta, 5, "rateLimit")},
		"list": {writeAt(meta, 5, metadata.Assignment{Value: *list})},
	}
	got := r.listRefs(localIdent(meta, "list"), localIdent(meta, "m"), readPoint{pos: codePos{file: "a.go", line: 9, col: 2}})
	if !got.readable || len(got.refs) != 1 || got.refs[0].FunctionName != "jwtAuth" {
		t.Errorf("list holds %+v, want jwtAuth alone", got)
	}
}

// A copy remembers the variables its value came through, nearest to the value
// first, on the value and on the variable itself.
func TestMiddlewareReader_CopiedThrough(t *testing.T) {
	r, meta := copyBody(nil)
	r.body.assigns = map[string][]metadata.Assignment{
		"base": {calleeAt(meta, 3, "house")},
		"src":  {copyOfVar(meta, 4, "base")},
		"cp":   {copyOfVar(meta, 5, "src")},
		"cp2":  {copyOfVar(meta, 6, "cp")},
	}
	names := func(c *copiedThrough) (out []string) {
		if c != nil {
			for _, v := range c.names {
				out = append(out, v.FunctionName)
			}
		}
		return out
	}
	ref, _ := r.read(localIdent(meta, "cp2"), readPoint{pos: codePos{file: "a.go", line: 9, col: 2}}, true)
	if ref.Alts == nil || len(ref.Alts.Refs) != 1 {
		t.Fatalf("cp2 = %+v, want one value", ref)
	}
	// base holds house itself, so a mapping on base's name decides nothing there
	// and is not part of the chain.
	want := []string{"src", "cp"}
	if got := names(ref.Alts.Refs[0].through); !slices.Equal(got, want) {
		t.Errorf("the value came through %v, want %v", got, want)
	}
	if got := names(ref.Alts.through); !slices.Equal(got, want) {
		t.Errorf("the variable is a copy through %v, want %v", got, want)
	}
}
