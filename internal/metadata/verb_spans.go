// Copyright 2027 Ehab Terra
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

// VerbSpan is a stretch of a function where a test of the request's method
// bears on who gets there: an arm of it, or what follows a statement that some
// verbs do not get past. Requests of the Never verbs do not run it. For the
// Unsure ones the test cannot be read. Any other verb is not kept out by it.
//
// Only a test of the request the function was given counts, and only what the
// source proves. Conditions on anything else are not looked at: a span says
// what the method decides, not whether the code runs.
type VerbSpan struct {
	StartLine, StartCol int // inclusive
	EndLine, EndCol     int // exclusive
	Never, Unsure       []string
}

// verbFacts reads the method tests of one function body.
type verbFacts struct {
	info *types.Info
	fset *token.FileSet
	meta *Metadata
	// served spells the request expression the function was given, `r` or
	// `c.Request`, root is the parameter it is read from, and defs the locals
	// that only name another expression. An expression spelled the same and
	// read from something else, a shadowing `c`, is another request.
	served string
	root   types.Object
	defs   map[types.Object]ast.Expr
}

// recordVerbSpans records the VerbSpans of one function. params are the
// names it receives, receiver included, from which its request is read.
func recordVerbSpans(params []*ast.FieldList, body *ast.BlockStmt, info *types.Info, fset *token.FileSet, meta *Metadata) {
	f := &verbFacts{info: info, fset: fset, meta: meta, defs: localNames(body, info)}
	roots := map[types.Object]bool{}
	for _, list := range params {
		if list == nil {
			continue
		}
		for _, field := range list.List {
			for _, name := range field.Names {
				if o := info.Defs[name]; o != nil {
					roots[o] = true
				}
			}
		}
	}
	var reads []*ast.SelectorExpr
	inTest := map[ast.Node]bool{}
	test := func(e ast.Expr) {
		if e != nil {
			ast.Inspect(e, func(n ast.Node) bool { inTest[n] = true; return true })
		}
	}
	jumps := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false // read for itself, with its own request
		case *ast.SelectorExpr:
			if isRequestMethodExpr(x, info) {
				reads = append(reads, x)
			}
		case *ast.IfStmt:
			test(x.Cond)
		case *ast.SwitchStmt:
			test(x.Tag)
		case *ast.CaseClause:
			for _, e := range x.List {
				test(e)
			}
		case *ast.BranchStmt:
			jumps = jumps || x.Tok == token.GOTO
		}
		return true
	})
	if len(reads) == 0 {
		return
	}
	served, escapes := map[string]bool{}, false
	for _, read := range reads {
		expr, root := f.named(read.X)
		if roots[root] {
			served[expr], f.root = true, root
		}
		// A method kept or handed on can be tested where this cannot see it.
		escapes = escapes || !inTest[read]
	}
	if len(served) == 1 {
		for expr := range served {
			f.served = expr
		}
	}
	// A `goto` can carry a verb anywhere, so nothing after a test is certain.
	if f.served == "" || escapes || jumps {
		f.add(body.Lbrace, body.End(), nil, allVerbs(), body)
	}
	if f.served != "" {
		f.arms(body)
		if !jumps {
			f.rests(body)
		}
	}
}

// localNames maps each local declared once from another expression, and never
// written again, to that expression: `req := c.Request`.
func localNames(body *ast.BlockStmt, info *types.Info) map[types.Object]ast.Expr {
	defs := map[types.Object]ast.Expr{}
	written := map[types.Object]bool{}
	write := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			written[info.Uses[id]] = true
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range x.Lhs {
				id, ok := lhs.(*ast.Ident)
				if ok && x.Tok == token.DEFINE && info.Defs[id] != nil && len(x.Lhs) == len(x.Rhs) {
					defs[info.Defs[id]] = x.Rhs[i]
					continue
				}
				write(lhs)
			}
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				write(x.Key)
				write(x.Value)
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				write(x.X)
			}
		}
		return true
	})
	for o := range written {
		delete(defs, o)
	}
	return defs
}

// named spells a request expression through the locals that only name it, and
// returns the object it is read from.
func (f *verbFacts) named(expr ast.Expr) (string, types.Object) {
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		o := f.info.Uses[x]
		if def, ok := f.defs[o]; ok {
			delete(f.defs, o) // a name cannot lead back to itself
			s, root := f.named(def)
			f.defs[o] = def
			return s, root
		}
		return x.Name, o
	case *ast.SelectorExpr:
		s, root := f.named(x.X)
		return s + "." + x.Sel.Name, root
	case *ast.CallExpr:
		if len(x.Args) == 0 {
			s, root := f.named(x.Fun)
			return s + "()", root
		}
	}
	return "", nil
}

// isServed reports whether expr is the request the function was given.
func (f *verbFacts) isServed(expr ast.Expr) bool {
	spelled, root := f.named(expr)
	return spelled == f.served && root == f.root
}

// tests reports whether n tests the served request's method, and whether every
// method it tests is that one.
func (f *verbFacts) tests(n ast.Node) (any, only bool) {
	only = true
	if n == nil {
		return false, true
	}
	ast.Inspect(n, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && isRequestMethodExpr(sel, f.info) {
			if f.isServed(sel.X) {
				any = true
			} else {
				only = false
			}
		}
		return true
	})
	return any, only
}

// outcomes reports which ways cond can go for a verb, and whether what it
// says of the method could be read. Both ways and read means something other
// than the method decides.
func (f *verbFacts) outcomes(cond ast.Expr, verb string) (t, fl, read bool) {
	if !f.reads(cond) {
		return true, true, false
	}
	return methodCondMay(cond, f.info, verb, true), methodCondMay(cond, f.info, verb, false), true
}

// reads reports whether every method cond looks at is the served one, compared
// with a verb as a request carries it.
func (f *verbFacts) reads(cond ast.Expr) bool {
	if _, only := f.tests(cond); !only || !spelledAsSent(cond, f.info) {
		return false
	}
	compared := map[ast.Expr]bool{}
	all := true
	ast.Inspect(cond, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BinaryExpr:
			if ifMethodEqVerb(x, f.info) != "" || ifMethodNeVerb(x, f.info) != "" {
				compared[x.X], compared[x.Y] = true, true
			}
		case *ast.SelectorExpr:
			all = all && (!isRequestMethodExpr(x, f.info) || compared[x])
		}
		return true
	})
	return all
}

// add records one span. A function literal inside it may run later, or for
// another request, so the span goes around it.
func (f *verbFacts) add(from, to token.Pos, never, unsure []string, body ast.Node) {
	if len(never) == 0 && len(unsure) == 0 {
		return
	}
	record := func(from, to token.Pos) {
		start, end := f.fset.Position(from), f.fset.Position(to)
		if f.meta.VerbSpans == nil {
			f.meta.VerbSpans = map[string][]VerbSpan{}
		}
		f.meta.VerbSpans[start.Filename] = append(f.meta.VerbSpans[start.Filename], VerbSpan{
			StartLine: start.Line, StartCol: start.Column,
			EndLine: end.Line, EndCol: end.Column,
			Never: never, Unsure: unsure,
		})
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.FuncLit); ok && lit.Pos() >= from && lit.End() <= to {
			record(from, lit.Pos())
			from = lit.End()
			return false
		}
		return true
	})
	record(from, to)
}

// arms records the spans of the arms of each method test.
func (f *verbFacts) arms(body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch stmt := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.IfStmt:
			if tested, _ := f.tests(stmt.Cond); !tested {
				return true
			}
			var thenNever, thenUnsure, elseNever, elseUnsure []string
			for _, verb := range allVerbs() {
				t, fl, read := f.outcomes(stmt.Cond, verb)
				if !read {
					thenUnsure = append(thenUnsure, verb)
					elseUnsure = append(elseUnsure, verb)
					continue
				}
				if !t {
					thenNever = append(thenNever, verb)
				}
				if !fl {
					elseNever = append(elseNever, verb)
				}
			}
			f.add(stmt.Body.Pos(), stmt.Body.End(), thenNever, thenUnsure, body)
			if stmt.Else != nil {
				f.add(stmt.Else.Pos(), stmt.Else.End(), elseNever, elseUnsure, body)
			}
		case *ast.SwitchStmt:
			tagged := f.isServedMethod(stmt.Tag)
			enter, sure := caseEntry(stmt, f.info)
			for i, clause := range stmt.Body.List {
				cc := clause.(*ast.CaseClause)
				var never, unsure []string
				switch {
				case tagged:
					for _, verb := range allVerbs() {
						if !enter[i][verb] {
							never = append(never, verb)
						} else if !sure[i][verb] {
							unsure = append(unsure, verb)
						}
					}
				case stmt.Tag == nil && f.testsCases(stmt):
					unsure = allVerbs()
				}
				f.add(cc.Colon, cc.End(), never, unsure, body)
			}
		}
		return true
	})
}

func (f *verbFacts) isServedMethod(tag ast.Expr) bool {
	sel, ok := ast.Unparen(tag).(*ast.SelectorExpr)
	if !ok || !isRequestMethodExpr(sel, f.info) {
		return false
	}
	return f.isServed(sel.X)
}

func (f *verbFacts) testsCases(stmt *ast.SwitchStmt) bool {
	return slices.ContainsFunc(stmt.Body.List, func(c ast.Stmt) bool {
		return slices.ContainsFunc(c.(*ast.CaseClause).List, func(e ast.Expr) bool {
			tested, _ := f.tests(e)
			return tested
		})
	})
}

// caseEntry returns, for each clause of an r.Method switch, the verbs that may
// run it and those that surely do when their turn comes: a clause that names
// them with no unreadable label ahead, and those a `fallthrough` brings.
func caseEntry(stmt *ast.SwitchStmt, info *types.Info) (may, sure []map[string]bool) {
	may = caseVerbs(stmt, info)
	named := make([]map[string]bool, len(stmt.Body.List))
	dynamic, anyDynamic := make([]bool, len(named)), false
	for i, clause := range stmt.Body.List {
		named[i] = map[string]bool{}
		// `default` is tried last, whatever its place, so labels below one
		// count for it too.
		for _, e := range clause.(*ast.CaseClause).List {
			if v, ok := constString(e, info); ok {
				named[i][v] = true
			} else {
				dynamic[i], anyDynamic = true, true
			}
		}
	}
	sure = make([]map[string]bool, len(named))
	unread := false
	for i, clause := range stmt.Body.List {
		cc := clause.(*ast.CaseClause)
		sure[i] = map[string]bool{}
		for _, v := range allVerbs() {
			if cc.List == nil {
				sure[i][v] = may[i][v] && !anyDynamic
			} else {
				sure[i][v] = may[i][v] && named[i][v] && !unread
			}
			if i > 0 && sure[i-1][v] && fallsThroughTo(stmt.Body.List[i-1].(*ast.CaseClause)) {
				sure[i][v] = true
			}
		}
		unread = unread || dynamic[i]
	}
	return may, sure
}

// rests records, after each statement a method test can keep a verb from
// getting past, what is left of its list.
func (f *verbFacts) rests(body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		var list []ast.Stmt
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BlockStmt:
			list = x.List
		case *ast.CaseClause:
			list = x.Body
		case *ast.CommClause:
			list = x.Body
		}
		for i := 0; i+1 < len(list); i++ {
			if tested, _ := f.tests(list[i]); !tested {
				continue
			}
			var never, unsure []string
			for _, verb := range allVerbs() {
				may, must := f.passes(list[i], "", verb)
				if !may {
					never = append(never, verb)
				} else if !must {
					unsure = append(unsure, verb)
				}
			}
			f.add(list[i].End(), list[len(list)-1].End(), never, unsure, body)
		}
		return true
	})
}

// passes reports whether a request of verb can get past a statement to the one
// after it: may unless the source proves it cannot, must unless that takes a
// method test this cannot read. Anything but a method test can go either way.
func (f *verbFacts) passes(stmt ast.Stmt, label, verb string) (may, must bool) {
	switch s := stmt.(type) {
	case *ast.ReturnStmt:
		return false, false
	case *ast.BranchStmt:
		// A `break` is counted by the statement it leaves.
		on := s.Tok == token.FALLTHROUGH
		return on, on
	case *ast.ExprStmt:
		on := !terminates([]ast.Stmt{s}, f.info)
		return on, on
	case *ast.LabeledStmt:
		return f.passes(s.Stmt, s.Label.Name, verb)
	case *ast.BlockStmt:
		return f.passesAll(s.List, verb)
	case *ast.IfStmt:
		bodyMay, bodyMust := f.passesAll(s.Body.List, verb)
		elseMay, elseMust := true, true
		if s.Else != nil {
			elseMay, elseMust = f.passes(s.Else, "", verb)
		}
		if tested, _ := f.tests(s.Cond); !tested {
			return bodyMay || elseMay, bodyMust || elseMust
		}
		t, fl, read := f.outcomes(s.Cond, verb)
		may = t && bodyMay || fl && elseMay
		if !read {
			return may, bodyMust && elseMust
		}
		return may, t && bodyMust || fl && elseMust
	case *ast.SwitchStmt:
		return f.passesSwitch(s, label, verb)
	case *ast.TypeSwitchStmt:
		return f.passesClauses(s.Body, label, verb)
	case *ast.SelectStmt:
		return f.passesClauses(s.Body, label, verb)
	case *ast.ForStmt, *ast.RangeStmt:
		// A loop that can end the function on a verb's word is not followed.
		tested, _ := f.tests(s)
		return true, !tested || !f.returns(s)
	}
	return true, true
}

// returns reports whether a statement can end the function it is in.
func (f *verbFacts) returns(stmt ast.Stmt) bool {
	found := false
	ast.Inspect(stmt, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = true
		case *ast.ExprStmt:
			found = found || terminates([]ast.Stmt{x}, f.info)
		}
		return true
	})
	return found
}

func (f *verbFacts) passesAll(list []ast.Stmt, verb string) (may, must bool) {
	must = true
	for _, s := range list {
		on, sure := f.passes(s, "", verb)
		if !on {
			return false, false
		}
		must = must && sure
	}
	return true, must
}

// passesSwitch is passes for a switch: one on the served method is entered
// where the verb takes it, and any other at any clause.
func (f *verbFacts) passesSwitch(s *ast.SwitchStmt, label, verb string) (may, must bool) {
	if !f.isServedMethod(s.Tag) {
		may, must = f.passesClauses(s.Body, label, verb)
		if s.Tag == nil && f.testsCases(s) {
			// Which of the tagless cases runs cannot be read.
			for _, c := range s.Body.List {
				_, sure := f.passesAll(c.(*ast.CaseClause).Body, verb)
				must = must && (sure || leftByBreak(c.(*ast.CaseClause).Body, label))
			}
		}
		return may, must
	}
	enter, sure := caseEntry(s, f.info)
	defaulted, taken := false, false
	on, all := make([]bool, len(s.Body.List)), make([]bool, len(s.Body.List))
	for i := len(s.Body.List) - 1; i >= 0; i-- {
		cc := s.Body.List[i].(*ast.CaseClause)
		on[i], all[i] = f.passesAll(cc.Body, verb)
		if fallsThroughTo(cc) && i+1 < len(on) {
			on[i], all[i] = on[i] && on[i+1], all[i] && all[i+1]
		}
		if leftByBreak(cc.Body, label) {
			on[i], all[i] = true, true
		}
		defaulted = defaulted || cc.List == nil
		taken = taken || cc.List != nil && sure[i][verb]
	}
	must = true
	for i := range on {
		if enter[i][verb] {
			may, must = may || on[i], must && all[i]
		}
	}
	// With no `default`, a verb no case surely takes may run none.
	if !defaulted && !taken {
		may = true
	}
	return may, may && must
}

// passesClauses is passes for a statement whose clause no method test picks.
func (f *verbFacts) passesClauses(body *ast.BlockStmt, label, verb string) (may, must bool) {
	defaulted := false
	for _, clause := range body.List {
		var list []ast.Stmt
		switch c := clause.(type) {
		case *ast.CaseClause:
			list, defaulted = c.Body, defaulted || c.List == nil
		case *ast.CommClause:
			list, defaulted = c.Body, defaulted || c.Comm == nil
		}
		on, sure := f.passesAll(list, verb)
		left := leftByBreak(list, label)
		may, must = may || on || left, must || sure || left
	}
	return may || !defaulted, must || !defaulted
}

// leftByBreak reports whether a clause holds a `break` out of its own statement,
// which label names.
func leftByBreak(list []ast.Stmt, label string) bool {
	found := false
	var walk func(n ast.Node, nested bool)
	walk = func(n ast.Node, nested bool) {
		ast.Inspect(n, func(c ast.Node) bool {
			switch x := c.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				if c != n {
					walk(c, true)
					return false
				}
			case *ast.BranchStmt:
				if x.Tok == token.BREAK {
					found = found || x.Label == nil && !nested || x.Label != nil && x.Label.Name == label
				}
			}
			return true
		})
	}
	for _, s := range list {
		switch s.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			walk(s, true)
		default:
			walk(s, false)
		}
	}
	return found
}
