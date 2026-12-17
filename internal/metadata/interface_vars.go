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

// interfaceVars collects what fn's body does to its interface-typed variables
// that its AssignmentMap does not show (see InterfaceVars), or nil when there
// is nothing to say. Variables are listed in the order the body first names
// them, so the result does not depend on map order. Decls is left to the
// caller, which walks the declarations anyway.
func interfaceVars(fn *ast.FuncDecl, info *types.Info, fset *token.FileSet) *InterfaceVars {
	if fn.Body == nil || info == nil {
		return nil
	}
	results := namedResults(fn, info)
	var out InterfaceVars
	// named is one variable the body names, with where it does.
	type named struct {
		InterfaceVar
		iface bool
		// read reports that the body names it, beside its declaration.
		read bool
		at   []token.Pos
	}
	byVar := map[*types.Var]*named{}
	var order []*named
	// sharing counts the variables under each name. `h := health{}` in one
	// block and `var h http.Handler` in another share the name's writes, so a
	// variable of any type counts.
	sharing := map[string]int{}

	varOf := func(v *types.Var) *named {
		n := byVar[v]
		if n == nil {
			n = &named{InterfaceVar: InterfaceVar{Name: v.Name()}, iface: types.IsInterface(v.Type())}
			n.Given = v.Kind() == types.PackageVar
			byVar[v] = n
			order = append(order, n)
			sharing[n.Name]++
		}
		return n
	}
	rewritten := func(v *types.Var) {
		if i, ok := results[v]; ok && !slices.Contains(out.RewrittenResults, i) {
			out.RewrittenResults = append(out.RewrittenResults, i)
		}
	}
	indirect := func(e ast.Expr) {
		if v := interfaceVarOf(e, info); v != nil {
			varOf(v).Indirect = true
			rewritten(v)
		}
	}

	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if v, ok := info.ObjectOf(n).(*types.Var); ok && !v.IsField() && n.Name != "_" {
				nv := varOf(v)
				nv.read = nv.read || info.Uses[n] != nil
				if nv.iface {
					nv.at = append(nv.at, n.Pos())
				}
			}
		case *ast.CaseClause:
			// The guard `switch h := x.(type)` declares one variable per
			// clause, which go/types records on the clauses (Implicits).
			if v, ok := info.Implicits[n].(*types.Var); ok {
				varOf(v).Given = true
			}
		case *ast.BranchStmt:
			out.Jumps = out.Jumps || n.Tok == token.GOTO
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				indirect(n.X)
			}
		case *ast.RangeStmt:
			indirect(n.Key)
			indirect(n.Value)
		case *ast.FuncLit:
			for _, field := range n.Type.Params.List {
				for _, name := range field.Names {
					if v, ok := info.Defs[name].(*types.Var); ok && name.Name != "_" {
						varOf(v).Given = true
					}
				}
			}
			if len(results) == 0 {
				return true
			}
			ast.Inspect(n.Body, func(nd ast.Node) bool {
				if as, ok := nd.(*ast.AssignStmt); ok {
					for _, lhs := range as.Lhs {
						if v := interfaceVarOf(lhs, info); v != nil {
							rewritten(v)
						}
					}
				}
				return true
			})
		}
		return true
	})

	for _, n := range order {
		shared := sharing[n.Name] > 1
		if !n.iface || (!shared && !n.Indirect) {
			continue
		}
		if shared {
			n.At = make([]SourcePoint, len(n.at))
			for i, pos := range n.at {
				p := fset.Position(pos)
				n.At[i] = SourcePoint{Line: p.Line, Col: p.Column}
			}
		}
		out.Vars = append(out.Vars, n.InterfaceVar)
	}
	if fn.Type.Results != nil {
		for _, field := range fn.Type.Params.List {
			for _, name := range field.Names {
				if v, ok := info.Defs[name].(*types.Var); ok && (name.Name == "_" || !byVar[v].read) {
					out.Unread = append(out.Unread, name.Name)
				}
			}
		}
	}
	if len(out.Vars) == 0 && len(out.RewrittenResults) == 0 && len(out.Unread) == 0 && !out.Jumps {
		return nil
	}
	return &out
}

// interfaceVarOf returns the interface-typed variable e names, or nil. A field
// or an element of a variable is not the variable: an interface has neither.
func interfaceVarOf(e ast.Expr, info *types.Info) *types.Var {
	if e == nil {
		return nil
	}
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := info.ObjectOf(id).(*types.Var)
	if !ok || !types.IsInterface(v.Type()) {
		return nil
	}
	return v
}

// namedResults maps fn's named results to their index in the result list.
func namedResults(fn *ast.FuncDecl, info *types.Info) map[types.Object]int {
	if fn.Type.Results == nil {
		return nil
	}
	var out map[types.Object]int
	i := 0
	for _, field := range fn.Type.Results.List {
		for _, name := range field.Names {
			if obj := info.Defs[name]; obj != nil {
				if out == nil {
					out = map[types.Object]int{}
				}
				out[obj] = i
			}
			i++
		}
	}
	return out
}

// declaresInterfaceVar reports whether an assignment synthesized from a `var`
// declaration (declAssigns) declares an interface-typed variable.
func declaresInterfaceVar(assign *ast.AssignStmt, info *types.Info) bool {
	if info == nil {
		return false
	}
	return slices.ContainsFunc(assign.Lhs, func(lhs ast.Expr) bool {
		return interfaceVarOf(lhs, info) != nil
	})
}
