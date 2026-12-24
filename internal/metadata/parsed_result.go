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
	"net/http"
	"strings"
)

// ParsedResult says that a string can only mean what one parse function
// accepts: the string goes nowhere but into the parse, and the function
// answers a failed parse with an error (issue #911). It is a fact about the
// code; which schema a parse function stands for is the spec layer's to say.
type ParsedResult struct {
	// Func is the parse function, package-qualified: `strconv.Atoi`.
	Func string
	// Args holds the constant arguments after the string, as Go writes them
	// (the base and the bit size of `strconv.ParseInt`), and "" for one that
	// is not constant.
	Args []string
	// ReturnsError is set when the failure is only returned as an error, even
	// one that names a status (`return echo.NewHTTPError(400)`), and nothing is
	// sent. What that does to the request is the caller's to say: a framework
	// refuses it, a helper's caller may go on.
	ReturnsError bool
}

// parsedResults holds, by call expression, what parsedResultsOf found in a
// file.
type parsedResults struct {
	// calls are the calls whose own result is parsed: `Atoi(c.Param("id"))`.
	calls map[*ast.CallExpr]*ParsedResult
	// keys are the calls that return a map read by constant keys, with what
	// each key's value is parsed by: `Atoi(mux.Vars(r)["id"])`. A key read in
	// any other way as well is present and nil.
	keys map[*ast.CallExpr]map[string]*ParsedResult
}

// parseSite is one `n, err := parse(value)` whose failure is answered.
type parseSite struct {
	value  ast.Expr       // the string, as written at the call
	reject *ast.BlockStmt // the block that answers the failure
	result *ParsedResult
}

// parsedResultsOf finds the calls of a file whose string result is parsed and
// used for nothing else.
//
// It is strict on purpose. The error must be tested right after the parse, by
// an `if` that every failure enters, and the block must answer it: an error
// returned from a function that returns only an error, or an error status and a
// return. `page = 1` or `return 1` accepts any string, so the string stays one.
func parsedResultsOf(file *ast.File, info *types.Info) parsedResults {
	found := parsedResults{}
	if info == nil {
		return found
	}
	sites := parseSites(file, info)
	if len(sites) == 0 {
		return found
	}
	flow := newValueFlow(file, info)
	for i := range sites {
		site := &sites[i]
		switch source := flow.source(site).(type) {
		case *ast.CallExpr:
			if found.calls == nil {
				found.calls = map[*ast.CallExpr]*ParsedResult{}
			}
			found.calls[source] = site.result
		case *ast.IndexExpr:
			call := flow.producer(source.X)
			if call == nil {
				continue
			}
			if _, done := found.keys[call]; done {
				continue
			}
			if found.keys == nil {
				found.keys = map[*ast.CallExpr]map[string]*ParsedResult{}
			}
			found.keys[call] = flow.keyReads(call, sites)
		}
	}
	return found
}

// parseSites collects the parses of a file whose failure is answered.
func parseSites(file *ast.File, info *types.Info) []parseSite {
	var sites []parseSite
	var visit func(body *ast.BlockStmt, onlyError bool)
	visit = func(body *ast.BlockStmt, onlyError bool) {
		if body == nil {
			return
		}
		ast.Inspect(body, func(n ast.Node) bool {
			var list []ast.Stmt
			switch n := n.(type) {
			case *ast.FuncLit:
				visit(n.Body, returnsOnlyError(info.TypeOf(n)))
				return false
			case *ast.BlockStmt:
				list = n.List
			case *ast.CaseClause:
				list = n.Body
			case *ast.CommClause:
				list = n.Body
			default:
				return true
			}
			for i, stmt := range list {
				check, _ := stmt.(*ast.IfStmt)
				parse := stmt
				if check != nil {
					// `if n, err := parse(s); err != nil {`
					parse = check.Init
				} else if i+1 < len(list) {
					check, _ = list[i+1].(*ast.IfStmt)
					if check != nil && check.Init != nil {
						check = nil
					}
				}
				if site, ok := parseSiteAt(parse, check, info, onlyError); ok {
					sites = append(sites, site)
				}
			}
			return true
		})
	}
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			onlyError := false
			if obj := info.Defs[decl.Name]; obj != nil {
				onlyError = returnsOnlyError(obj.Type())
			}
			visit(decl.Body, onlyError)
		case *ast.GenDecl:
			// A handler held in a package variable is a function literal here.
			ast.Inspect(decl, func(n ast.Node) bool {
				if lit, ok := n.(*ast.FuncLit); ok {
					visit(lit.Body, returnsOnlyError(info.TypeOf(lit)))
					return false
				}
				return true
			})
		}
	}
	return sites
}

// parseSiteAt reads `n, err := parse(value, …)` and the `if` that tests err.
func parseSiteAt(stmt ast.Stmt, check *ast.IfStmt, info *types.Info, onlyError bool) (parseSite, bool) {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || check == nil || len(assign.Lhs) != 2 || len(assign.Rhs) != 1 {
		return parseSite{}, false
	}
	call, ok := ast.Unparen(assign.Rhs[0]).(*ast.CallExpr)
	if !ok || len(call.Args) == 0 || call.Ellipsis.IsValid() {
		return parseSite{}, false
	}
	errIdent, ok := assign.Lhs[1].(*ast.Ident)
	if !ok || errIdent.Name == "_" || !isErrorType(info.TypeOf(errIdent)) {
		return parseSite{}, false
	}
	fn := calledFunc(call, info)
	if fn == nil || fn.Pkg() == nil || fn.Signature().Recv() != nil || !isString(info.TypeOf(call.Args[0])) {
		return parseSite{}, false
	}
	errObj := info.ObjectOf(errIdent)
	if !everyFailureEnters(check.Cond, errObj, info) || !answersFailure(check.Body, errObj, info, onlyError) {
		return parseSite{}, false
	}
	result := &ParsedResult{
		Func:         fn.Pkg().Path() + "." + fn.Name(),
		ReturnsError: !answersItself(check.Body, info),
	}
	for _, arg := range call.Args[1:] {
		text := ""
		if value := info.Types[arg].Value; value != nil {
			text = value.ExactString()
		}
		result.Args = append(result.Args, text)
	}
	return parseSite{value: call.Args[0], reject: check.Body, result: result}, true
}

// everyFailureEnters reports whether cond holds whenever errObj is not nil:
// `err != nil`, alone or as a side of `||`.
func everyFailureEnters(cond ast.Expr, errObj types.Object, info *types.Info) bool {
	binary, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || errObj == nil {
		return false
	}
	switch binary.Op {
	case token.LOR:
		return everyFailureEnters(binary.X, errObj, info) || everyFailureEnters(binary.Y, errObj, info)
	case token.NEQ:
		x, y := ast.Unparen(binary.X), ast.Unparen(binary.Y)
		return isUseOf(x, errObj, info) && info.Types[y].IsNil() || isUseOf(y, errObj, info) && info.Types[x].IsNil()
	}
	return false
}

// answersFailure reports whether a block leaves the function having refused
// the request. In a function that returns only an error, returning one does.
// Otherwise the block has to name an error status before it returns, since
// `log(err); return` answers 200.
func answersFailure(body *ast.BlockStmt, errObj types.Object, info *types.Info, onlyError bool) bool {
	if len(body.List) == 0 {
		return false
	}
	last, ok := body.List[len(body.List)-1].(*ast.ReturnStmt)
	if !ok || leavesEarly(body.List[:len(body.List)-1]) {
		return false
	}
	if onlyError && len(last.Results) == 1 {
		result := ast.Unparen(last.Results[0])
		// `return err`, `return ErrBadID`, `return &APIError{…}`,
		// `return fmt.Errorf(…)`: an error, whatever it is. Another variable may hold nil. A response helper
		// (`return c.JSON(status, …)`) returns an error type too, so a call has
		// to be a function of no receiver, or name the status below.
		if call, isCall := result.(*ast.CallExpr); !isCall {
			if isUseOf(result, errObj, info) || isPackageVar(result, info) || isComposite(result) {
				return true
			}
		} else if typ := info.TypeOf(call); typ != nil && !types.IsInterface(typ) {
			// `echo.NewHTTPError(…)` returns *echo.HTTPError: no plain nil.
			return true
		} else if fn := calledFunc(call, info); fn != nil && fn.Signature().Recv() == nil && namesError(fn) {
			return true
		}
	}
	for _, stmt := range body.List {
		if namesErrorStatus(stmt, info) {
			return true
		}
	}
	return false
}

// namesError reports whether a function whose result is a plain `error` makes
// one: errors.New, fmt.Errorf.
func namesError(fn *types.Func) bool {
	return fn.Name() == "Errorf" || fn.Pkg() != nil && fn.Pkg().Path() == "errors" ||
		strings.HasPrefix(fn.Name(), "New") && strings.Contains(fn.Name(), "Error")
}

// leavesEarly reports whether statements can leave the block before its last
// one: `if legacy { return }` ahead of the answer lets a bad value through.
func leavesEarly(stmts []ast.Stmt) bool {
	leaves := false
	for _, stmt := range stmts {
		ast.Inspect(stmt, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt, *ast.BranchStmt:
				leaves = true
			}
			return !leaves
		})
	}
	return leaves
}

// isComposite reports whether an expression is `T{…}` or `&T{…}`, never nil as
// an error.
func isComposite(expr ast.Expr) bool {
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		expr = ast.Unparen(unary.X)
	}
	_, ok := expr.(*ast.CompositeLit)
	return ok
}

// isPackageVar reports whether an expression is a package's variable, which is
// how a sentinel error is declared.
func isPackageVar(expr ast.Expr, info *types.Info) bool {
	ident, ok := expr.(*ast.Ident)
	if sel, isSel := expr.(*ast.SelectorExpr); isSel {
		ident, ok = sel.Sel, true
	}
	if !ok {
		return false
	}
	v, ok := info.Uses[ident].(*types.Var)
	return ok && v.Kind() == types.PackageVar
}

// namesErrorStatus reports whether a plain statement answers with a 4xx or 5xx
// constant: one it returns, or one it hands to a call that is also given a
// parameter of the function, since the response is only reached through those
// (`http.Error(w, …, 400)`, `c.JSON(400, …)`). `log.Println(400)` has neither.
// A nested block may not run, so it is not read.
func namesErrorStatus(stmt ast.Stmt, info *types.Info) bool {
	switch stmt := stmt.(type) {
	case *ast.ReturnStmt:
		return holdsErrorStatus(stmt, info)
	case *ast.ExprStmt:
		return answersThroughCall(stmt.X, info)
	case *ast.AssignStmt:
		for _, value := range stmt.Rhs {
			if answersThroughCall(value, info) {
				return true
			}
		}
	}
	return false
}

// answersItself reports whether a block sends an error status, rather than
// leaving that to whoever is returned the error.
func answersItself(body *ast.BlockStmt, info *types.Info) bool {
	for _, stmt := range body.List {
		if ret, ok := stmt.(*ast.ReturnStmt); ok {
			for _, result := range ret.Results {
				if answersThroughCall(result, info) {
					return true
				}
			}
		} else if namesErrorStatus(stmt, info) {
			return true
		}
	}
	return false
}

// answersThroughCall reports whether a call chain is given both an error status
// and a parameter: as an argument, or as what its method is called on.
func answersThroughCall(expr ast.Expr, info *types.Info) bool {
	status, param := false, false
	for {
		switch e := ast.Unparen(expr).(type) {
		case *ast.CallExpr:
			for _, arg := range e.Args {
				status = status || holdsErrorStatus(arg, info)
				param = param || isParam(arg, info)
			}
			expr = e.Fun
		case *ast.SelectorExpr:
			expr = e.X
		default:
			return status && (param || isParam(expr, info))
		}
	}
}

// isParam reports whether an expression is a parameter of a function.
func isParam(expr ast.Expr, info *types.Info) bool {
	ident, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := info.Uses[ident].(*types.Var)
	return ok && v.Kind() == types.ParamVar
}

// holdsErrorStatus reports whether a node holds a 4xx or 5xx constant.
func holdsErrorStatus(node ast.Node, info *types.Info) bool {
	named := false
	ast.Inspect(node, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok || named {
			return false
		}
		expr, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if value := info.Types[expr].Value; value != nil && value.Kind() == constant.Int {
			if status, exact := constant.Int64Val(value); exact && status >= http.StatusBadRequest && status < 600 {
				named = true
			}
		}
		return !named
	})
	return named
}

// valueFlow answers where a value read in a file came from, and what else
// reads it.
type valueFlow struct {
	info *types.Info
	// parent is the node each identifier and index expression sits in,
	// parentheses skipped.
	parent map[ast.Expr]ast.Node
	uses   map[types.Object][]*ast.Ident
	// defs is the one expression a local variable is ever given, nil for one
	// given several, or given in a way that is not followed.
	defs map[types.Object]ast.Expr
}

func newValueFlow(file *ast.File, info *types.Info) *valueFlow {
	flow := &valueFlow{
		info:   info,
		parent: map[ast.Expr]ast.Node{},
		uses:   map[types.Object][]*ast.Ident{},
		defs:   map[types.Object]ast.Expr{},
	}
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if expr, ok := n.(ast.Expr); ok {
			for i := len(stack) - 1; i >= 0; i-- {
				if _, paren := stack[i].(*ast.ParenExpr); !paren {
					flow.parent[expr] = stack[i]
					break
				}
			}
		}
		stack = append(stack, n)
		switch n := n.(type) {
		case *ast.Ident:
			if obj := info.Uses[n]; obj != nil {
				flow.uses[obj] = append(flow.uses[obj], n)
			}
		case *ast.AssignStmt:
			for i, lhs := range n.Lhs {
				var value ast.Expr
				if len(n.Lhs) == len(n.Rhs) && (n.Tok == token.DEFINE || n.Tok == token.ASSIGN) {
					value = n.Rhs[i]
				}
				flow.define(lhs, value)
			}
		case *ast.ValueSpec:
			for i, name := range n.Names {
				if len(n.Values) == len(n.Names) {
					flow.define(name, n.Values[i])
				} else {
					flow.define(name, nil)
				}
			}
		case *ast.RangeStmt:
			flow.define(n.Key, nil)
			flow.define(n.Value, nil)
		case *ast.IncDecStmt:
			flow.define(n.X, nil)
		}
		return true
	})
	return flow
}

// define records what lhs is given; a second time, or nil, ends following it.
func (f *valueFlow) define(lhs, value ast.Expr) {
	ident, ok := lhs.(*ast.Ident)
	if !ok {
		return
	}
	obj := f.info.ObjectOf(ident)
	if obj == nil {
		return
	}
	if _, again := f.defs[obj]; again {
		value = nil
	}
	f.defs[obj] = value
}

// local is the variable an expression names when it is one declared inside a
// function and given one value; nil otherwise.
func (f *valueFlow) local(expr ast.Expr) (*types.Var, ast.Expr) {
	ident, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return nil, nil
	}
	obj, ok := f.info.ObjectOf(ident).(*types.Var)
	if !ok || obj.Parent() == nil || obj.Pkg() == nil || obj.Parent() == obj.Pkg().Scope() {
		return nil, nil
	}
	return obj, f.defs[obj]
}

// source follows a parsed string back to the call or index expression that
// produced it. It returns nil when anything but the parse reads the string on
// the way.
func (f *valueFlow) source(site *parseSite) ast.Expr {
	expr := ast.Unparen(site.value)
	for {
		switch e := expr.(type) {
		case *ast.CallExpr, *ast.IndexExpr:
			return e
		}
		obj, def := f.local(expr)
		if obj == nil || def == nil {
			return nil
		}
		for _, use := range f.uses[obj] {
			if use != expr && !f.harmless(use, site.reject) {
				return nil
			}
		}
		expr = ast.Unparen(def)
	}
}

// harmless reports whether a read of the string leaves the parse the only
// judge of it: a comparison with "", which asks whether the client sent it, its
// length, or a mention in the answer to the failure.
func (f *valueFlow) harmless(use *ast.Ident, reject *ast.BlockStmt) bool {
	if reject.Pos() <= use.Pos() && use.End() <= reject.End() {
		return true
	}
	switch parent := f.parent[use].(type) {
	case *ast.BinaryExpr:
		if parent.Op != token.EQL && parent.Op != token.NEQ {
			return false
		}
		other := parent.X
		if ast.Unparen(other) == ast.Expr(use) {
			other = parent.Y
		}
		value := f.info.Types[other].Value
		return value != nil && value.Kind() == constant.String && constant.StringVal(value) == ""
	case *ast.CallExpr:
		builtin, ok := ast.Unparen(parent.Fun).(*ast.Ident)
		if !ok {
			return false
		}
		_, isBuiltin := f.info.Uses[builtin].(*types.Builtin)
		return isBuiltin && builtin.Name == "len"
	}
	return false
}

// producer is the call whose result a map expression is, directly or through
// one local variable.
func (f *valueFlow) producer(m ast.Expr) *ast.CallExpr {
	if _, def := f.local(m); def != nil {
		m = def
	}
	call, _ := ast.Unparen(m).(*ast.CallExpr)
	return call
}

// keyReads lists the constant keys read from the map a call returns, with the
// parse that is all each key's value goes to, or nil for a key with another
// use. A map used as a whole has no key that can be vouched for.
func (f *valueFlow) keyReads(call *ast.CallExpr, sites []parseSite) map[string]*ParsedResult {
	parsed := map[ast.Expr]*ParsedResult{}
	for i := range sites {
		if index, ok := f.source(&sites[i]).(*ast.IndexExpr); ok {
			parsed[index] = sites[i].result
		}
	}

	var reads []ast.Node
	switch parent := f.parent[call].(type) {
	case *ast.IndexExpr:
		reads = append(reads, parent)
	default:
		for obj, def := range f.defs {
			if def == nil || ast.Unparen(def) != ast.Expr(call) {
				continue
			}
			for _, use := range f.uses[obj] {
				reads = append(reads, f.parent[use])
			}
		}
	}

	keys := map[string]*ParsedResult{}
	for _, read := range reads {
		index, ok := read.(*ast.IndexExpr)
		if !ok {
			return nil
		}
		value := f.info.Types[index.Index].Value
		if value == nil || value.Kind() != constant.String {
			return nil
		}
		key := constant.StringVal(value)
		result := parsed[index]
		if known, seen := keys[key]; seen && !known.same(result) {
			result = nil
		}
		keys[key] = result
	}
	return keys
}

// same reports whether two parses accept the same strings.
func (p *ParsedResult) same(other *ParsedResult) bool {
	if p == nil || other == nil {
		return p == other
	}
	return p.Func == other.Func && strings.Join(p.Args, ",") == strings.Join(other.Args, ",")
}

// calledFunc is the declared function a call runs, nil for a function value.
func calledFunc(call *ast.CallExpr, info *types.Info) *types.Func {
	var name *ast.Ident
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		name = fun
	case *ast.SelectorExpr:
		name = fun.Sel
	default:
		return nil
	}
	fn, _ := info.Uses[name].(*types.Func)
	return fn
}

func isUseOf(expr ast.Expr, obj types.Object, info *types.Info) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && info.Uses[ident] == obj
}

func isString(t types.Type) bool {
	basic, ok := types.Unalias(t).(*types.Basic)
	return ok && basic.Info()&types.IsString != 0
}

func isErrorType(t types.Type) bool {
	return t != nil && types.Identical(t, types.Universe.Lookup("error").Type())
}

// returnsOnlyError reports whether t is a function whose one result is error.
func returnsOnlyError(t types.Type) bool {
	if t == nil {
		return false
	}
	signature, ok := t.Underlying().(*types.Signature)
	return ok && signature.Results().Len() == 1 && isErrorType(signature.Results().At(0).Type())
}
