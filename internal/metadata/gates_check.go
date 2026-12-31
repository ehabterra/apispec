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
	"maps"
)

// maxCheckDepth is how many functions deep a check is read.
const maxCheckDepth = 3

// mayAccept reports whether a function of the project can let its caller go on
// when the reads it is given found nothing: `valid(key)` for a request without a
// key. It is true when that cannot be told, and false for a function of another
// module, which is taken to be the check it is used as.
func (s *gateScan) mayAccept(given []gateValue, fn *types.Func) bool {
	if fn == nil {
		return false
	}
	if _, ok := s.declared[fn.Origin()]; !ok {
		return false
	}
	inner, body := s.bodyOf(given, fn)
	if inner == nil {
		return true
	}
	results := fn.Signature().Results()
	check := &checkRun{gateScan: inner, last: results.At(results.Len() - 1).Type(), named: results.At(0).Name() != ""}
	return check.list(body.List, false) || check.accepted
}

// bodyOf is the body of a function of the project, and a scan of it that knows
// the arguments of one call. Nil for any other function, and for one too deep.
func (s *gateScan) bodyOf(given []gateValue, fn *types.Func) (*gateScan, *ast.BlockStmt) {
	decl, ok := s.declared[fn.Origin()]
	sig := fn.Origin().Signature()
	params := sig.Params()
	if !ok || s.depth == maxCheckDepth || sig.Results().Len() == 0 {
		return nil, nil
	}
	if n := params.Len() - 1; sig.Variadic() && len(given) >= n {
		// How many there are says nothing of what was read.
		rest := gateValue{when: isNil}
		for i, v := range given[n:] {
			if i == 0 {
				rest = gateValue{}
			}
			rest = s.unsure(s.together(rest, v))
		}
		given = append(given[:n:n], rest)
	}
	if params.Len() != len(given) {
		return nil, nil // f(g()), with the results of g as its arguments
	}
	inner := &gateScan{info: decl.info, fset: s.fset, declared: s.declared, emptyVars: s.emptyVars, depth: s.depth + 1, env: map[types.Object]gateValue{}, words: s.words}
	for i := range params.Len() {
		inner.env[params.At(i)] = given[i]
	}
	return inner, decl.body
}

// checkRun follows a check in the order it runs in, with reads that found
// nothing. Where a condition says nothing of them, both ways are followed.
type checkRun struct {
	*gateScan
	last     types.Type // of the last result, the one that is the answer
	named    bool       // the results have names
	accepted bool       // a return was reached that lets the caller go on
	broke    bool       // a break was reached, which goes on behind the statement
}

// list runs statements, and reports whether what follows them is reached.
// perhaps is set for the ones that may not run.
func (c *checkRun) list(stmts []ast.Stmt, perhaps bool) bool {
	for _, stmt := range stmts {
		if !c.run(stmt, perhaps) {
			return false
		}
	}
	return true
}

func (c *checkRun) run(stmt ast.Stmt, perhaps bool) bool {
	switch stmt := stmt.(type) {
	case nil:
	case *ast.ReturnStmt:
		c.accepted = c.accepted || len(stmt.Results) == 0 || c.lets(stmt.Results[len(stmt.Results)-1])
		return false
	case *ast.BlockStmt:
		return c.list(stmt.List, perhaps)
	case *ast.LabeledStmt:
		return c.run(stmt.Stmt, perhaps)
	case *ast.BranchStmt:
		c.accepted = c.accepted || stmt.Tok == token.GOTO || stmt.Label != nil
		c.broke = c.broke || stmt.Tok == token.BREAK
	case *ast.IfStmt:
		return c.either(stmt, perhaps)
	case *ast.SwitchStmt:
		c.run(stmt.Init, perhaps)
		return c.leftBy(func() bool {
			if chain := switchChain(stmt); chain != nil {
				return c.run(chain, perhaps)
			}
			return c.clauses(stmt.Body)
		})
	case *ast.TypeSwitchStmt:
		c.run(stmt.Init, perhaps)
		return c.leftBy(func() bool { return c.clauses(stmt.Body) })
	case *ast.SelectStmt:
		return c.leftBy(func() bool { return c.clauses(stmt.Body) })
	case *ast.ForStmt:
		c.run(stmt.Init, perhaps)
		if stmt.Cond != nil {
			c.eval(stmt.Cond)
		}
		c.rewritten(stmt)
		c.leftBy(func() bool { return c.branch(stmt.Body, stmt.Post) })
	case *ast.RangeStmt:
		for _, v := range []ast.Expr{stmt.Key, stmt.Value} {
			if v != nil {
				c.store(v, c.derived(c.eval(stmt.X)), true)
			}
		}
		c.rewritten(stmt)
		c.leftBy(func() bool { return c.branch(stmt.Body) })
	case *ast.DeferStmt:
		// It may change a result that has a name, whatever a return says.
		c.accepted = c.accepted || c.named
	case *ast.ExprStmt:
		c.eval(stmt.X)
		if call, ok := ast.Unparen(stmt.X).(*ast.CallExpr); ok {
			if ident, ok := ast.Unparen(call.Fun).(*ast.Ident); ok && c.info.Uses[ident] == types.Universe.Lookup("panic") {
				return false
			}
		}
	default:
		c.stmt(stmt, gateScope{nested: perhaps})
	}
	return true
}

// leftBy runs a statement that a break leaves, and reports whether what follows
// it is reached.
func (c *checkRun) leftBy(run func() bool) bool {
	outer := c.broke
	c.broke = false
	goesOn := run()
	goesOn = goesOn || c.broke
	c.broke = outer
	return goesOn
}

// either runs the branches of an if that can be taken.
func (c *checkRun) either(stmt *ast.IfStmt, perhaps bool) bool {
	c.run(stmt.Init, perhaps)
	taken, skipped := false, true
	switch {
	case c.is(stmt.Cond, true):
		c.withFailed(stmt.Cond, func() { taken = c.run(stmt.Body, perhaps) })
		return taken
	case c.is(stmt.Cond, false):
		return c.run(stmt.Else, perhaps)
	}
	c.withFailed(stmt.Cond, func() { taken = c.branch(stmt.Body) })
	if stmt.Else != nil {
		skipped = c.branch(stmt.Else)
	}
	return taken || skipped
}

// is reports whether a condition comes out as want for reads that found nothing.
func (c *checkRun) is(cond ast.Expr, want bool) bool {
	if value := c.info.Types[cond].Value; value != nil && value.Kind() == constant.Bool {
		return constant.BoolVal(value) == want
	}
	return len(c.forced(cond, want)) > 0
}

// branch runs statements that may not run. What they change is only seen by
// what follows when that is reached from them.
func (c *checkRun) branch(stmts ...ast.Stmt) bool {
	before := maps.Clone(c.env)
	if c.list(stmts, true) || c.broke {
		return true
	}
	c.env = before
	return false
}

func (c *checkRun) clauses(body *ast.BlockStmt) (goesOn bool) {
	all := false
	for _, clause := range body.List {
		switch clause := clause.(type) {
		case *ast.CaseClause:
			all = all || clause.List == nil
			goesOn = c.branch(clause.Body...) || goesOn
		case *ast.CommClause:
			all = true // it waits for one of them
			goesOn = c.branch(communicated(clause)...) || goesOn
		}
	}
	return goesOn || !all
}

// switchChain is ifChain, for a switch that compares a value too.
func switchChain(stmt *ast.SwitchStmt) ast.Stmt {
	if stmt.Tag == nil {
		return ifChain(stmt)
	}
	plain := &ast.SwitchStmt{Body: &ast.BlockStmt{}}
	for _, clause := range stmt.Body.List {
		clause, ok := clause.(*ast.CaseClause)
		if !ok {
			return nil
		}
		same := &ast.CaseClause{Body: clause.Body}
		for _, value := range clause.List {
			same.List = append(same.List, &ast.BinaryExpr{X: stmt.Tag, Op: token.EQL, Y: value})
		}
		plain.Body.List = append(plain.Body.List, same)
	}
	return ifChain(plain)
}

// lets reports whether a result can let the caller go on: true, no error, or
// something that was found.
func (c *checkRun) lets(result ast.Expr) bool {
	result = ast.Unparen(result)
	tv := c.info.Types[result]
	if isBool(c.last) {
		return !c.is(result, false)
	}
	v := c.eval(result)
	fromRead := len(v.reads) > 0 && !v.mixed && v.when != opaque
	if !isErrorType(c.last) {
		if isComposite(result) {
			return true // &user{key} is there, whatever is in it
		}
		return !tv.IsNil() && (tv.Value == nil || !isZero(tv.Value)) && !fromRead
	}
	return tv.IsNil() || !fromRead && !c.isError(result)
}

// isError reports whether an expression is an error for sure, and not one that
// may be nil.
func (c *checkRun) isError(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return c.failed[c.info.ObjectOf(e)] || isPackageVar(e, c.info) && !c.holdsNil(e)
	case *ast.SelectorExpr:
		return isPackageVar(e, c.info) && !c.holdsNil(e)
	case *ast.UnaryExpr:
		return e.Op == token.AND
	case *ast.CompositeLit:
		return true
	case *ast.CallExpr:
		if tv := c.info.Types[e.Fun]; tv.IsType() {
			return true // authError("no key")
		}
		fn := calledFunc(e, c.info)
		if fn == nil || fn.Pkg() == nil {
			return false
		}
		if _, ok := c.declared[fn.Origin()]; ok {
			given := make([]gateValue, len(e.Args))
			for i, arg := range e.Args {
				given[i] = c.eval(arg)
			}
			return !c.mayAccept(given, fn)
		}
		if !isErrorType(c.info.TypeOf(e)) {
			return true // a type of its own, *echo.HTTPError
		}
		// errors.New("no key"), and not db.Ping().
		return fn.Signature().Recv() == nil && len(e.Args) > 0
	}
	return false
}
