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
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// localWrite is one assignment to a local variable, its declaration included.
type localWrite struct {
	end    token.Pos // the variable holds the value from here on
	scope  ast.Node  // the node whose code after end always runs after the write
	branch ast.Node  // the innermost if that contains the write, or nil
	owner  *localVar // the variable this write belongs to
	value  ast.Expr  // nil when no single expression is assigned
}

// localVar is a variable declared by `:=` or `var` inside a function.
type localVar struct {
	fn     ast.Node // the function declaring it
	writes []localWrite
	// opaque marks a variable that can change where its writes do not show it:
	// assigned from another function literal, by a range clause or by address.
	opaque bool
}

// localLoop is a loop and the part of it that every iteration runs.
type localLoop struct {
	stmt ast.Node
	body *ast.BlockStmt
}

// localFlow is what one file says about the values of its local variables.
type localFlow struct {
	info  *types.Info
	vars  map[*types.Var]*localVar
	lits  []*ast.FuncLit // outer before inner
	loops []localLoop
	gotos map[ast.Node]bool // functions where source order is not run order
	// reassigned lists the variables that are not tracked (a parameter, a
	// package-level variable) and are written, or have their address taken.
	reassigned map[*types.Var]bool
}

// recordLocalCallees fills m.localCallees for the calls written in file.
func recordLocalCallees(file *ast.File, info *types.Info, m *Metadata) {
	if file == nil || info == nil {
		return
	}
	flow := &localFlow{info: info, vars: map[*types.Var]*localVar{}, gotos: map[ast.Node]bool{}, reassigned: map[*types.Var]bool{}}
	// Resolved after the walk: a write further down can reach a call in a loop
	// or in a literal.
	calls := flow.collect(file)
	for _, call := range calls {
		id := ast.Unparen(call.Fun).(*ast.Ident)
		fns := flow.valuesAt(id)
		if len(fns) == 1 && flow.receiverHolds(file, fns[0], call.Pos()) {
			if m.localCallees == nil {
				m.localCallees = map[*ast.CallExpr]ast.Expr{}
			}
			m.localCallees[call] = fns[0]
			continue
		}
		// An if may leave one of two functions in the variable. Both can run,
		// so both are callees (issue #1250). A set that is not fully known
		// stays unresolved.
		if len(fns) > 1 {
			held := true
			for _, fn := range fns {
				if !flow.receiverHolds(file, fn, call.Pos()) {
					held = false
					break
				}
			}
			if held {
				if m.localCalleeAlts == nil {
					m.localCalleeAlts = map[*ast.CallExpr][]ast.Expr{}
				}
				m.localCalleeAlts[call] = fns
			}
		}
	}
	flow.recordOnlyCalled(calls, m)
}

// recordOnlyCalled fills m.onlyCalled: a variable that holds a literal from its
// declaration on, and that is read nowhere but as the function of a call that
// was pinned to the literal.
func (f *localFlow) recordOnlyCalled(calls []*ast.CallExpr, m *Metadata) {
	pinned := map[*types.Var]int{}
	for _, call := range calls {
		if _, ok := m.localCallees[call].(*ast.FuncLit); ok {
			if obj, ok := f.info.Uses[ast.Unparen(call.Fun).(*ast.Ident)].(*types.Var); ok {
				pinned[obj]++
			}
		}
	}
	for obj, n := range pinned {
		v := f.vars[obj]
		if v == nil || len(v.writes) != 1 || len(m.usesOf(f.info, obj)) != n {
			continue
		}
		if lit, ok := ast.Unparen(v.writes[0].value).(*ast.FuncLit); ok {
			if m.onlyCalled == nil {
				m.onlyCalled = map[*ast.FuncLit]bool{}
			}
			m.onlyCalled[lit] = true
		}
	}
}

// receiverHolds reports whether the variable a method value was taken from is
// still the one its name finds at pos: a name declared in between, such as a
// literal's parameter, would make the call read another receiver, and so would
// a value the variable is given after the method was taken from it. A receiver
// that is no name holds only when it is made by a call.
func (f *localFlow) receiverHolds(file *ast.File, fn ast.Expr, pos token.Pos) bool {
	info := f.info
	sel, ok := fn.(*ast.SelectorExpr)
	if !ok {
		return true
	}
	id, ok := ast.Unparen(sel.X).(*ast.Ident)
	if !ok {
		// A receiver made at the call cannot change; a field can.
		_, made := ast.Unparen(sel.X).(*ast.CallExpr)
		return made
	}
	obj, ok := info.Uses[id].(*types.Var)
	if !ok {
		return true
	}
	if v := f.vars[obj]; v != nil {
		// A variable another function can write holds what it holds now only
		// where the writes show it.
		if v.opaque {
			return false
		}
		for _, w := range v.writes {
			if w.end > fn.Pos() {
				return false
			}
		}
	} else if (obj.Kind() != types.ParamVar && obj.Kind() != types.RecvVar) || f.reassigned[obj] {
		// Not a local this file tracks: only a parameter that is never written
		// certainly holds the same router at the call. A package variable may be
		// written from anywhere.
		return false
	}
	scope := info.Scopes[file]
	if scope == nil {
		return false
	}
	if scope = scope.Innermost(pos); scope == nil {
		return false
	}
	_, found := scope.LookupParent(id.Name, pos)
	return found == obj
}

// calledAs returns call with the function it runs as its Fun, when it goes
// through a local variable pinned to one; otherwise call itself.
func (m *Metadata) calledAs(call *ast.CallExpr) *ast.CallExpr {
	if m == nil {
		return call
	}
	fn, ok := m.localCallees[call]
	if !ok {
		return call
	}
	called := *call
	called.Fun = fn
	return &called
}

// collect records the variables, literals and loops of file, and returns the
// calls made through a plain name.
func (f *localFlow) collect(file *ast.File) []*ast.CallExpr {
	var calls []*ast.CallExpr
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		var parent ast.Node
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		stack = append(stack, n)

		switch n := n.(type) {
		case *ast.CallExpr:
			if _, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
				calls = append(calls, n)
			}
		case *ast.FuncLit:
			f.lits = append(f.lits, n)
		case *ast.ForStmt:
			f.loops = append(f.loops, localLoop{n, n.Body})
		case *ast.RangeStmt:
			f.loops = append(f.loops, localLoop{n, n.Body})
			f.markOpaque(n.Key)
			f.markOpaque(n.Value)
		case *ast.BranchStmt:
			if n.Tok == token.GOTO {
				f.gotos[enclosingFunc(stack)] = true
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				f.markOpaque(n.X)
			}
		case *ast.SelectorExpr:
			// `f.Reset()` with a pointer receiver takes f's address as surely as `&f`.
			if takesAddress(f.info.Selections[n]) {
				f.markOpaque(n.X)
			}
		case *ast.AssignStmt:
			scope := parent
			if loop, ok := parent.(*ast.ForStmt); ok && loop.Post == n {
				// Written above the body but run after it: precedes nothing.
				scope = n
			}
			for i, lhs := range n.Lhs {
				if id, ok := ast.Unparen(lhs).(*ast.Ident); ok {
					f.write(id, valueFor(i, len(n.Lhs), n.Rhs), n.End(), scope, enclosingFunc(stack), branchOf(stack))
				}
			}
		case *ast.DeclStmt:
			decl, ok := n.Decl.(*ast.GenDecl)
			if !ok {
				break
			}
			for _, spec := range decl.Specs {
				if vs, ok := spec.(*ast.ValueSpec); ok {
					for i, id := range vs.Names {
						f.write(id, valueFor(i, len(vs.Names), vs.Values), vs.End(), parent, enclosingFunc(stack), branchOf(stack))
					}
				}
			}
		}
		return true
	})
	return calls
}

// write records an assignment to the variable id names. A variable first met
// at anything but its own declaration (a parameter, a package-level variable)
// is not tracked.
func (f *localFlow) write(id *ast.Ident, value ast.Expr, end token.Pos, scope, fn, branch ast.Node) {
	obj, ok := f.info.ObjectOf(id).(*types.Var)
	if !ok {
		return
	}
	if f.info.Defs[id] != nil {
		f.vars[obj] = &localVar{fn: fn}
	}
	v := f.vars[obj]
	if v == nil {
		f.reassigned[obj] = true
		return
	}
	v.opaque = v.opaque || v.fn != fn
	v.writes = append(v.writes, localWrite{end: end, scope: scope, branch: branch, owner: v, value: value})
}

func (f *localFlow) markOpaque(expr ast.Expr) {
	if id, ok := ast.Unparen(expr).(*ast.Ident); ok {
		if v := f.varOf(id); v != nil {
			v.opaque = true
		} else if obj, ok := f.info.ObjectOf(id).(*types.Var); ok {
			f.reassigned[obj] = true
		}
	}
}

func (f *localFlow) varOf(id *ast.Ident) *localVar {
	obj, _ := f.info.ObjectOf(id).(*types.Var)
	return f.vars[obj]
}

// valuesAt returns every function the variable read at id may hold there.
// One value is the usual case. Two or more are the functions an if may leave
// in the variable (issue #1250). Nil means the set is not known.
func (f *localFlow) valuesAt(id *ast.Ident) []ast.Expr {
	if fn := f.valueAt(id); fn != nil {
		return []ast.Expr{fn}
	}
	v := f.varOf(id)
	if v == nil || v.opaque || f.gotos[v.fn] {
		return nil
	}
	at := id.Pos()
	decl := v.writes[0].end
	for _, lit := range f.lits {
		if within(lit, at) && !within(lit, decl) {
			return nil
		}
	}
	for _, loop := range f.loops {
		if !within(loop.stmt, at) {
			continue
		}
		for _, w := range v.writes {
			if within(loop.stmt, w.end) {
				return nil
			}
		}
	}

	live := make([]bool, len(v.writes))
	for i, w := range v.writes {
		if w.end > at {
			continue
		}
		// A write whose block contains the call still reaches it only until a
		// later write replaces it. The opening `f := A` sits in the function
		// block, so without the kill check it stayed live after both branches
		// wrote something else.
		if f.writeReaches(w, at) && !f.writeKilled(v, i, at) {
			live[i] = true
		}
	}
	for i, w := range v.writes {
		if w.end > at || live[i] {
			continue
		}
		if !f.writeKilled(v, i, at) {
			return nil
		}
	}

	var fns []ast.Expr
	seen := map[string]bool{}
	for i, w := range v.writes {
		if !live[i] {
			continue
		}
		fn := f.function(w.value)
		if fn == nil {
			return nil
		}
		key := calleeKey(fn)
		if seen[key] {
			continue
		}
		seen[key] = true
		fns = append(fns, fn)
	}
	if len(fns) == 0 {
		return nil
	}
	return fns
}

// calleeKey identifies the function a write resolved to. Two writes of the
// same declared function are one callee; two literals are two, even when
// their text matches.
func calleeKey(fn ast.Expr) string {
	if lit, ok := fn.(*ast.FuncLit); ok {
		return fmt.Sprintf("lit:%d", lit.Pos())
	}
	return types.ExprString(fn)
}

// writeReaches reports whether write w can still be the value at pos.
func (f *localFlow) writeReaches(w localWrite, pos token.Pos) bool {
	if within(w.scope, pos) {
		return true
	}
	// A write inside an if can be the value after that if. A write in a
	// switch case, or in a sibling branch, cannot.
	return w.branch != nil && pos > w.branch.End() && w.owner != nil && w.owner.fn != nil && within(w.owner.fn, pos)
}

// writeKilled reports whether a later write definitely replaces write i
// before pos.
func (f *localFlow) writeKilled(v *localVar, i int, pos token.Pos) bool {
	w := v.writes[i]
	for j := i + 1; j < len(v.writes); j++ {
		later := v.writes[j]
		if later.end > pos {
			break
		}
		if within(later.scope, pos) {
			return true
		}
		if stmt, ok := later.branch.(*ast.IfStmt); ok && pos > stmt.End() && f.ifAssignsOnEveryPath(v, stmt) && w.end < stmt.Pos() {
			return true
		}
	}
	return false
}

// ifAssignsOnEveryPath reports whether every path through stmt writes v.
func (f *localFlow) ifAssignsOnEveryPath(v *localVar, stmt *ast.IfStmt) bool {
	if !f.branchWrites(v, stmt, stmt.Body) {
		return false
	}
	switch els := stmt.Else.(type) {
	case *ast.BlockStmt:
		return f.branchWrites(v, stmt, els)
	case *ast.IfStmt:
		return f.ifAssignsOnEveryPath(v, els)
	default:
		return false
	}
}

func (f *localFlow) branchWrites(v *localVar, stmt *ast.IfStmt, body ast.Node) bool {
	if body == nil {
		return false
	}
	for _, w := range v.writes {
		if w.branch == stmt && w.scope != nil && w.scope.Pos() >= body.Pos() && w.end <= body.End() {
			return true
		}
	}
	return false
}

// valueAt returns the one function the variable read at id holds there, or nil
// when id is no local variable or more than one value can reach it.
func (f *localFlow) valueAt(id *ast.Ident) ast.Expr {
	v := f.varOf(id)
	if v == nil || v.opaque || f.gotos[v.fn] {
		return nil
	}

	// A literal reading a variable from outside runs at any time after it is
	// written, so the variable must hold its value from there on for good.
	at, captured := id.Pos(), false
	decl := v.writes[0].end
	for _, lit := range f.lits {
		if within(lit, at) && !within(lit, decl) {
			at, captured = lit.Pos(), true
			break
		}
	}

	last := -1
	for i, w := range v.writes {
		if w.end <= at {
			last = i
		} else if captured {
			return nil
		}
	}
	if last < 0 || !within(v.writes[last].scope, at) {
		return nil
	}

	// An iteration sees the writes of the one before it, unless it makes its
	// own first: by the write that is read or, for a literal that may outlive
	// the iteration, by declaring the variable anew.
	fresh := v.writes[last].end
	if captured {
		fresh = decl
	}
	for _, loop := range f.loops {
		if !within(loop.stmt, at) || within(loop.body, fresh) {
			continue
		}
		for i, w := range v.writes {
			if i != last && within(loop.stmt, w.end) {
				return nil
			}
		}
	}
	return f.function(v.writes[last].value)
}

// function returns the literal or the name of the declared function that value
// evaluates to, following copies of local variables.
func (f *localFlow) function(value ast.Expr) ast.Expr {
	switch e := ast.Unparen(value).(type) {
	case *ast.FuncLit:
		return e
	case *ast.Ident:
		if _, ok := f.info.Uses[e].(*types.Func); ok {
			return e
		}
		return f.valueAt(e)
	case *ast.SelectorExpr:
		fn, ok := f.info.Uses[e.Sel].(*types.Func)
		if !ok {
			return nil
		}
		if sel := f.info.Selections[e]; sel != nil {
			// T.Method takes its receiver as an argument, and an interface's
			// method is no declared function.
			if sel.Kind() != types.MethodVal || types.IsInterface(fn.Signature().Recv().Type()) {
				return nil
			}
		}
		return e
	}
	return nil
}

// valueFor returns the expression assigned to the i-th of n names, or nil when
// there is none of its own (`a, b := f()`, `var a T`).
func valueFor(i, n int, values []ast.Expr) ast.Expr {
	if len(values) != n {
		return nil
	}
	return values[i]
}

func within(n ast.Node, pos token.Pos) bool {
	return n.Pos() <= pos && pos <= n.End()
}

// branchOf returns the innermost if around the current node, or nil.
func branchOf(stack []ast.Node) ast.Node {
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i].(type) {
		case *ast.IfStmt:
			return stack[i]
		case *ast.FuncDecl, *ast.FuncLit:
			return nil
		}
	}
	return nil
}

func enclosingFunc(stack []ast.Node) ast.Node {
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i].(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return stack[i]
		}
	}
	return nil
}
