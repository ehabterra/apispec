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

// recordFuncValueUses fills FuncValueUses: every place a declared function or
// method is named without being called. Whether such a function runs where its
// parameter is bound cannot be told from its call sites, so the spec layer needs
// to know every way it is reached (issue #1133).
func (m *Metadata) recordFuncValueUses(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info, fset *token.FileSet) {
	for _, pkgName := range slices.Sorted(maps.Keys(pkgs)) {
		files := pkgs[pkgName]
		for _, fileName := range slices.Sorted(maps.Keys(files)) {
			file := files[fileName]
			info := fileToInfo[file]
			if info == nil {
				continue
			}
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
				if fn, ok := info.Uses[id].(*types.Func); ok {
					m.noteFuncUse(fn, id, stack[:len(stack)-1], info, fset)
				}
				return true
			})
		}
	}
}

// noteFuncUse records the use of fn at id, whose enclosing nodes are outer.
func (m *Metadata) noteFuncUse(fn *types.Func, id *ast.Ident, outer []ast.Node, info *types.Info, fset *token.FileSet) {
	var expr ast.Expr = id
	i := len(outer) - 1
	// pkg.F, recv.M, F[T] and (F) name the same function as F does.
	for ; i >= 0; i-- {
		wraps := false
		switch p := outer[i].(type) {
		case *ast.SelectorExpr:
			wraps = p.Sel == expr
			if wraps {
				expr = p
			}
		case *ast.ParenExpr:
			wraps, expr = true, p
		case *ast.IndexExpr:
			wraps = p.X == expr
			if wraps {
				expr = p
			}
		case *ast.IndexListExpr:
			wraps = p.X == expr
			if wraps {
				expr = p
			}
		}
		// A conversion, `Setup(fn)`, hands on the function it is given.
		if call, ok := outer[i].(*ast.CallExpr); ok && !wraps && call.Fun != expr && len(call.Args) == 1 {
			if tv, ok := info.Types[call.Fun]; ok && tv.IsType() {
				wraps, expr = true, call
			}
		}
		if !wraps {
			break
		}
	}
	at := ""
	if i >= 0 {
		if call, ok := outer[i].(*ast.CallExpr); ok {
			if call.Fun == expr {
				return
			}
			at = formatPosition(fset.Position(call.Pos()))
		}
	}
	if m.FuncValueUses == nil {
		m.FuncValueUses = map[string][]string{}
	}
	key := fn.FullName()
	if !slices.Contains(m.FuncValueUses[key], at) {
		m.FuncValueUses[key] = append(m.FuncValueUses[key], at)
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
