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
)

var (
	requestBuilders = []string{"NewRequest", "NewRequestWithContext"}
	responseClients = []string{"Get", "Head", "Post", "PostForm"}
)

type sentScan struct {
	info            *types.Info
	writes          map[*types.Var][]ast.Expr
	reads           []*ast.SelectorExpr
	anonymous       map[string]bool
	responseWritten bool
	overwritten     bool
}

func (m *Metadata) recordSentRequests(files map[string]*ast.File, infos map[*ast.File]*types.Info, fset *token.FileSet) {
	s := &sentScan{writes: map[*types.Var][]ast.Expr{}, anonymous: map[string]bool{}}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file := files[name]
		unsafe := slices.ContainsFunc(file.Imports, func(i *ast.ImportSpec) bool { return i.Path.Value == `"unsafe"` })
		if s.info = infos[file]; s.info == nil || unsafe {
			return
		}
		ast.Inspect(file, s.visit)
	}
	if s.overwritten || s.info != nil && checkedFiles(s.info) > len(files) {
		return
	}
	for _, sel := range s.reads {
		var calls []*ast.CallExpr
		var ok bool
		switch field := s.field(sel); {
		case field == nil:
			continue
		case isRequestPointer(field.Type()) && !field.Exported() && !s.anonymous[field.Name()]:
			calls, ok = s.origins(field, requestBuilders, 0)
		case isResponseRequest(field) && !s.responseWritten:
			calls, ok = s.origins(s.local(sel.X), responseClients, 0)
		}
		if !ok || slices.ContainsFunc(calls, s.handsReassigned) {
			continue
		}
		if m.sentReads == nil {
			m.sentReads = map[int][]int{}
		}
		at := m.positionIndex(sel.Sel.Pos(), fset)
		for _, call := range calls {
			m.sentReads[at] = append(m.sentReads[at], m.positionIndex(call.Pos(), fset))
		}
	}
}

func (m *Metadata) SentAt(arg *CallArgument) []int {
	if arg.GetKind() != KindSelector || arg.Sel == nil {
		return nil
	}
	return m.sentReads[arg.Sel.Position]
}

func (s *sentScan) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.AssignStmt:
		for i, lhs := range n.Lhs {
			s.write(lhs, assigned(n.Rhs, len(n.Lhs), i))
		}
	case *ast.ValueSpec:
		for i, name := range n.Names {
			if len(n.Values) > 0 {
				s.write(name, assigned(n.Values, len(n.Names), i))
			}
		}
	case *ast.RangeStmt:
		s.write(n.Key, nil)
		s.write(n.Value, nil)
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			s.write(n.X, nil)
		}
	case *ast.FuncType:
		for _, list := range []*ast.FieldList{n.Params, n.Results} {
			if list == nil {
				continue
			}
			for _, field := range list.List {
				for _, name := range field.Names {
					s.write(name, nil)
				}
			}
		}
	case *ast.CompositeLit:
		s.literal(n)
	case *ast.CallExpr:
		if len(n.Args) == 1 && s.info.Types[n.Fun].IsType() {
			for _, t := range []types.Type{s.info.TypeOf(n.Fun), s.info.TypeOf(n.Args[0])} {
				if st := structOf(t); st != nil {
					for field := range st.Fields() {
						s.add(field, nil)
					}
				}
			}
		}
	case *ast.TypeSpec:
		if st, ok := n.Type.(*ast.StructType); ok && !n.Assign.IsValid() {
			ast.Inspect(st.Fields, s.visit)
			return false
		}
	case *ast.StructType:
		for _, field := range n.Fields.List {
			for _, name := range field.Names {
				s.anonymous[name.Name] = true
			}
		}
	case *ast.SelectorExpr:
		s.reads = append(s.reads, n)
	}
	return true
}

func (s *sentScan) literal(lit *ast.CompositeLit) {
	st := structOf(s.info.TypeOf(lit))
	if st == nil {
		return
	}
	for i, elt := range lit.Elts {
		if kv, keyed := elt.(*ast.KeyValueExpr); keyed {
			if key, ok := kv.Key.(*ast.Ident); ok {
				if field, ok := s.info.Uses[key].(*types.Var); ok {
					s.add(field, kv.Value)
				}
			}
		} else if i < st.NumFields() {
			s.add(st.Field(i), elt)
		}
	}
}

func (s *sentScan) write(target, value ast.Expr) {
	switch target := ast.Unparen(target).(type) {
	case *ast.Ident:
		if v, ok := s.info.ObjectOf(target).(*types.Var); ok {
			s.add(v, value)
		}
	case *ast.SelectorExpr:
		if field := s.field(target); field != nil {
			s.add(field, value)
		}
	case *ast.StarExpr:
		s.overwritten = s.overwritten || isHTTPType(s.info.TypeOf(target), "Request", "Response")
		s.write(target.X, nil)
	}
}

func (s *sentScan) add(v *types.Var, value ast.Expr) {
	s.responseWritten = s.responseWritten || isResponseRequest(v)
	s.writes[v.Origin()] = append(s.writes[v.Origin()], value)
}

func (s *sentScan) field(sel *ast.SelectorExpr) *types.Var {
	if v, ok := s.info.Uses[sel.Sel].(*types.Var); ok && v.IsField() {
		return v.Origin()
	}
	return nil
}

func (s *sentScan) local(expr ast.Expr) *types.Var {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := s.info.Uses[id].(*types.Var)
	if !ok || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() {
		return nil
	}
	return v
}

func (s *sentScan) origins(v *types.Var, names []string, depth int) ([]*ast.CallExpr, bool) {
	if v == nil || depth > 3 || len(s.writes[v]) == 0 {
		return nil, false
	}
	var calls []*ast.CallExpr
	for _, value := range s.writes[v] {
		if call, ok := ast.Unparen(value).(*ast.CallExpr); ok && s.callsHTTP(call, names) {
			calls = append(calls, call)
			continue
		}
		from, ok := s.origins(s.local(value), names, depth+1)
		if !ok {
			return nil, false
		}
		calls = append(calls, from...)
	}
	return calls, true
}

func (s *sentScan) callsHTTP(call *ast.CallExpr, names []string) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := s.info.Uses[sel.Sel].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == "net/http" && fn.Signature().Recv() == nil && slices.Contains(names, fn.Name())
}

func (s *sentScan) handsReassigned(call *ast.CallExpr) bool {
	return slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return s.reassigned(arg, 0) })
}

func (s *sentScan) reassigned(expr ast.Expr, depth int) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return !found
		}
		if v, ok := s.info.Uses[id].(*types.Var); ok && !v.IsField() {
			writes := s.writes[v.Origin()]
			found = found || len(writes) > 1 ||
				len(writes) == 1 && writes[0] != nil && (depth == 3 || s.reassigned(writes[0], depth+1))
		}
		return !found
	})
	return found
}

func checkedFiles(info *types.Info) int {
	count := 0
	for node := range info.Scopes {
		if _, ok := node.(*ast.File); ok {
			count++
		}
	}
	return count
}

func assigned(values []ast.Expr, targets, i int) ast.Expr {
	if len(values) == targets || i == 0 && len(values) == 1 {
		return values[i]
	}
	return nil
}

func structOf(t types.Type) *types.Struct {
	if t == nil {
		return nil
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	st, _ := t.Underlying().(*types.Struct)
	return st
}

func isResponseRequest(field *types.Var) bool {
	return field.Name() == "Request" && field.Pkg() != nil && field.Pkg().Path() == "net/http" && isRequestPointer(field.Type())
}

func isRequestPointer(t types.Type) bool {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	return isHTTPType(ptr.Elem(), "Request")
}

func isHTTPType(t types.Type, names ...string) bool {
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "net/http" && slices.Contains(names, named.Obj().Name())
}
