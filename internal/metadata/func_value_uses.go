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
	"maps"
	"slices"
	"strings"
)

// recordFuncValueUses fills FuncValueUses and FuncCallers: every place a declared
// function or method is named without being called, and the functions that call
// it with a router they may have been handed themselves. Whether such a function
// runs where its parameter is bound cannot be told from its call sites alone, so
// the spec layer needs to know every way it is reached (issue #1133).
func (m *Metadata) recordFuncValueUses(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info, fset *token.FileSet) {
	m.FuncValueUses = map[string]map[string]bool{}
	m.FuncCallers = map[string]map[string]bool{}
	methods := map[string][]*types.Func{}  // the declared methods, by name
	viaInterface := map[*types.Func]bool{} // the interface methods used
	for _, pkgName := range slices.Sorted(maps.Keys(pkgs)) {
		files := pkgs[pkgName]
		for _, fileName := range slices.Sorted(maps.Keys(files)) {
			m.Guard().Check()
			file := files[fileName]
			info := fileToInfo[file]
			if info == nil {
				continue
			}
			r := &funcUses{m: m, info: info, fset: fset, writes: varWrites(file, info), noted: map[litUse]bool{}}
			var stack []ast.Node
			ast.Inspect(file, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return true
				}
				stack = append(stack, n)
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				if fn, ok := info.Defs[id].(*types.Func); ok && fn.Signature().Recv() != nil && !isInterfaceMethod(fn) {
					methods[fn.Name()] = append(methods[fn.Name()], fn)
				}
				if fn, ok := info.Uses[id].(*types.Func); ok {
					if isInterfaceMethod(fn) {
						viaInterface[fn] = true
						return true
					}
					// Origin: a method of Page[int] is declared once, on Page[T].
					r.noteUse(fn.Origin().FullName(), id, stack[:len(stack)-1])
				}
				return true
			})
		}
	}
	// An interface method may run any declared method that can stand for it.
	for used := range viaInterface {
		m.Guard().Check()
		for _, fn := range methods[used.Name()] {
			if standsFor(fn, used) {
				addTo(m.FuncValueUses, fn.FullName(), "")
			}
		}
	}
}

// isInterfaceMethod reports whether fn is declared by an interface.
func isInterfaceMethod(fn *types.Func) bool {
	recv := fn.Signature().Recv()
	return recv != nil && types.IsInterface(recv.Type())
}

// standsFor reports whether a declared method has the signature of an interface
// method of its name. Type parameters are not solved: a signature that may hold
// one is compared by its number of parameters.
func standsFor(fn, used *types.Func) bool {
	a, b := fn.Signature(), used.Signature()
	if types.Identical(a, b) {
		return true
	}
	return (a.RecvTypeParams().Len() > 0 || isGenericRecv(b)) && a.Params().Len() == b.Params().Len()
}

// isGenericRecv reports whether a method belongs to an instance of a generic type.
func isGenericRecv(sig *types.Signature) bool {
	n, ok := types.Unalias(sig.Recv().Type()).(*types.Named)
	return ok && n.TypeArgs().Len()+n.TypeParams().Len() > 0
}

// funcUses records the function uses of one file (recordFuncValueUses).
type funcUses struct {
	m    *Metadata
	info *types.Info
	fset *token.FileSet
	// writes are the values each variable of the file is given (varWrites).
	writes map[types.Object][]ast.Expr
	// noted are the literals a use was already followed through: literals called
	// on the spot inside each other are reached along exponentially many paths.
	noted map[litUse]bool
}

// litUse is a function literal and the key its use is recorded under.
type litUse struct {
	key string
	lit *ast.FuncLit
}

// varWrites collects the values the variables of a file are given; nil stands
// for one that has no expression of its own, what a range hands out.
func varWrites(file *ast.File, info *types.Info) map[types.Object][]ast.Expr {
	writes := map[types.Object][]ast.Expr{}
	add := func(lhs, rhs ast.Expr) {
		if id, ok := lhs.(*ast.Ident); ok {
			if obj := info.ObjectOf(id); obj != nil {
				writes[obj] = append(writes[obj], rhs)
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			for i, lhs := range s.Lhs {
				add(lhs, s.Rhs[min(i, len(s.Rhs)-1)])
			}
		case *ast.ValueSpec:
			for i, name := range s.Names {
				if len(s.Values) > 0 {
					add(name, s.Values[min(i, len(s.Values)-1)])
				}
			}
		case *ast.RangeStmt:
			add(s.Key, nil)
			add(s.Value, nil)
		}
		return true
	})
	return writes
}

// origins follows a router to where its value comes from: it adds every variable
// it passes to from, so that the parameters among them can be told. It reports
// false for a place its calls cannot be followed from: a struct field, an
// element, a pointer, a channel, a range or a type assertion, directly, through
// a local variable, or below a group made on it. The router the framework's own
// type embeds (`&engine.RouterGroup`) is that value itself.
func (r *funcUses) origins(e ast.Expr, from map[types.Object]bool) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return r.origins(e.X, from)
	case *ast.UnaryExpr:
		return e.Op == token.AND && r.origins(e.X, from)
	case *ast.SelectorExpr:
		sel := r.info.Selections[e]
		if sel == nil {
			return true // a variable of another package
		}
		v, ok := sel.Obj().(*types.Var)
		return ok && v.Embedded() && samePackage(sel.Recv(), v.Type()) && r.origins(e.X, from)
	case *ast.CallExpr:
		if sel, ok := ast.Unparen(e.Fun).(*ast.SelectorExpr); ok && r.info.Selections[sel] != nil {
			made := typePackage(r.info.TypeOf(e))
			if samePackage(r.info.TypeOf(sel.X), r.info.TypeOf(e)) {
				if !r.origins(sel.X, from) {
					return false
				}
			} else if made != nil && r.info.Selections[sel].Obj().Pkg() == made {
				return false // a group made on the router a struct of the program embeds
			}
		}
		for _, arg := range e.Args {
			if samePackage(r.info.TypeOf(arg), r.info.TypeOf(e)) && !r.origins(arg, from) {
				return false
			}
		}
		return true
	case *ast.Ident:
		obj := r.info.ObjectOf(e)
		if obj == nil || from[obj] {
			return true
		}
		from[obj] = true
		if v, ok := obj.(*types.Var); ok && len(r.writes[obj]) == 0 && !isParamVar(v) && v.Parent() != v.Pkg().Scope() {
			return false // a type switch's variable, or one filled through its address
		}
		for _, w := range r.writes[obj] {
			if w == nil || !r.origins(w, from) {
				return false
			}
		}
		return true
	case *ast.CompositeLit:
		return true
	}
	return false
}

// samePackage reports whether both types are declared by one package.
func samePackage(a, b types.Type) bool {
	pkg := typePackage(a)
	return pkg != nil && pkg == typePackage(b)
}

// FuncParamKey is the FuncValueUses and FuncCallers key of what is known only of
// the values the function fn is given for its parameter param.
func FuncParamKey(fn, param string) string { return fn + " " + param }

// noteUse records under key the use of a function at expr, whose enclosing
// nodes are outer.
func (r *funcUses) noteUse(key string, expr ast.Expr, outer []ast.Node) {
	i := len(outer) - 1
	// pkg.F, recv.M, F[T] and (F) name the same function as F does.
	for ; i >= 0; i-- {
		wraps := false
		switch p := outer[i].(type) {
		case *ast.SelectorExpr:
			wraps = p.Sel == expr
		case *ast.ParenExpr:
			wraps = true
		case *ast.IndexExpr:
			wraps = p.X == expr
		case *ast.IndexListExpr:
			wraps = p.X == expr
		case *ast.CallExpr:
			// A conversion, `Setup(fn)`, hands on the function it is given.
			wraps = p.Fun != expr && len(p.Args) == 1 && r.info.Types[p.Fun].IsType()
		}
		if !wraps {
			break
		}
		expr = outer[i].(ast.Expr)
	}
	at := ""
	if i >= 0 {
		if call, ok := outer[i].(*ast.CallExpr); ok {
			if call.Fun == expr {
				r.noteCall(key, call, outer[:i])
				return
			}
			at = FuncUseSite(formatPosition(r.fset.Position(call.Pos())), calleeIdentName(call.Fun))
		}
	}
	addTo(r.m.FuncValueUses, key, at)
}

// noteCall records, for each parameter of the function key that a call gives
// a value, who decides that value: the enclosing function whose own parameter
// it comes from (origins). A literal has no name to be asked by, so where it is
// used counts as a use of the function it calls. A value that cannot be followed
// counts as a use nothing is known about.
func (r *funcUses) noteCall(key string, call *ast.CallExpr, outer []ast.Node) {
	sig, ok := r.info.TypeOf(call.Fun).(*types.Signature)
	if !ok {
		return
	}
	if sig.Params().Len() == 0 {
		return
	}
	_, onTheSpot := ast.Unparen(call.Fun).(*ast.FuncLit)
	for i, arg := range call.Args {
		param := key // of a literal called on the spot: the parameter it hands on to
		if !onTheSpot {
			param = FuncParamKey(key, sig.Params().At(min(i, sig.Params().Len()-1)).Name())
		}
		if typePackage(r.info.TypeOf(arg)) == nil {
			continue
		}
		from := map[types.Object]bool{}
		if !r.origins(arg, from) {
			addTo(r.m.FuncValueUses, param, "")
			continue
		}
		for j, n := range outer {
			switch f := n.(type) {
			case *ast.FuncDecl:
				fn, ok := r.info.Defs[f.Name].(*types.Func)
				if !ok {
					continue
				}
				for v := range fn.Signature().Params().Variables() {
					if !from[v] {
						continue
					}
					addTo(r.m.FuncCallers, param, fn.FullName())
					addTo(r.m.FuncCallers, param, FuncParamKey(fn.FullName(), v.Name()))
				}
			case *ast.FuncLit:
				lit, ok := r.info.TypeOf(f).(*types.Signature)
				if use := (litUse{param, f}); !ok || r.noted[use] {
					continue
				}
				for v := range lit.Params().Variables() {
					if from[v] {
						r.noted[litUse{param, f}] = true
						r.noteUse(param, f, outer[:j])
						break
					}
				}
			}
		}
	}
}

// addTo adds v to the set of key.
func addTo(sets map[string]map[string]bool, key, v string) {
	if sets[key] == nil {
		sets[key] = map[string]bool{}
	}
	sets[key][v] = true
}

// typePackage is the package that declares t, or the type t points to; nil for a
// type no package names.
func typePackage(t types.Type) *types.Package {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	if n, ok := t.(*types.Named); ok {
		return n.Obj().Pkg()
	}
	return nil
}

// FuncUseSite names a call for FuncValueUses. The callee is part of it because
// the calls of one chain, `mk(r, setup).Route("/x", fn)`, all start at the same
// position.
func FuncUseSite(position, callee string) string {
	return position + " " + callee
}

// calleeIdentName is the name a call is written with, as the call graph records
// it: the function's own, or the method's or package member's after the dot.
func calleeIdentName(fun ast.Expr) string {
	for {
		switch f := fun.(type) {
		case *ast.ParenExpr:
			fun = f.X
		case *ast.IndexExpr:
			fun = f.X
		case *ast.IndexListExpr:
			fun = f.X
		case *ast.SelectorExpr:
			return f.Sel.Name
		case *ast.Ident:
			return f.Name
		default:
			return ""
		}
	}
}

// declaredFuncKey is the FuncValueUses key of the declared function that holds
// pos, or "" when the variable at pos belongs to a function literal.
func declaredFuncKey(file *ast.File, info *types.Info, pos token.Pos, name string) string {
	if strings.HasPrefix(name, FuncLitPrefix) {
		return ""
	}
	for _, decl := range file.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Pos() <= pos && pos <= fd.End() {
			if fn, ok := info.Defs[fd.Name].(*types.Func); ok {
				return fn.FullName()
			}
		}
	}
	return ""
}
