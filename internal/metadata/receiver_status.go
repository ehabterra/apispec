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

// A response built in a struct and sent at the end (issue #1297):
//
//	New(w).WithStatus(201).Write()   // Write: w.WriteHeader(b.status)
//
// The status is a field that the constructor sets, methods of the chain may
// replace, and the last method reads. This file follows that one value through
// one chain of calls, in the text of the functions that make them, and says for
// each call what the field holds there. Nothing is said where a branch, a loop
// or a value that is handed elsewhere leaves it open.
//
// It is a small stand-in: it reads source text, and knows the few forms listed
// here. It is to be replaced by reading each handler's data flow (the values
// its SSA form carries to the call that sends), which answers this for any
// form of code. Then this file, CallGraphEdge.Fields and the reader of it in
// internal/spec are deleted.

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"

	"golang.org/x/tools/go/types/typeutil"
)

// FieldFlow says what is known, at one call, of the fields that decide a status.
type FieldFlow struct {
	// Reads are the arguments of this call that are a field of the method's own
	// receiver, as it was when the method was entered: argument index to field.
	// The status pattern says which argument is the status, so the same fact
	// serves `w.WriteHeader(b.status)` and `c.Status(b.status)`.
	Reads map[int]string
	// Replaced are the arguments that are a field which the program assigns
	// after the value is built, so what a constructor gave it may not be what
	// is sent.
	Replaced map[int]bool
	// Values are the fields of this call's receiver and what they hold: a
	// constant, or a parameter of the calling function.
	Values map[string]*CallArgument
	// Inherits are the fields that hold here what they held when the calling
	// method was entered, the receiver being its own.
	Inherits []string
}

type fieldValue struct {
	constant string   // a status in the code
	param    ast.Expr // or a parameter of the function the value is read in
	inherit  bool     // or what the method was entered with
}

type methodDecl struct {
	decl *ast.FuncDecl
	info *types.Info
	pkg  string
	recv types.Object // nil for a function
	// reads are the fields of the receiver that may be sent as a status by the
	// method, itself or through another of its methods.
	reads map[string]bool
}

type fieldReader struct {
	funcs   map[*types.Func]*methodDecl
	parents map[*ast.FuncDecl]map[ast.Node]ast.Node
	// busy holds the calls being followed, reading the uses a variable is
	// being followed up to: a chain on a variable is both.
	busy    map[ast.Node]bool
	reading map[ast.Node]bool
}

// fieldSite names a call. The calls of a chain begin at one position, so the
// name of what is called is needed too.
type fieldSite struct {
	position int
	callee   string
}

func (m *Metadata) recordReceiverStatus(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info, fset *token.FileSet) {
	r := &fieldReader{funcs: map[*types.Func]*methodDecl{},
		parents: map[*ast.FuncDecl]map[ast.Node]ast.Node{}, busy: map[ast.Node]bool{}, reading: map[ast.Node]bool{}}
	var decls []*methodDecl
	for _, pkg := range slices.Sorted(maps.Keys(pkgs)) {
		for _, name := range slices.Sorted(maps.Keys(pkgs[pkg])) {
			m.Guard().Check()
			file := pkgs[pkg][name]
			info := fileToInfo[file]
			if info == nil {
				continue
			}
			for _, d := range file.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				fn, ok := info.Defs[fd.Name].(*types.Func)
				if !ok {
					continue
				}
				md := &methodDecl{decl: fd, info: info, pkg: pkg}
				if fd.Recv != nil && len(fd.Recv.List) == 1 && len(fd.Recv.List[0].Names) == 1 {
					md.recv = info.Defs[fd.Recv.List[0].Names[0]]
				}
				r.funcs[fn] = md
				decls = append(decls, md)
			}
		}
	}

	at := map[fieldSite]*FieldFlow{}
	// The links of a chain begin at one position, so two of them that call the
	// same name cannot be told apart, and nothing is said of either.
	owners, shared := map[fieldSite]*ast.CallExpr{}, map[fieldSite]bool{}
	claim := func(call *ast.CallExpr, name string) fieldSite {
		key := fieldSite{m.positionIndex(call.Pos(), fset), name}
		if owner := owners[key]; owner != nil && owner != call {
			shared[key] = true
		}
		owners[key] = call
		return key
	}
	flow := func(call *ast.CallExpr, name string) *FieldFlow {
		key := claim(call, name)
		if at[key] == nil {
			at[key] = &FieldFlow{}
		}
		return at[key]
	}
	// The int fields that are assigned anywhere.
	assigned := map[types.Object]bool{}
	for _, md := range decls {
		m.Guard().Check()
		ast.Inspect(md.decl.Body, func(n ast.Node) bool {
			var written []ast.Expr
			switch x := n.(type) {
			case *ast.AssignStmt:
				written = x.Lhs
			case *ast.IncDecStmt:
				written = []ast.Expr{x.X}
			case *ast.UnaryExpr:
				if x.Op == token.AND {
					written = []ast.Expr{x.X}
				}
			case *ast.RangeStmt:
				written = []ast.Expr{x.Key, x.Value}
			}
			for _, e := range written {
				if sel, ok := ast.Unparen(e).(*ast.SelectorExpr); ok {
					if s := md.info.Selections[sel]; s != nil && s.Kind() == types.FieldVal {
						assigned[s.Obj()] = true
					}
				}
			}
			return true
		})
	}
	// The methods that pass a field of their receiver on, and those that call
	// them.
	sends := false
	for _, md := range decls {
		if md.recv == nil {
			continue
		}
		m.Guard().Check()
		ast.Inspect(md.decl.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if name := calledName(call); name != "" && r.declOf(md.info, call) == nil {
				claim(call, name)
			}
			for i, sel := range r.fieldArgs(md, call) {
				field := sel.Sel.Name
				md.mark(field)
				if assigned[md.info.Selections[sel].Obj()] {
					f := flow(call, calledName(call))
					if f.Replaced == nil {
						f.Replaced = map[int]bool{}
					}
					f.Replaced[i] = true
					sends = true
				}
				// Only what the method has not changed itself by then.
				if v, ok := r.valueOfVariable(md, md.recv, field, call, nil); !ok || !v.inherit {
					continue
				}
				f := flow(call, calledName(call))
				if f.Reads == nil {
					f.Reads = map[int]string{}
				}
				f.Reads[i] = field
				sends = true
			}
			return true
		})
	}
	if !sends {
		return
	}
	for changed := true; changed; {
		changed = false
		for _, md := range decls {
			if md.recv == nil {
				continue
			}
			m.Guard().Check()
			ast.Inspect(md.decl.Body, func(n ast.Node) bool {
				call, callee, recv := r.methodCall(md.info, n)
				if call == nil || !usesObject(md.info, recv, md.recv) {
					return true
				}
				for field := range callee.reads {
					changed = md.mark(field) || changed
				}
				return true
			})
		}
	}

	for _, md := range decls {
		m.Guard().Check()
		ast.Inspect(md.decl.Body, func(n ast.Node) bool {
			call, callee, recv := r.methodCall(md.info, n)
			if call == nil {
				return true
			}
			if len(callee.reads) > 0 {
				claim(call, callee.decl.Name.Name)
			}
			for _, field := range slices.Sorted(maps.Keys(callee.reads)) {
				v, ok := r.valueOf(md, recv, field, call)
				if !ok {
					continue
				}
				f := flow(call, callee.decl.Name.Name)
				if v.inherit {
					f.Inherits = append(f.Inherits, field)
					continue
				}
				var arg *CallArgument
				if v.param != nil {
					arg = ExprToCallArgument(v.param, md.info, md.pkg, fset, m)
				} else {
					arg = NewCallArgument(m)
					arg.SetKind(KindLiteral)
					arg.SetValue(v.constant)
				}
				if f.Values == nil {
					f.Values = map[string]*CallArgument{}
				}
				f.Values[field] = arg
			}
			return true
		})
	}

	for i := range m.CallGraph {
		edge := &m.CallGraph[i]
		if key := (fieldSite{edge.Position, m.StringPool.GetString(edge.Callee.Name)}); !shared[key] {
			edge.Fields = at[key]
		}
	}
}

func (md *methodDecl) mark(field string) bool {
	if md.reads[field] {
		return false
	}
	if md.reads == nil {
		md.reads = map[string]bool{}
	}
	md.reads[field] = true
	return true
}

// fieldArgs are the arguments of a call to code outside the program (the
// standard library, a framework) that are an int field of the receiver: where a
// kept status is sent.
func (r *fieldReader) fieldArgs(md *methodDecl, call *ast.CallExpr) map[int]*ast.SelectorExpr {
	if r.declOf(md.info, call) != nil || calledName(call) == "" {
		return nil
	}
	var out map[int]*ast.SelectorExpr
	for i, arg := range call.Args {
		sel, ok := ast.Unparen(arg).(*ast.SelectorExpr)
		if !ok || !usesObject(md.info, sel.X, md.recv) {
			continue
		}
		s := md.info.Selections[sel]
		if s == nil || s.Kind() != types.FieldVal || len(s.Index()) != 1 || !types.Identical(s.Type(), types.Typ[types.Int]) {
			continue
		}
		if out == nil {
			out = map[int]*ast.SelectorExpr{}
		}
		out[i] = sel
	}
	return out
}

// calledName is the name a call is made by.
func calledName(call *ast.CallExpr) string {
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		return fun.Sel.Name
	}
	return ""
}

// methodCall is a call of a method that is declared in the program.
func (r *fieldReader) methodCall(info *types.Info, n ast.Node) (*ast.CallExpr, *methodDecl, ast.Expr) {
	call, ok := n.(*ast.CallExpr)
	if !ok {
		return nil, nil, nil
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil, nil, nil
	}
	md := r.declOf(info, call)
	// A method promoted from an embedded struct reads that struct's fields, not
	// the ones of the value it is called on.
	picked := info.Selections[sel]
	if md == nil || md.recv == nil || picked == nil || picked.Kind() != types.MethodVal || len(picked.Index()) != 1 {
		return nil, nil, nil
	}
	return call, md, sel.X
}

func (r *fieldReader) declOf(info *types.Info, call *ast.CallExpr) *methodDecl {
	fn := typeutil.StaticCallee(info, call)
	if fn == nil {
		return nil
	}
	return r.funcs[fn.Origin()]
}

// valueOf is what the field of the value of expr holds when use is reached, in
// the body of md.
func (r *fieldReader) valueOf(md *methodDecl, expr ast.Expr, field string, use ast.Node) (fieldValue, bool) {
	switch x := ast.Unparen(expr).(type) {
	case *ast.CallExpr:
		return r.valueOfCall(md, x, field)
	case *ast.UnaryExpr, *ast.CompositeLit:
		return r.valueOfLiteral(md, md, expr, field, nil)
	case *ast.Ident:
		if obj := md.info.Uses[x]; obj != nil {
			return r.valueOfVariable(md, obj, field, use, x)
		}
	}
	return fieldValue{}, false
}

// valueOfCall is the field of what a call returns: a constructor's literal, or
// the receiver of a method that returns it, as it was or as the method set it.
func (r *fieldReader) valueOfCall(md *methodDecl, call *ast.CallExpr, field string) (fieldValue, bool) {
	callee := r.declOf(md.info, call)
	if callee == nil || r.busy[call] {
		return fieldValue{}, false
	}
	r.busy[call] = true
	defer delete(r.busy, call)

	stmts := callee.decl.Body.List
	if callee.recv == nil {
		if len(stmts) != 1 {
			return fieldValue{}, false
		}
		ret, ok := stmts[0].(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			return fieldValue{}, false
		}
		return r.valueOfLiteral(md, callee, ret.Results[0], field, call)
	}

	_, _, recv := r.methodCall(md.info, call)
	if recv == nil || !returnsReceiver(callee) {
		return fieldValue{}, false
	}
	set, ok := r.setBy(callee, field)
	switch {
	case !ok:
		return fieldValue{}, false
	case set == nil:
		return r.valueOf(md, recv, field, call)
	}
	return r.scalar(md, callee, set, call)
}

// valueOfLiteral reads the field of `&T{…}` in the function in, whose
// parameters are the arguments of call.
func (r *fieldReader) valueOfLiteral(md, in *methodDecl, expr ast.Expr, field string, call *ast.CallExpr) (fieldValue, bool) {
	expr = ast.Unparen(expr)
	if u, ok := expr.(*ast.UnaryExpr); ok && u.Op == token.AND {
		expr = u.X
	}
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return fieldValue{}, false
	}
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok && key.Name == field {
				return r.scalar(md, in, kv.Value, call)
			}
		}
	}
	return fieldValue{}, false
}

// scalar is a status written in the function in: a constant, or a parameter,
// which is the argument of call in md when there is one.
func (r *fieldReader) scalar(md, in *methodDecl, expr ast.Expr, call *ast.CallExpr) (fieldValue, bool) {
	if tv := in.info.Types[expr]; tv.Value != nil && tv.Value.Kind() == constant.Int {
		n, ok := constant.Int64Val(tv.Value)
		return fieldValue{constant: strconv.FormatInt(n, 10)}, ok && n >= 100 && n <= 599
	}
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return fieldValue{}, false
	}
	obj := in.info.Uses[id]
	i := paramIndex(in, obj)
	if i < 0 || written(in.info, in.decl.Body, obj) {
		return fieldValue{}, false
	}
	if call == nil {
		return fieldValue{param: id}, true
	}
	if i >= len(call.Args) || call.Ellipsis.IsValid() {
		return fieldValue{}, false
	}
	return r.scalar(md, md, call.Args[i], nil)
}

// setBy is what a method writes to the field of its receiver: nil for nothing,
// and not ok when it cannot be told.
func (r *fieldReader) setBy(md *methodDecl, field string) (set ast.Expr, ok bool) {
	ok = true
	var direct []ast.Expr
	leftBefore := false
	for _, stmt := range md.decl.Body.List {
		if a, is := stmt.(*ast.AssignStmt); is && a.Tok == token.ASSIGN && len(a.Lhs) == 1 && len(a.Rhs) == 1 &&
			isField(md.info, a.Lhs[0], md.recv, field) {
			direct = append(direct, a.Lhs[0])
			set = a.Rhs[0]
			// After an early return the write is not sure to run.
			ok = ok && !leftBefore
		}
		leftBefore = leftBefore || mayLeave(stmt)
	}
	parents := r.parentsOf(md.decl)
	ast.Inspect(md.decl.Body, func(n ast.Node) bool {
		id, is := n.(*ast.Ident)
		if !is || md.recv == nil || md.info.Uses[id] != md.recv {
			return true
		}
		switch p := parents[id].(type) {
		case *ast.SelectorExpr:
			if call, is := parents[p].(*ast.CallExpr); is && call.Fun == p {
				leaves, same := r.chain(md, call, field)
				top := chainTop(parents, call)
				_, statement := parents[top].(*ast.ExprStmt)
				_, returned := parents[top].(*ast.ReturnStmt)
				// A chain that ends in the receiver and is kept is another
				// name for it.
				if !leaves || same && !statement && !returned {
					ok = false
				}
			} else if methodValue(md.info, p) {
				ok = false
			}
			if p.Sel.Name == field && writtenTo(parents, p) && !slices.Contains(direct, ast.Expr(p)) {
				ok = false
			}
		case *ast.ReturnStmt:
		default:
			ok = false // handed elsewhere
		}
		return true
	})
	return set, ok && len(direct) <= 1
}

// leaves reports whether a method leaves the field of its receiver as it is.
func (r *fieldReader) leaves(md *methodDecl, field string) bool {
	if !pointerReceiver(md) || r.busy[md.decl] {
		return true
	}
	r.busy[md.decl] = true
	defer delete(r.busy, md.decl)
	set, ok := r.setBy(md, field)
	return ok && set == nil
}

// chain follows the calls chained on a variable from its first one. leaves is
// that none of them changes the field of the variable; same, that the chain ends
// in the variable itself.
func (r *fieldReader) chain(md *methodDecl, call *ast.CallExpr, field string) (leaves, same bool) {
	parents := r.parentsOf(md.decl)
	leaves = true
	for link := call; ; {
		_, callee, _ := r.methodCall(md.info, link)
		// A value receiver works on a copy.
		if callee == nil || !pointerReceiver(callee) {
			return leaves, false
		}
		leaves = leaves && r.leaves(callee, field)
		returns := returnsReceiver(callee)
		sel, is := parents[link].(*ast.SelectorExpr)
		if !is {
			return leaves, returns
		}
		next, is := parents[sel].(*ast.CallExpr)
		if !is || next.Fun != sel {
			return leaves, returns
		}
		if !returns {
			// What came back may still be the variable.
			_, after, _ := r.methodCall(md.info, next)
			unrelated := after == nil || !types.Identical(after.recv.Type(), callee.recv.Type())
			return leaves && unrelated, false
		}
		link = next
	}
}

// varWrite is the last write of a variable that is sure to have run before a use.
type varWrite struct {
	at    ast.Node
	value ast.Expr // what the variable is given
	field ast.Expr // or what its field is set to
}

// valueOfVariable follows the writes of a variable up to use. Each must be a
// statement of a block that use is in, and the variable must go nowhere else
// before: every other way it appears ahead of use, or inside it, must be one
// that is understood here, or nothing is said. self is the mention of the
// variable that is being asked about; it is not one of those ways.
func (r *fieldReader) valueOfVariable(md *methodDecl, obj types.Object, field string, use ast.Node, self ast.Expr) (fieldValue, bool) {
	if v, ok := obj.(*types.Var); !ok || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() || r.reading[use] {
		return fieldValue{}, false
	}
	r.reading[use] = true
	defer delete(r.reading, use)
	parents := r.parentsOf(md.decl)
	// The whole chain is evaluated with use, its arguments before it runs.
	whole := use
	if call, is := use.(*ast.CallExpr); is {
		whole = chainTop(parents, call)
	}

	// The blocks and loops around use.
	around := map[ast.Node]bool{}
	var loops []ast.Node
	var lit *ast.FuncLit
	body := md.decl.Body // of the function use is directly in
	inner := false
	for n := use; n != nil; n = parents[n] {
		around[n] = true
		switch x := n.(type) {
		case *ast.ForStmt:
			// A variable the loop body declares is new in every round.
			if !encloses(x.Body, declaredAt(obj)) {
				loops = append(loops, x)
			}
		case *ast.RangeStmt:
			if !encloses(x.Body, declaredAt(obj)) {
				loops = append(loops, x)
			}
		case *ast.DeferStmt, *ast.GoStmt:
			return fieldValue{}, false // runs later than it is written
		case *ast.FuncLit:
			if !inner {
				body, inner = x.Body, true
			}
			// A captured variable holds what it holds when the literal is
			// run, which the text does not say.
			if obj.Pos() < x.Pos() || obj.Pos() >= x.End() {
				return fieldValue{}, false
			}
			if lit == nil && declares(md.info, x, obj) {
				lit = x
			}
		}
	}
	if jumps(body) {
		return fieldValue{}, false
	}

	// What it holds before any write in sight.
	var value fieldValue
	known := false
	switch {
	case obj == md.recv:
		value, known = fieldValue{inherit: true}, true
	case lit != nil:
		value, known = r.handedTo(md, lit, field)
	}

	ok := true
	var last varWrite // in source order
	inLoop := func(n ast.Node) bool {
		return slices.ContainsFunc(loops, func(l ast.Node) bool { return encloses(l, n) })
	}
	// unsure gives up on a use of the variable that cannot be followed, unless
	// it comes after.
	unsure := func(n ast.Node) {
		ok = ok && n.Pos() > whole.End() && !inLoop(n)
	}
	note := func(w varWrite) {
		// The other branch of a loop ran in an earlier round.
		if otherBranch(parents, w.at, use) && !inLoop(w.at) {
			return
		}
		stmt, is := w.at.(ast.Stmt)
		if w.at.Pos() > use.Pos() || encloses(w.at, use) || !is || !around[parents[stmt]] {
			unsure(w.at)
			return
		}
		last, known = w, true
	}
	ast.Inspect(md.decl.Body, func(n ast.Node) bool {
		id, is := n.(*ast.Ident)
		if !is || md.info.Uses[id] != obj && md.info.Defs[id] != obj || ast.Expr(id) == self {
			return true
		}
		switch p := parents[id].(type) {
		case *ast.AssignStmt:
			i := slices.Index(p.Lhs, ast.Expr(id))
			switch {
			case i < 0 || len(p.Lhs) != len(p.Rhs):
				unsure(id)
			case !encloses(p.Rhs[i], use):
				note(varWrite{at: p, value: p.Rhs[i]})
			}
		case *ast.ValueSpec:
			i := slices.Index(p.Names, id)
			if decl, is := parents[parents[p]].(*ast.DeclStmt); is && i >= 0 && len(p.Names) == len(p.Values) {
				note(varWrite{at: decl, value: p.Values[i]})
			} else {
				unsure(id)
			}
		case *ast.Field: // where a func literal declares it
		case *ast.SelectorExpr:
			if call, is := parents[p].(*ast.CallExpr); is && call.Fun == p {
				leaves, same := r.chain(md, call, field)
				top := chainTop(parents, call)
				switch s := parents[top].(type) {
				case *ast.ExprStmt:
					if !leaves {
						note(varWrite{at: s, value: top})
					}
				case *ast.AssignStmt:
					// `b = b.WithStatus(…)` is noted at its left side.
					i := slices.Index(s.Rhs, top)
					switch {
					case i >= 0 && len(s.Lhs) == len(s.Rhs) && usesObject(md.info, s.Lhs[i], obj):
					case same:
						unsure(id) // another name for the variable
					case !leaves:
						note(varWrite{at: s, value: top})
					}
				default:
					if !leaves || same {
						unsure(id)
					}
				}
				return true
			} else if methodValue(md.info, p) {
				unsure(id) // bound to be called later
				return true
			}
			if p.Sel.Name == field && writtenTo(parents, p) {
				a, is := parents[p].(*ast.AssignStmt)
				if is && a.Tok == token.ASSIGN && len(a.Lhs) == 1 && len(a.Rhs) == 1 {
					note(varWrite{at: a, field: a.Rhs[0]})
				} else {
					unsure(id)
				}
			}
		default:
			unsure(id) // handed elsewhere
		}
		return true
	})
	switch {
	case !ok || !known:
		return fieldValue{}, false
	case last.field != nil:
		return r.scalar(md, md, last.field, nil)
	case last.value != nil:
		return r.valueOf(md, last.value, field, last.at)
	}
	return value, true
}

// otherBranch reports whether a and b are in two branches of one if or switch,
// so that a run that comes to b has not run a.
func otherBranch(parents map[ast.Node]ast.Node, a, b ast.Node) bool {
	for n := a; n != nil; n = parents[n] {
		switch p := parents[n].(type) {
		case *ast.IfStmt:
			if p.Else != nil && (n == p.Body && encloses(p.Else, b) || n == p.Else && encloses(p.Body, b)) {
				return true
			}
		case *ast.BlockStmt:
			clause, ok := n.(*ast.CaseClause)
			if ok && !encloses(clause, b) && encloses(p, b) && !slices.ContainsFunc(p.List, func(c ast.Stmt) bool { return fallsThrough(c.(*ast.CaseClause).Body) }) {
				return true
			}
		}
	}
	return false
}

// chainTop is the last call of the chain that call is a link of.
func chainTop(parents map[ast.Node]ast.Node, call *ast.CallExpr) ast.Expr {
	top := ast.Expr(call)
	for {
		next, is := parents[top].(*ast.SelectorExpr)
		if !is {
			return top
		}
		outer, is := parents[next].(*ast.CallExpr)
		if !is || outer.Fun != next {
			return top
		}
		top = outer
	}
}

// handedTo is the field of the parameter of a func literal that is given to a
// method of the chain, which calls it with its own receiver:
//
//	New(w).Cached(tag, func(b *Builder) { b.Write() })
func (r *fieldReader) handedTo(md *methodDecl, lit *ast.FuncLit, field string) (fieldValue, bool) {
	call, ok := r.parentsOf(md.decl)[lit].(*ast.CallExpr)
	if !ok {
		return fieldValue{}, false
	}
	_, callee, recv := r.methodCall(md.info, call)
	i := slices.Index(call.Args, ast.Expr(lit))
	if callee == nil || i < 0 || lit.Type.Params.NumFields() != 1 {
		return fieldValue{}, false
	}
	fn := paramObject(callee, i)
	calls, inherits := 0, true
	parents := r.parentsOf(callee.decl)
	ast.Inspect(callee.decl.Body, func(n ast.Node) bool {
		if id, is := n.(*ast.Ident); is && fn != nil && callee.info.Uses[id] == fn {
			if c, is := parents[id].(*ast.CallExpr); !is || c.Fun != ast.Expr(id) {
				inherits = false // kept, to be called some other time
			}
		}
		c, is := n.(*ast.CallExpr)
		if !is || !usesObject(callee.info, c.Fun, fn) {
			return true
		}
		calls++
		if len(c.Args) != 1 || !usesObject(callee.info, c.Args[0], callee.recv) {
			inherits = false
			return true
		}
		v, ok := r.valueOfVariable(callee, callee.recv, field, c, c.Args[0])
		inherits = inherits && ok && v.inherit
		return true
	})
	if calls == 0 || !inherits {
		return fieldValue{}, false
	}
	return r.valueOf(md, recv, field, call)
}

func (r *fieldReader) parentsOf(fd *ast.FuncDecl) map[ast.Node]ast.Node {
	if p := r.parents[fd]; p != nil {
		return p
	}
	p := map[ast.Node]ast.Node{}
	var stack []ast.Node
	ast.Inspect(fd, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) > 0 {
			p[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		return true
	})
	r.parents[fd] = p
	return p
}

func pointerReceiver(md *methodDecl) bool {
	if md.recv == nil {
		return false
	}
	_, ok := md.recv.Type().Underlying().(*types.Pointer)
	return ok
}

// methodValue reports whether sel takes a method as a value.
func methodValue(info *types.Info, sel *ast.SelectorExpr) bool {
	s := info.Selections[sel]
	return s != nil && s.Kind() == types.MethodVal
}

// mayLeave reports whether stmt holds a return or a jump, so that what follows
// it is not sure to run.
func mayLeave(stmt ast.Stmt) (found bool) {
	ast.Inspect(stmt, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt, *ast.BranchStmt:
			found = true
		}
		return true
	})
	return found
}

// jumps reports whether body has a goto, after which the text no longer says
// what ran before what.
func jumps(body *ast.BlockStmt) (found bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		b, ok := n.(*ast.BranchStmt)
		found = found || ok && b.Tok == token.GOTO
		return true
	})
	return found
}

func returnsReceiver(md *methodDecl) bool {
	returns, own := 0, true
	ast.Inspect(md.decl.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			returns++
			own = own && len(x.Results) == 1 && usesObject(md.info, x.Results[0], md.recv)
		}
		return true
	})
	return returns > 0 && own
}

func usesObject(info *types.Info, e ast.Expr, obj types.Object) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && obj != nil && info.Uses[id] == obj
}

func isField(info *types.Info, e ast.Expr, recv types.Object, field string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == field && usesObject(info, sel.X, recv)
}

// writtenTo reports whether e is assigned, stepped, ranged into, or has its
// address taken, in parentheses or not. Go changes an int variable in no other
// way.
func writtenTo(parents map[ast.Node]ast.Node, e ast.Expr) bool {
	for {
		paren, ok := parents[e].(*ast.ParenExpr)
		if !ok {
			break
		}
		e = paren
	}
	switch p := parents[e].(type) {
	case *ast.RangeStmt:
		return p.Key == e || p.Value == e
	case *ast.AssignStmt:
		return slices.Contains(p.Lhs, e)
	case *ast.IncDecStmt:
		return true
	case *ast.UnaryExpr:
		return p.Op == token.AND
	}
	return false
}

// written reports whether the variable is given another value in body.
func written(info *types.Info, body *ast.BlockStmt, obj types.Object) (found bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				found = found || usesObject(info, l, obj)
			}
		case *ast.IncDecStmt:
			found = found || usesObject(info, x.X, obj)
		case *ast.UnaryExpr:
			found = found || x.Op == token.AND && usesObject(info, x.X, obj)
		case *ast.RangeStmt:
			found = found || usesObject(info, x.Key, obj) || usesObject(info, x.Value, obj)
		}
		return true
	})
	return found
}

func encloses(outer, inner ast.Node) bool {
	return outer.Pos() <= inner.Pos() && inner.End() <= outer.End()
}

func paramObject(md *methodDecl, i int) types.Object {
	n := 0
	for _, field := range md.decl.Type.Params.List {
		for _, name := range field.Names {
			if n == i {
				return md.info.Defs[name]
			}
			n++
		}
	}
	return nil
}

func paramIndex(md *methodDecl, obj types.Object) int {
	for i := range md.decl.Type.Params.NumFields() {
		if obj != nil && paramObject(md, i) == obj {
			return i
		}
	}
	return -1
}

// declaredAt is the point a variable is declared at, as a node.
func declaredAt(obj types.Object) ast.Node {
	return &ast.Ident{NamePos: obj.Pos()}
}

func declares(info *types.Info, lit *ast.FuncLit, obj types.Object) bool {
	for _, field := range lit.Type.Params.List {
		if slices.ContainsFunc(field.Names, func(name *ast.Ident) bool { return info.Defs[name] == obj }) {
			return true
		}
	}
	return false
}
