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

// VarFacts is what the program text says about one router-like variable, found
// by its declaration (go/types object), never by its name: two variables of one
// name in different blocks, literals or functions have separate facts.
//
// A variable is router-like when its type has a method that returns the type
// itself (`With`, `Group`, `Use` on a builder). Nothing else is recorded, so a
// project's ordinary variables cost nothing.
type VarFacts struct {
	// Name and Position are the declaration, for a report.
	Name     string
	Position string

	// Writes counts every write in the whole program text: the declaration with
	// a value, an assignment (so `var a R; a = x` is one write), a range, an
	// increment, and taking its address (it may be written through the
	// pointer). A parameter's own incoming value is not a write; see Param.
	Writes int

	// Param says the variable is a parameter or receiver, so a value arrives from
	// each caller as well as from its writes. Lit says it is a function literal's.
	Param, Lit bool

	// Calls is the pooled position of the call each write takes its value from,
	// for a write whose right side is a call (conversions looked through).
	Calls []int

	// Aliases are the declaration marks (see DeclMark) of the variables the
	// writes copy, for each write that is a plain copy `a := b`.
	Aliases []int
}

// DeclMark identifies the variable an identifier names: the file-set offset of
// its declaration, which two variables of one name never share. Zero means
// unknown. It is not pooled and not serialized.
func DeclMark(info *types.Info, id *ast.Ident) int {
	if info == nil || id == nil {
		return 0
	}
	if obj := info.ObjectOf(id); obj != nil && obj.Pos().IsValid() {
		return int(obj.Pos())
	}
	return 0
}

// Facts returns the recorded facts of the variable with the given declaration
// mark, or nil when it is not a router-like variable.
func (m *Metadata) Facts(decl int) *VarFacts {
	if m == nil {
		return nil
	}
	return m.varFacts[decl]
}

// ArgDecl returns which variable an identifier argument names, as a DeclMark,
// or zero when it names no router-like variable.
func (m *Metadata) ArgDecl(arg *CallArgument) int {
	if m == nil || arg == nil || arg.Position <= 0 {
		return 0
	}
	return m.argDecls[arg.Position]
}

// noteArgDecl records the router-like variable an identifier argument names.
func (m *Metadata) noteArgDecl(arg *CallArgument, id *ast.Ident, info *types.Info) {
	if arg == nil || arg.Position <= 0 {
		return
	}
	if mark := DeclMark(info, id); mark != 0 && m.varFacts[mark] != nil {
		if m.argDecls == nil {
			m.argDecls = map[int]int{}
		}
		m.argDecls[arg.Position] = mark
	}
}

// routerLike reports whether a variable of this type is one the facts follow:
// the type has a method returning the type itself.
func (m *Metadata) routerLike(t types.Type) bool {
	if t == nil {
		return false
	}
	if v, ok := m.routerLikeMemo[t]; ok {
		return v
	}
	ms := types.NewMethodSet(t)
	got := false
	for sel := range ms.Methods() {
		sig, ok := sel.Type().(*types.Signature)
		if ok && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), t) {
			got = true
			break
		}
	}
	if m.routerLikeMemo == nil {
		m.routerLikeMemo = map[types.Type]bool{}
	}
	m.routerLikeMemo[t] = got
	return got
}

// recordVarFacts reads every write of every router-like variable, in all
// packages and all files, before any call is recorded: a package-level
// variable can be written from another package.
func (m *Metadata) recordVarFacts(pkgs map[string]map[string]*ast.File, fileToInfo map[*ast.File]*types.Info, fset *token.FileSet) {
	m.varFacts = map[int]*VarFacts{}
	for _, pkgName := range slices.Sorted(maps.Keys(pkgs)) {
		files := pkgs[pkgName]
		for _, fileName := range slices.Sorted(maps.Keys(files)) {
			file := files[fileName]
			if info := fileToInfo[file]; info != nil {
				m.factsOfFile(file, info, fset)
			}
		}
	}
}

func (m *Metadata) factsOfFile(file *ast.File, info *types.Info, fset *token.FileSet) {
	factsFor := func(id *ast.Ident, def bool) *VarFacts {
		var obj types.Object
		if def {
			obj = info.Defs[id]
		} else {
			obj = info.ObjectOf(id)
		}
		v, ok := obj.(*types.Var)
		if !ok || v.IsField() || !v.Pos().IsValid() || id.Name == "_" || !m.routerLike(v.Type()) {
			return nil
		}
		f := m.varFacts[int(v.Pos())]
		if f == nil {
			f = &VarFacts{Name: v.Name(), Position: m.positionString(v.Pos(), fset)}
			m.varFacts[int(v.Pos())] = f
		}
		return f
	}
	params := func(lit bool, lists ...*ast.FieldList) {
		for _, l := range lists {
			if l == nil {
				continue
			}
			for _, field := range l.List {
				for _, id := range field.Names {
					if f := factsFor(id, true); f != nil {
						f.Param, f.Lit = true, lit
					}
				}
			}
		}
	}
	// write records one write of the variable id names; rhs is its value when the
	// write is a plain `=`/`:=`/declaration of exactly that value.
	write := func(id *ast.Ident, def bool, rhs ast.Expr) {
		f := factsFor(id, def)
		if f == nil {
			return
		}
		f.Writes++
		rhs = valueOf(rhs, info)
		switch e := rhs.(type) {
		case *ast.CallExpr:
			f.Calls = append(f.Calls, m.positionIndex(e.Pos(), fset))
		case *ast.Ident:
			if mark := DeclMark(info, e); mark != 0 {
				f.Aliases = append(f.Aliases, mark)
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.FuncDecl:
			params(false, s.Recv, s.Type.Params)
			// A named result is written by every return; its value is unknown.
			if s.Type.Results != nil {
				for _, field := range s.Type.Results.List {
					for _, id := range field.Names {
						write(id, true, nil)
					}
				}
			}
		case *ast.FuncLit:
			params(true, s.Type.Params)
			if s.Type.Results != nil {
				for _, field := range s.Type.Results.List {
					for _, id := range field.Names {
						write(id, true, nil)
					}
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range s.Lhs {
				var rhs ast.Expr
				if s.Tok == token.ASSIGN || s.Tok == token.DEFINE {
					if len(s.Lhs) == len(s.Rhs) {
						rhs = s.Rhs[i]
					}
				}
				switch l := ast.Unparen(lhs).(type) {
				case *ast.Ident:
					// `:=` may redeclare: a name it only assigns is a plain write.
					write(l, s.Tok == token.DEFINE && info.Defs[l] != nil, rhs)
				case *ast.SelectorExpr:
					// pkg.Var = ...: a package variable written from elsewhere.
					write(l.Sel, false, nil)
				}
			}
		case *ast.ValueSpec:
			for i, id := range s.Names {
				var rhs ast.Expr
				if len(s.Values) == len(s.Names) {
					rhs = s.Values[i]
				}
				// A declaration without a value is the zero value, and a router
				// that is nil is not one a call can be made on: it is not a write
				// a registration could be reached through.
				if len(s.Values) == 0 {
					factsFor(id, true)
					continue
				}
				write(id, true, rhs)
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{s.Key, s.Value} {
				if id, ok := e.(*ast.Ident); ok {
					write(id, s.Tok == token.DEFINE && info.Defs[id] != nil, nil)
				}
			}
		case *ast.IncDecStmt:
			if id, ok := ast.Unparen(s.X).(*ast.Ident); ok {
				write(id, false, nil)
			}
		case *ast.UnaryExpr:
			if id, ok := ast.Unparen(s.X).(*ast.Ident); ok && s.Op == token.AND {
				write(id, false, nil)
			}
		}
		return true
	})
}

// valueOf looks through parentheses and a conversion (`chi.Router(x)`).
func valueOf(e ast.Expr, info *types.Info) ast.Expr {
	for e != nil {
		e = ast.Unparen(e)
		call, ok := e.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 || !info.Types[call.Fun].IsType() {
			return e
		}
		e = call.Args[0]
	}
	return nil
}
