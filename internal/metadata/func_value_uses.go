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
	for _, pkgName := range slices.Sorted(maps.Keys(pkgs)) {
		files := pkgs[pkgName]
		for _, fileName := range slices.Sorted(maps.Keys(files)) {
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
				if id, ok := n.(*ast.Ident); ok {
					if fn, ok := info.Uses[id].(*types.Func); ok {
						r.noteUse(funcUseKey(fn), id, stack[:len(stack)-1])
					}
				}
				return true
			})
		}
	}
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
// for one that has no expression of its own, a range value.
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
			add(s.Value, nil)
		}
		return true
	})
	return writes
}

// unread reports whether a router comes from a place its calls cannot be
// followed from: a struct field, an element, a type assertion, directly, through
// a local variable, or below a group made on it. The router a type embeds
// (`&engine.RouterGroup`) is that value itself.
func (r *funcUses) unread(e ast.Expr, seen map[types.Object]bool) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return r.unread(e.X, seen)
	case *ast.UnaryExpr:
		return r.unread(e.X, seen)
	case *ast.StarExpr:
		return r.unread(e.X, seen)
	case *ast.SelectorExpr:
		sel := r.info.Selections[e]
		if sel == nil {
			return false // a variable of another package
		}
		if v, ok := sel.Obj().(*types.Var); ok && v.Embedded() {
			return r.unread(e.X, seen)
		}
		return true
	case *ast.CallExpr:
		if sel, ok := ast.Unparen(e.Fun).(*ast.SelectorExpr); ok && r.info.Selections[sel] != nil &&
			samePackage(r.info.TypeOf(sel.X), r.info.TypeOf(e)) && r.unread(sel.X, seen) {
			return true
		}
		return slices.ContainsFunc(e.Args, func(arg ast.Expr) bool {
			return samePackage(r.info.TypeOf(arg), r.info.TypeOf(e)) && r.unread(arg, seen)
		})
	case *ast.Ident:
		obj := r.info.ObjectOf(e)
		if seen[obj] {
			return false
		}
		seen[obj] = true
		return slices.ContainsFunc(r.writes[obj], func(w ast.Expr) bool {
			return w == nil || r.unread(w, seen)
		})
	case *ast.CompositeLit:
		return false
	}
	return true
}

// samePackage reports whether both types are declared by one package.
func samePackage(a, b types.Type) bool {
	pkg := typePackage(a)
	return pkg != nil && pkg == typePackage(b)
}

// funcUseKey is a function's key in FuncValueUses and FuncCallers. A call through
// an interface may run any method of that name, so all of them share one key.
func funcUseKey(fn *types.Func) string {
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		return InterfaceMethodKey(fn.Name())
	}
	// Origin: a method of Page[int] is declared once, on Page[T].
	return fn.Origin().FullName()
}

// InterfaceMethodKey is the FuncValueUses and FuncCallers key of the interface
// methods called name.
func InterfaceMethodKey(name string) string { return interfaceMethodPrefix + name }

const interfaceMethodPrefix = "interface "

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
// a value, who may decide that value: each enclosing function that takes a
// parameter from the package the argument's type is from (echo's Echo and
// Group). A literal has no name to be asked by, so where it is used counts as a
// use of the function it calls. A call through an interface names no function, and
// some values cannot be followed (unread): both count as a use nothing is known
// about.
func (r *funcUses) noteCall(key string, call *ast.CallExpr, outer []ast.Node) {
	sig, ok := r.info.TypeOf(call.Fun).(*types.Signature)
	if !ok {
		return
	}
	if strings.HasPrefix(key, interfaceMethodPrefix) {
		addTo(r.m.FuncValueUses, key, "")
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
		pkg := typePackage(r.info.TypeOf(arg))
		if pkg == nil {
			continue
		}
		if r.unread(arg, map[types.Object]bool{}) {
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
					if typePackage(v.Type()) != pkg {
						continue
					}
					addTo(r.m.FuncCallers, param, fn.FullName())
					addTo(r.m.FuncCallers, param, FuncParamKey(fn.FullName(), v.Name()))
					if f.Recv != nil {
						addTo(r.m.FuncCallers, param, InterfaceMethodKey(fn.Name()))
					}
				}
			case *ast.FuncLit:
				lit, ok := r.info.TypeOf(f).(*types.Signature)
				if use := (litUse{param, f}); !ok || r.noted[use] {
					continue
				}
				for v := range lit.Params().Variables() {
					if typePackage(v.Type()) == pkg {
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
