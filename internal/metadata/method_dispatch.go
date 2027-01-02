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
	"slices"
	"strings"
)

// httpMethodVerbs is the set of HTTP verbs a method-dispatch branch may name.
var httpMethodVerbs = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "DELETE": true,
	"PATCH": true, "HEAD": true, "OPTIONS": true, "CONNECT": true, "TRACE": true,
}

// detectMethodDispatch finds control-flow dispatch on `r.Method` inside a
// handler body — a `switch r.Method { case http.MethodGet: … }` or an
// `if r.Method == http.MethodGet { … } else if … ` chain — and returns one
// MethodBranch per arm (the HTTP method(s) it handles and its source line
// range). Returns nil when the body doesn't dispatch on the request method, so
// ordinary handlers carry no MethodDispatch.
//
// Method values are resolved through the type checker's constant value
// (`info.Types[expr].Value`), so `http.MethodGet`, a bare `"GET"` literal, and
// a project-local `const MyGet = "GET"` all resolve uniformly. The request
// operand is identified by type (`*net/http.Request`), not by parameter name,
// so it is robust to any naming.
func detectMethodDispatch(body *ast.BlockStmt, info *types.Info, fset *token.FileSet) []MethodBranch {
	if body == nil || info == nil || fset == nil {
		return nil
	}
	var branches, guards []MethodBranch
	ast.Inspect(body, func(n ast.Node) bool {
		switch stmt := n.(type) {
		case *ast.SwitchStmt:
			if !isRequestMethodExpr(stmt.Tag, info) {
				return true
			}
			var arms, verbless []MethodBranch
			var named []string // verbs of the clauses so far
			var defaults []int // indexes into verbless of the `default:` arms
			for _, clause := range stmt.Body.List {
				cc, ok := clause.(*ast.CaseClause)
				if !ok {
					continue
				}
				end := fset.Position(cc.End())
				arm := MethodBranch{
					StartLine: fset.Position(cc.Pos()).Line,
					EndLine:   end.Line,
					EndCol:    end.Column,
				}
				if colon := fset.Position(cc.Colon); colon.Line == arm.StartLine {
					arm.StartCol = colon.Column
				}
				// The `default:` arm, and a case naming no known verb, answer
				// no method; they are still recorded (see MethodBranch).
				if len(cc.List) > 0 {
					arm.Methods = caseMethodVerbs(cc.List, info)
				}
				if len(arm.Methods) == 0 {
					// A case that matches nothing the checker can name still
					// runs for the verbs no earlier clause took; `default:` runs
					// for those no clause at all took, which is settled below.
					if len(cc.List) > 0 {
						arm.Excludes = slices.Clone(named)
						if allConstant(cc.List, info) {
							// Constants no verb equals (`case "BOGUS":`)
							// are reached by none of them.
							arm.Excludes = allVerbs()
						}
					} else {
						defaults = append(defaults, len(verbless))
					}
					verbless = append(verbless, arm)
					continue
				}
				named = appendVerbs(named, arm.Methods)
				arms = append(arms, arm)
			}
			for _, i := range defaults {
				verbless[i].Excludes = slices.Clone(named)
			}
			if len(arms) > 0 {
				branches = append(branches, arms...)
				branches = append(branches, verbless...)
			}
			return false // switch handled; nested method-switches are not expected
		case *ast.IfStmt:
			if arms, ok := methodIfBranches(stmt, info, fset); ok {
				branches = append(branches, arms...)
				return false // the whole if/else-if chain is consumed here
			}
			guards = append(guards, methodGuardArms(stmt, info, fset)...)
		}
		return true
	})
	// A guard alone is no dispatch: it says who skips a block, not what each
	// verb does.
	if len(branches) == 0 {
		return nil
	}
	return append(branches, guards...)
}

// branchOf is the range of an arm written as a statement: from its opening
// brace to its closing one, or the whole of an `else if`.
func branchOf(arm ast.Stmt, fset *token.FileSet) MethodBranch {
	start, end := fset.Position(arm.Pos()), fset.Position(arm.End()-1)
	return MethodBranch{StartLine: start.Line, StartCol: start.Column, EndLine: end.Line, EndCol: end.Column}
}

// methodGuardArms returns the blocks of an `if` that tests r.Method without
// being an arm of its own (`if r.Method != http.MethodGet { … }`, `if r.Method ==
// http.MethodPost || r.Method == http.MethodPut { … }`) as verb-less arms, each
// excluding the verbs that cannot enter it.
func methodGuardArms(stmt *ast.IfStmt, info *types.Info, fset *token.FileSet) []MethodBranch {
	if !testsRequestMethod(stmt.Cond, info) {
		return nil
	}
	arm := func(block ast.Stmt, outcome bool) MethodBranch {
		b := branchOf(block, fset)
		b.Excludes = verbsWithout(stmt.Cond, info, outcome)
		return b
	}
	arms := []MethodBranch{arm(stmt.Body, true)}
	if stmt.Else != nil {
		arms = append(arms, arm(stmt.Else, false))
	}
	return arms
}

func testsRequestMethod(cond ast.Expr, info *types.Info) bool {
	found := false
	ast.Inspect(cond, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && isRequestMethodExpr(e, info) {
			found = true
		}
		return !found
	})
	return found
}

// verbsWithout returns the verbs for which cond cannot have the given outcome.
func verbsWithout(cond ast.Expr, info *types.Info, outcome bool) []string {
	var out []string
	for _, verb := range allVerbs() {
		if !methodCondMay(cond, info, verb, outcome) {
			out = append(out, verb)
		}
	}
	return out
}

// methodCondMay reports whether cond can have the given outcome for a request
// of this verb. Anything it cannot read may go either way.
func methodCondMay(cond ast.Expr, info *types.Info, verb string, outcome bool) bool {
	switch e := cond.(type) {
	case *ast.ParenExpr:
		return methodCondMay(e.X, info, verb, outcome)
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			return methodCondMay(e.X, info, verb, !outcome)
		}
	case *ast.BinaryExpr:
		if e.Op == token.LAND || e.Op == token.LOR {
			x, y := methodCondMay(e.X, info, verb, outcome), methodCondMay(e.Y, info, verb, outcome)
			if (e.Op == token.LAND) == outcome {
				return x && y
			}
			return x || y
		}
		if v := ifMethodEqVerb(e, info); v != "" {
			return (v == verb) == outcome
		}
		if v := ifMethodNeVerb(e, info); v != "" {
			return (v != verb) == outcome
		}
	}
	return true
}

// detectLitDispatch records the r.Method dispatch of every function literal in
// the file that has one, keyed by the literal's identity — the same
// `pkg.FuncLit:<stable position>` a closure route carries as its handler.
//
// A literal is not in File.Functions, so the dispatch of a closure written at a
// registration site (`http.HandleFunc("/x", func(w, r) { switch r.Method … })`)
// had no record reachable from the route's handler: it was folded into the
// ENCLOSING declaration's MethodDispatch, alongside the arms of every other
// literal in that function, and a consumer holding the closure's identity could
// neither find it nor tell the arms apart (issue #382).
//
// The whole file is walked rather than each declaration's body, because a
// registration is as often written inside a method (`func (s *Server) routes()`)
// as inside a plain function, and methods are not in File.Functions at all.
//
// Nested literals are recorded independently, and an outer literal's entry also
// covers the arms of a literal nested inside it. Both are true statements about
// where the dispatch is written, and the range each entry carries is what tells
// a consumer which arms are its own.
func detectLitDispatch(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) {
	if file == nil || info == nil || fset == nil || meta == nil {
		return
	}
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if !ok || lit.Body == nil {
			return true
		}
		branches := detectMethodDispatch(lit.Body, info, fset)
		if len(branches) == 0 {
			return true
		}
		key := pkgName + "." + funcLitName(meta.stablePosition(lit.Pos(), fset))
		if meta.LitDispatch == nil {
			meta.LitDispatch = map[string]DispatchScope{}
		}
		meta.LitDispatch[key] = dispatchScope(lit.Body, branches, BlockFuncLit, fset, meta)
		return true
	})
}

// detectBodyDispatch is detectMethodDispatch plus the body range its arms have
// to be scoped against, or nil when the body does not dispatch on the request
// method. It is what a METHOD handler needs (issue #427): Method records a
// Position but no EndLine, so its arms would otherwise be comparable only
// against the whole file — and a handler routinely shares its file with the
// helpers it calls.
func detectBodyDispatch(body *ast.BlockStmt, info *types.Info, fset *token.FileSet, meta *Metadata) *DispatchScope {
	if body == nil || meta == nil {
		return nil
	}
	branches := detectMethodDispatch(body, info, fset)
	if len(branches) == 0 {
		return nil
	}
	scope := dispatchScope(body, branches, BlockPlain, fset, meta)
	return &scope
}

// dispatchScope pairs the arms with the absolute position of the body they were
// found in.
func dispatchScope(body *ast.BlockStmt, branches []MethodBranch, kind BlockKind, fset *token.FileSet, meta *Metadata) DispatchScope {
	start, end := fset.Position(body.Lbrace), fset.Position(body.Rbrace)
	return DispatchScope{
		File: meta.StringPool.Get(start.Filename),
		Body: Block{
			Kind:      kind,
			StartLine: start.Line, StartCol: start.Column,
			EndLine: end.Line, EndCol: end.Column,
		},
		Branches: branches,
	}
}

// isRequestMethodExpr reports whether expr is `<request>.Method` where
// <request> is typed `*net/http.Request`.
func isRequestMethodExpr(expr ast.Expr, info *types.Info) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel == nil || sel.Sel.Name != "Method" {
		return false
	}
	t := info.TypeOf(sel.X)
	return t != nil && t.String() == "*net/http.Request"
}

// caseMethodVerbs resolves the expressions of a `case` clause to HTTP verbs
// (a single clause may list several: `case http.MethodGet, http.MethodHead:`).
func caseMethodVerbs(exprs []ast.Expr, info *types.Info) []string {
	var out []string
	for _, e := range exprs {
		if v := constMethodVerb(e, info); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// constMethodVerb returns the upper-cased HTTP verb an expression constant-folds
// to, or "" if it is not a constant string naming a known method.
func constMethodVerb(e ast.Expr, info *types.Info) string {
	tv, ok := info.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return ""
	}
	v := strings.ToUpper(constant.StringVal(tv.Value))
	if httpMethodVerbs[v] {
		return v
	}
	return ""
}

// methodIfBranches walks an `if r.Method == X { … } else if r.Method == Y { … }`
// chain, returning one MethodBranch per matching arm. ok is false when the head
// `if` does not compare the request method (so the caller keeps descending).
//
// An arm whose condition names no verb, and a trailing `else`, are returned as
// verb-less arms (see MethodBranch) once the chain is known to dispatch.
func methodIfBranches(ifStmt *ast.IfStmt, info *types.Info, fset *token.FileSet) (arms []MethodBranch, ok bool) {
	armOf := func(body ast.Stmt, methods, excludes []string) MethodBranch {
		b := branchOf(body, fset)
		b.Methods, b.Excludes = methods, slices.Clone(excludes)
		return b
	}
	var named []string // verbs of the arms so far
	for cur := ifStmt; cur != nil; {
		if cur.Body != nil {
			if verb := ifMethodEqVerb(cur.Cond, info); verb != "" {
				ok = true
				arms = append(arms, armOf(cur.Body, []string{verb}, nil))
				named = appendVerbs(named, []string{verb})
			} else {
				// Any other condition is open to the verbs that can meet it
				// and that no arm above took: `if r.URL.Path == "/a"` ahead of
				// the verb tests runs for GET too, `r.Method == POST ||
				// r.Method == PUT` does not. The arms below get the verbs that
				// can fail it.
				arms = append(arms, armOf(cur.Body, nil, appendVerbs(slices.Clone(named), verbsWithout(cur.Cond, info, true))))
				named = appendVerbs(named, verbsWithout(cur.Cond, info, false))
			}
		}
		switch els := cur.Else.(type) {
		case *ast.IfStmt:
			cur = els
		case *ast.BlockStmt:
			arms = append(arms, armOf(els, nil, named))
			cur = nil
		default:
			cur = nil
		}
	}
	if !ok {
		return nil, false
	}
	return arms, true
}

// allConstant reports whether every expression is a compile-time constant, so
// what a case compares the method with is known.
func allConstant(exprs []ast.Expr, info *types.Info) bool {
	for _, e := range exprs {
		if tv, ok := info.Types[e]; !ok || tv.Value == nil {
			return false
		}
	}
	return len(exprs) > 0
}

// allVerbs lists every verb a dispatch can name, in a fixed order.
func allVerbs() []string {
	return []string{"CONNECT", "DELETE", "GET", "HEAD", "OPTIONS", "PATCH", "POST", "PUT", "TRACE"}
}

// ifMethodNeVerb returns the verb when cond is `r.Method != <method>` (in either
// operand order), else "".
func ifMethodNeVerb(cond ast.Expr, info *types.Info) string {
	be, ok := cond.(*ast.BinaryExpr)
	if !ok || be.Op != token.NEQ {
		return ""
	}
	switch {
	case isRequestMethodExpr(be.X, info):
		return constMethodVerb(be.Y, info)
	case isRequestMethodExpr(be.Y, info):
		return constMethodVerb(be.X, info)
	default:
		return ""
	}
}

// appendVerbs adds verbs to a list, once each, keeping the order they were
// named in.
func appendVerbs(list, verbs []string) []string {
	for _, v := range verbs {
		if !slices.Contains(list, v) {
			list = append(list, v)
		}
	}
	return list
}

// ifMethodEqVerb returns the verb when cond is `r.Method == <method>` (in either
// operand order), else "".
func ifMethodEqVerb(cond ast.Expr, info *types.Info) string {
	be, ok := cond.(*ast.BinaryExpr)
	if !ok || be.Op != token.EQL {
		return ""
	}
	switch {
	case isRequestMethodExpr(be.X, info):
		return constMethodVerb(be.Y, info)
	case isRequestMethodExpr(be.Y, info):
		return constMethodVerb(be.X, info)
	default:
		return ""
	}
}
