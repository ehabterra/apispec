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
	"go/constant"
	"go/token"
	"go/types"
)

// Control-flow block ranges.
//
// Metadata records where a call is written (`file:line:col` on the edge) but
// nothing about the code AROUND it, so the only structural question a consumer
// could previously ask was "same file?". That is too weak for anything that has
// to reason about what runs together: a status write in one `if` arm and a body
// write in the other arm are adjacent in source order and can never both run,
// and line order alone cannot tell them apart.
//
// collectBlocks records each control-flow region of a body as a source range,
// with two relations on top: PARENT (this region is nested in that one) and
// GROUP (these regions are arms of one conditional, so at most one runs).
// Together with Function.EndLine that is enough to place any call edge within
// its function's control flow using only the position the edge already carries.
//
// Nothing here interprets the code — no matcher, no framework knowledge. It
// records facts, and the spec layer decides what they mean (golden rule #4).

// collectBlocks returns the control-flow regions of a function body in source
// order. Nil for a declaration without one. info tells `log.Fatal` from a method
// of a variable called log; without it, no such call is taken to end a region.
func collectBlocks(body *ast.BlockStmt, fset *token.FileSet, info *types.Info) []Block {
	if body == nil || fset == nil {
		return nil
	}
	c := &blockCollector{fset: fset, info: info}
	c.stmts(body.List, 0)
	return c.blocks
}

// blockCollector accumulates blocks in source order. Indices handed around are
// 1-based (see Block.Parent), so 0 is "the function body itself".
type blockCollector struct {
	fset   *token.FileSet
	info   *types.Info
	blocks []Block
	groups int

	// targets holds the regions an unwinding `break` or `continue` can leave,
	// innermost last — see Block.Leaves. A function literal starts its own
	// stack: no branch reaches out of one.
	targets []branchTarget
	// label is the label written on the statement being walked, consumed by
	// the loop, switch or select it names.
	label string
}

// branchTarget is one statement a branch can name: a loop, or the clause of a
// switch or select being walked. region is the 1-based index of the region the
// branch skips the rest of.
type branchTarget struct {
	label  string
	loop   bool
	region int
}

// add records one region and returns its 1-based index, for use as a parent.
func (c *blockCollector) add(kind BlockKind, start, end token.Pos, parent, group int, body []ast.Stmt) int {
	sp, ep := c.fset.Position(start), c.fset.Position(end)
	c.blocks = append(c.blocks, Block{
		Kind:       kind,
		StartLine:  sp.Line,
		StartCol:   sp.Column,
		EndLine:    ep.Line,
		EndCol:     ep.Column,
		Parent:     parent,
		Group:      group,
		Terminates: terminates(body, c.info),
	})
	idx := len(c.blocks)
	c.blocks[idx-1].Leaves = c.leaves(body, idx)
	c.blocks[idx-1].FallsThrough = fallsThrough(body)
	return idx
}

// fallsThrough reports whether a statement list ends in `fallthrough`, which
// Go allows only as the last statement of an expression switch's case.
func fallsThrough(body []ast.Stmt) bool {
	branch, ok := finalStmt(body).(*ast.BranchStmt)
	return ok && branch.Tok == token.FALLTHROUGH
}

// finalStmt returns the statement a list ends in, as go/types judges it:
// trailing empty statements do not count (`return; ;`), and labels are looked
// through (`L: break`). Nil for a list with no other statement. Terminates,
// Leaves and FallsThrough all read it, so a stray semicolon cannot hide one of
// the three facts while the others still see it.
func finalStmt(body []ast.Stmt) ast.Stmt {
	for i := len(body) - 1; i >= 0; i-- {
		if _, empty := body[i].(*ast.EmptyStmt); empty {
			continue
		}
		last := body[i]
		for {
			labeled, ok := last.(*ast.LabeledStmt)
			if !ok {
				return last
			}
			last = labeled.Stmt
		}
	}
	return nil
}

// leaves resolves the region a `break` or `continue` ending body skips the rest
// of, as Go resolves its target: a label names its statement, an unlabeled
// `continue` the innermost loop, an unlabeled `break` the innermost loop,
// switch or select — so a break in a case inside a loop ends the case, not the
// loop. Zero for any other ending, for a target that is the region itself, and
// for a branch with no target in this declaration (code that does not compile).
func (c *blockCollector) leaves(body []ast.Stmt, self int) int {
	branch, ok := finalStmt(body).(*ast.BranchStmt)
	if !ok || (branch.Tok != token.BREAK && branch.Tok != token.CONTINUE) {
		return 0
	}
	for i := len(c.targets) - 1; i >= 0; i-- {
		t := c.targets[i]
		switch {
		case branch.Label != nil && t.label != branch.Label.Name:
			continue
		case branch.Label == nil && branch.Tok == token.CONTINUE && !t.loop:
			continue
		case branch.Tok == token.CONTINUE && !t.loop, t.region == self:
			return 0
		}
		return t.region
	}
	return 0
}

// stops marks the loops a statement leaves before their last turn
// (Block.StopsEarly): those inside the statement a `break` or `continue` names,
// with that one itself for a `break`, and all of them for a `return` (nil) or a
// `goto`, which may land anywhere.
func (c *blockCollector) stops(branch *ast.BranchStmt) {
	for i := len(c.targets) - 1; i >= 0; i-- {
		t, named := c.targets[i], false
		if branch != nil {
			switch branch.Tok {
			case token.FALLTHROUGH:
				return
			case token.BREAK, token.CONTINUE:
				named = t.loop || branch.Tok == token.BREAK
				if branch.Label != nil {
					named = t.label == branch.Label.Name
				}
			}
		}
		if named && branch.Tok == token.CONTINUE {
			return
		}
		if t.loop {
			c.blocks[t.region-1].StopsEarly = true
		}
		if named {
			return
		}
	}
}

// loopBody records a loop's body as a region a branch can leave, and walks it.
// head is the first part of the statement that runs again with the body (see
// Block.Head), nil when none does.
func (c *blockCollector) loopBody(body *ast.BlockStmt, head ast.Node, parent int, label string) {
	c.targets = append(c.targets, branchTarget{label: label, loop: true, region: len(c.blocks) + 1})
	idx := c.add(BlockLoop, body.Lbrace, body.Rbrace, parent, 0, body.List)
	if head != nil {
		p := c.fset.Position(head.Pos())
		c.blocks[idx-1].Head = SourcePoint{Line: p.Line, Col: p.Column}
	}
	c.stmts(body.List, idx)
	c.targets = c.targets[:len(c.targets)-1]
}

// terminates reports whether a statement list ends in a way that stops control
// reaching the code after its conditional.
//
// Only `return`, a direct `panic(...)` and the calls in exitFuncs qualify. A BRANCH statement does not,
// even though it leaves the region: `break` leaves a switch and lands on the
// statement after it, `fallthrough` deliberately continues into the next
// clause, `continue` starts another iteration, and `goto` goes somewhere this
// cannot know. Counting them would make a body written after a switch an
// "alternative" of a break-terminated case, which is the opposite of true.
//
// A project's own function that never returns (`fail(err)` around os.Exit) is not
// counted: whether it always exits would be a guess, and a wrong "terminates"
// turns sequential statements into alternatives (golden rule #7).
func terminates(body []ast.Stmt, info *types.Info) bool {
	switch last := finalStmt(body).(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		call, ok := last.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		if ident, ok := call.Fun.(*ast.Ident); ok && ident.Name == "panic" {
			return true
		}
		return neverReturns(call, info)
	default:
		return false
	}
}

// exitFuncs are the standard library's functions that never return.
var exitFuncs = map[string]bool{
	"os.Exit":               true,
	"runtime.Goexit":        true,
	"log.Fatal":             true,
	"log.Fatalf":            true,
	"log.Fatalln":           true,
	"(*log.Logger).Fatal":   true,
	"(*log.Logger).Fatalf":  true,
	"(*log.Logger).Fatalln": true,
}

func neverReturns(call *ast.CallExpr, info *types.Info) bool {
	if info == nil {
		return false
	}
	var name *ast.Ident
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		name = fun
	case *ast.SelectorExpr:
		name = fun.Sel
	default:
		return false
	}
	fn, ok := info.Uses[name].(*types.Func)
	return ok && exitFuncs[fn.FullName()]
}

// scope records where the names an initializer declares stop being visible.
//
// The init statement itself is recorded under the SURROUNDING region (it runs
// unconditionally, so for dominance it belongs there), which leaves nothing
// marking that `h` in `if h := func…; h != nil {}` ends with the statement: a
// call written after it names a different `h`. The range runs from the init to
// the end of the whole statement — for an if chain, past the last else, since
// the binding is visible in every arm. Only a `:=` initializer declares names;
// a plain `=` writes to an existing variable that outlives the statement, so it
// (and a missing or call-only init) records nothing.
func (c *blockCollector) scope(init ast.Stmt, whole ast.Stmt, parent int) {
	assign, ok := init.(*ast.AssignStmt)
	if !ok || assign.Tok != token.DEFINE || whole == nil {
		return
	}
	c.add(BlockScope, init.Pos(), whole.End(), parent, 0, nil)
}

// nextGroup mints the id shared by the arms of one conditional.
func (c *blockCollector) nextGroup() int {
	c.groups++
	return c.groups
}

func (c *blockCollector) stmts(list []ast.Stmt, parent int) {
	for _, stmt := range list {
		c.stmt(stmt, parent)
	}
}

// stmt records the regions a statement opens, then descends. Statements that
// open nothing are still scanned for function literals, whose bodies are
// regions of their own.
func (c *blockCollector) stmt(stmt ast.Stmt, parent int) {
	label := c.label
	c.label = ""
	switch s := stmt.(type) {
	case nil:
		return

	case *ast.BlockStmt:
		idx := c.add(BlockPlain, s.Lbrace, s.Rbrace, parent, 0, s.List)
		c.stmts(s.List, idx)

	case *ast.IfStmt:
		c.ifChain(s, parent)

	case *ast.SwitchStmt:
		c.scope(s.Init, s, parent)
		c.stmt(s.Init, parent)
		c.exprs(parent, s.Tag)
		c.clauses(s.Body, parent, label)

	case *ast.TypeSwitchStmt:
		c.scope(s.Init, s, parent)
		c.scope(s.Assign, s, parent)
		c.stmt(s.Init, parent)
		c.stmt(s.Assign, parent)
		c.clauses(s.Body, parent, label)

	case *ast.SelectStmt:
		c.clauses(s.Body, parent, label)

	case *ast.ForStmt:
		c.scope(s.Init, s, parent)
		c.stmt(s.Init, parent)
		c.exprs(parent, s.Cond)
		// The post statement is written before the body but runs after each
		// pass of it, so it is a loop region of its own: inside the body's
		// region it would read as running first, outside any region as
		// running once, unconditionally.
		var head ast.Node
		if s.Post != nil {
			post := c.add(BlockLoop, s.Post.Pos(), s.Post.End(), parent, 0, nil)
			c.stmt(s.Post, post)
			head = s.Post
		}
		if s.Cond != nil {
			head = s.Cond
		}
		c.loopBody(s.Body, head, parent, label)

	case *ast.RangeStmt:
		// `for mw := range xs` declares mw for the loop only; with `=` it writes
		// a variable that outlives it, so it declares nothing.
		if s.Tok == token.DEFINE && s.Key != nil {
			idx := c.add(BlockScope, s.Key.Pos(), s.End(), parent, 0, nil)
			from, to := c.fset.Position(s.X.Pos()), c.fset.Position(s.X.End())
			c.blocks[idx-1].SkipFrom = SourcePoint{Line: from.Line, Col: from.Column}
			c.blocks[idx-1].SkipTo = SourcePoint{Line: to.Line, Col: to.Column}
		}
		c.exprs(parent, s.Key, s.Value, s.X)
		c.loopBody(s.Body, nil, parent, label)

	case *ast.BranchStmt:
		c.stops(s)
		if s.Tok == token.GOTO {
			c.add(BlockGoto, s.Pos(), s.End(), parent, 0, nil)
		}

	case *ast.ReturnStmt:
		c.stops(nil)
		c.funcLits(s, parent)

	case *ast.LabeledStmt:
		c.label = s.Label.Name
		c.stmt(s.Stmt, parent)

	default:
		// Anything else (an expression, an assignment, a defer) opens
		// no region of its own, but may carry a function literal that does.
		c.funcLits(stmt, parent)
	}
}

// ifChain records every arm of one if/else-if/else chain under a single group.
// An `else if` is an ALTERNATIVE to the arm before it, not a region nested in
// it, so walking the chain iteratively here is what keeps the group flat —
// descending into the else as an ordinary statement would nest each arm inside
// the previous one and lose the exclusivity relation.
func (c *blockCollector) ifChain(stmt *ast.IfStmt, parent int) {
	group := c.nextGroup()
	for cur := stmt; cur != nil; {
		// The init and condition run BEFORE the arm is entered and are not part
		// of it — which is exactly why block ranges carry columns, since on a
		// one-line `if` they share the arm's lines.
		c.scope(cur.Init, stmt, parent)
		c.stmt(cur.Init, parent)
		c.exprs(parent, cur.Cond)

		idx := c.add(BlockIf, cur.Body.Lbrace, cur.Body.Rbrace, parent, group, cur.Body.List)
		if guard := c.intGuard(cur.Cond); guard != nil {
			guard.Later = cur != stmt || cur.Init != nil
			c.blocks[idx-1].Guard = guard
		}
		c.stmts(cur.Body.List, idx)

		switch alt := cur.Else.(type) {
		case *ast.IfStmt:
			cur = alt // `else if`: another arm of this same chain
		case *ast.BlockStmt:
			elseIdx := c.add(BlockElse, alt.Lbrace, alt.Rbrace, parent, group, alt.List)
			c.stmts(alt.List, elseIdx)
			cur = nil
		default:
			cur = nil
		}
	}
}

// intGuard reads a condition that compares a variable with a constant integer.
// Nil for any other.
func (c *blockCollector) intGuard(cond ast.Expr) *IntGuard {
	bin, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || c.info == nil {
		return nil
	}
	x, y := ast.Unparen(bin.X), ast.Unparen(bin.Y)
	// The same comparison with the constant written first.
	mirrored, ok := map[token.Token]token.Token{
		token.EQL: token.EQL, token.LSS: token.GTR, token.GTR: token.LSS,
		token.LEQ: token.GEQ, token.GEQ: token.LEQ,
	}[bin.Op]
	if !ok {
		return nil
	}
	op := bin.Op
	if c.info.Types[x].Value != nil {
		x, y, op = y, x, mirrored
	}
	name, ok := x.(*ast.Ident)
	value := c.info.Types[y].Value
	if !ok || value == nil || value.Kind() != constant.Int {
		return nil
	}
	n, exact := constant.Int64Val(value)
	if !exact {
		return nil
	}
	return &IntGuard{Var: name.Name, Op: op, Value: int(n)}
}

// clauses records the arms of a switch, type switch or select. Every arm shares
// one group, the `default` included: it is as exclusive with the others as any
// case, and the reason MethodBranch drops it (no verb to name it by) does not
// apply to a plain control-flow fact.
func (c *blockCollector) clauses(body *ast.BlockStmt, parent int, label string) {
	if body == nil {
		return
	}
	group := c.nextGroup()
	for _, clause := range body.List {
		switch cl := clause.(type) {
		case *ast.CaseClause:
			kind := BlockCase
			if len(cl.List) == 0 {
				kind = BlockDefault
			}
			c.exprs(parent, cl.List...)
			// A clause has no braces: its region runs from the colon to the end
			// of its last statement, so the case expressions stay outside it.
			c.clause(kind, cl.Colon, cl.End(), parent, group, label, nil, cl.Body)
		case *ast.CommClause:
			kind := BlockCase
			if cl.Comm == nil {
				kind = BlockDefault
			}
			// Unlike a case expression, a select's communication runs only
			// when its arm is chosen — `case v = <-ch:` writes v on that arm
			// alone — so the region starts at the `case` keyword.
			c.clause(kind, cl.Case, cl.End(), parent, group, label, cl.Comm, cl.Body)
		}
	}
}

// clause records one arm and walks it as the region a `break` of its
// statement leaves: the break skips the rest of the arm and lands after the
// statement, where the other arms' exclusivity already accounts for it.
func (c *blockCollector) clause(kind BlockKind, start, end token.Pos, parent, group int, label string, comm ast.Stmt, body []ast.Stmt) {
	c.targets = append(c.targets, branchTarget{label: label, region: len(c.blocks) + 1})
	idx := c.add(kind, start, end, parent, group, body)
	c.stmt(comm, idx)
	c.stmts(body, idx)
	c.targets = c.targets[:len(c.targets)-1]
}

// exprs descends into expressions for function literals only.
func (c *blockCollector) exprs(parent int, list ...ast.Expr) {
	for _, expr := range list {
		if expr != nil {
			c.funcLits(expr, parent)
		}
	}
}

// funcLits records the body of every function literal written in a node that
// opens no region itself. A literal gets no Function record, so this is the
// only place its extent is recorded — and a literal reached from here is walked
// with c.stmt, so control flow INSIDE it is recorded too (issue #382's shape: a
// `switch r.Method` inside a closure handler).
func (c *blockCollector) funcLits(node ast.Node, parent int) {
	ast.Inspect(node, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if !ok || lit.Body == nil {
			return true
		}
		outer := c.targets
		c.targets = nil
		idx := c.add(BlockFuncLit, lit.Body.Lbrace, lit.Body.Rbrace, parent, 0, lit.Body.List)
		c.stmts(lit.Body.List, idx)
		c.targets = outer
		return false // this literal's interior is walked by c.stmts, not here
	})
}

// bodyEndLine is the line of a declaration's closing brace, or 0 when it has no
// body. Paired with Function.Position (its opening line) this bounds the
// declaration, which is what distinguishes "written in this function" from
// "written in this file".
func bodyEndLine(fn *ast.FuncDecl, fset *token.FileSet) int {
	if fn == nil || fn.Body == nil || fset == nil {
		return 0
	}
	return fset.Position(fn.Body.Rbrace).Line
}
