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
	"slices"
)

// localWrite is one assignment to a local variable, its declaration included.
type localWrite struct {
	end   token.Pos // the variable holds the value from here on
	scope ast.Node  // the node whose code after end always runs after the write
	value ast.Expr  // nil when no single expression is assigned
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
	// discarded holds the calls written as a statement: nothing reads what
	// they return.
	discarded map[*ast.CallExpr]bool
}

// recordLocalCallees fills m.localCallees for the calls written in file.
func recordLocalCallees(file *ast.File, info *types.Info, m *Metadata) {
	if file == nil || info == nil {
		return
	}
	flow := &localFlow{info: info, vars: map[*types.Var]*localVar{}, gotos: map[ast.Node]bool{}, reassigned: map[*types.Var]bool{}, discarded: map[*ast.CallExpr]bool{}}
	// Resolved after the walk: a write further down can reach a call in a loop
	// or in a literal.
	calls := flow.collect(file)
	for _, call := range calls {
		fns := flow.valuesAt(ast.Unparen(call.Fun).(*ast.Ident))
		if len(fns) == 0 || slices.ContainsFunc(fns, func(fn ast.Expr) bool { return !flow.receiverHolds(file, fn, call.Pos()) }) {
			continue
		}
		if len(fns) == 1 {
			if m.localCallees == nil {
				m.localCallees = map[*ast.CallExpr]ast.Expr{}
			}
			m.localCallees[call] = fns[0]
			continue
		}
		if !flow.resultStandsAlone(call) {
			continue
		}
		if m.localCalleeAlts == nil {
			m.localCalleeAlts = map[*ast.CallExpr][]ast.Expr{}
		}
		m.localCalleeAlts[call] = fns
	}
	flow.recordOnlyCalled(calls, m)
}

// resultStandsAlone reports whether nothing the called function builds goes on
// through the call's result: the result is dropped, or is only errors and basic
// values. What one of several functions returns has no single producer, so the
// routes of `r.Mount("/sub", sub())` would be documented without the prefix
// when sub may be either of two functions. Such a call stays unresolved.
func (f *localFlow) resultStandsAlone(call *ast.CallExpr) bool {
	if f.discarded[call] {
		return true
	}
	plain := func(t types.Type) bool {
		_, basic := t.Underlying().(*types.Basic)
		return basic || types.Identical(t, types.Universe.Lookup("error").Type())
	}
	switch t := f.info.TypeOf(call).(type) {
	case nil:
		return false
	case *types.Tuple:
		for v := range t.Variables() {
			if !plain(v.Type()) {
				return false
			}
		}
		return true
	default:
		return plain(t)
	}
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
		case *ast.ExprStmt:
			if call, ok := ast.Unparen(n.X).(*ast.CallExpr); ok {
				f.discarded[call] = true
			}
		case *ast.DeferStmt:
			f.discarded[n.Call] = true
		case *ast.GoStmt:
			f.discarded[n.Call] = true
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
					f.write(id, valueFor(i, len(n.Lhs), n.Rhs), n.End(), scope, enclosingFunc(stack))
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
						f.write(id, valueFor(i, len(vs.Names), vs.Values), vs.End(), parent, enclosingFunc(stack))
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
func (f *localFlow) write(id *ast.Ident, value ast.Expr, end token.Pos, scope, fn ast.Node) {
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
	v.writes = append(v.writes, localWrite{end: end, scope: scope, value: value})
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

// valuesAt returns every function the variable read at id may hold there: one,
// or the several an if may leave in it (issue #1250). Nil means the set is not
// known.
func (f *localFlow) valuesAt(id *ast.Ident) []ast.Expr {
	if fn := f.valueAt(id); fn != nil {
		return []ast.Expr{fn}
	}
	v := f.varOf(id)
	if v == nil || v.opaque || f.gotos[v.fn] {
		return nil
	}
	for _, lit := range f.lits {
		if within(lit, id.Pos()) && !within(lit, v.writes[0].end) {
			return nil // runs at any time, see valueAt
		}
	}
	reaching, ok := f.writesReaching(v, id.Pos())
	if !ok {
		return nil
	}
	var fns []ast.Expr
	seen := map[string]bool{}
	for _, i := range reaching {
		fn := f.function(v.writes[i].value)
		if fn == nil {
			return nil
		}
		if key := f.calleeKey(fn); !seen[key] {
			seen[key] = true
			fns = append(fns, fn)
		}
	}
	return fns
}

// calleeKey identifies the function a write resolved to. Two writes of the
// same declared function are one callee; two literals are two, even when
// their text matches. Two method values can print the same text when a
// receiver name is shadowed, so the receiver's object is part of the key.
func (f *localFlow) calleeKey(fn ast.Expr) string {
	if lit, ok := fn.(*ast.FuncLit); ok {
		return fmt.Sprintf("lit:%d", lit.Pos())
	}
	if sel, ok := fn.(*ast.SelectorExpr); ok && f.info != nil {
		if id, ok := ast.Unparen(sel.X).(*ast.Ident); ok {
			if obj := f.info.ObjectOf(id); obj != nil {
				return fmt.Sprintf("%p.%s", obj, sel.Sel.Name)
			}
		}
		return fmt.Sprintf("sel:%d", sel.Pos())
	}
	return types.ExprString(fn)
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

func enclosingFunc(stack []ast.Node) ast.Node {
	for i := len(stack) - 1; i >= 0; i-- {
		switch stack[i].(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return stack[i]
		}
	}
	return nil
}
