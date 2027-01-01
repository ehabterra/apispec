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

// Gates says which reads of its request a function insists on: for each way
// out of its body, which reads send the request there when they find nothing.
// It is a fact about the code (issue #373). Which reads are credentials and
// which exits refuse a request is the spec layer's to say.
type Gates struct {
	// Exits are the places the function can stop early, in source order.
	Exits []GateExit
	// Tail is what runs when none of the exits was taken. Nil when one of them
	// always is (`if ok { next() } else { refuse() }`).
	Tail *GateExit
	// Via is set instead when the function only returns what another function
	// makes: `func Protected() Handler { return requireToken("api") }`.
	Via *CallRef
}

// GateExit is one block of statements that ends the function.
type GateExit struct {
	// Calls are the calls the block always makes: those in nested blocks are
	// not listed.
	Calls []CallRef
	// Before are the calls that have always run when the block is reached.
	Before []CallRef
	// Ran is set when one of them ran the handler: it is too late to stop the
	// request.
	Ran bool
	// ReturnedVar is the package variable the block returns, as in
	// `return echo.ErrUnauthorized`.
	ReturnedVar *PackageValue
	// ReturnsError is set when the block returns an error that is not nil.
	ReturnsError bool
	// Fails is set when the block returns what a caller takes for a no: an
	// error, false, or nothing at all.
	Fails bool
	// Reads lead here, each on its own, when they find nothing. Empty for an
	// exit that is only reached under another condition.
	Reads []GateGroup
	// Unless all have to find something for the request to get here.
	Unless []GateGroup
	// Returns has to find something for the function to return anything here.
	Returns GateGroup
}

// GateGroup is one read, or several of which one has to find something: a key
// taken from a header, or else from the query.
type GateGroup []GateRead

// CallRef names a call by where it is written and what it calls. A chained call
// starts where its receiver does, so the position alone can name two.
type CallRef struct {
	Position string
	Name     string
}

// GateRead is one read of the request.
type GateRead struct {
	CallRef
	// Args are the constant strings the call is given, "" for an argument that
	// is anything else.
	Args []string
	// Words are the constant strings the value is compared with, or handed to a
	// function of package strings with: "Bearer " in
	// `strings.HasPrefix(value, "Bearer ")`.
	Words []string
}

// PackageValue is a package-level variable.
type PackageValue struct {
	Pkg, Name, Type string
}

// GatesOf returns what is known of a function, by its call graph identity
// (`pkg.Name`, `pkg.Type.Name`) or, for a function literal, its position.
func (m *Metadata) GatesOf(function string) *Gates {
	if m == nil {
		return nil
	}
	return m.gates[function]
}

// recordGates finds the gates of the functions of a file, for those that have
// any. The positions are not put in the string pool, which is written out with
// the metadata: these facts are not.
func (m *Metadata) recordGates(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet) {
	if info == nil {
		return
	}
	record := func(key string, body *ast.BlockStmt, sig *types.Signature) {
		s := &gateScan{info: info, fset: fset, declared: m.declared, emptyVars: m.emptyVars}
		if gates := s.function(body, sig); gates != nil && key != "" {
			if m.gates == nil {
				m.gates = map[string]*Gates{}
			}
			m.gates[key] = gates
		}
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
			obj, ok := info.Defs[fn.Name].(*types.Func)
			if !ok {
				continue
			}
			key := pkgName + "." + fn.Name.Name
			if recv := receiverTypeName(obj.Signature()); recv != "" {
				key = pkgName + "." + recv + "." + fn.Name.Name
			}
			if branches(fn.Body) {
				if m.through == nil {
					m.through = map[string][][]CallRef{}
				}
				m.through[key] = waysThrough(fn.Body, fset)
			}
			if takesOrMakesHandler(obj.Signature()) {
				record(key, fn.Body, obj.Signature())
				if changed := changedInPlace(fn.Body); len(changed) > 0 {
					if m.changed == nil {
						m.changed = map[string][]string{}
					}
					m.changed[key] = changed
				}
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok {
				if sig, ok := info.TypeOf(lit).(*types.Signature); ok && takesOrMakesHandler(sig) {
					record(formatPosition(fset.Position(lit.Pos())), lit.Body, sig)
				}
			}
			return true
		})
	}
}

// declaredFunc is the body of a function of the project, and the type facts it
// is read with.
type declaredFunc struct {
	body *ast.BlockStmt
	info *types.Info
}

// emptyVars lists the variables the packages declare without a value: an error
// of these is nil, or was given to it when the program runs.
func emptyVars(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info) map[types.Object]bool {
	found := map[types.Object]bool{}
	for _, files := range pkgs {
		for _, file := range files {
			info := fileToInfo[file]
			if info == nil {
				continue
			}
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.VAR {
					continue
				}
				for _, spec := range gen.Specs {
					value, ok := spec.(*ast.ValueSpec)
					for i := 0; ok && i < len(value.Names); i++ {
						if len(value.Values) == 0 || len(value.Values) == len(value.Names) && info.Types[value.Values[i]].IsNil() {
							found[info.Defs[value.Names[i]]] = true
						}
					}
				}
			}
		}
	}
	return found
}

// holdsNil reports whether a package variable may hold nil.
func (s *gateScan) holdsNil(expr ast.Expr) bool {
	name, ok := expr.(*ast.Ident)
	if sel, isSel := expr.(*ast.SelectorExpr); isSel {
		name, ok = sel.Sel, true
	}
	return ok && s.emptyVars[s.info.Uses[name]]
}

// declaredFuncs lists the functions the packages declare.
func declaredFuncs(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info) map[*types.Func]declaredFunc {
	found := map[*types.Func]declaredFunc{}
	for _, files := range pkgs {
		for _, file := range files {
			info := fileToInfo[file]
			if info == nil {
				continue
			}
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
					if obj, ok := info.Defs[fn.Name].(*types.Func); ok {
						found[obj] = declaredFunc{fn.Body, info}
					}
				}
			}
		}
	}
	return found
}

// maxWaysThrough bounds the ways listed through one function.
const maxWaysThrough = 32

// WaysThrough lists, for a function that does not always run the same
// statements, the calls each way through it makes. branches is false for one
// that runs all of them, and ways is nil for one with too many ways to list.
func (m *Metadata) WaysThrough(function string) (ways [][]CallRef, branches bool) {
	if m == nil {
		return nil, false
	}
	ways, branches = m.through[function]
	return ways, branches
}

// ChangesInPlace reports whether a function counts one of its variables up or
// down or takes its address: no assignment is recorded for either.
func (m *Metadata) ChangesInPlace(function, variable string) bool {
	return m != nil && slices.Contains(m.changed[function], variable)
}

func changedInPlace(body *ast.BlockStmt) (names []string) {
	ast.Inspect(body, func(n ast.Node) bool {
		var target ast.Expr
		switch n := n.(type) {
		case *ast.IncDecStmt:
			target = n.X
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				target = n.X
			}
		}
		if ident, ok := ast.Unparen(target).(*ast.Ident); ok {
			names = append(names, ident.Name)
		}
		return true
	})
	return names
}

// branches reports whether a body has statements that may not run.
func branches(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BinaryExpr:
			found = found || n.Op == token.LAND || n.Op == token.LOR
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.BranchStmt:
			found = true
		}
		return !found
	})
	return found
}

// waysThrough follows every way through a body. A loop is followed as one that
// may not run at all, and what cannot be followed (goto, break) gives nil.
func waysThrough(body *ast.BlockStmt, fset *token.FileSet) [][]CallRef {
	scan := &gateScan{fset: fset}
	var ended [][]CallRef
	lost := false
	var list func(stmts []ast.Stmt, open [][]CallRef) [][]CallRef
	with := func(open [][]CallRef, nodes ...ast.Node) [][]CallRef {
		var calls []CallRef
		for _, n := range nodes {
			calls = append(calls, scan.callsIn(n)...)
		}
		out := make([][]CallRef, len(open))
		for i, way := range open {
			out[i] = append(slices.Clone(way), calls...)
		}
		return out
	}
	clauses := func(body *ast.BlockStmt, open [][]CallRef) [][]CallRef {
		var out [][]CallRef
		always := false
		for _, clause := range body.List {
			switch clause := clause.(type) {
			case *ast.CaseClause:
				always = always || clause.List == nil
				out = append(out, list(clause.Body, open)...)
			case *ast.CommClause:
				always = true
				out = append(out, list(clause.Body, open)...)
			}
		}
		if !always {
			out = append(out, open...)
		}
		return out
	}
	var one func(stmt ast.Stmt, open [][]CallRef) [][]CallRef
	one = func(stmt ast.Stmt, open [][]CallRef) [][]CallRef {
		switch stmt := stmt.(type) {
		case *ast.IfStmt:
			if stmt.Init != nil {
				open = one(stmt.Init, open)
			}
			open = with(open, stmt.Cond)
			out := list(stmt.Body.List, open)
			if stmt.Else != nil {
				return append(out, one(stmt.Else, open)...)
			}
			return append(out, open...)
		case *ast.BlockStmt:
			return list(stmt.List, open)
		case *ast.ReturnStmt:
			ended = append(ended, with(open, stmt)...)
			return nil
		case *ast.ForStmt:
			return append(list(stmt.Body.List, open), open...)
		case *ast.RangeStmt:
			open = with(open, stmt.X)
			return append(list(stmt.Body.List, open), open...)
		case *ast.SwitchStmt:
			if stmt.Init != nil {
				open = one(stmt.Init, open)
			}
			return clauses(stmt.Body, open)
		case *ast.TypeSwitchStmt:
			return clauses(stmt.Body, open)
		case *ast.SelectStmt:
			return clauses(stmt.Body, open)
		case *ast.BranchStmt, *ast.LabeledStmt:
			lost = lost || !isContinue(stmt)
			return open
		case *ast.GoStmt:
			return open
		}
		return with(open, stmt)
	}
	list = func(stmts []ast.Stmt, open [][]CallRef) [][]CallRef {
		for _, stmt := range stmts {
			if len(open) == 0 || lost {
				return nil
			}
			if open = one(stmt, open); len(open)+len(ended) > maxWaysThrough {
				lost = true
			}
		}
		return open
	}
	ended = append(ended, list(body.List, [][]CallRef{{}})...)
	if lost {
		return nil
	}
	return ended
}

func isContinue(stmt ast.Stmt) bool {
	branch, ok := stmt.(*ast.BranchStmt)
	return ok && branch.Tok == token.CONTINUE
}

// callsIn lists the calls that run whenever the node does: not those of function
// literals, nor what is behind && and ||.
func (s *gateScan) callsIn(n ast.Node) (calls []CallRef) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				calls = append(calls, s.callsIn(n.X)...)
				return false
			}
		case *ast.CallExpr:
			if ref := s.ref(n); ref != nil {
				calls = append(calls, *ref)
			}
		}
		return true
	})
	return calls
}

// takesOrMakesHandler keeps the scan off the functions no middleware can be:
// one that has nothing to read a request from and returns no function either.
func takesOrMakesHandler(sig *types.Signature) bool {
	return sig != nil && (sig.Params().Len() > 0 || sig.Results().Len() == 1)
}

func receiverTypeName(sig *types.Signature) string {
	if sig.Recv() == nil {
		return ""
	}
	t := types.Unalias(sig.Recv().Type())
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	if named, ok := t.(*types.Named); ok {
		return named.Obj().Name()
	}
	return ""
}

// absent is what a value is known to be when the read it comes from finds
// nothing.
type absent uint8

const (
	unrelated absent = iota // the value has nothing to do with a read
	judged                  // it depends on the read, and what it is then is not known
	isEmpty                 // "", 0 or false
	isTrue
	isNil
	notNil // an error
	// opaque is made from the read in a way that says nothing of its absence:
	// `"id-" + key` is not empty. It still does not match another value.
	opaque
)

// readGroup is a GateGroup while a body is scanned.
type readGroup []*ast.CallExpr

// gateValue is what is known of a value while a body is scanned.
type gateValue struct {
	reads readGroup
	when  absent
	// joint is set when the value is made from all of its reads at once, so
	// that none of them can stand for the others.
	joint bool
	// request is set for the request itself, or what it holds: a parameter, a
	// field of one.
	request bool
	// mixed is set when the value can also come from somewhere that is not a
	// read: `key = cfg.DefaultKey`.
	mixed bool
	// sized is set when the length is known too, for a read that finds nothing:
	// strings.Split("", ",") has one element.
	sized bool
	size  int64
}

// gateScan reads one function body. It is strict on purpose: a wrong fact
// documents a login where there is none. A value with an origin it cannot
// follow, or two origins, proves nothing.
type gateScan struct {
	info   *types.Info
	fset   *token.FileSet
	params map[types.Object]bool
	// literals are the variables a nested function writes: at any time.
	literals map[types.Object]bool
	// written is what the function itself puts into the request
	// (`r.Header.Set("X-Key", …)`).
	written []writtenValue
	words   map[*ast.CallExpr][]string
	env     map[types.Object]gateValue
	exits   []gateExit
	returns bool // the function has results, so it cannot end without return
	onlyErr bool
	// lastResult is the type of the last result, nil without one.
	lastResult types.Type
	lost       bool // control flow that is not followed (goto)
	// failed are the error variables a condition around the scanned block has
	// found not to be nil.
	failed map[types.Object]bool
	// declared are the functions of the project, for the checks a body calls.
	// depth is how many calls deep the scanned body is in one.
	declared  map[*types.Func]declaredFunc
	emptyVars map[types.Object]bool
	// sig is what the scanned function takes.
	sig   *types.Signature
	depth int
}

// writtenValue is a value by its name, "" for any, and by what it is put into,
// a header or a query. That is "" when only the framework knows (`c.Set(…)`).
type writtenValue struct{ name, into string }

// containerOf tells a header from a query, for writtenValue. A map keeps what is
// put into it under another type too, `url.Values(r.Header).Set(…)`, so only one
// that no conversion made is told apart.
func (s *gateScan) containerOf(expr ast.Expr) string {
	expr = ast.Unparen(expr)
	if call, ok := expr.(*ast.CallExpr); ok && s.info.Types[call.Fun].IsType() {
		return ""
	}
	if ident, ok := expr.(*ast.Ident); ok && !s.params[s.info.ObjectOf(ident)] {
		return "" // it may hold a converted one
	}
	if name := types.TypeString(s.info.TypeOf(expr), nil); name == "net/http.Header" || name == "net/url.Values" {
		return name
	}
	return ""
}

// gateExit is a GateExit before its reads are written out: the words of a read
// are only complete once the whole body is scanned.
type gateExit struct {
	exit          GateExit
	reads, unless []readGroup
}

// function returns the gates of a function, looking through the functions it
// returns to the one that handles the request.
func (s *gateScan) function(body *ast.BlockStmt, sig *types.Signature) *Gates {
	made, call, conditional := s.madeHandler(body, sig)
	switch {
	case conditional:
		return nil
	case made != nil:
		inner, ok := s.info.TypeOf(made).(*types.Signature)
		if !ok {
			return nil
		}
		return s.function(made.Body, inner)
	case call != nil:
		return &Gates{Via: s.ref(call)}
	}
	return s.handler(body, sig)
}

// madeHandler is the function literal, or the call, whose result a function
// returns as its only one. conditional is set when it makes a function, but not
// always the same.
func (s *gateScan) madeHandler(body *ast.BlockStmt, sig *types.Signature) (lit *ast.FuncLit, call *ast.CallExpr, conditional bool) {
	if sig.Results().Len() != 1 || !isHandlerLike(sig.Results().At(0).Type()) {
		return nil, nil, false
	}
	returned := returnStmts(body)
	if len(returned) != 1 || len(body.List) == 0 || body.List[len(body.List)-1] != ast.Stmt(returned[0]) || len(returned[0].Results) != 1 {
		return nil, nil, true
	}
	value := unwrapConversions(returned[0].Results[0], s.info)
	if ident, ok := value.(*ast.Ident); ok {
		value = s.onlyValue(body, s.info.ObjectOf(ident))
	}
	switch value := value.(type) {
	case *ast.FuncLit:
		return value, nil, false
	case *ast.CallExpr:
		if calledFunc(value, s.info) != nil {
			return nil, value, false
		}
	}
	return nil, nil, true
}

// onlyValue is the one expression a body gives a variable, nil when there are
// more.
func (s *gateScan) onlyValue(body *ast.BlockStmt, obj types.Object) ast.Expr {
	var value ast.Expr
	count := 0
	give := func(lhs []ast.Expr, rhs []ast.Expr) {
		for i, l := range lhs {
			if l == nil {
				continue
			}
			if ident, ok := ast.Unparen(l).(*ast.Ident); ok && obj != nil && s.info.ObjectOf(ident) == obj {
				if count++; len(lhs) == len(rhs) {
					value = unwrapConversions(rhs[i], s.info)
				}
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			give(n.Lhs, n.Rhs)
		case *ast.ValueSpec:
			names := make([]ast.Expr, len(n.Names))
			for i, name := range n.Names {
				names[i] = name
			}
			give(names, n.Values)
		case *ast.RangeStmt:
			give([]ast.Expr{n.Key, n.Value}, nil)
		case *ast.UnaryExpr:
			if ident, ok := ast.Unparen(n.X).(*ast.Ident); ok && n.Op == token.AND && s.info.ObjectOf(ident) == obj {
				count++
			}
		}
		return true
	})
	if count != 1 {
		return nil
	}
	return value
}

// isHandlerLike reports whether a result type is a function, or has a method
// that serves requests: what a middleware or its constructor returns.
func isHandlerLike(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Signature:
		return true
	case *types.Interface:
		return u.NumMethods() == 1 && !isErrorType(t)
	}
	return false
}

// returnStmts are the return statements of a body, those of nested functions
// left out.
func returnStmts(node ast.Node) []*ast.ReturnStmt {
	var found []*ast.ReturnStmt
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = append(found, n)
		}
		return true
	})
	return found
}

// handler scans the body that handles the request.
func (s *gateScan) handler(body *ast.BlockStmt, sig *types.Signature) *Gates {
	s.sig = sig
	s.params = map[types.Object]bool{}
	for v := range sig.Params().Variables() {
		// What is read back from the response is not the client's.
		s.params[v] = types.TypeString(v.Type(), nil) != "net/http.ResponseWriter"
	}
	s.returns = sig.Results().Len() > 0
	s.onlyErr = returnsOnlyError(sig)
	if s.returns {
		s.lastResult = sig.Results().At(sig.Results().Len() - 1).Type()
	}
	s.env = map[types.Object]gateValue{}
	s.words = map[*ast.CallExpr][]string{}
	s.literals = map[types.Object]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.FuncLit); ok {
			ast.Inspect(lit.Body, func(n ast.Node) bool {
				if assign, ok := n.(*ast.AssignStmt); ok && assign.Tok != token.DEFINE {
					for _, lhs := range assign.Lhs {
						if ident, ok := ast.Unparen(lhs).(*ast.Ident); ok {
							s.literals[s.info.ObjectOf(ident)] = true
						}
					}
				}
				return true
			})
		}
		return true
	})

	rest, always := s.list(body.List, gateScope{last: !s.returns})
	if s.lost {
		return nil
	}
	useful := false
	gates := &Gates{}
	for _, e := range s.exits {
		e.exit.Reads, e.exit.Unless = s.gateGroups(e.reads), s.gateGroups(e.unless)
		useful = useful || len(e.reads) > 0 || len(e.unless) > 0 || len(e.exit.Returns) > 0
		gates.Exits = append(gates.Exits, e.exit)
	}
	if !always {
		tail := s.exitBehind(gateScope{}, body.List, rest)
		gates.Tail = &tail
		useful = useful || len(tail.Returns) > 0
	}
	if !useful {
		return nil
	}
	return gates
}

// gateScope is how a list of statements is reached.
type gateScope struct {
	// nested is set for a list that does not always run.
	nested bool
	// last is set when nothing runs after the list, and the function may end
	// without a return.
	last bool
	// unless are the reads that must have found something to get here.
	unless []readGroup
	// before are the calls that have always run to get here, and ran is set when
	// one of them runs the handler.
	before []CallRef
	ran    bool
}

// after is the scope behind a statement.
func (s *gateScan) after(at gateScope, stmt ast.Stmt) gateScope {
	at.before = append(slices.Clip(at.before), s.block([]ast.Stmt{stmt}, nil).Calls...)
	at.ran = at.ran || s.runsHandler(stmt)
	return at
}

// runsHandler reports whether a statement always runs what comes behind the
// middleware: next(c) and next.ServeHTTP(w, r) hand on all that the middleware is
// given, and c.Next() is a method of the one value that it is given.
func (s *gateScan) runsHandler(stmt ast.Stmt) bool {
	switch stmt := stmt.(type) {
	case *ast.ExprStmt, *ast.AssignStmt, *ast.DeclStmt:
	case *ast.BlockStmt:
		return slices.ContainsFunc(stmt.List, s.runsHandler)
	case *ast.IfStmt:
		return stmt.Init != nil && s.runsHandler(stmt.Init)
	default:
		return false
	}
	if s.sig == nil || s.sig.Params().Len() == 0 {
		return false
	}
	runs := false
	ast.Inspect(stmt, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			runs = runs || s.handsOn(call)
		}
		return true
	})
	return runs
}

func (s *gateScan) handsOn(call *ast.CallExpr) bool {
	of := s.info.TypeOf(call.Fun)
	if of == nil {
		return false
	}
	sig, ok := of.Underlying().(*types.Signature)
	if !ok {
		return false
	}
	params := s.sig.Params()
	if sig.Params().Len() > 0 {
		if fn := calledFunc(call, s.info); fn != nil {
			if _, ok := s.declared[fn.Origin()]; ok {
				return false // audit(w, r): a function of the project
			}
		}
		return types.Identical(types.NewTuple(unnamed(params)...), types.NewTuple(unnamed(sig.Params())...))
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || params.Len() != 1 {
		return false
	}
	recv, ok := ast.Unparen(sel.X).(*ast.Ident)
	return ok && s.info.Uses[recv] == params.At(0) &&
		(sig.Results().Len() == 0 || sig.Results().Len() == 1 && isErrorType(sig.Results().At(0).Type()))
}

// unnamed are the parameters by their types alone.
func unnamed(params *types.Tuple) []*types.Var {
	out := make([]*types.Var, params.Len())
	for i := range out {
		out[i] = types.NewParam(token.NoPos, nil, "", params.At(i).Type())
	}
	return out
}

// list scans statements that run one after the other. It returns the statements
// after the last exit, and whether the function never gets past the list.
func (s *gateScan) list(stmts []ast.Stmt, at gateScope) (rest []ast.Stmt, always bool) {
	rest = stmts
	for i, stmt := range stmts {
		before := len(s.exits)
		inner := at
		inner.last = at.last && i == len(stmts)-1
		if s.stmt(stmt, inner) {
			return nil, true
		}
		if len(s.exits) != before {
			rest = stmts[i+1:]
		}
		at = s.after(at, stmt)
	}
	return rest, false
}

// stmt scans one statement, and reports whether the function never gets past
// it. A return that ends the function's own body is not an exit: it is the tail.
func (s *gateScan) stmt(stmt ast.Stmt, at gateScope) bool {
	switch stmt := stmt.(type) {
	case *ast.IfStmt:
		return s.ifStmt(stmt, at)
	case *ast.AssignStmt:
		s.assign(stmt.Lhs, stmt.Rhs, stmt.Tok != token.DEFINE && stmt.Tok != token.ASSIGN || at.nested)
	case *ast.DeclStmt:
		if decl, ok := stmt.Decl.(*ast.GenDecl); ok {
			for _, spec := range decl.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if ok && len(value.Values) == 0 {
					for _, name := range value.Names {
						s.store(name, gateValue{when: isEmpty}, false)
					}
				} else if ok {
					names := make([]ast.Expr, len(value.Names))
					for i, name := range value.Names {
						names[i] = name
					}
					s.assign(names, value.Values, at.nested)
				}
			}
		}
	case *ast.ExprStmt:
		s.eval(stmt.X)
	case *ast.DeferStmt, *ast.GoStmt, *ast.ReturnStmt, *ast.EmptyStmt, *ast.SendStmt:
	case *ast.IncDecStmt:
		s.store(stmt.X, s.unsure(s.eval(stmt.X)), at.nested)
	case *ast.BlockStmt:
		return s.inner(stmt.List, at)
	case *ast.BranchStmt:
		s.lost = s.lost || stmt.Tok == token.GOTO
	case *ast.LabeledStmt:
		return s.stmt(stmt.Stmt, at)
	case *ast.RangeStmt:
		for _, v := range []ast.Expr{stmt.Key, stmt.Value} {
			if v != nil {
				s.store(v, s.derived(s.eval(stmt.X)), true)
			}
		}
		s.rewritten(stmt)
		s.nested(stmt.Body.List, at)
	case *ast.ForStmt:
		if stmt.Init != nil {
			s.stmt(stmt.Init, at)
		}
		if stmt.Cond != nil {
			s.eval(stmt.Cond) // it may fill a variable: for fill(&key) {}
		}
		if stmt.Post != nil {
			// It runs behind the body, so the body sees what it writes too.
			again := at
			again.nested = true
			s.stmt(stmt.Post, again)
		}
		s.rewritten(stmt)
		s.nested(stmt.Body.List, at)
	case *ast.SwitchStmt:
		if stmt.Init != nil {
			s.stmt(stmt.Init, at)
		}
		if chain := ifChain(stmt); chain != nil {
			return s.stmt(chain, at)
		}
		s.clauses(stmt.Body, at)
	case *ast.TypeSwitchStmt:
		s.clauses(stmt.Body, at)
	case *ast.SelectStmt:
		s.clauses(stmt.Body, at)
	default:
		s.lost = true
	}
	return false
}

// rewritten marks the reads that a loop replaces: every turn but the first sees
// what the one before left.
func (s *gateScan) rewritten(loop ast.Stmt) {
	mark := func(lhs ast.Expr) {
		if obj := s.info.ObjectOf(rootIdent(lhs)); obj != nil {
			if value, ok := s.env[obj]; ok && len(value.reads) > 0 {
				value.mixed = true
				s.env[obj] = value
			}
		}
	}
	ast.Inspect(loop, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE {
				for _, lhs := range n.Lhs {
					mark(lhs)
				}
			}
		case *ast.IncDecStmt:
			mark(n.X)
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				mark(n.X)
			}
		}
		return true
	})
}

// rootIdent is the variable that `v`, `v.field`, `v[i]` and `*v` are, or are a
// part of. A name of no variable when there is none.
func rootIdent(expr ast.Expr) *ast.Ident {
	for {
		switch e := ast.Unparen(expr).(type) {
		case *ast.Ident:
			return e
		case *ast.SelectorExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.StarExpr:
			expr = e.X
		default:
			return ast.NewIdent("_")
		}
	}
}

// inner scans a plain block, whose return is an exit like any other.
func (s *gateScan) inner(stmts []ast.Stmt, at gateScope) bool {
	if leaves(stmts) {
		s.leaving(stmts, at, nil)
		return true
	}
	_, always := s.list(stmts, at)
	return always
}

// ifChain is a switch without a tag as the if statements it stands for. Nil
// for a switch that compares a value, or has a break or fallthrough.
func ifChain(stmt *ast.SwitchStmt) ast.Stmt {
	if stmt.Tag != nil {
		return nil
	}
	plain := true
	ast.Inspect(stmt.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BranchStmt:
			plain = plain && n.Tok == token.CONTINUE
		}
		return plain
	})
	if !plain {
		return nil
	}
	var chain ast.Stmt
	for _, clause := range stmt.Body.List {
		if clause, ok := clause.(*ast.CaseClause); ok && clause.List == nil {
			chain = &ast.BlockStmt{List: clause.Body}
		}
	}
	for _, clause := range slices.Backward(stmt.Body.List) {
		clause, ok := clause.(*ast.CaseClause)
		if !ok || clause.List == nil {
			continue
		}
		cond := clause.List[0]
		for _, other := range clause.List[1:] {
			cond = &ast.BinaryExpr{X: cond, Op: token.LOR, Y: other}
		}
		chain = &ast.IfStmt{Cond: cond, Body: &ast.BlockStmt{List: clause.Body}, Else: chain}
	}
	return chain
}

func (s *gateScan) clauses(body *ast.BlockStmt, at gateScope) {
	for _, clause := range body.List {
		switch clause := clause.(type) {
		case *ast.CaseClause:
			s.nested(clause.Body, at)
		case *ast.CommClause:
			s.nested(communicated(clause), at)
		}
	}
}

// nested scans statements that may not run.
func (s *gateScan) nested(stmts []ast.Stmt, at gateScope) {
	at.nested, at.last = true, false
	if leaves(stmts) {
		s.leaving(stmts, at, nil)
		return
	}
	s.list(stmts, at)
}

// leaving scans a block the function does not get past, reached when one of
// reads finds nothing.
func (s *gateScan) leaving(stmts []ast.Stmt, at gateScope, reads []readGroup) {
	outer := s.env
	s.env = make(map[types.Object]gateValue, len(outer))
	for obj, value := range outer {
		s.env[obj] = value
	}
	if at.nested {
		reads = nil
	}
	inner := at
	inner.nested, inner.last = true, false
	rest, _ := s.list(stmts, inner)
	s.exits = append(s.exits, gateExit{exit: s.exitBehind(at, stmts, rest), reads: reads, unless: at.unless})
	s.env = outer
}

func (s *gateScan) ifStmt(stmt *ast.IfStmt, at gateScope) bool {
	if stmt.Init != nil {
		s.stmt(stmt.Init, at)
	}
	s.eval(stmt.Cond)
	entered, skipped := s.forced(stmt.Cond, true), s.forced(stmt.Cond, false)

	branch := func(list []ast.Stmt, reads, unless []readGroup, ends bool) {
		in := at
		in.unless = joinGroups(at.unless, unless)
		if ends {
			s.leaving(list, in, reads)
			return
		}
		in.nested = true
		s.list(list, in)
	}

	var other []ast.Stmt
	switch e := stmt.Else.(type) {
	case *ast.BlockStmt:
		other = e.List
	case *ast.IfStmt:
		other = []ast.Stmt{e}
	}
	thenEnds := leaves(stmt.Body.List) || at.last
	elseEnds := leaves(other) || at.last && stmt.Else != nil

	if thenEnds {
		// What follows only runs when the block did not, so an else is the same
		// as the statements after the if.
		s.withFailed(stmt.Cond, func() { branch(stmt.Body.List, entered, skipped, true) })
		if _, chained := stmt.Else.(*ast.IfStmt); chained {
			return s.stmt(stmt.Else, at)
		}
		if elseEnds {
			branch(other, skipped, entered, true)
			return true
		}
		s.list(other, at)
		return false
	}
	if elseEnds {
		branch(other, skipped, entered, true)
		s.list(stmt.Body.List, at)
		return false
	}
	branch(stmt.Body.List, nil, skipped, false)
	branch(other, nil, entered, false)
	return false
}

// withFailed runs the branch that cond leads to, where the error of `err != nil`
// is one.
func (s *gateScan) withFailed(cond ast.Expr, branch func()) {
	if err := testedError(cond, s.info); err != nil && !s.failed[err] {
		if s.failed == nil {
			s.failed = map[types.Object]bool{}
		}
		s.failed[err] = true
		defer delete(s.failed, err)
	}
	branch()
}

// communicated is what a clause of a select runs: `case key = <-keys` first.
func communicated(clause *ast.CommClause) []ast.Stmt {
	if clause.Comm == nil {
		return clause.Body
	}
	return append([]ast.Stmt{clause.Comm}, clause.Body...)
}

// testedError is the error of `err != nil`.
func testedError(cond ast.Expr, info *types.Info) types.Object {
	binary, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || binary.Op != token.NEQ || !info.Types[binary.Y].IsNil() {
		return nil
	}
	ident, ok := ast.Unparen(binary.X).(*ast.Ident)
	if !ok || !isErrorType(info.TypeOf(ident)) {
		return nil
	}
	return info.ObjectOf(ident)
}

// leaves reports whether a list of statements ends in a return.
func leaves(stmts []ast.Stmt) bool {
	_, ok := finalStmt(stmts).(*ast.ReturnStmt)
	return ok
}

// exit is what a list of statements that ends the function does and returns.
func (s *gateScan) exit(stmts []ast.Stmt) GateExit {
	exit := s.block(stmts, nil)
	last, ok := finalStmt(stmts).(*ast.ReturnStmt)
	if !ok || len(last.Results) == 0 {
		return exit
	}
	// By convention the last result says whether there is one: an error, or a
	// bool. A result on its own says so itself.
	result := ast.Unparen(last.Results[len(last.Results)-1])
	if isErrorType(s.lastResult) {
		s.returned(result, &exit)
		if exit.Fails = exit.ReturnsError; exit.Fails {
			return exit
		}
	}
	value := s.eval(result)
	if len(value.reads) == 0 {
		exit.Fails = value.when == isEmpty || value.when == isNil && !isErrorType(s.lastResult)
		return exit
	}
	if !value.mixed && !value.joint && value.when != isTrue {
		exit.Returns = s.gateReads(value.reads)
	}
	return exit
}

// exitBehind is exit for rest, the end of stmts, with what ran before it.
func (s *gateScan) exitBehind(at gateScope, stmts, rest []ast.Stmt) GateExit {
	exit := s.exit(rest)
	for _, stmt := range stmts[:len(stmts)-len(rest)] {
		at = s.after(at, stmt)
	}
	exit.Before, exit.Ran = at.before, at.ran
	return exit
}

// block lists what a list of statements always does.
func (s *gateScan) block(stmts []ast.Stmt, exit *GateExit) GateExit {
	if exit == nil {
		exit = &GateExit{}
	}
	calls := func(n ast.Node) {
		exit.Calls = append(exit.Calls, s.callsIn(n)...)
	}
	for _, stmt := range stmts {
		switch stmt := stmt.(type) {
		case *ast.ExprStmt, *ast.AssignStmt, *ast.DeclStmt:
			calls(stmt)
		case *ast.IfStmt:
			// `if err := writeError(w, 401); err != nil { log(err) }`
			if stmt.Init != nil {
				calls(stmt.Init)
			}
		case *ast.BlockStmt:
			s.block(stmt.List, exit)
		case *ast.ReturnStmt:
			calls(stmt)
			if s.onlyErr && len(stmt.Results) == 1 {
				s.returned(ast.Unparen(stmt.Results[0]), exit)
			}
		}
	}
	return *exit
}

// returned records the error a block returns.
func (s *gateScan) returned(result ast.Expr, exit *GateExit) {
	if isPackageVar(result, s.info) {
		if s.holdsNil(result) {
			return
		}
		name, ok := result.(*ast.Ident)
		if sel, isSel := result.(*ast.SelectorExpr); isSel {
			name, ok = sel.Sel, true
		}
		if v, isVar := s.info.Uses[name].(*types.Var); ok && isVar && v.Pkg() != nil {
			exit.ReturnedVar = &PackageValue{Pkg: v.Pkg().Path(), Name: v.Name(), Type: types.TypeString(v.Type(), nil)}
			exit.ReturnsError = true
		}
		return
	}
	if ident, ok := result.(*ast.Ident); ok {
		obj := s.info.ObjectOf(ident)
		exit.ReturnsError = s.failed[obj] || s.env[obj].when == notNil
		return
	}
	if call, ok := result.(*ast.CallExpr); ok {
		if fn := calledFunc(call, s.info); fn != nil && fn.Signature().Recv() == nil {
			exit.ReturnsError = !types.IsInterface(s.info.TypeOf(call)) || namesError(fn)
		}
		return
	}
	exit.ReturnsError = isComposite(result)
}

// ref names a call; nil for one of a function value.
func (s *gateScan) ref(call *ast.CallExpr) *CallRef {
	name := ""
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		name = fun.Name
	case *ast.SelectorExpr:
		name = fun.Sel.Name
	default:
		return nil
	}
	return &CallRef{Position: formatPosition(s.fset.Position(call.Pos())), Name: name}
}

func (s *gateScan) gateReads(calls readGroup) GateGroup {
	var out GateGroup
	for _, call := range calls {
		if ref := s.ref(call); ref != nil {
			read := GateRead{CallRef: *ref, Words: s.words[call]}
			for _, arg := range call.Args {
				text := ""
				if s.isConstString(arg) {
					text = constant.StringVal(s.info.Types[arg].Value)
				}
				read.Args = append(read.Args, text)
			}
			out = append(out, read)
		}
	}
	return out
}

func (s *gateScan) gateGroups(groups []readGroup) []GateGroup {
	var out []GateGroup
	for _, group := range groups {
		out = append(out, s.gateReads(group))
	}
	return out
}

func joinGroups(a, b []readGroup) []readGroup {
	out := slices.Clone(a)
	for _, group := range b {
		if !hasGroup(out, group) {
			out = append(out, group)
		}
	}
	return out
}

func hasGroup(groups []readGroup, group readGroup) bool {
	return slices.ContainsFunc(groups, func(other readGroup) bool { return slices.Equal(other, group) })
}

func joinReads(a, b readGroup) readGroup {
	out := slices.Clone(a)
	for _, call := range b {
		if !slices.Contains(out, call) {
			out = append(out, call)
		}
	}
	return out
}

// assign gives variables their values. A weak assignment may not run, so what
// the variable held before stays possible.
func (s *gateScan) assign(lhs, rhs []ast.Expr, weak bool) {
	if len(lhs) == len(rhs) {
		values := make([]gateValue, len(rhs))
		for i := range rhs {
			values[i] = s.eval(rhs[i])
		}
		for i := range lhs {
			s.store(lhs[i], values[i], weak)
		}
		return
	}
	if len(rhs) != 1 {
		return
	}
	value := s.eval(rhs[0])
	found := isReadItself(value, rhs[0])
	if call, ok := ast.Unparen(rhs[0]).(*ast.CallExpr); ok && !found {
		// strings.CutPrefix("", …) finds nothing either.
		fn := calledFunc(call, s.info)
		found = value.when == isEmpty && isTextPkg(fn)
	}
	for _, l := range lhs {
		v := value
		if len(v.reads) > 0 {
			switch {
			case found:
				v.when = nothing(s.info.TypeOf(l))
			case value.when != opaque:
				v.when = judged
			}
		}
		s.store(l, v, weak)
	}
}

// isReadItself reports whether an expression is the read, and not a value made
// from one.
func isReadItself(value gateValue, expr ast.Expr) bool {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	return ok && value.when != judged && len(value.reads) == 1 && value.reads[0] == call
}

func (s *gateScan) store(lhs ast.Expr, value gateValue, weak bool) {
	ident, ok := ast.Unparen(lhs).(*ast.Ident)
	if !ok {
		s.storePart(lhs)
		return
	}
	if ident.Name == "_" {
		return
	}
	obj := s.info.ObjectOf(ident)
	if obj == nil {
		return
	}
	if _, declared := s.env[obj]; weak && (declared || s.info.Defs[ident] == nil) {
		value = s.either(s.env[obj], value)
	}
	if s.literals[obj] {
		value.mixed = true
	}
	s.env[obj] = value
}

// storePart is store for a field or an element. What was read into the whole
// may be gone, and one of the request's own no longer says what was sent.
func (s *gateScan) storePart(lhs ast.Expr) {
	obj := s.info.ObjectOf(rootIdent(lhs))
	if value, ok := s.env[obj]; ok {
		if len(value.reads) > 0 {
			value.mixed = true
			s.env[obj] = value
		}
		if !value.request {
			return
		}
	} else if !s.params[obj] {
		return
	}
	if index, ok := ast.Unparen(lhs).(*ast.IndexExpr); ok {
		s.written = append(s.written, writtenValue{s.constString(index.Index), s.containerOf(index.X)})
	} else if _, isMap := s.info.TypeOf(lhs).Underlying().(*types.Map); isMap {
		s.written = append(s.written, writtenValue{into: s.containerOf(lhs)})
	}
}

// constString is the text of a constant expression, "" for any other.
func (s *gateScan) constString(expr ast.Expr) string {
	if value := s.info.Types[expr].Value; value != nil && value.Kind() == constant.String {
		return constant.StringVal(value)
	}
	return ""
}

// isWritten reports whether the function itself may have written what a read of
// name from a header or query gives.
func (s *gateScan) isWritten(name string, from ast.Expr) bool {
	other := s.containerOf(from)
	return slices.ContainsFunc(s.written, func(w writtenValue) bool {
		return (w.name == "" || strings.EqualFold(w.name, name)) && (w.into == "" || other == "" || w.into == other)
	})
}

// either is a value that is one of two.
func (s *gateScan) either(a, b gateValue) gateValue {
	out := gateValue{reads: joinReads(a.reads, b.reads), when: a.when, mixed: a.mixed || b.mixed, joint: a.joint || b.joint}
	if a.when != b.when {
		out.when = judged
		if a.when == opaque || b.when == opaque {
			out.when = opaque
		}
	}
	if len(out.reads) == 0 {
		out.when = a.when
		if a.when != b.when {
			out.when = unrelated
		}
		return out
	}
	// A variable that starts out empty (`token := ""`) says the same as a read
	// that found nothing. Any other value is another source.
	for _, v := range []gateValue{a, b} {
		if len(v.reads) == 0 && v.when != isEmpty && v.when != isNil {
			out.mixed = true
		}
	}
	return out
}

// derived is a value made from another.
func (s *gateScan) derived(v gateValue) gateValue {
	if len(v.reads) == 0 {
		return gateValue{when: unrelated, request: v.request, mixed: v.mixed}
	}
	return gateValue{reads: v.reads, when: judged, mixed: v.mixed, joint: v.joint}
}

// unsure is derived for what is known not to say whether the read found
// anything.
func (s *gateScan) unsure(v gateValue) gateValue {
	out := s.derived(v)
	if len(out.reads) > 0 {
		out.when = opaque
	}
	return out
}

// part is derived for a piece of a value: what is not known of the whole is not
// known of the piece.
func (s *gateScan) part(v gateValue) gateValue {
	if v.when == opaque {
		return s.unsure(v)
	}
	return s.derived(v)
}

// nothing is what a read that finds nothing gives a result of type t.
func nothing(t types.Type) absent {
	if t == nil {
		return judged
	}
	if isErrorType(t) {
		return notNil
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		if u.Kind() != types.UntypedNil {
			return isEmpty
		}
	case *types.Pointer, *types.Slice, *types.Map, *types.Interface:
		return isNil
	}
	return judged
}

// eval says what is known of an expression.
func (s *gateScan) eval(expr ast.Expr) gateValue {
	expr = ast.Unparen(expr)
	if tv, ok := s.info.Types[expr]; ok {
		if tv.Value != nil {
			if isZero(tv.Value) {
				return gateValue{when: isEmpty}
			}
			return gateValue{}
		}
		if tv.IsNil() {
			return gateValue{when: isNil}
		}
	}
	if isAnswerType(s.info.TypeOf(expr)) {
		if call, ok := expr.(*ast.CallExpr); ok {
			s.call(call) // it may still fill a variable: fill(&key)
		}
		return gateValue{} // what a response says, a request does not have to
	}
	switch e := expr.(type) {
	case *ast.Ident:
		obj := s.info.ObjectOf(e)
		if v, ok := s.env[obj]; ok {
			return v
		}
		return gateValue{request: s.params[obj]}
	case *ast.SelectorExpr:
		return s.part(s.eval(e.X))
	case *ast.StarExpr:
		return s.part(s.eval(e.X))
	case *ast.SliceExpr:
		return s.part(s.eval(e.X))
	case *ast.TypeAssertExpr:
		return s.part(s.eval(e.X))
	case *ast.IndexExpr:
		v := s.part(s.eval(e.X))
		if index := s.derived(s.eval(e.Index)); len(index.reads) > 0 {
			// keys[token]: what is found depends on the read.
			v = s.derived(s.together(gateValue{reads: v.reads, mixed: v.mixed || v.request, joint: v.joint}, index))
		}
		return v
	case *ast.UnaryExpr:
		return s.unary(e)
	case *ast.BinaryExpr:
		return s.binary(e)
	case *ast.CompositeLit:
		out := gateValue{}
		for _, elt := range e.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				elt = kv.Value
			}
			out = s.together(out, s.eval(elt))
		}
		return s.derived(out)
	case *ast.CallExpr:
		return s.call(e)
	}
	return gateValue{}
}

func (s *gateScan) unary(e *ast.UnaryExpr) gateValue {
	x := s.eval(e.X)
	if e.Op == token.AND && isComposite(ast.Unparen(e.X)) {
		return s.unsure(x) // &user{key} is never nil
	}
	switch e.Op {
	case token.NOT:
		out := s.unsure(x)
		if len(s.forced(e, false)) == 1 {
			out.when = isEmpty
		} else if len(s.forced(e, true)) == 1 {
			out.when = isTrue
		}
		return out
	case token.XOR:
		return s.unsure(x) // ^0 is not 0
	}
	return s.part(x)
}

// together is a value made from two others.
func (s *gateScan) together(a, b gateValue) gateValue {
	return gateValue{
		reads:   joinReads(a.reads, b.reads),
		joint:   a.joint || b.joint || len(a.reads) > 0 && len(b.reads) > 0 && !slices.Equal(a.reads, b.reads),
		when:    max(a.when, b.when),
		request: a.request || b.request,
		mixed:   a.mixed || b.mixed,
	}
}

func (s *gateScan) binary(e *ast.BinaryExpr) gateValue {
	x, y := s.eval(e.X), s.eval(e.Y)
	switch e.Op {
	case token.EQL, token.NEQ:
		s.noteWords(x.reads, e.Y)
		s.noteWords(y.reads, e.X)
	case token.LAND, token.LOR, token.LSS, token.LEQ, token.GTR, token.GEQ:
	default:
		// `"id-" + key`: there is something even when the key is not.
		return s.unsure(s.together(x, y))
	}
	out := s.derived(s.together(x, y))
	if len(out.reads) > 0 && !out.joint {
		// `ok := key == expected` is false when the key is not there.
		if len(s.forced(e, false)) == 1 {
			out.when = isEmpty
		} else if len(s.forced(e, true)) == 1 {
			out.when = isTrue
		}
	}
	return out
}

// noteWords adds the constant strings of an expression to those the reads are
// compared with.
func (s *gateScan) noteWords(reads readGroup, expr ast.Expr) {
	if len(reads) != 1 {
		return
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if value := s.info.Types[e].Value; value != nil {
			if value.Kind() == constant.String && constant.StringVal(value) != "" {
				word := constant.StringVal(value)
				if !slices.Contains(s.words[reads[0]], word) {
					s.words[reads[0]] = append(s.words[reads[0]], word)
				}
			}
			return false
		}
		return true
	})
}

func (s *gateScan) call(call *ast.CallExpr) gateValue {
	if tv, ok := s.info.Types[call.Fun]; ok && tv.IsType() && len(call.Args) == 1 {
		return s.eval(call.Args[0]) // a conversion
	}
	var recv gateValue
	method := false
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if _, method = s.info.Selections[sel]; method {
			recv = s.eval(sel.X)
		}
	}
	args := gateValue{}
	given := make([]gateValue, len(call.Args))
	for i, arg := range call.Args {
		v := s.eval(arg)
		if s.isContextArg(call, i) {
			continue // but it may have filled a variable
		}
		given[i] = v
		if unary, ok := ast.Unparen(arg).(*ast.UnaryExpr); ok && unary.Op == token.AND {
			defer s.filled(unary.X, call)
		}
		args = s.together(args, v)
	}
	result := s.info.TypeOf(call)
	if tuple, ok := result.(*types.Tuple); ok && tuple.Len() == 0 && method && recv.request && len(call.Args) > 1 {
		// r.Header.Set("X-Key", "guest"): a later read finds that.
		if basic, ok := s.info.TypeOf(call.Args[0]).Underlying().(*types.Basic); ok && basic.Info()&types.IsString != 0 {
			into := s.containerOf(ast.Unparen(call.Fun).(*ast.SelectorExpr).X)
			s.written = append(s.written, writtenValue{s.constString(call.Args[0]), into})
		}
	}
	if isContextType(result) {
		return gateValue{}
	}
	if builtin, ok := ast.Unparen(call.Fun).(*ast.Ident); ok {
		if _, isBuiltin := s.info.Uses[builtin].(*types.Builtin); isBuiltin {
			if args.when != isEmpty || builtin.Name != "len" {
				args = s.part(args)
			}
			return args
		}
	}

	itself := gateValue{reads: readGroup{call}, when: judged}
	if len(call.Args) <= 1 {
		itself.when = nothing(result)
		if tuple, ok := result.(*types.Tuple); ok && tuple.Len() > 1 {
			itself.when = unrelated // told per result (see assign)
		}
	}
	// `r.Header.Get("X-API-Key")`, `r.URL.Query().Get("key")`, or `q.Get("key")`
	// on what a call gave: the read is the one that names what it reads.
	if named := len(call.Args) > 0 && s.isConstString(call.Args[0]); method && named && (recv.request || len(recv.reads) > 0) {
		// A second argument is what the read gives when it finds nothing
		// (`c.DefaultQuery("key", "guest")`), so finding nothing proves nothing.
		itself.mixed = len(call.Args) > 1 || s.isWritten(s.constString(call.Args[0]), ast.Unparen(call.Fun).(*ast.SelectorExpr).X)
		return itself
	}
	all := s.together(recv, args)
	if all.request {
		if len(all.reads) == 0 {
			return itself
		}
		// It is given the request too, so it may look somewhere else.
		all.reads, all.when, all.joint = joinReads(all.reads, itself.reads), judged, true
		return all
	}
	if len(all.reads) == 0 {
		return gateValue{mixed: all.mixed}
	}
	fn := calledFunc(call, s.info)
	switch {
	case isTextPkg(fn):
		for _, arg := range call.Args {
			s.noteWords(all.reads, arg)
		}
		return s.text(fn.Name(), given, all)
	case fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "fmt":
		for _, arg := range call.Args {
			s.noteWords(all.reads, arg)
		}
		if isString(result) {
			return s.unsure(all) // fmt.Sprintf("id-%s", key)
		}
	case fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "errors":
		// errors.Is(err, http.ErrNoCookie) is true when there is none, and
		// errors.Is(err, errExpired) is not.
		return s.unsure(all)
	case isBool(result):
		return s.predicate(given, fn, all)
	}
	if s.mayAccept(given, fn) {
		return s.unsure(all) // `if !enabled { return nil }`
	}
	return s.derived(all)
}

// isAnswerType reports whether a value is a response: the one that is written
// (whatever has the methods of http.ResponseWriter) or one that came back.
func isAnswerType(t types.Type) bool {
	if t == nil {
		return false
	}
	elem := types.Unalias(t)
	if ptr, ok := elem.(*types.Pointer); ok {
		elem = types.Unalias(ptr.Elem())
	}
	if named, ok := elem.(*types.Named); ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "net/http" && named.Obj().Name() == "Response" {
		return true
	}
	for _, name := range []string{"Header", "Write", "WriteHeader"} {
		obj, _, _ := types.LookupFieldOrMethod(t, true, nil, name)
		if _, ok := obj.(*types.Func); !ok {
			return false
		}
	}
	return true
}

// isTextPkg reports whether a function is one of package strings or bytes, which
// have the same names for the same things.
func isTextPkg(fn *types.Func) bool {
	return fn != nil && fn.Pkg() != nil && (fn.Pkg().Path() == "strings" || fn.Pkg().Path() == "bytes")
}

func isBool(t types.Type) bool {
	basic, ok := types.Unalias(t).(*types.Basic)
	return ok && basic.Info()&types.IsBoolean != 0
}

// text is what a function of package strings makes of a read that found nothing.
// given are its arguments, and all is the value of the call without that.
func (s *gateScan) text(name string, given []gateValue, all gateValue) gateValue {
	out := s.unsure(all)
	if len(out.reads) == 0 || len(given) == 0 {
		return out
	}
	first := given[0]
	empty := len(first.reads) > 0 && first.when == isEmpty
	// A word that is only known at run time is taken to be there, as the key a
	// value is compared with is. "" is found everywhere.
	word := len(given) > 1 && given[1].when != isEmpty && len(given[1].reads) == 0
	switch name {
	case "TrimSpace", "Trim", "TrimLeft", "TrimRight", "TrimPrefix", "TrimSuffix", "TrimFunc", "TrimLeftFunc",
		"TrimRightFunc", "ToLower", "ToUpper", "ToTitle", "Title", "Clone", "Repeat", "ContainsAny", "ContainsRune", "ContainsFunc":
		if empty {
			out.when = isEmpty
		}
	case "HasPrefix", "HasSuffix", "Contains", "Cut", "CutPrefix", "CutSuffix", "Replace", "ReplaceAll":
		if empty && word {
			out.when = isEmpty
		}
	case "EqualFold", "Equal":
		if empty && word {
			out.when = isEmpty
		} else if len(given) == 2 {
			second := given[1]
			if len(second.reads) > 0 && second.when == isEmpty && len(first.reads) == 0 && first.when != isEmpty {
				out.when = isEmpty
			}
		}
	case "Split", "SplitN", "SplitAfter", "SplitAfterN":
		if empty && word {
			out.sized, out.size = true, 1
		}
	case "Fields", "FieldsFunc":
		if empty {
			out.sized = true
		}
	}
	return out
}

// predicate is what a function that answers yes or no says of a read that found
// nothing. A check is taken to say no, `valid(token)`, unless its own body says
// otherwise: `isBlank(token)`.
func (s *gateScan) predicate(given []gateValue, fn *types.Func, all gateValue) gateValue {
	out := s.derived(all)
	if fn == nil || len(out.reads) == 0 {
		return out
	}
	inner, body := s.bodyOf(given, fn)
	if inner != nil && len(body.List) == 1 {
		// One expression: it is read with the arguments of this call.
		if last, ok := body.List[0].(*ast.ReturnStmt); ok && len(last.Results) == 1 {
			switch {
			case len(inner.forced(last.Results[0], false)) > 0:
				out.when = isEmpty
				return out
			case len(inner.forced(last.Results[0], true)) > 0:
				out.when = isTrue
				return out
			}
		}
	}
	if s.mayAccept(given, fn) {
		return s.unsure(all)
	}
	return out
}

// filled marks a variable a call was given the address of: it holds what the
// call made of its other arguments.
func (s *gateScan) filled(target ast.Expr, call *ast.CallExpr) {
	out := gateValue{}
	for _, arg := range call.Args {
		if unary, ok := ast.Unparen(arg).(*ast.UnaryExpr); ok && unary.Op == token.AND {
			continue
		}
		out = s.together(out, s.eval(arg))
	}
	out = s.derived(out)
	out.mixed = out.mixed || len(out.reads) == 0 || out.request
	s.store(target, out, true)
}

func (s *gateScan) isConstString(expr ast.Expr) bool {
	value := s.info.Types[expr].Value
	return value != nil && value.Kind() == constant.String
}

// isContextArg reports whether an argument is only handed over as a
// context.Context: a call cannot read the request from that.
func (s *gateScan) isContextArg(call *ast.CallExpr, i int) bool {
	sig, ok := s.info.TypeOf(call.Fun).(*types.Signature)
	return ok && i < sig.Params().Len() && isContextType(sig.Params().At(i).Type())
}

func isContextType(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "context" && named.Obj().Name() == "Context"
}

func isZero(value constant.Value) bool {
	switch value.Kind() {
	case constant.String:
		return constant.StringVal(value) == ""
	case constant.Bool:
		return !constant.BoolVal(value)
	case constant.Int, constant.Float:
		return constant.Sign(value) == 0
	}
	return false
}

// forced lists the groups that, each on its own, make a condition come out as
// want when they find nothing.
func (s *gateScan) forced(cond ast.Expr, want bool) []readGroup {
	cond = ast.Unparen(cond)
	switch e := cond.(type) {
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			return s.forced(e.X, !want)
		}
	case *ast.BinaryExpr:
		switch e.Op {
		case token.LOR, token.LAND:
			x, y := s.forced(e.X, want), s.forced(e.Y, want)
			if (e.Op == token.LOR) == want {
				return joinGroups(x, y)
			}
			// Both sides have to come out so, which takes a group of each.
			var both []readGroup
			for _, a := range x {
				for _, b := range y {
					both = joinGroups(both, []readGroup{joinReads(a, b)})
				}
			}
			return both
		case token.EQL, token.NEQ:
			return s.forcedEqual(e.X, e.Y, (e.Op == token.EQL) == want)
		case token.LSS, token.LEQ, token.GTR, token.GEQ:
			return s.forcedOrder(e, want)
		}
		return nil
	}
	v := s.eval(cond)
	if len(v.reads) == 0 || v.mixed || v.joint {
		return nil
	}
	switch v.when {
	case isEmpty:
		if !want {
			return []readGroup{v.reads}
		}
	case isTrue:
		if want {
			return []readGroup{v.reads}
		}
	case judged:
		// `if !valid(token)`: a check that has to say yes. `if blocked(token)`
		// says nothing of a request without one.
		if !want {
			return []readGroup{v.reads}
		}
	}
	return nil
}

// forcedEqual is forced for `x == y`.
func (s *gateScan) forcedEqual(xe, ye ast.Expr, want bool) []readGroup {
	x, y := s.eval(xe), s.eval(ye)
	if len(x.reads) == 0 {
		x, y, xe, ye = y, x, ye, xe
	}
	if bound := s.info.Types[ye].Value; bound != nil {
		if group, ok := s.forcedLength(xe, token.EQL, bound, want); ok {
			return group
		}
	}
	if len(x.reads) == 0 || len(y.reads) > 0 || x.mixed || x.joint || y.mixed || y.request {
		return nil
	}
	same := false
	switch y.when {
	case isEmpty, isNil:
		switch x.when {
		case opaque:
			return nil
		case notNil, isTrue:
		case judged:
			// `user == nil`, `id == ""`: what a lookup gives for nothing. An
			// error is the other way around.
			same = !isErrorType(s.info.TypeOf(xe))
		default:
			same = true
		}
	default:
		if x.when == opaque && s.info.Types[ye].Value != nil {
			return nil // key+"guest" != "guest"
		}
		if isErrorType(s.info.TypeOf(xe)) {
			return nil // err == http.ErrNoCookie is what a read gives for nothing
		}
		// Another value: a key that is not there does not match it. For a bool
		// that is the constant true.
		if x.when == isTrue && s.info.Types[ye].Value != nil {
			same = true
		}
	}
	if same == want {
		return []readGroup{x.reads}
	}
	return nil
}

// forcedOrder is forced for a length or count compared with a constant:
// `len(parts) < 2`.
func (s *gateScan) forcedOrder(e *ast.BinaryExpr, want bool) []readGroup {
	x, op := e.X, e.Op
	if s.info.Types[e.X].Value != nil {
		x = e.Y
		op = map[token.Token]token.Token{token.LSS: token.GTR, token.LEQ: token.GEQ, token.GTR: token.LSS, token.GEQ: token.LEQ}[op]
	} else if s.info.Types[e.Y].Value == nil {
		return nil
	}
	bound := s.info.Types[e.Y].Value
	if x == e.Y {
		bound = s.info.Types[e.X].Value
	}
	group, _ := s.forcedLength(x, op, bound, want)
	return group
}

// forcedLength is forced for `len(x) op bound`. ok is false when the expression
// is not the length of a value that comes from a read.
func (s *gateScan) forcedLength(expr ast.Expr, op token.Token, bound constant.Value, want bool) (groups []readGroup, ok bool) {
	call, isCall := ast.Unparen(expr).(*ast.CallExpr)
	if !isCall || len(call.Args) != 1 || bound.Kind() != constant.Int {
		return nil, false
	}
	ident, isIdent := ast.Unparen(call.Fun).(*ast.Ident)
	if !isIdent || ident.Name != "len" {
		return nil, false
	}
	if _, isBuiltin := s.info.Uses[ident].(*types.Builtin); !isBuiltin {
		return nil, false
	}
	v := s.eval(call.Args[0])
	if len(v.reads) == 0 {
		return nil, false
	}
	if v.mixed || v.joint || v.when == opaque && !v.sized || v.when == notNil || v.when == isTrue {
		return nil, true
	}
	if constant.Compare(constant.MakeInt64(v.size), op, bound) == want {
		return []readGroup{v.reads}, true
	}
	return nil, true
}
