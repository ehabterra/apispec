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

type RequestIndexRead struct {
	Request  string
	Query    bool
	PostForm bool
	Key      string
	KeyParam string
}

func (m *Metadata) RequestIndexReads(baseID string) []RequestIndexRead {
	return m.requestIndexReads[baseID]
}

func recordRequestIndexReads(file *ast.File, info *types.Info, pkgName string, fset *token.FileSet, meta *Metadata) {
	if info == nil {
		return
	}
	reassigned := reassignedVars(file, info)
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			ast.Inspect(decl, func(n ast.Node) bool {
				if lit, ok := n.(*ast.FuncLit); ok {
					recordFrameReads(funcLitName(meta.stablePosition(lit.Pos(), fset)), "", pkgName, lit.Type, lit.Body, info, reassigned, meta)
				}
				return true
			})
			continue
		}
		if fn.Body == nil {
			continue
		}
		recv := ""
		if fn.Recv != nil && len(fn.Recv.List) > 0 {
			recv = getTypeName(fn.Recv.List[0].Type, info)
		}
		recordFrameReads(meta.declName(fn), recv, pkgName, fn.Type, fn.Body, info, reassigned, meta)
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok {
				recordFrameReads(funcLitName(meta.stablePosition(lit.Pos(), fset)), "", pkgName, lit.Type, lit.Body, info, reassigned, meta)
			}
			return true
		})
	}
}

func reassignedVars(file *ast.File, info *types.Info) map[types.Object]bool {
	out := map[types.Object]bool{}
	mark := func(e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok && info.Uses[id] != nil {
			out[info.Uses[id]] = true
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				mark(ast.Unparen(lhs))
			}
		case *ast.RangeStmt:
			mark(n.Key)
			mark(n.Value)
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				mark(ast.Unparen(n.X))
			}
		}
		return true
	})
	return out
}

func recordFrameReads(name, recv, pkgName string, sig *ast.FuncType, body *ast.BlockStmt, info *types.Info, reassigned map[types.Object]bool, meta *Metadata) {
	params := map[types.Object]bool{}
	for _, field := range sig.Params.List {
		for _, id := range field.Names {
			if obj := info.Defs[id]; obj != nil {
				params[obj] = true
			}
		}
	}

	var reads []RequestIndexRead
	written := map[RequestIndexRead]bool{}
	sameKey := func(r RequestIndexRead) RequestIndexRead {
		r.Request = ""
		return r
	}
	skipped := map[*ast.IndexExpr]bool{}
	markWrite := func(target ast.Expr) {
		for {
			index, ok := ast.Unparen(target).(*ast.IndexExpr)
			if !ok {
				return
			}
			skipped[index] = true
			if read, ok := requestIndexRead(index, info, params, reassigned); ok {
				written[sameKey(read)] = true
			}
			target = index.X
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				markWrite(lhs)
			}
		case *ast.RangeStmt:
			markWrite(n.Key)
			markWrite(n.Value)
		case *ast.CallExpr:
			if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok && info.Uses[id] == types.Universe.Lookup("len") && len(n.Args) == 1 {
				if index, ok := ast.Unparen(n.Args[0]).(*ast.IndexExpr); ok {
					skipped[index] = true
				}
			}
		case *ast.IndexExpr:
			if skipped[n] {
				return true
			}
			if read, ok := requestIndexRead(n, info, params, reassigned); ok && !slices.Contains(reads, read) {
				reads = append(reads, read)
			}
		}
		return true
	})
	reads = slices.DeleteFunc(reads, func(r RequestIndexRead) bool { return written[sameKey(r)] })
	if len(reads) == 0 {
		return
	}
	if meta.requestIndexReads == nil {
		meta.requestIndexReads = map[string][]RequestIndexRead{}
	}
	meta.requestIndexReads[NewCallIdentifier(pkgName, name, recv, "", nil).ID(BaseID)] = reads
}

func requestIndexRead(index *ast.IndexExpr, info *types.Info, params, reassigned map[types.Object]bool) (RequestIndexRead, bool) {
	var read RequestIndexRead
	switch x := ast.Unparen(index.X).(type) {
	case *ast.SelectorExpr:
		read.Request = requestParamOfField(x, info, reassigned, "Form")
		if read.Request == "" {
			read.Request = requestParamOfField(x, info, reassigned, "PostForm")
			read.PostForm = true
		}
	case *ast.CallExpr:
		method, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr)
		if !ok {
			return read, false
		}
		fn, ok := info.Uses[method.Sel].(*types.Func)
		if !ok || fn.FullName() != "(*net/url.URL).Query" {
			return read, false
		}
		url, ok := ast.Unparen(method.X).(*ast.SelectorExpr)
		if !ok {
			return read, false
		}
		read.Request = requestParamOfField(url, info, reassigned, "URL")
		read.Query = true
	default:
		return read, false
	}

	if read.Request == "" {
		return read, false
	}

	if value := info.Types[index.Index].Value; value != nil {
		if value.Kind() != constant.String {
			return read, false
		}
		read.Key = constant.StringVal(value)
		return read, read.Key != ""
	}
	id, ok := ast.Unparen(index.Index).(*ast.Ident)
	if !ok || !params[info.Uses[id]] || reassigned[info.Uses[id]] {
		return read, false
	}
	read.KeyParam = id.Name
	return read, true
}

func requestParamOfField(sel *ast.SelectorExpr, info *types.Info, reassigned map[types.Object]bool, name string) string {
	field, ok := info.Uses[sel.Sel].(*types.Var)
	if !ok || !field.IsField() || field.Name() != name || field.Pkg() == nil || field.Pkg().Path() != "net/http" {
		return ""
	}
	id, ok := ast.Unparen(sel.X).(*ast.Ident)
	if !ok {
		return ""
	}
	v, ok := info.Uses[id].(*types.Var)
	if !ok || v.Kind() != types.ParamVar || reassigned[v] {
		return ""
	}
	ptr, ok := v.Type().(*types.Pointer)
	if !ok {
		return ""
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok || named.Obj().Name() != "Request" || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != "net/http" {
		return ""
	}
	return id.Name
}
