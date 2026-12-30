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
	"go/ast"
	"go/types"
	"slices"
	"strings"
	"testing"
)

// TestNilAtCalls covers the order-aware record of what may hold nil at a call
// (issue #949): a write after the call does not reach it, one inside a loop
// does, and an arm that returns does not join the straight path.
func TestNilAtCalls(t *testing.T) {
	src := `package p
func fetch() []int { return nil }
func CALL(v []int) { _ = v }
func after() {
	items := fetch()
	CALL(items)
	items = nil
}
func loop() {
	items := fetch()
	for i := 0; i < 2; i++ {
		CALL(items)
		items = nil
	}
}
func returned() {
	items := []int{}
	if len(items) == 0 {
		items = nil
		return
	}
	CALL(items)
}
func appended() {
	var items []int
	for range fetch() {
		items = append(items, 1)
	}
	CALL(items)
}
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)

	// Every CALL(items) site, by the function it is in and its rendered position.
	sites := map[string]string{}
	for _, fn := range file.Decls {
		fd, ok := fn.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "CALL" {
				sites[fd.Name.Name] = formatPosition(fset.Position(call.Pos()))
			}
			return true
		})
	}
	if len(sites) != 4 {
		t.Fatalf("found %d CALL sites, want 4: %v", len(sites), sites)
	}

	fn := md.FunctionInPackage("p", "after")
	if fn.NilAtCalls == nil {
		t.Fatal("after: NilAtCalls is nil")
	}
	// The nil write comes after the call: recorded for the call, but clean.
	if names, ok := fn.NilAtCalls[sites["after"]]; !ok || slices.Contains(names, "items") {
		t.Errorf("after: NilAtCalls[CALL] = %v (recorded %v), want recorded without items", names, ok)
	}
	if names := md.FunctionInPackage("p", "loop").NilAtCalls[sites["loop"]]; !slices.Contains(names, "items") {
		t.Errorf("loop: NilAtCalls[CALL] = %v, want items", names)
	}
	if names := md.FunctionInPackage("p", "returned").NilAtCalls[sites["returned"]]; slices.Contains(names, "items") {
		t.Errorf("returned: NilAtCalls[CALL] = %v, want no items", names)
	}
	if names := md.FunctionInPackage("p", "appended").NilAtCalls[sites["appended"]]; !slices.Contains(names, "items") {
		t.Errorf("appended: NilAtCalls[CALL] = %v, want items", names)
	}
	if !strings.Contains(sites["loop"], "p.go:") {
		t.Errorf("loop call position = %q, want a p.go position", sites["loop"])
	}
}
