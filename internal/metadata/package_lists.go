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

	"golang.org/x/tools/go/types/typeutil"
)

var inPlaceFuncs = map[string]map[string]bool{
	"slices": {"Compact": true, "CompactFunc": true, "Delete": true, "DeleteFunc": true, "Insert": true, "Replace": true, "Reverse": true, "Sort": true, "SortFunc": true, "SortStableFunc": true},
	"sort":   {"Slice": true, "SliceStable": true, "Sort": true, "Stable": true, "Strings": true},
}

// PackageStringList returns the values v was initialised with, when v is a
// package-level []string initialised by a literal of constants, and whether
// loaded code visibly changes it. It is not serialised to YAML.
func (m *Metadata) PackageStringList(v PackageVar) (values []string, changed, ok bool) {
	values, ok = m.stringLists[v]
	if !ok {
		return nil, false, false
	}
	changed = m.listWrites[v] || m.PackageVarAddressed(m.StringPool.GetString(v.Pkg), m.StringPool.GetString(v.Name))
	return values, changed, true
}

func recordStringLists(file *ast.File, info *types.Info, metadata *Metadata) {
	if info == nil {
		return
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			recordStringListSpec(spec.(*ast.ValueSpec), info, metadata)
		}
	}
	write := func(expr ast.Expr) {
		if pv := packageVarOf(writtenSlice(expr, info), info, metadata); pv != nil {
			metadata.listWrites[*pv] = true
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				write(lhs)
			}
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				write(n.Key)
				write(n.Value)
			}
		case *ast.CallExpr:
			if len(n.Args) > 0 && changesFirstArg(typeutil.Callee(info, n)) {
				write(n.Args[0])
			}
		}
		return true
	})
}

func recordStringListSpec(spec *ast.ValueSpec, info *types.Info, metadata *Metadata) {
	if len(spec.Names) != len(spec.Values) {
		return
	}
next:
	for i, name := range spec.Names {
		v, ok := info.Defs[name].(*types.Var)
		lit, isLit := ast.Unparen(spec.Values[i]).(*ast.CompositeLit)
		if !ok || !isLit || !types.Identical(v.Type(), types.NewSlice(types.Typ[types.String])) {
			continue
		}
		values := make([]string, 0, len(lit.Elts))
		for _, elt := range lit.Elts {
			value := info.Types[elt].Value
			if value == nil || value.Kind() != constant.String {
				continue next
			}
			values = append(values, constant.StringVal(value))
		}
		metadata.stringLists[PackageVar{
			Pkg:  metadata.StringPool.Get(v.Pkg().Path()),
			Name: metadata.StringPool.Get(v.Name()),
		}] = values
	}
}

func writtenSlice(expr ast.Expr, info *types.Info) ast.Expr {
	for {
		switch x := ast.Unparen(expr).(type) {
		case *ast.IndexExpr:
			expr = x.X
		case *ast.SliceExpr:
			expr = x.X
		case *ast.CallExpr:
			if len(x.Args) != 1 || !info.Types[x.Fun].IsType() {
				return x
			}
			expr = x.Args[0]
		default:
			return x
		}
	}
}

func changesFirstArg(callee types.Object) bool {
	switch f := callee.(type) {
	case *types.Builtin:
		return f.Name() == "clear" || f.Name() == "copy"
	case *types.Func:
		return f.Pkg() != nil && f.Signature().Recv() == nil && inPlaceFuncs[f.Pkg().Path()][f.Name()]
	}
	return false
}
