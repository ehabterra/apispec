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
	"cmp"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// A setting is a text that comes from outside the program, such as the base path
// of a configuration. What it is by default is often written in the program all
// the same, and then that is where the routes are.

// settingMark is the first character of the name of a hole that is a setting.
const settingMark = "="

// entryMark is the first character of the name of a hole that is in an entry of a
// list, where which entries there are is only known when the program runs.
const entryMark = "+"

// bare is the name of a hole without its mark.
func bare(name string) string {
	return strings.TrimPrefix(strings.TrimPrefix(name, settingMark), entryMark)
}

// entryPart is what is known of a part of something that is not known, called
// label: a part of an entry is in that entry.
func entryPart(whole aUnk, part string) (string, bool) { return entryMark + part, inEntry(whole) }

func inEntry(a aUnk) bool { return a.label == "element" || strings.HasPrefix(a.label, entryMark) }

// setting is the value of a field or variable that something outside the project
// may have written.
func (in *interp) setting(o types.Object, label string) value {
	v, ok := o.(*types.Var)
	if !ok || !isString(v.Type()) || strings.HasPrefix(label, entryMark) {
		return in.unk(label)
	}
	out := in.unk(settingMark + label)
	if text, ok := in.sl.usually(v.Origin()); ok {
		out = in.join(out, in.one(aStr{text}))
	}
	return out
}

// written is one text that the source gives a field.
type written struct {
	text string
	// constant: text is it. always: in a function that never leaves the field as
	// it was.
	constant, always bool
	in               *types.Func // nil outside of functions
}

// usually is the text a field has when nothing outside sets it: the one constant
// the program gives it, or the empty one where the program itself leaves it so.
func (s *slicer) usually(o types.Object) (string, bool) {
	var texts []string
	other, always := false, false
	for _, w := range s.written[o] {
		switch {
		case !s.used(w.in):
		case !w.constant:
			other, always = true, always || w.always
		case !slices.Contains(texts, w.text):
			texts = append(texts, w.text)
		}
	}
	if len(texts) == 1 {
		return texts[0], true
	}
	return "", len(texts) == 0 && other && !always
}

// used reports whether the program can come to a function. A method counts as
// used: an interface may call it. So does what a library exports.
func (s *slicer) used(fn *types.Func) bool {
	if fn == nil || fn.Signature().Recv() != nil {
		return true
	}
	if s.uses == nil {
		s.uses = map[*types.Func]bool{}
		s.scanUses()
	}
	return s.uses[fn.Origin()]
}

func (s *slicer) scanUses() {
	program := false
	for _, p := range s.info {
		program = program || p.Name == "main"
	}
	from := map[*types.Func][]*types.Func{} // what each function names
	var next []*types.Func
	for _, p := range s.info {
		if p.TypesInfo == nil {
			continue
		}
		for _, file := range p.Syntax {
			for _, d := range file.Decls {
				var by *types.Func
				if fd, ok := d.(*ast.FuncDecl); ok {
					by, _ = p.TypesInfo.Defs[fd.Name].(*types.Func)
					if by != nil && (fd.Recv != nil || by.Name() == "init" || by.Name() == "main" || !program && by.Exported()) {
						next = append(next, by)
					}
				}
				ast.Inspect(d, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						if fn, ok := p.TypesInfo.Uses[id].(*types.Func); ok && by == nil {
							next = append(next, fn.Origin())
						} else if ok {
							from[by] = append(from[by], fn.Origin())
						}
					}
					return true
				})
			}
		}
	}
	for len(next) > 0 {
		fn := next[len(next)-1]
		next = next[:len(next)-1]
		if !s.uses[fn] {
			s.uses[fn] = true
			next = append(next, from[fn]...)
		}
	}
}

// writes records what the source gives a field.
func (s *slicer) writes(o types.Object, w written) {
	if v, ok := o.(*types.Var); ok && isString(v.Type()) {
		s.written[v.Origin()] = append(s.written[v.Origin()], w)
	}
}

func textConstant(info *types.Info, e ast.Expr) (string, bool) {
	val := info.Types[e].Value
	if val == nil || val.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(val), true
}

// scanSettings records what the package gives its text fields.
func (s *slicer) scanSettings(p *packages.Package) {
	info := p.TypesInfo
	if info == nil {
		return
	}
	for _, file := range p.Syntax {
		sure := map[ast.Node]bool{} // the assignments that run whenever their function does
		var fn *types.Func
		visit := func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Body != nil {
					for _, stmt := range n.Body.List {
						if hasReturn(stmt) {
							break
						}
						sure[stmt] = true
					}
				}
			case *ast.StructType:
				for _, f := range n.Fields.List {
					if text, ok := defaultTag(f.Tag); ok {
						for _, name := range f.Names {
							s.writes(info.Defs[name], written{text: text, constant: true})
						}
					}
				}
			case *ast.CompositeLit:
				for _, elt := range n.Elts {
					if kv, ok := elt.(*ast.KeyValueExpr); ok {
						if key, ok := kv.Key.(*ast.Ident); ok {
							text, ok := textConstant(info, kv.Value)
							s.writes(info.Uses[key], written{text, ok, true, fn})
						}
					}
				}
			case *ast.AssignStmt:
				if n.Tok == token.DEFINE {
					return true
				}
				for i, l := range n.Lhs {
					sel, ok := ast.Unparen(l).(*ast.SelectorExpr)
					if !ok {
						continue
					}
					w := written{always: sure[n], in: fn}
					if len(n.Lhs) == len(n.Rhs) && n.Tok == token.ASSIGN {
						w.text, w.constant = textConstant(info, n.Rhs[i])
					}
					s.writes(info.Uses[sel.Sel], w)
				}
			}
			return true
		}
		for _, d := range file.Decls {
			fn = nil
			if fd, ok := d.(*ast.FuncDecl); ok {
				fn, _ = info.Defs[fd.Name].(*types.Func)
			}
			ast.Inspect(d, visit)
		}
	}
}

func hasReturn(n ast.Node) (found bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = true
		}
		return !found
	})
	return found
}

// defaultTag is the default a configuration library finds in a struct tag.
func defaultTag(tag *ast.BasicLit) (string, bool) {
	if tag == nil {
		return "", false
	}
	for _, key := range []string{"default", "envDefault", "env-default"} {
		if text, ok := reflect.StructTag(strings.Trim(tag.Value, "`")).Lookup(key); ok {
			return text, true
		}
	}
	return "", false
}

// usual leaves out the texts with a setting in them when the program gives
// others: those are where the routes are unless somebody changes the setting.
func (in *interp) usual(texts []string) []string {
	known := slices.DeleteFunc(slices.Clone(texts), hasSetting)
	if len(known) == 0 {
		return texts
	}
	return known
}

// fromSetting reports whether a value is a setting, or was made from one:
// url.Parse(siteURL), and what its methods give.
func (in *interp) fromSetting(v value) bool {
	return slices.ContainsFunc(v, func(id int32) bool {
		switch a := in.atoms[id].(type) {
		case aStr:
			return hasSetting(a.s)
		case aUnk:
			return strings.HasPrefix(a.label, settingMark)
		}
		return false
	})
}

func hasSetting(s string) bool { return strings.Contains(s, holeMark+settingMark) }

// withoutSettings is a path with each setting in it left empty.
func withoutSettings(path string) string {
	parts := strings.Split(path, holeMark)
	out := parts[0]
	for i := 1; i+1 < len(parts); i += 2 {
		if strings.HasPrefix(parts[i], settingMark) {
			if strings.HasSuffix(out, "/") {
				parts[i+1] = strings.TrimPrefix(parts[i+1], "/")
			}
		} else {
			out += holeMark + parts[i] + holeMark
		}
		out += parts[i+1]
	}
	return cmp.Or(out, "/")
}
