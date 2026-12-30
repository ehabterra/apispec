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
	"go/token"
	"go/types"
	"sort"
)

// nilAtCalls records, for the nilable variables fn's body declares, the calls
// that run while one of them may hold nil (Function.NilAtCalls, issue #949).
//
// AssignmentMap and LocalDecls are keyed by name and say nothing about ORDER,
// so a write of nil that comes after the call it would widen (`Encode(items);
// items = nil`) read as though it could reach the call. Here the body is
// walked in execution order, keeping per variable whether a value reaching the
// current point can be nil:
//
//	var items []Item      // nil may reach here
//	items := fetch()      // a value: nil does not reach here
//	items = nil           // nil may reach here
//	items = append(items, x) // keeps what items held
//	if q { items = nil }  // the two arms join: nil may reach here
//	if q { items = nil; return } // the arm ends, so after the if items is as before
//	for { Encode(items); items = nil } // the loop repeats: nil reaches Encode
//
// The answer is an over-approximation: anything it is not sure about is "may
// be nil", which keeps a body documented as nullable rather than dropping a
// null the wire can carry. A call inside a function literal is not recorded:
// its execution is not ordered by position (the literal may run after later
// writes), so the reader falls back to the position-free rule there. `goto`
// and labeled branches are not modeled either: the whole body falls back.
//
// The result maps a call's rendered position («file:line:col», the string
// CallGraphEdge.Position pools) to the sorted names that may hold nil when it
// runs; a call entered with no such name maps to an empty slice, so a caller
// can tell the two from a call that was never recorded. nil means the body
// was not analyzed.
//
// The key is rendered here and not interned: a position string added to the
// pool before the call graph is built would reorder the pool every existing
// golden records.
func nilAtCalls(fn *ast.FuncDecl, info *types.Info, fset *token.FileSet, metadata *Metadata) map[string][]string {
	if fn.Body == nil || info == nil || fset == nil || metadata == nil {
		return nil
	}
	unsupported := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if unsupported {
			return false
		}
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.LabeledStmt:
			unsupported = true
			return false
		case *ast.BranchStmt:
			if n.Tok == token.GOTO || n.Label != nil {
				unsupported = true
				return false
			}
		}
		return true
	})
	if unsupported {
		return nil
	}

	f := &nilFlow{
		info:      info,
		fset:      fset,
		tracked:   map[*types.Var]bool{},
		nameCount: map[string]int{},
		positions: map[string][]string{},
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		id, ok := n.(*ast.Ident)
		if !ok || id.Name == "_" {
			return true
		}
		v, ok := info.Defs[id].(*types.Var)
		if !ok || v.IsField() || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() {
			return true
		}
		if !nilable(v.Type()) {
			return true
		}
		f.tracked[v] = true
		f.nameCount[v.Name()]++
		return true
	})

	start := make(nilState, len(f.tracked))
	for v := range f.tracked {
		start[v] = false
	}
	f.block(fn.Body.List, start)
	return f.positions
}

// nilState says, per tracked variable, whether a value reaching the current
// point can be nil. The map always holds every tracked variable.
type nilState map[*types.Var]bool

type nilFlow struct {
	info      *types.Info
	fset      *token.FileSet
	tracked   map[*types.Var]bool
	nameCount map[string]int
	positions map[string][]string
	breaks    []nilState
}

func cloneNilState(s nilState) nilState {
	out := make(nilState, len(s))
	for v, b := range s {
		out[v] = b
	}
	return out
}

// mergeNilState joins src into dst: a variable may be nil after the join when
// it may be nil on either path.
func mergeNilState(dst, src nilState) {
	for v, b := range src {
		if b {
			dst[v] = true
		}
	}
}

func sameNilState(a, b nilState) bool {
	for v, x := range a {
		if b[v] != x {
			return false
		}
	}
	return true
}

// record stores what may be nil when the call at pos runs. A position seen
// twice — `f(g()).Encode(x)` puts the outer call and the first call at one
// position — is evaluated at the same point, so the answers agree.
func (f *nilFlow) record(pos token.Pos, s nilState) {
	if !pos.IsValid() {
		return
	}
	p := f.fset.Position(pos)
	if !p.IsValid() {
		return
	}
	names := []string{}
	for v := range f.tracked {
		if s[v] && f.nameCount[v.Name()] == 1 {
			names = append(names, v.Name())
		}
	}
	sort.Strings(names)
	f.positions[formatPosition(p)] = names
}

// recordExpr records every call in expr at the current state, leaving function
// literals alone for the reason in nilAtCalls.
func (f *nilFlow) recordExpr(expr ast.Expr, s nilState) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			f.record(n.Pos(), s)
		}
		return true
	})
}

func (f *nilFlow) isNilExpr(expr ast.Expr) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok || f.info == nil {
		return false
	}
	_, isNil := f.info.ObjectOf(id).(*types.Nil)
	return isNil
}

func (f *nilFlow) isBuiltinCall(expr ast.Expr, name string) bool {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok {
		return false
	}
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok || f.info == nil {
		return false
	}
	b, ok := f.info.ObjectOf(id).(*types.Builtin)
	return ok && b.Name() == name
}

func (f *nilFlow) isPanic(stmt ast.Stmt) bool {
	es, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return false
	}
	return f.isBuiltinCall(es.X, "panic")
}

// varOf returns the tracked local an identifier names, or nil: a definition
// (`x := …`, `var x …`, a range variable) or a use (`x = …`).
func (f *nilFlow) varOf(id *ast.Ident) *types.Var {
	if id == nil || id.Name == "_" || f.info == nil {
		return nil
	}
	obj := f.info.Defs[id]
	if obj == nil {
		obj = f.info.Uses[id]
	}
	v, ok := obj.(*types.Var)
	if !ok || !f.tracked[v] {
		return nil
	}
	return v
}

// appendsToItself reports whether expr is `append(v, …)` for the variable v.
func (f *nilFlow) appendsToItself(expr ast.Expr, v *types.Var) bool {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok || len(call.Args) == 0 || f.info == nil {
		return false
	}
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok {
		return false
	}
	if b, ok := f.info.ObjectOf(id).(*types.Builtin); !ok || b.Name() != "append" {
		return false
	}
	first, ok := ast.Unparen(call.Args[0]).(*ast.Ident)
	if !ok {
		return false
	}
	return f.info.ObjectOf(first) == v
}

// assign applies an assignment statement to the state. All right-hand sides
// are evaluated first, against the state before the write.
func (f *nilFlow) assign(st *ast.AssignStmt, s nilState) (nilState, bool) {
	for _, r := range st.Rhs {
		f.recordExpr(r, s)
	}
	next := map[*types.Var]bool{}
	for i, l := range st.Lhs {
		id, ok := ast.Unparen(l).(*ast.Ident)
		if !ok {
			continue
		}
		v := f.varOf(id)
		if v == nil {
			continue
		}
		// Any value settles the variable as not known to be nil; only the
		// predeclared nil, and an append to itself, keep or make it nil.
		nilNow := false
		if len(st.Rhs) == len(st.Lhs) {
			rhs := st.Rhs[i]
			switch {
			case f.isNilExpr(rhs):
				nilNow = true
			case f.appendsToItself(rhs, v):
				nilNow = s[v]
			}
		}
		next[v] = nilNow
	}
	for v, b := range next {
		s[v] = b
	}
	return s, true
}

// decl applies a `var` declaration to the state: a name with no value, or
// with the predeclared nil, holds nil; any other initializer settles it.
func (f *nilFlow) decl(st *ast.DeclStmt, s nilState) {
	gd, ok := st.Decl.(*ast.GenDecl)
	if !ok || gd.Tok != token.VAR {
		return
	}
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for _, val := range vs.Values {
			f.recordExpr(val, s)
		}
		for i, name := range vs.Names {
			v := f.varOf(name)
			if v == nil {
				continue
			}
			switch {
			case len(vs.Values) == 0:
				s[v] = true
			case len(vs.Values) == len(vs.Names):
				s[v] = f.isNilExpr(vs.Values[i])
			default:
				s[v] = false
			}
		}
	}
}

// simpleStmt applies a statement that never nests a body. The bool reports
// whether it falls through to the statement after it.
func (f *nilFlow) simpleStmt(st ast.Stmt, s nilState) (nilState, bool) {
	switch st := st.(type) {
	case nil:
		return s, true
	case *ast.AssignStmt:
		return f.assign(st, s)
	case *ast.ExprStmt:
		f.recordExpr(st.X, s)
		if f.isPanic(st) {
			return s, false
		}
	case *ast.IncDecStmt:
		f.recordExpr(st.X, s)
	case *ast.SendStmt:
		f.recordExpr(st.Chan, s)
		f.recordExpr(st.Value, s)
	case *ast.DeclStmt:
		f.decl(st, s)
	}
	return s, true
}

func (f *nilFlow) block(stmts []ast.Stmt, s nilState) (nilState, bool) {
	cur := s
	falls := true
	for _, st := range stmts {
		cur, falls = f.stmt(st, cur)
		if !falls {
			break
		}
	}
	return cur, falls
}

// loop runs step to a fixed point: a write late in the body can reach a call
// early in the next iteration, and a break leaves the loop with the state it
// saw. The state only ever grows, so the iteration ends.
func (f *nilFlow) loop(step func(in nilState) nilState, pre nilState) nilState {
	cur := cloneNilState(pre)
	saved := f.breaks
	for i := 0; i < 16; i++ {
		f.breaks = nil
		out := step(cloneNilState(cur))
		next := cloneNilState(cur)
		mergeNilState(next, out)
		for _, b := range f.breaks {
			mergeNilState(next, b)
		}
		if sameNilState(next, cur) {
			break
		}
		cur = next
	}
	f.breaks = saved
	return cur
}

func (f *nilFlow) stmt(st ast.Stmt, s nilState) (nilState, bool) {
	switch st := st.(type) {
	case nil:
		return s, true
	case *ast.BlockStmt:
		return f.block(st.List, s)
	case *ast.AssignStmt, *ast.ExprStmt, *ast.IncDecStmt, *ast.SendStmt, *ast.DeclStmt:
		return f.simpleStmt(st, s)
	case *ast.EmptyStmt:
		return s, true
	case *ast.ReturnStmt:
		for _, r := range st.Results {
			f.recordExpr(r, s)
		}
		return s, false
	case *ast.BranchStmt:
		// break and continue end this statement list. A break leaves the loop
		// with the state here; a continue starts the next iteration, which the
		// loop's fixed point already over-approximates.
		if f.breaks != nil {
			f.breaks = append(f.breaks, cloneNilState(s))
		}
		return s, false
	case *ast.DeferStmt:
		f.recordExpr(st.Call, s)
		return s, true
	case *ast.GoStmt:
		f.recordExpr(st.Call, s)
		return s, true
	case *ast.LabeledStmt:
		return f.stmt(st.Stmt, s)
	case *ast.IfStmt:
		s2, _ := f.simpleStmt(st.Init, cloneNilState(s))
		f.recordExpr(st.Cond, s2)
		thenOut, thenFalls := f.block(st.Body.List, cloneNilState(s2))
		elseOut, elseFalls := cloneNilState(s2), true
		if st.Else != nil {
			elseOut, elseFalls = f.stmt(st.Else, cloneNilState(s2))
		}
		out := make(nilState, len(s2))
		if thenFalls {
			mergeNilState(out, thenOut)
		}
		if elseFalls {
			mergeNilState(out, elseOut)
		}
		return out, thenFalls || elseFalls
	case *ast.ForStmt:
		s2, _ := f.simpleStmt(st.Init, cloneNilState(s))
		out := f.loop(func(in nilState) nilState {
			f.recordExpr(st.Cond, in)
			bodyOut, _ := f.block(st.Body.List, cloneNilState(in))
			if st.Post != nil {
				bodyOut, _ = f.simpleStmt(st.Post, bodyOut)
			}
			return bodyOut
		}, s2)
		return out, true
	case *ast.RangeStmt:
		f.recordExpr(st.X, s)
		assignRange := func(in nilState) nilState {
			for _, e := range []ast.Expr{st.Key, st.Value} {
				id, ok := ast.Unparen(e).(*ast.Ident)
				if !ok {
					continue
				}
				if v := f.varOf(id); v != nil {
					in[v] = false
				}
			}
			return in
		}
		out := f.loop(func(in nilState) nilState {
			bodyOut, _ := f.block(st.Body.List, assignRange(cloneNilState(in)))
			return bodyOut
		}, cloneNilState(s))
		return out, true
	case *ast.SwitchStmt:
		s2, _ := f.simpleStmt(st.Init, cloneNilState(s))
		f.recordExpr(st.Tag, s2)
		record := func(exprs []ast.Expr) {
			for _, e := range exprs {
				f.recordExpr(e, s2)
			}
		}
		return f.switchCases(st.Body, s2, record)
	case *ast.TypeSwitchStmt:
		s2, _ := f.simpleStmt(st.Init, cloneNilState(s))
		// The guard's call, `x.(type)` on a call result, runs once here.
		switch a := st.Assign.(type) {
		case *ast.ExprStmt:
			f.recordExpr(a.X, s2)
		case *ast.AssignStmt:
			for _, r := range a.Rhs {
				f.recordExpr(r, s2)
			}
		}
		record := func(exprs []ast.Expr) {
			for _, e := range exprs {
				f.recordExpr(e, s2)
			}
		}
		return f.switchCases(st.Body, s2, record)
	case *ast.SelectStmt:
		out := make(nilState, len(s))
		falls := false
		hasDefault := false
		for _, c := range st.Body.List {
			cc, ok := c.(*ast.CommClause)
			if !ok {
				continue
			}
			base := cloneNilState(s)
			if cc.Comm == nil {
				hasDefault = true
			} else {
				base, _ = f.simpleStmt(cc.Comm, base)
			}
			co, cf := f.block(cc.Body, base)
			if cf {
				mergeNilState(out, co)
				falls = true
			}
		}
		if !hasDefault {
			mergeNilState(out, s)
			falls = true
		}
		return out, falls
	default:
		// Unreachable for well-formed Go: every statement type is above.
		return s, true
	}
}

// switchCases runs a switch body's clauses from base. An arm that ends the
// function (return, panic) does not reach the statement after the switch, and
// a switch without a default can take no arm at all.
func (f *nilFlow) switchCases(body *ast.BlockStmt, base nilState, record func([]ast.Expr)) (nilState, bool) {
	out := make(nilState, len(base))
	falls := false
	hasDefault := false
	for _, c := range body.List {
		cc, ok := c.(*ast.CaseClause)
		if !ok {
			continue
		}
		if cc.List == nil {
			hasDefault = true
		}
		record(cc.List)
		co, cf := f.block(cc.Body, cloneNilState(base))
		if cf {
			mergeNilState(out, co)
			falls = true
		}
	}
	if !hasDefault {
		mergeNilState(out, base)
		falls = true
	}
	return out, falls
}
