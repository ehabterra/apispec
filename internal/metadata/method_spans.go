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
)

// MethodSpan is a stretch of source that requests of some verbs never enter:
// an arm of an r.Method switch or a block of an `if` that tests r.Method.
//
// It is a stricter reading than MethodBranch, which attributes the bodies of a
// handler to its verbs. A span is used to leave something out, so it covers
// only what cannot run: an initializer or a condition ahead of a block is
// outside it, and a verb stays out of Excludes whenever it may get in.
type MethodSpan struct {
	StartLine, StartCol int // inclusive
	EndLine, EndCol     int // exclusive
	Excludes            []string
}

// recordMethodSpans records the MethodSpans of the functions of file that
// dispatch on r.Method, and whether the file rewrites a request's method.
func recordMethodSpans(file *ast.File, info *types.Info, fset *token.FileSet, meta *Metadata) {
	if file == nil || info == nil || fset == nil || meta == nil {
		return
	}
	read := false
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			read = read || isRequestMethodExpr(x, info)
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				meta.RequestMethodWritten = meta.RequestMethodWritten || isMethodOfRequest(lhs, info) || isWholeRequest(lhs, info)
			}
		case *ast.RangeStmt:
			for _, target := range []ast.Expr{x.Key, x.Value} {
				meta.RequestMethodWritten = meta.RequestMethodWritten || isMethodOfRequest(target, info) || isWholeRequest(target, info)
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				meta.RequestMethodWritten = meta.RequestMethodWritten || isMethodOfRequest(x.X, info)
			}
		}
		return true
	})
	if !read {
		return
	}
	ast.Inspect(file, func(n ast.Node) bool {
		var sig *ast.FuncType
		var recv *ast.FieldList
		var body *ast.BlockStmt
		switch fn := n.(type) {
		case *ast.FuncDecl:
			sig, recv, body = fn.Type, fn.Recv, fn.Body
		case *ast.FuncLit:
			sig, body = fn.Type, fn.Body
		}
		if body != nil {
			recordVerbSpans([]*ast.FieldList{recv, sig.Params}, body, info, fset, meta)
		}
		if body != nil && len(detectMethodDispatch(body, info, fset)) > 0 {
			addMethodSpans(sig, body, info, fset, meta)
		}
		return true
	})
}

// isWholeRequest reports whether expr is `*r`, the request a pointer holds: a
// write to it replaces the method too.
func isWholeRequest(expr ast.Expr, info *types.Info) bool {
	star, ok := ast.Unparen(expr).(*ast.StarExpr)
	if !ok {
		return false
	}
	t := info.TypeOf(star)
	return t != nil && t.String() == "net/http.Request"
}

// spelledAsSent reports whether every verb cond names is written as a request
// carries it: `r.Method == "post"` is never true of a POST.
func spelledAsSent(cond ast.Expr, info *types.Info) bool {
	sent := true
	ast.Inspect(cond, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok {
			v := constMethodVerb(e, info)
			sent = sent && (v == "" || constant.StringVal(info.Types[e].Value) == v)
		}
		return sent
	})
	return sent
}

// servedRequest returns the request a function serves: its only *http.Request
// parameter, and only while the body never rebinds it. Nil otherwise, as a
// test of any other request says nothing about what this one can read. Nil too
// for a function that takes a part of a request besides, as the part can be of
// another one: `inspect(other, r.URL)`.
func servedRequest(sig *ast.FuncType, body *ast.BlockStmt, info *types.Info) types.Object {
	var served []types.Object
	for _, field := range sig.Params.List {
		for _, name := range field.Names {
			o := info.Defs[name]
			if o == nil {
				continue
			}
			switch o.Type().String() {
			case "*net/http.Request":
				served = append(served, o)
			case "*net/url.URL", "net/url.URL", "net/url.Values", "net/http.Header":
				return nil
			}
		}
	}
	if len(served) != 1 {
		return nil
	}
	rebound := false
	is := func(e ast.Expr) { rebound = rebound || isObject(e, served[0], info) }
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				is(lhs)
			}
		case *ast.RangeStmt:
			is(x.Key)
			is(x.Value)
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				is(x.X)
			}
		}
		return true
	})
	if rebound {
		return nil
	}
	return served[0]
}

// isObject reports whether expr is the name of obj.
func isObject(expr ast.Expr, obj types.Object, info *types.Info) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	return ok && info.Uses[id] == obj
}

// testsOnly reports whether every method cond reads is that of served.
func testsOnly(cond ast.Expr, served types.Object, info *types.Info) bool {
	only := true
	ast.Inspect(cond, func(n ast.Node) bool {
		if e, ok := n.(*ast.SelectorExpr); ok && isRequestMethodExpr(e, info) {
			only = only && isObject(e.X, served, info)
		}
		return only
	})
	return only
}

// isMethodOfRequest reports whether expr is the Method field of an
// http.Request, held by value or by pointer.
func isMethodOfRequest(expr ast.Expr, info *types.Info) bool {
	sel, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Method" {
		return false
	}
	t := info.TypeOf(sel.X)
	return t != nil && (t.String() == "*net/http.Request" || t.String() == "net/http.Request")
}

func addMethodSpans(sig *ast.FuncType, body *ast.BlockStmt, info *types.Info, fset *token.FileSet, meta *Metadata) {
	served := servedRequest(sig, body, info)
	if served == nil {
		return
	}
	record := func(from, to token.Pos, excludes []string) {
		start, end := fset.Position(from), fset.Position(to)
		if meta.MethodSpans == nil {
			meta.MethodSpans = map[string][]MethodSpan{}
		}
		meta.MethodSpans[start.Filename] = append(meta.MethodSpans[start.Filename], MethodSpan{
			StartLine: start.Line, StartCol: start.Column,
			EndLine: end.Line, EndCol: end.Column,
			Excludes: excludes,
		})
	}
	// A function literal inside the stretch may run later, or for another
	// request, so the span goes around it.
	add := func(from, to token.Pos, excludes []string) {
		if len(excludes) == 0 {
			return
		}
		ast.Inspect(body, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok && lit.Pos() >= from && lit.End() <= to {
				record(from, lit.Pos(), excludes)
				from = lit.End()
				return false
			}
			return true
		})
		record(from, to, excludes)
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch stmt := n.(type) {
		case *ast.FuncLit:
			return false // visited for itself, with its own request
		case *ast.SwitchStmt:
			if !isRequestMethodExpr(stmt.Tag, info) || !testsOnly(stmt.Tag, served, info) {
				return true
			}
			for i, enter := range caseVerbs(stmt, info) {
				cc := stmt.Body.List[i].(*ast.CaseClause)
				add(cc.Colon, cc.End(), slices.DeleteFunc(allVerbs(), func(v string) bool { return enter[v] }))
			}
		case *ast.IfStmt:
			if !testsRequestMethod(stmt.Cond, info) || !testsOnly(stmt.Cond, served, info) || !spelledAsSent(stmt.Cond, info) {
				return true
			}
			add(stmt.Body.Pos(), stmt.Body.End(), verbsWithout(stmt.Cond, info, true))
			if stmt.Else != nil {
				add(stmt.Else.Pos(), stmt.Else.End(), verbsWithout(stmt.Cond, info, false))
			}
		}
		return true
	})
}

// constString returns the string an expression is a constant of.
func constString(e ast.Expr, info *types.Info) (string, bool) {
	tv, ok := info.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// caseVerbs returns, for each clause of an r.Method switch, the verbs whose
// requests may run it. A label that is no constant may equal any verb no
// earlier constant took, and `fallthrough` brings in the verbs of the clause
// above.
func caseVerbs(stmt *ast.SwitchStmt, info *types.Info) []map[string]bool {
	clauses := stmt.Body.List
	constants := make([][]string, len(clauses))
	dynamic := make([]bool, len(clauses))
	named := map[string]bool{}
	for i, clause := range clauses {
		for _, e := range clause.(*ast.CaseClause).List {
			v, ok := constString(e, info)
			if !ok {
				dynamic[i] = true
				continue
			}
			constants[i] = append(constants[i], v)
			named[v] = true
		}
	}
	out := make([]map[string]bool, len(clauses))
	taken := map[string]bool{}
	for i, clause := range clauses {
		cc := clause.(*ast.CaseClause)
		out[i] = map[string]bool{}
		for _, v := range allVerbs() {
			switch {
			case cc.List == nil: // default
				out[i][v] = !named[v]
			case !taken[v]:
				out[i][v] = dynamic[i] || slices.Contains(constants[i], v)
			}
		}
		for _, v := range constants[i] {
			taken[v] = true
		}
		if i > 0 && fallsThroughTo(clauses[i-1].(*ast.CaseClause)) {
			for v, in := range out[i-1] {
				out[i][v] = out[i][v] || in
			}
		}
	}
	return out
}

func fallsThroughTo(above *ast.CaseClause) bool {
	if len(above.Body) == 0 {
		return false
	}
	last := above.Body[len(above.Body)-1]
	for {
		labeled, ok := last.(*ast.LabeledStmt)
		if !ok {
			break
		}
		last = labeled.Stmt
	}
	branch, ok := last.(*ast.BranchStmt)
	return ok && branch.Tok == token.FALLTHROUGH
}
