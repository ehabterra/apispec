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

// TestNilAtCallsControlFlow covers named results, captured writes in function
// literals, target-specific break/continue state, nil comparisons, and
// fallthrough between switch clauses.
// TestNilAtCallsLoopCompareSelect covers condition-less loop exits, infeasible
// nil comparisons, and blocking select fallthrough.
func TestNilAtCallsLoopCompareSelect(t *testing.T) {
	src := `package p
func CALL(v []int) { _ = v }
func fetch() []int { return nil }
func conditionless() {
	var items []int
	for {
		items = []int{}
		break
	}
	CALL(items)
}
func infeasible() {
	items := []int{}
	if items != nil {
		CALL(items)
	}
	CALL(items)
}
func nullable() {
	items := fetch()
	if items == nil {
		CALL(items)
	}
}
func blockingSelect() {
	var items []int
	ch := make(chan int)
	select {
	case <-ch:
		items = []int{}
	}
	CALL(items)
}
func defaultSelect() {
	var items []int
	ch := make(chan int)
	select {
	case <-ch:
		items = []int{}
	default:
	}
	CALL(items)
}
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset,
	)
	sites := map[string][]string{}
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
				sites[fd.Name.Name] = append(sites[fd.Name.Name], formatPosition(fset.Position(call.Pos())))
			}
			return true
		})
	}
	wantNil := map[string][]bool{
		"conditionless":  {false},
		"infeasible":     {false, false},
		"nullable":       {true},
		"blockingSelect": {false},
		"defaultSelect":  {true},
	}
	for name, want := range wantNil {
		fn := md.FunctionInPackage("p", name)
		if fn == nil || fn.NilAtCalls == nil {
			t.Fatalf("%s: NilAtCalls is nil", name)
		}
		if len(sites[name]) != len(want) {
			t.Fatalf("%s: got %d CALL sites, want %d", name, len(sites[name]), len(want))
		}
		for i, pos := range sites[name] {
			names, ok := fn.NilAtCalls[pos]
			if !ok {
				t.Errorf("%s CALL #%d: missing NilAtCalls entry", name, i)
				continue
			}
			got := slices.Contains(names, "items")
			if got != want[i] {
				t.Errorf("%s CALL #%d: NilAtCalls = %v, want items=%v", name, i, names, want[i])
			}
		}
	}
}

func TestNilAtCallsControlFlow(t *testing.T) {
	src := `package p
func CALL(v []int) { _ = v }
func run(func()) {}
var q bool
func named() (items []int) {
	items = nil
	CALL(items)
	return
}
func captured() {
	items := []int{}
	run(func() { items = nil })
	CALL(items)
}
func loopBreak() {
	items := []int{}
	for q {
		if q {
			items = nil
			break
		}
	}
	CALL(items)
}
func switchBreak() {
	items := []int{}
	switch {
	case q:
		items = nil
		break
	}
	CALL(items)
}
func compared() {
	var items []int
	if items == nil {
		items = []int{}
	}
	CALL(items)
}
func fallthroughCase() {
	items := []int{}
	switch {
	case q:
		items = nil
		fallthrough
	default:
		CALL(items)
	}
}
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset,
	)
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
	for _, name := range []string{"named", "loopBreak", "switchBreak", "fallthroughCase"} {
		fn := md.FunctionInPackage("p", name)
		if fn == nil || fn.NilAtCalls == nil {
			t.Fatalf("%s: NilAtCalls is nil", name)
		}
		names, ok := fn.NilAtCalls[sites[name]]
		if !ok {
			t.Errorf("%s: missing NilAtCalls entry for CALL", name)
		} else if !slices.Contains(names, "items") {
			t.Errorf("%s: NilAtCalls[CALL] = %v, want items", name, names)
		}
	}
	if fn := md.FunctionInPackage("p", "compared"); fn == nil || fn.NilAtCalls == nil {
		t.Fatal("compared: NilAtCalls is nil")
	} else if names, ok := fn.NilAtCalls[sites["compared"]]; !ok {
		t.Errorf("compared: missing NilAtCalls entry for CALL")
	} else if slices.Contains(names, "items") {
		t.Errorf("compared: NilAtCalls[CALL] = %v, want no items", names)
	}
	if fn := md.FunctionInPackage("p", "captured"); fn == nil || fn.NilAtCalls != nil {
		t.Errorf("captured: NilAtCalls = %v, want nil fallback", fn.NilAtCalls)
	}
}

// TestNilAtCallsLoopEdges covers joins that must keep the first non-nil fact,
// breaks that leave the loop instead of flowing to the next iteration,
// terminating loop bodies, and continue states that reach a for post statement.
func TestNilAtCallsLoopEdges(t *testing.T) {
	src := `package p
func CALL(v []int) { _ = v }
func fetch() []int { return nil }
var q bool
func nonNilJoin() {
	items := []int{}
	if q { println() }
	if items != nil { println() }
	CALL(items)
}
func breakBackedge() {
	items := []int{}
	for q {
		CALL(items)
		if q {
			items = nil
			break
		}
	}
}
func returningLoop() {
	items := []int{}
	for q {
		CALL(items)
		items = nil
		return
	}
	items = []int{}
	CALL(items)
}
func rangeReturn() {
	items := []int{}
	for range []int{1} {
		CALL(items)
		items = nil
		return
	}
	items = []int{}
	CALL(items)
}
func continuePost() {
	items := []int{}
	for i := 0; i < 2; CALL(items) {
		if q {
			items = nil
			continue
		}
	}
}
func loopExitRefine() {
	var items []int
	for items == nil {
		items = []int{}
	}
	CALL(items)
}
func postPanic() {
	items := []int{}
	for ; q; panic(items) {
		CALL(items)
		items = nil
	}
	items = []int{}
	CALL(items)
}
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset,
	)
	sites := map[string][]string{}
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
				sites[fd.Name.Name] = append(sites[fd.Name.Name], formatPosition(fset.Position(call.Pos())))
			}
			return true
		})
	}
	wantNil := map[string][]bool{
		"nonNilJoin":     {false},
		"breakBackedge":  {false},
		"returningLoop":  {false, false},
		"rangeReturn":    {false, false},
		"continuePost":   {true},
		"loopExitRefine": {false},
		"postPanic":      {false, false},
	}
	for name, want := range wantNil {
		fn := md.FunctionInPackage("p", name)
		if fn == nil || fn.NilAtCalls == nil {
			t.Fatalf("%s: NilAtCalls is nil", name)
		}
		if len(sites[name]) != len(want) {
			t.Fatalf("%s: got %d CALL sites, want %d", name, len(sites[name]), len(want))
		}
		for i, pos := range sites[name] {
			names, ok := fn.NilAtCalls[pos]
			if !ok {
				t.Errorf("%s CALL #%d: missing NilAtCalls entry", name, i)
				continue
			}
			got := slices.Contains(names, "items")
			if got != want[i] {
				t.Errorf("%s CALL #%d: NilAtCalls = %v, want items=%v", name, i, names, want[i])
			}
		}
	}
}

// TestNilAtCallsLogicalConditions covers conjunctions and disjunctions in
// nil conditions, including negated comparisons and infeasible branches.
func TestNilAtCallsLogicalConditions(t *testing.T) {
	src := `package p
func CALL(v []int) { _ = v }
func fetch() []int { return nil }
var q bool
func andTrue() {
	items := fetch()
	if items != nil && q {
		CALL(items)
	}
}
func andFalseJoin() {
	items := fetch()
	if items != nil && q {
	} else {
		CALL(items)
	}
}
func andInfeasibleThen() {
	items := []int{}
	if items == nil && q {
		println()
	}
	CALL(items)
}
func andInfeasibleElse() {
	items := []int{}
	other := []int{}
	if items != nil && other != nil {
	} else {
		println()
	}
	CALL(items)
}
func orTrueJoin() {
	items := fetch()
	if items != nil || q {
		CALL(items)
	}
}
func orFalse() {
	items := fetch()
	if items != nil || q {
	} else {
		CALL(items)
	}
}
func orFalseUnaryInfeasible() {
	items := []int{}
	if items != nil || q {
	} else {
		println()
	}
	CALL(items)
}
func orInfeasibleTrue() {
	items := []int{}
	other := []int{}
	if items == nil || other == nil {
		println()
	}
	CALL(items)
}
func negated() {
	items := fetch()
	if !(items != nil) {
		CALL(items)
	}
}
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset,
	)
	sites := map[string][]string{}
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
				sites[fd.Name.Name] = append(sites[fd.Name.Name], formatPosition(fset.Position(call.Pos())))
			}
			return true
		})
	}
	wantNil := map[string][]bool{
		"andTrue":                {false},
		"andFalseJoin":           {true},
		"andInfeasibleThen":      {false},
		"andInfeasibleElse":      {false},
		"orTrueJoin":             {true},
		"orFalse":                {true},
		"orFalseUnaryInfeasible": {false},
		"orInfeasibleTrue":       {false},
		"negated":                {true},
	}
	for name, want := range wantNil {
		fn := md.FunctionInPackage("p", name)
		if fn == nil || fn.NilAtCalls == nil {
			t.Fatalf("%s: NilAtCalls is nil", name)
		}
		if len(sites[name]) != len(want) {
			t.Fatalf("%s: got %d CALL sites, want %d", name, len(sites[name]), len(want))
		}
		for i, pos := range sites[name] {
			names, ok := fn.NilAtCalls[pos]
			if !ok {
				t.Errorf("%s CALL #%d: missing NilAtCalls entry", name, i)
				continue
			}
			got := slices.Contains(names, "items")
			if got != want[i] {
				t.Errorf("%s CALL #%d: NilAtCalls = %v, want items=%v", name, i, names, want[i])
			}
		}
	}
}

// TestNilAtCallsStatements covers tagged and type switches, len comparisons
// written with the call on the right, nil on the left, declarations with
// initializers, and the goto/label fallback.
func TestNilAtCallsStatements(t *testing.T) {
	src := `package p
func CALL(v []int) { _ = v }
func fetch() []int { return nil }
var q bool
func taggedDefault() {
	var items []int
	switch {
	case q:
		items = []int{}
	case !q:
		return
	default:
		CALL(items)
	}
}
func taggedNoDefault() {
	var items []int
	switch q {
	case true:
		items = []int{}
	}
	CALL(items)
}
func typeSwitch(v any) {
	var items []int
	switch v.(type) {
	case int:
		items = []int{}
	}
	CALL(items)
}
func nilLeft() {
	items := fetch()
	if nil != items {
		CALL(items)
	}
}
func lenNeq() {
	items := fetch()
	if len(items) != 0 {
		CALL(items)
	}
}
func zeroEqLen() {
	var items []int
	if 0 == len(items) {
		CALL(items)
	}
}
func zeroLtLen() {
	items := fetch()
	if 0 < len(items) {
		CALL(items)
	}
}
func declared() {
	var items = fetch()
	CALL(items)
}
func labeled() {
	items := fetch()
loop:
	for q {
		break loop
	}
	CALL(items)
}
func gotos() {
	items := fetch()
	goto done
done:
	CALL(items)
}
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset,
	)
	sites := map[string][]string{}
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
				sites[fd.Name.Name] = append(sites[fd.Name.Name], formatPosition(fset.Position(call.Pos())))
			}
			return true
		})
	}
	wantNil := map[string][]bool{
		"taggedDefault":   {true},
		"taggedNoDefault": {true},
		"typeSwitch":      {true},
		"nilLeft":         {false},
		"lenNeq":          {false},
		"zeroEqLen":       {true},
		"zeroLtLen":       {false},
		"declared":        {false},
	}
	for name, want := range wantNil {
		fn := md.FunctionInPackage("p", name)
		if fn == nil || fn.NilAtCalls == nil {
			t.Fatalf("%s: NilAtCalls is nil", name)
		}
		if len(sites[name]) != len(want) {
			t.Fatalf("%s: got %d CALL sites, want %d", name, len(sites[name]), len(want))
		}
		for i, pos := range sites[name] {
			names, ok := fn.NilAtCalls[pos]
			if !ok {
				t.Errorf("%s CALL #%d: missing NilAtCalls entry", name, i)
				continue
			}
			got := slices.Contains(names, "items")
			if got != want[i] {
				t.Errorf("%s CALL #%d: NilAtCalls = %v, want items=%v", name, i, names, want[i])
			}
		}
	}
	for _, name := range []string{"labeled", "gotos"} {
		fn := md.FunctionInPackage("p", name)
		if fn == nil || fn.NilAtCalls != nil {
			t.Errorf("%s: NilAtCalls = %v, want nil fallback", name, fn.NilAtCalls)
		}
	}
}
