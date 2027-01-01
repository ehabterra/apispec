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
	"slices"
)

// reaching is what a local variable may hold at one point of its function.
type reaching struct {
	writes  []int // the writes that may be the last one, as indexes of localVar.writes
	unknown bool  // a write that is not followed may be the last one
	dead    bool  // control never gets here
}

// joined is the state after two branches meet: what either leaves behind, and
// nothing of one that never gets there.
func (r reaching) joined(o reaching) reaching {
	if r.dead {
		return o
	}
	if o.dead {
		return r
	}
	writes := slices.Concat(r.writes, o.writes)
	slices.Sort(writes)
	return reaching{writes: slices.Compact(writes), unknown: r.unknown || o.unknown}
}

// reachWalk follows the writes of v through its function up to pos.
type reachWalk struct {
	f   *localFlow
	v   *localVar
	pos token.Pos
}

// writesReaching returns the writes of v that may be the last one before pos,
// in source order. It reports false when they are not all known, or when pos is
// never reached.
//
// Only an if is followed path by path. A loop, a switch or a select that writes
// v leaves it unknown until the next write.
func (f *localFlow) writesReaching(v *localVar, pos token.Pos) ([]int, bool) {
	var body *ast.BlockStmt
	switch fn := v.fn.(type) {
	case *ast.FuncDecl:
		body = fn.Body
	case *ast.FuncLit:
		body = fn.Body
	}
	if body == nil {
		return nil, false
	}
	w := &reachWalk{f: f, v: v, pos: pos}
	st, found := w.list(body.List, reaching{})
	return st.writes, found && !st.unknown && !st.dead
}

// list walks statements that run one after the other. Like stmt, it returns the
// state at pos and true when pos is in one of them, else the state after them.
func (w *reachWalk) list(stmts []ast.Stmt, st reaching) (reaching, bool) {
	for _, s := range stmts {
		var found bool
		if st, found = w.stmt(s, st); found {
			return st, true
		}
	}
	return st, false
}

func (w *reachWalk) stmt(s ast.Stmt, st reaching) (reaching, bool) {
	switch s := s.(type) {
	case nil:
		return st, false
	case *ast.BlockStmt:
		return w.list(s.List, st)
	case *ast.LabeledStmt:
		return w.stmt(s.Stmt, st)
	case *ast.IfStmt:
		st, found := w.stmt(s.Init, st)
		if found || within(s.Cond, w.pos) {
			return st, true
		}
		then, found := w.list(s.Body.List, st)
		if found {
			return then, true
		}
		els, found := w.stmt(s.Else, st)
		if found {
			return els, true
		}
		return then.joined(els), false
	case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
		if within(s, w.pos) {
			return w.enter(s, st), true
		}
		if w.writes(s) {
			st.unknown = true
		}
		st.dead = st.dead || w.neverEnds(s)
		return st, false
	}

	if within(s, w.pos) {
		return st, true
	}
	for i, write := range w.v.writes {
		if within(s, write.end) {
			st.writes, st.unknown = []int{i}, false
		}
	}
	switch s := s.(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		// A break lands after the statement it leaves, and that one is unknown
		// already when it writes the variable.
		st.dead = true
	case *ast.ExprStmt:
		if call, ok := ast.Unparen(s.X).(*ast.CallExpr); ok {
			st.dead = st.dead || neverReturns(call, w.f.info) || isPanic(call, w.f.info)
		}
	}
	return st, false
}

// enter returns the state at pos, which is in the loop, switch or select s.
func (w *reachWalk) enter(s ast.Stmt, st reaching) reaching {
	var init, tag ast.Stmt
	var body *ast.BlockStmt
	loop := false
	switch s := s.(type) {
	case *ast.ForStmt:
		init, body, loop = s.Init, s.Body, true
	case *ast.RangeStmt:
		body, loop = s.Body, true
	case *ast.SwitchStmt:
		init, body = s.Init, s.Body
	case *ast.TypeSwitchStmt:
		init, tag, body = s.Init, s.Assign, s.Body
	case *ast.SelectStmt:
		body = s.Body
	}
	st, found := w.stmt(init, st)
	if found {
		return st
	}
	if loop {
		// Any turn but the first starts with what the one before it left.
		// A read in the condition, the post statement or the range clause is
		// not in the body. Walking the body would take a write there as the
		// only value, and the first turn still sees the value from before
		// the loop. When the loop writes, that read is left unknown.
		if w.writes(s) {
			st.unknown = true
		}
		if body != nil && within(body, w.pos) {
			st, _ = w.list(body.List, st)
		}
		return st
	}
	if st, found = w.stmt(tag, st); found {
		return st
	}
	for i, clause := range body.List {
		if !within(clause, w.pos) {
			continue
		}
		for j := i - 1; j >= 0 && fallsThrough(clauseBody(body.List[j])); j-- {
			st.unknown = st.unknown || w.writes(body.List[j])
		}
		if comm, ok := clause.(*ast.CommClause); ok {
			if st, found = w.stmt(comm.Comm, st); found {
				return st
			}
		}
		// A case expression runs before the clause body. A write in the body
		// is not a value the expression can see.
		if cc, ok := clause.(*ast.CaseClause); ok {
			for _, expr := range cc.List {
				if within(expr, w.pos) {
					return st
				}
			}
		}
		st, _ = w.list(clauseBody(clause), st)
		return st
	}
	return st
}

// writes reports whether v is written anywhere in n.
func (w *reachWalk) writes(n ast.Node) bool {
	return slices.ContainsFunc(w.v.writes, func(write localWrite) bool { return within(n, write.end) })
}

// neverEnds reports whether control never gets past the loop, switch or select
// s: a loop with no condition, or clauses that all leave, and no break.
func (w *reachWalk) neverEnds(s ast.Stmt) bool {
	var body *ast.BlockStmt
	switch s := s.(type) {
	case *ast.ForStmt:
		return s.Cond == nil && !breaks(s.Body)
	case *ast.SwitchStmt:
		body = s.Body
	case *ast.TypeSwitchStmt:
		body = s.Body
	case *ast.SelectStmt:
		body = s.Body
	default:
		return false
	}
	_, isSelect := s.(*ast.SelectStmt)
	always := isSelect // a select waits for one of its clauses
	for _, clause := range body.List {
		if c, ok := clause.(*ast.CaseClause); ok && c.List == nil {
			always = true
		}
		if st, _ := w.list(clauseBody(clause), reaching{}); !st.dead {
			return false
		}
	}
	return always && !breaks(body)
}

func clauseBody(clause ast.Stmt) []ast.Stmt {
	switch c := clause.(type) {
	case *ast.CaseClause:
		return c.Body
	case *ast.CommClause:
		return c.Body
	}
	return nil
}

// breaks reports whether a break in body may leave the statement body belongs
// to. One with a label counts whatever it names.
func breaks(body ast.Node) bool {
	found := false
	var look func(n ast.Node, nested bool)
	look = func(n ast.Node, nested bool) {
		ast.Inspect(n, func(m ast.Node) bool {
			switch m := m.(type) {
			case *ast.FuncLit:
				return false
			case *ast.BranchStmt:
				found = found || m.Tok == token.BREAK && (m.Label != nil || !nested)
			case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				if !nested {
					look(m, true)
					return false
				}
			}
			return true
		})
	}
	look(body, false)
	return found
}

func isPanic(call *ast.CallExpr, info *types.Info) bool {
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok {
		return false
	}
	b, ok := info.Uses[id].(*types.Builtin)
	return ok && b.Name() == "panic"
}
