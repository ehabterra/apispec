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

// ValueUse says where the value of a local variable ends up.
type ValueUse struct {
	// Calls are the calls of other modules' functions the value is an argument
	// of (FuncUseSite): directly, or through variables, fields, parameters,
	// results and the calls wrapped around it.
	Calls []string
	// Shared are the ones it only reaches through a struct field that holds other
	// values too. Which struct a field is read from is not followed, so the
	// argument there may be another struct's value.
	Shared []string
	// Lost is set when the value also goes where it cannot be followed: into a
	// slice, a map, a pointer, or a function that is not known.
	Lost bool
}

// ValueUseAt returns where the variable that is the argument at position goes.
// It is known only of a variable that holds one new value, made by a call that
// is given no other (`m := chi.NewRouter()`), and is handed to a function of the
// program.
func (m *Metadata) ValueUseAt(position string) (ValueUse, bool) {
	use, ok := m.valueUses[position]
	return use, ok
}

// flowNode is a place that holds a value: a variable, a struct field, or a
// result of a function.
type flowNode struct {
	to    []flowEdge // the places its value is copied to
	from  []*flowNode
	calls []string // calls of other modules it is an argument of
	lost  bool     // its value goes where it cannot be followed
	// derived marks a place that may hold something else than what from says: a
	// group made on another router, an element, a value of an unknown call.
	derived bool
	// param marks a parameter: without a known call it holds anything.
	param bool

	// The rest is known of a struct field: how often it is given a new value, and
	// the functions that write it.
	field   bool
	made    int
	writers []*types.Func
}

// flowEdge is a copy of a value to another place. partial marks one of something
// a method of the value returns, such as a group made on a router.
type flowEdge struct {
	node    *flowNode
	partial bool
	shared  bool // see ValueUse.Shared; set while the value is followed
}

// resultKey is result i of a function, or of every interface method called name
// when fn is nil.
type resultKey struct {
	fn   *types.Func
	name string
	i    int
}

// flowEntry is an argument ValueUseAt may be asked about.
type flowEntry struct {
	pos  token.Pos
	node *flowNode
}

// useGraph builds the graph of the places a program's values are copied to.
type useGraph struct {
	m     *Metadata
	fset  *token.FileSet
	own   map[string]bool // the packages of the program
	nodes map[any]*flowNode
	// entries are the arguments to answer for, in source order.
	entries []flowEntry
	// calls counts the calls of the program's functions.
	calls map[*types.Func]int

	info  *types.Info // of the file being read
	stack []ast.Node
}

// recordValueUses fills valueUses.
func (m *Metadata) recordValueUses(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info, fset *token.FileSet) {
	f := &useGraph{m: m, fset: fset, own: map[string]bool{}, nodes: map[any]*flowNode{}, calls: map[*types.Func]int{}}
	for _, files := range pkgs {
		for _, file := range files {
			m.Guard().Check()
			if pkg := filePackage(file, fileToInfo[file]); pkg != nil {
				f.own[pkg.Path()] = true
			}
		}
	}
	for _, files := range pkgs {
		for _, file := range files {
			m.Guard().Check()
			if f.info = fileToInfo[file]; f.info == nil {
				continue
			}
			f.stack = f.stack[:0]
			ast.Inspect(file, func(n ast.Node) bool {
				if n == nil {
					f.stack = f.stack[:len(f.stack)-1]
					return true
				}
				f.read(n)
				f.stack = append(f.stack, n)
				return true
			})
		}
	}
	m.valueUses = map[string]ValueUse{}
	for _, e := range f.entries {
		m.Guard().Check()
		if !e.node.isNew() {
			continue
		}
		m.valueUses[formatPosition(fset.Position(e.pos))] = f.use(e.node)
	}
}

// filePackage is the package a file declares something in, or nil.
func filePackage(file *ast.File, info *types.Info) *types.Package {
	if info == nil {
		return nil
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if obj := info.Defs[d.Name]; obj != nil {
				return obj.Pkg()
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				var id *ast.Ident
				switch s := spec.(type) {
				case *ast.TypeSpec:
					id = s.Name
				case *ast.ValueSpec:
					id = s.Names[0]
				}
				if id != nil && info.Defs[id] != nil {
					return info.Defs[id].Pkg()
				}
			}
		}
	}
	return nil
}

// isNew reports whether n can only hold a value that was made for it.
func (n *flowNode) isNew() bool {
	seen := map[*flowNode]bool{n: true}
	for todo := []*flowNode{n}; len(todo) > 0; todo = todo[1:] {
		if todo[0].derived || todo[0].param && len(todo[0].from) == 0 {
			return false
		}
		for _, p := range todo[0].from {
			if !seen[p] {
				seen[p] = true
				todo = append(todo, p)
			}
		}
	}
	return true
}

// use follows the value of n. Losing sight of a part of it does not lose it.
func (f *useGraph) use(n *flowNode) ValueUse {
	var use ValueUse
	seen := map[flowEdge]bool{{node: n}: true}
	for todo := []flowEdge{{node: n}}; len(todo) > 0; todo = todo[1:] {
		at := todo[0]
		use.Lost = use.Lost || at.node.lost && !at.partial
		if at.shared {
			use.Shared = append(use.Shared, at.node.calls...)
		} else {
			use.Calls = append(use.Calls, at.node.calls...)
		}
		for _, next := range at.node.to {
			next.partial = next.partial || at.partial
			next.shared = at.shared || next.node.field && f.holdsOthers(next.node)
			if !seen[next] {
				seen[next] = true
				todo = append(todo, next)
			}
		}
	}
	for _, calls := range []*[]string{&use.Calls, &use.Shared} {
		slices.Sort(*calls)
		*calls = slices.Compact(*calls)
	}
	return use
}

// holdsOthers reports whether a struct field is given more than one value: by
// several writes, by one write of a parameter with several arguments, or by a
// function that is called more than once.
func (f *useGraph) holdsOthers(field *flowNode) bool {
	if slices.ContainsFunc(field.writers, func(fn *types.Func) bool { return f.calls[fn] > 1 }) {
		return true
	}
	seen := map[*flowNode]bool{field: true}
	for todo := []*flowNode{field}; len(todo) > 0; todo = todo[1:] {
		at := todo[0]
		if at.derived || at.made+len(at.from) > 1 {
			return true
		}
		for _, p := range at.from {
			if !seen[p] {
				seen[p] = true
				todo = append(todo, p)
			}
		}
	}
	return false
}

// node returns the node of a variable, a field or a result.
func (f *useGraph) node(key any) *flowNode {
	n := f.nodes[key]
	if n == nil {
		v, isVar := key.(*types.Var)
		n = &flowNode{field: isVar && v.IsField()}
		f.nodes[key] = n
	}
	return n
}

func copyTo(from, to *flowNode) { copyPart(from, to, false) }

func copyPart(from, to *flowNode, partial bool) {
	from.to = append(from.to, flowEdge{node: to, partial: partial})
	to.from = append(to.from, from)
}

// read records what one syntax node says; f.stack holds the nodes around it.
func (f *useGraph) read(n ast.Node) {
	switch n := n.(type) {
	case *ast.Ident:
		switch obj := f.info.Uses[n].(type) {
		case *types.Var:
			if !obj.IsField() && f.owned(obj) && carries(obj.Type()) {
				f.follow(f.node(obj), n, 0)
			}
		case *types.Func:
			f.usedAsValue(obj, n)
		}
	case *ast.SelectorExpr:
		if sel := f.info.Selections[n]; sel != nil && sel.Kind() == types.FieldVal && f.owned(sel.Obj()) && carries(sel.Type()) {
			field := f.node(sel.Obj().(*types.Var).Origin())
			// An embedded field is also read through the struct around it.
			field.lost = field.lost || sel.Obj().(*types.Var).Embedded()
			f.follow(field, n, 0)
		}
	case *ast.CallExpr:
		fn := f.callee(n)
		if fn == nil || !f.owned(fn) {
			return
		}
		f.calls[fn]++
		for i, arg := range n.Args {
			if !f.copiesOrMakes(arg) {
				f.toParam(func(to *flowNode) { to.derived = true }, &flowNode{}, i, fn.Signature())
			}
		}
		results := fn.Signature().Results()
		for i := range results.Len() {
			if carries(results.At(i).Type()) {
				key := resultKey{fn: fn, i: i}
				if isInterfaceMethod(fn) {
					key = resultKey{name: fn.Name(), i: i}
				}
				f.follow(f.node(key), n, i)
			}
		}
	case *ast.FuncDecl:
		f.declared(n)
	case *ast.FuncLit:
		if sig, ok := f.info.TypeOf(n).(*types.Signature); ok {
			for i := range sig.Params().Len() {
				f.node(sig.Params().At(i)).derived = true
			}
		}
	case *ast.ReturnStmt:
		for i, e := range n.Results {
			if f.copiesOrMakes(e) {
				continue
			}
			f.returned(func(to *flowNode) { to.derived = true }, &flowNode{}, i, len(n.Results), -1, len(f.stack)-1)
		}
	case *ast.CompositeLit:
		for i, e := range n.Elts {
			var key ast.Expr
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				key, e, i = kv.Key, kv.Value, -1
			}
			f.stored(func(to *flowNode) { f.given(to, e) }, &flowNode{}, n, key, i)
		}
	case *ast.AssignStmt:
		for i, lhs := range n.Lhs {
			f.written(lhs, valueFor(i, len(n.Lhs), n.Rhs))
		}
	case *ast.ValueSpec:
		for i, name := range n.Names {
			if len(n.Values) > 0 {
				f.written(name, valueFor(i, len(n.Names), n.Values))
			} else {
				f.written(name, name)
			}
		}
	case *ast.RangeStmt:
		f.written(n.Key, nil)
		f.written(n.Value, nil)
	}
}

// declared links a function's named results, and a method's results to those of
// the interface methods that may run it.
func (f *useGraph) declared(decl *ast.FuncDecl) {
	fn, ok := f.info.Defs[decl.Name].(*types.Func)
	if !ok {
		return
	}
	sig := fn.Signature()
	for i := range sig.Params().Len() {
		p := f.node(sig.Params().At(i))
		// An interface method may hand a method anything.
		p.param, p.derived = true, p.derived || sig.Recv() != nil
	}
	if sig.Recv() != nil {
		f.node(sig.Recv()).derived = true
	}
	results := sig.Results()
	for i := range results.Len() {
		v := results.At(i)
		if !carries(v.Type()) {
			continue
		}
		result := f.node(resultKey{fn: fn, i: i})
		if v.Name() != "" && v.Name() != "_" {
			copyTo(f.node(v), result)
		}
		if sig.Recv() != nil {
			copyTo(result, f.node(resultKey{name: fn.Name(), i: i}))
		}
	}
}

// usedAsValue notes a function that is named without being called: its calls,
// and so the places its results go to and its arguments come from, are not known.
func (f *useGraph) usedAsValue(fn *types.Func, id *ast.Ident) {
	fn = fn.Origin()
	if !f.owned(fn) || isInterfaceMethod(fn) {
		return
	}
	var expr ast.Expr = id
	for i := len(f.stack) - 1; i >= 0; i-- {
		switch p := f.stack[i].(type) {
		case *ast.SelectorExpr:
			expr = p
			continue
		case *ast.ParenExpr:
			expr = p
			continue
		case *ast.IndexExpr:
			if p.X == expr {
				expr = p
				continue
			}
		case *ast.IndexListExpr:
			if p.X == expr {
				expr = p
				continue
			}
		case *ast.CallExpr:
			if p.Fun == expr {
				return
			}
		}
		break
	}
	for i := range fn.Signature().Results().Len() {
		f.node(resultKey{fn: fn, i: i}).lost = true
	}
	for i := range fn.Signature().Params().Len() {
		f.node(fn.Signature().Params().At(i)).derived = true
	}
}

// written notes a variable or field that is given something else than a value
// copied from a place in the graph or made by a call that is given no other.
func (f *useGraph) written(lhs, value ast.Expr) {
	if lhs == nil {
		return
	}
	var to *flowNode
	switch l := ast.Unparen(lhs).(type) {
	case *ast.Ident:
		v, ok := f.info.ObjectOf(l).(*types.Var)
		if !ok || !carries(v.Type()) {
			return
		}
		to = f.node(v)
	case *ast.SelectorExpr:
		v := f.field(l)
		if v == nil {
			return
		}
		to = f.node(v)
	default:
		return
	}
	f.given(to, value)
}

// given notes what an expression, or an unknown value when it is nil, gives a
// variable or a field besides the copies follow links.
func (f *useGraph) given(to *flowNode, value ast.Expr) {
	if value == nil || !f.copiesOrMakes(value) {
		to.derived = true
		return
	}
	if !to.field {
		return
	}
	switch e := ast.Unparen(value).(type) {
	case *ast.CompositeLit, *ast.UnaryExpr:
		to.made++
	case *ast.CallExpr:
		if fn := f.callee(e); fn == nil || !f.owned(fn) {
			to.made++
		}
	}
	for _, n := range f.stack {
		if decl, ok := n.(*ast.FuncDecl); ok {
			if fn, ok := f.info.Defs[decl.Name].(*types.Func); ok {
				to.writers = append(to.writers, fn)
			}
		}
	}
}

// copiesOrMakes reports whether an expression is a place of the graph, which
// follow links, or a new value.
func (f *useGraph) copiesOrMakes(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return !f.foreignVar(e) // a variable or nil
	case *ast.SelectorExpr:
		return f.field(e) != nil || f.info.Selections[e] == nil && !f.foreignVar(e.Sel)
	case *ast.CompositeLit:
		return true
	case *ast.UnaryExpr:
		_, lit := ast.Unparen(e.X).(*ast.CompositeLit)
		return e.Op == token.AND && lit
	case *ast.CallExpr:
		if tv := f.info.Types[e.Fun]; tv.IsType() {
			return len(e.Args) == 1 && f.copiesOrMakes(e.Args[0])
		}
		fn := f.callee(e)
		return fn != nil // follow marks what another module derives from an argument
	}
	return false
}

// foreignVar reports whether id is a variable of another module
// (`http.DefaultServeMux`), whose uses there and elsewhere are not followed.
func (f *useGraph) foreignVar(id *ast.Ident) bool {
	v, ok := f.info.Uses[id].(*types.Var)
	return ok && !f.owned(v)
}

// follow records where the value that expr reads out of from goes. result is
// which of its values, when expr is a call with more than one.
func (f *useGraph) follow(from *flowNode, expr ast.Expr, result int) {
	through := false // the value is now what a call of another module made of it
	partial := false // and that call is one of its own methods
	source := from
	reach := func(to *flowNode) {
		if through {
			to.derived = true
		}
		copyPart(source, to, partial)
	}
	defer func() {
		if partial {
			source.calls = append(source.calls, from.calls...)
		}
	}()
	for i := len(f.stack) - 1; i >= 0; i-- {
		switch p := f.stack[i].(type) {
		case *ast.ParenExpr:
			expr = p
			continue
		case *ast.TypeAssertExpr:
			expr = p
			continue
		case *ast.StarExpr:
			expr = p
			continue
		case *ast.SelectorExpr:
			sel := f.info.Selections[p]
			if p.Sel == expr && sel == nil {
				expr = p // a variable of another package
				continue
			}
			if p.X != expr || sel == nil {
				return
			}
			if sel.Kind() == types.FieldVal {
				if f.owned(sel.Obj()) {
					return // the field has a node of its own
				}
				expr = p // a part of another module's value stands for it
				continue
			}
			// A method of the value. What it returns may be the value again.
			if i == 0 {
				return
			}
			call, ok := f.stack[i-1].(*ast.CallExpr)
			if !ok || call.Fun != p || f.owned(sel.Obj()) {
				return
			}
			if !partial {
				from = &flowNode{} // what is lost from here on is only the part
			}
			through, partial, result = true, true, -1
			expr, i = call, i-1
			continue
		case *ast.KeyValueExpr:
			if p.Value != expr || i == 0 {
				return
			}
			lit, ok := f.stack[i-1].(*ast.CompositeLit)
			if !ok {
				from.lost = true
				return
			}
			f.stored(reach, from, lit, p.Key, -1)
			return
		case *ast.CompositeLit:
			f.stored(reach, from, p, nil, slices.Index(p.Elts, expr))
			return
		case *ast.CallExpr:
			arg := slices.Index(p.Args, expr)
			if arg < 0 {
				return
			}
			if f.info.Types[p.Fun].IsType() {
				expr = p
				continue
			}
			if !f.passed(reach, from, p, arg) {
				return
			}
			through, result, expr = true, -1, p
			continue
		case *ast.ReturnStmt:
			f.returned(reach, from, slices.Index(p.Results, expr), len(p.Results), result, i)
			return
		case *ast.AssignStmt:
			at := slices.Index(p.Rhs, expr)
			if at < 0 {
				return
			}
			for k, lhs := range p.Lhs {
				if len(p.Rhs) == len(p.Lhs) && k == at || len(p.Rhs) < len(p.Lhs) && (result < 0 || k == result) {
					f.assigned(reach, from, lhs)
				}
			}
			return
		case *ast.ValueSpec:
			at := slices.Index(p.Values, expr)
			for k, name := range p.Names {
				if len(p.Values) == len(p.Names) && k == at || at >= 0 && len(p.Values) < len(p.Names) && (result < 0 || k == result) {
					f.assigned(reach, from, name)
				}
			}
			return
		case *ast.BinaryExpr, *ast.ExprStmt, *ast.IfStmt, *ast.SwitchStmt, *ast.CaseClause, *ast.IncDecStmt, *ast.Field, *ast.LabeledStmt, *ast.BranchStmt:
			return
		case *ast.IndexExpr:
			if p.X != expr {
				return
			}
		}
		from.lost = true
		return
	}
}

// passed records a value that is argument arg of call. It reports whether the
// value goes on into what the call returns.
func (f *useGraph) passed(reach func(*flowNode), from *flowNode, call *ast.CallExpr, arg int) bool {
	fun := ast.Unparen(f.m.calledAs(call).Fun)
	if lit, ok := fun.(*ast.FuncLit); ok {
		sig, _ := f.info.TypeOf(lit).(*types.Signature)
		f.toParam(reach, from, arg, sig)
		return false
	}
	if id, ok := fun.(*ast.Ident); ok {
		if _, builtin := f.info.Uses[id].(*types.Builtin); builtin {
			from.lost = from.lost || id.Name == "append" || id.Name == "copy"
			return false
		}
	}
	fn := f.callee(call)
	switch {
	case fn == nil:
		from.lost = true
		return false
	case !f.owned(fn):
		at := formatPosition(f.fset.Position(call.Pos()))
		from.calls = append(from.calls, FuncUseSite(at, fn.Name()))
		return fn.Signature().Results().Len() > 0
	case isInterfaceMethod(fn):
		from.lost = true
		return false
	}
	f.toParam(reach, from, arg, fn.Signature())
	if id, ok := ast.Unparen(call.Args[arg]).(*ast.Ident); ok {
		if v, ok := f.info.Uses[id].(*types.Var); ok && isLocalVar(v) && f.fromOutside(v.Type()) {
			f.entries = append(f.entries, flowEntry{pos: id.Pos(), node: f.node(v)})
		}
	}
	return false
}

// toParam links a value to the parameter that takes argument arg.
func (f *useGraph) toParam(reach func(*flowNode), from *flowNode, arg int, sig *types.Signature) {
	if sig == nil || arg >= sig.Params().Len() || sig.Variadic() && arg == sig.Params().Len()-1 {
		from.lost = true
		return
	}
	reach(f.node(sig.Params().At(arg)))
}

// returned links a value to the result it is of the function around it.
func (f *useGraph) returned(reach func(*flowNode), from *flowNode, at, n, result, i int) {
	for ; i >= 0; i-- {
		switch fn := f.stack[i].(type) {
		case *ast.FuncLit:
			from.lost = true // which calls run the literal is not known here
			return
		case *ast.FuncDecl:
			obj, ok := f.info.Defs[fn.Name].(*types.Func)
			if !ok {
				from.lost = true
				return
			}
			for k := range obj.Signature().Results().Len() {
				if n > 1 && k == at || n == 1 && (result < 0 || obj.Signature().Results().Len() == 1 || k == result) {
					reach(f.node(resultKey{fn: obj, i: k}))
				}
			}
			return
		}
	}
}

// assigned links a value to the variable or field it is written to.
func (f *useGraph) assigned(reach func(*flowNode), from *flowNode, lhs ast.Expr) {
	switch l := ast.Unparen(lhs).(type) {
	case *ast.Ident:
		if l.Name == "_" {
			return
		}
		if v, ok := f.info.ObjectOf(l).(*types.Var); ok {
			reach(f.node(v))
			return
		}
	case *ast.SelectorExpr:
		if v := f.field(l); v != nil {
			reach(f.node(v))
			return
		}
		if sel := f.info.Selections[l]; sel != nil && !f.owned(sel.Obj()) {
			return // `server.Handler = m`: another module's struct serves it
		}
		if v, ok := f.info.Uses[l.Sel].(*types.Var); ok && f.owned(v) {
			reach(f.node(v)) // a variable of another package
			return
		}
	}
	from.lost = true
}

// stored links a value to the field of the struct literal it is written in.
func (f *useGraph) stored(reach func(*flowNode), from *flowNode, lit *ast.CompositeLit, key ast.Expr, at int) {
	t := f.info.TypeOf(lit)
	if t == nil {
		from.lost = true
		return
	}
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		from.lost = true
		return
	}
	if named, ok := types.Unalias(t).(*types.Named); ok && !f.owned(named.Obj()) {
		return // `http.Server{Handler: m}`
	}
	if id, ok := key.(*ast.Ident); ok {
		if v, ok := f.info.Uses[id].(*types.Var); ok {
			reach(f.node(v.Origin()))
			return
		}
	}
	if at >= 0 && at < st.NumFields() {
		reach(f.node(st.Field(at).Origin()))
		return
	}
	from.lost = true
}

// field is the program's own struct field e names, or nil.
func (f *useGraph) field(e *ast.SelectorExpr) *types.Var {
	sel := f.info.Selections[e]
	if sel == nil || sel.Kind() != types.FieldVal || !f.owned(sel.Obj()) {
		return nil
	}
	return sel.Obj().(*types.Var).Origin()
}

// callee is the declared function a call runs, or nil.
func (f *useGraph) callee(call *ast.CallExpr) *types.Func {
	fun := ast.Unparen(f.m.calledAs(call).Fun)
	for {
		switch e := fun.(type) {
		case *ast.IndexExpr:
			fun = ast.Unparen(e.X)
			continue
		case *ast.IndexListExpr:
			fun = ast.Unparen(e.X)
			continue
		case *ast.Ident:
			fn, _ := f.info.Uses[e].(*types.Func)
			return originOf(fn)
		case *ast.SelectorExpr:
			fn, _ := f.info.Uses[e.Sel].(*types.Func)
			return originOf(fn)
		}
		return nil
	}
}

func originOf(fn *types.Func) *types.Func {
	if fn == nil {
		return nil
	}
	return fn.Origin()
}

// owned reports whether the program itself declares obj.
func (f *useGraph) owned(obj types.Object) bool {
	return obj != nil && obj.Pkg() != nil && f.own[obj.Pkg().Path()]
}

// fromOutside reports whether another module declares the type, as a
// framework's router is: `*gin.Engine`, `chi.Router`.
func (f *useGraph) fromOutside(t types.Type) bool {
	pkg := typePackage(t)
	return pkg != nil && !f.own[pkg.Path()]
}

// carries reports whether a value of the type can hold another value that
// matters here. A number, a string, an error and a function do not.
func carries(t types.Type) bool {
	if t == nil {
		return false
	}
	switch t.Underlying().(type) {
	case *types.Basic, *types.Signature:
		return false
	}
	return !types.Identical(t, types.Universe.Lookup("error").Type())
}
