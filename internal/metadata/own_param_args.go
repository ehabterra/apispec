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
)

// maxOwnParamArgs is how many arguments of a call OwnParamArgs can describe.
const maxOwnParamArgs = 32

// fileFuncFacts is what ownParamArgs reads of a file: where each function (a
// declaration or a literal) starts and ends, and which variables are written
// anywhere after they are declared. Built once per file.
type fileFuncFacts struct {
	funcs   []funcSpan
	written map[*types.Var]bool
}

// funcSpan is a function's extent and where its signature, parameters included,
// is written.
type funcSpan struct {
	pos, end token.Pos
	sigPos   token.Pos
	sigEnd   token.Pos
}

// ownParamArgs returns a bit for each argument of call that is, by its go/types
// object, a parameter of the function the call is written in (the innermost
// one: a literal, not the declaration around it) and is never written. Such an
// argument holds what the caller of that function gave. A name that merely
// matches a parameter of an outer function, a variable assigned from one, or a
// parameter that is reassigned, has no bit.
func (m *Metadata) ownParamArgs(call *ast.CallExpr, file *ast.File, info *types.Info) uint32 {
	if info == nil || file == nil || len(call.Args) == 0 {
		return 0
	}
	facts := (*fileFuncFacts)(nil)
	var bits uint32
	for i, arg := range call.Args {
		if i >= maxOwnParamArgs {
			break
		}
		if facts == nil {
			facts = m.funcFacts(file, info)
		}
		if facts.ownParam(arg, call.Pos(), info) {
			bits |= 1 << uint(i)
		}
	}
	return bits
}

// ownParamIdent is ownParamArgs for one expression: the router a call is made on.
func (m *Metadata) ownParamIdent(e ast.Expr, call *ast.CallExpr, file *ast.File, info *types.Info) bool {
	if info == nil || file == nil {
		return false
	}
	return m.funcFacts(file, info).ownParam(e, call.Pos(), info)
}

// ownParam reports whether e is an identifier for a parameter of the innermost
// function containing pos, never written.
func (f *fileFuncFacts) ownParam(e ast.Expr, pos token.Pos, info *types.Info) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := info.Uses[id].(*types.Var)
	if !ok || v.Kind() != types.ParamVar || f.written[v] {
		return false
	}
	inner := f.innermost(pos)
	return inner != nil && v.Pos() >= inner.sigPos && v.Pos() < inner.sigEnd
}

// innermost is the function with the latest start that contains pos.
func (f *fileFuncFacts) innermost(pos token.Pos) *funcSpan {
	var best *funcSpan
	for i := range f.funcs {
		s := &f.funcs[i]
		if pos >= s.pos && pos < s.end && (best == nil || s.pos > best.pos) {
			best = s
		}
	}
	return best
}

func (m *Metadata) funcFacts(file *ast.File, info *types.Info) *fileFuncFacts {
	if cached, ok := m.funcFactsByFile.Load(file); ok {
		return cached.(*fileFuncFacts)
	}
	facts := &fileFuncFacts{written: map[*types.Var]bool{}}
	note := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			if v, ok := info.Uses[id].(*types.Var); ok {
				facts.written[v] = true
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if x.Body != nil {
				facts.funcs = append(facts.funcs, funcSpan{pos: x.Pos(), end: x.End(), sigPos: x.Type.Pos(), sigEnd: x.Type.End()})
			}
		case *ast.FuncLit:
			facts.funcs = append(facts.funcs, funcSpan{pos: x.Pos(), end: x.End(), sigPos: x.Type.Pos(), sigEnd: x.Type.End()})
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				note(l)
			}
		case *ast.IncDecStmt:
			note(x.X)
		case *ast.RangeStmt:
			if x.Key != nil {
				note(x.Key)
			}
			if x.Value != nil {
				note(x.Value)
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				note(x.X)
			}
		}
		return true
	})
	actual, _ := m.funcFactsByFile.LoadOrStore(file, facts)
	return actual.(*fileFuncFacts)
}

// OwnParamArg reports whether argument i of the call is a parameter of the
// function the call is written in, never written (see ownParamArgs).
func (e *CallGraphEdge) OwnParamArg(i int) bool {
	return i >= 0 && i < maxOwnParamArgs && e.OwnParamArgs&(1<<uint(i)) != 0
}
