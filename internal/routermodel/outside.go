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

package routermodel

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"strconv"
)

// constantTexts gives, for each result of a function of another module, the text
// it always returns, or nil where that is not one fixed text. Generated servers
// need it: connect's NewFooHandler returns the path to mount its handler at.
//
// Only the types of other modules are loaded, so the one file that declares the
// function is parsed here, once.
func (s *slicer) constantTexts(fn *types.Func, results int) []*string {
	if out, ok := s.texts[fn]; ok {
		return out
	}
	var out []*string
	if at := s.prog.Fset.Position(fn.Pos()); at.Filename != "" {
		if d := s.declaration(at.Filename, fn.Name(), at.Line); d != nil {
			out = returnedTexts(d, fn.Pkg(), results)
		}
	}
	s.texts[fn] = out
	return out
}

// declaration finds the function called name that is declared on line.
func (s *slicer) declaration(file, name string, line int) *ast.FuncDecl {
	f, ok := s.parsed[file]
	if !ok {
		if src, err := os.ReadFile(file); err == nil {
			fset := token.NewFileSet()
			if t, err := parser.ParseFile(fset, file, src, 0); err == nil {
				f = &parsedFile{fset, t}
			}
		}
		s.parsed[file] = f
	}
	if f == nil {
		return nil
	}
	for _, d := range f.file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == name && f.fset.Position(fd.Name.Pos()).Line == line {
			return fd
		}
	}
	return nil
}

type parsedFile struct {
	fset *token.FileSet
	file *ast.File
}

// returnedTexts reads the return statements of d. A result counts when every one
// of them gives the same text.
func returnedTexts(d *ast.FuncDecl, pkg *types.Package, results int) []*string {
	if d.Body == nil {
		return nil
	}
	named := d.Type.Results != nil && len(d.Type.Results.List) > 0 && len(d.Type.Results.List[0].Names) > 0
	out := make([]*string, results)
	seen, fixed := false, true
	ast.Inspect(d.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.DeferStmt:
			fixed = fixed && !named // it can change a named result
		case *ast.ReturnStmt:
			if len(n.Results) != results {
				fixed = false // return f(), or the named results as they are
				return false
			}
			for i, e := range n.Results {
				text, ok := constantText(e, pkg)
				switch {
				case !ok, seen && (out[i] == nil || *out[i] != text):
					out[i] = nil
				case !seen:
					out[i] = &text
				}
			}
			seen = true
		}
		return true
	})
	if !seen || !fixed {
		return nil
	}
	return out
}

// constantText evaluates a text literal, a constant, or a sum of them.
func constantText(e ast.Expr, pkg *types.Package) (string, bool) {
	switch e := ast.Unparen(e).(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			text, err := strconv.Unquote(e.Value)
			return text, err == nil
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			x, okX := constantText(e.X, pkg)
			y, okY := constantText(e.Y, pkg)
			return x + y, okX && okY
		}
	case *ast.Ident:
		if e.Obj == nil { // declared in another file of the package
			c, ok := pkg.Scope().Lookup(e.Name).(*types.Const)
			if !ok || !isString(c.Type()) {
				return "", false
			}
			return constant.StringVal(c.Val()), true
		}
		spec, ok := e.Obj.Decl.(*ast.ValueSpec)
		if e.Obj.Kind != ast.Con || !ok {
			return "", false
		}
		for i, name := range spec.Names {
			if name.Obj == e.Obj && i < len(spec.Values) {
				return constantText(spec.Values[i], pkg)
			}
		}
	}
	return "", false
}
