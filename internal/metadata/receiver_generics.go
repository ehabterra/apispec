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
	"go/types"
	"strconv"
	"strings"
)

// ReceiverGeneric is what go/types says about an expression and a generic
// receiver: TypeArgs on a method value, Template on an expression whose type
// mentions the enclosing method's receiver type parameters.
type ReceiverGeneric struct {
	TypeArgs []string
	Template string
}

// Instantiate renders Template with the receiver's type arguments.
func (g *ReceiverGeneric) Instantiate(typeArgs []string) (string, bool) {
	out := g.Template
	for i, arg := range typeArgs {
		out = strings.ReplaceAll(out, typeParamSlot(i), arg)
	}
	return out, out != "" && !strings.Contains(out, "$")
}

func typeParamSlot(i int) string { return "$" + strconv.Itoa(i) + "$" }

func (m *Metadata) indexGenericReceivers(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info) {
	for _, files := range pkgs {
		for _, file := range files {
			m.Guard().Check()
			info := fileToInfo[file]
			if info == nil {
				continue
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil {
					continue
				}
				method, ok := info.Defs[fn.Name].(*types.Func)
				if !ok {
					continue
				}
				sig := method.Signature()
				params := sig.RecvTypeParams()
				if params.Len() == 0 {
					continue
				}
				if m.recvTypeParams == nil {
					m.recvTypeParams = map[*types.TypeParam]int{}
					m.genericRecvVars = map[types.Object]bool{}
				}
				for i := range params.Len() {
					m.recvTypeParams[params.At(i)] = i
				}
				m.genericRecvVars[sig.Recv()] = true
			}
		}
	}
}

func (m *Metadata) noteReceiverTemplate(arg *CallArgument, expr ast.Expr, info *types.Info) {
	if len(m.recvTypeParams) == 0 || info == nil || expr == nil {
		return
	}
	t := info.TypeOf(expr)
	if t == nil {
		return
	}
	r := typeRenderer{params: m.recvTypeParams}
	// Asked of every expression, and few mention a receiver's type parameter:
	// only those are worth rendering.
	if !r.mentions(t) {
		return
	}
	s, ok := r.render(t)
	if !ok || !r.used {
		return
	}
	if arg.ReceiverGeneric == nil {
		arg.ReceiverGeneric = &ReceiverGeneric{}
	}
	arg.ReceiverGeneric.Template = s
}

func (m *Metadata) isOwnReceiverCall(e *ast.SelectorExpr, info *types.Info) bool {
	x, ok := ast.Unparen(e.X).(*ast.Ident)
	if !ok || info == nil || !m.genericRecvVars[info.Uses[x]] {
		return false
	}
	selection := info.Selections[e]
	return selection != nil && selection.Kind() == types.MethodVal && len(selection.Index()) == 1
}

func methodValueTypeArgs(e *ast.SelectorExpr, info *types.Info) []string {
	if info == nil {
		return nil
	}
	selection := info.Selections[e]
	if selection == nil || selection.Kind() != types.MethodVal || len(selection.Index()) != 1 {
		return nil
	}
	recv := types.Unalias(selection.Recv())
	if ptr, ok := recv.(*types.Pointer); ok {
		recv = types.Unalias(ptr.Elem())
	}
	named, ok := recv.(*types.Named)
	if !ok || types.IsInterface(named) {
		return nil
	}
	var out []string
	for i := range named.TypeArgs().Len() {
		r := typeRenderer{}
		s, ok := r.render(named.TypeArgs().At(i))
		if !ok {
			return nil
		}
		out = append(out, s)
	}
	return out
}

type typeRenderer struct {
	params map[*types.TypeParam]int
	used   bool
}

// mentions reports whether render would meet one of params in t. It follows the
// same types render does.
func (r *typeRenderer) mentions(t types.Type) bool {
	if a, ok := t.(*types.Alias); ok && a.TypeArgs().Len() == 0 {
		if obj := a.Obj(); obj.Pkg() != nil && obj.Parent() == obj.Pkg().Scope() {
			return false
		}
	}
	switch t := types.Unalias(t).(type) {
	case *types.TypeParam:
		_, ok := r.params[t]
		return ok
	case *types.Pointer:
		return r.mentions(t.Elem())
	case *types.Slice:
		return r.mentions(t.Elem())
	case *types.Array:
		return r.mentions(t.Elem())
	case *types.Map:
		return r.mentions(t.Key()) || r.mentions(t.Elem())
	case *types.Named:
		for i := range t.TypeArgs().Len() {
			if r.mentions(t.TypeArgs().At(i)) {
				return true
			}
		}
	}
	return false
}

func (r *typeRenderer) render(t types.Type) (string, bool) {
	if a, ok := t.(*types.Alias); ok && a.TypeArgs().Len() == 0 {
		if obj := a.Obj(); obj.Pkg() != nil && obj.Parent() == obj.Pkg().Scope() {
			return obj.Pkg().Path() + "." + obj.Name(), true
		}
	}
	switch t := types.Unalias(t).(type) {
	case *types.Basic:
		return t.Name(), t.Info()&types.IsUntyped == 0 && t.Kind() != types.Invalid
	case *types.TypeParam:
		i, ok := r.params[t]
		r.used = r.used || ok
		return typeParamSlot(i), ok
	case *types.Pointer:
		elem, ok := r.render(t.Elem())
		return "*" + elem, ok
	case *types.Slice:
		elem, ok := r.render(t.Elem())
		return "[]" + elem, ok
	case *types.Array:
		elem, ok := r.render(t.Elem())
		return "[" + strconv.FormatInt(t.Len(), 10) + "]" + elem, ok
	case *types.Map:
		key, keyOK := r.render(t.Key())
		elem, ok := r.render(t.Elem())
		return "map[" + key + "]" + elem, keyOK && ok
	case *types.Interface:
		return "any", t.Empty()
	case *types.Named:
		obj := t.Obj()
		name := obj.Name()
		if pkg := obj.Pkg(); pkg != nil {
			if obj.Parent() != pkg.Scope() {
				return "", false
			}
			name = pkg.Path() + "." + name
		}
		args := make([]string, t.TypeArgs().Len())
		for i := range args {
			arg, ok := r.render(t.TypeArgs().At(i))
			if !ok {
				return "", false
			}
			args[i] = arg
		}
		if len(args) > 0 {
			name += "[" + strings.Join(args, ", ") + "]"
		}
		return name, true
	}
	return "", false
}
