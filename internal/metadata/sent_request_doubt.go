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

type sentProgram struct {
	scans    []*sentScan
	altered  map[*types.Var]bool
	touched  map[*types.Var][]*sentScan
	params   map[*types.Var]sentParam
	bodies   map[*types.Func]sentBody
	methods  map[string][]*types.Func
	abstract map[string][]sentCall
	urls     map[*ast.CallExpr]map[string]bool
}

type sentHandOver struct {
	fn   *types.Func
	part ast.Expr
}

type sentBody struct {
	scan *sentScan
	decl *ast.FuncDecl
}

type sentCall struct {
	scan *sentScan
	call *ast.CallExpr
}

const receiverIndex = -1

type sentParam struct {
	fn    *types.Func
	index int
}

type sourceExpr struct {
	scan *sentScan
	expr ast.Expr
	in   *types.Func
}

func newSentProgram() *sentProgram {
	return &sentProgram{
		altered:  map[*types.Var]bool{},
		touched:  map[*types.Var][]*sentScan{},
		params:   map[*types.Var]sentParam{},
		bodies:   map[*types.Func]sentBody{},
		methods:  map[string][]*types.Func{},
		abstract: map[string][]sentCall{},
		urls:     map[*ast.CallExpr]map[string]bool{},
	}
}

func (p *sentProgram) scan(files map[string]*ast.File, infos map[*ast.File]*types.Info) {
	s := &sentScan{
		program:   p,
		writes:    map[*types.Var][]ast.Expr{},
		handed:    map[*types.Var][]ast.Expr{},
		passed:    map[*types.Var][]ast.Expr{},
		anonymous: map[string]bool{},
		decls:     map[*types.Func]*ast.FuncDecl{},
		loose:     map[*types.Var]bool{},
	}
	var last *types.Info
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file := files[name]
		unsafe := slices.ContainsFunc(file.Imports, func(i *ast.ImportSpec) bool { return i.Path.Value == `"unsafe"` })
		s.partial = s.partial || unsafe || infos[file] == nil
		if s.info = infos[file]; s.info == nil {
			continue
		}
		last = s.info
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && s.info.Defs[fn.Name] != nil {
				s.pkg = s.info.Defs[fn.Name].Pkg()
			}
		}
		ast.Inspect(file, s.visit)
	}
	if s.info = last; last != nil {
		s.partial = s.partial || checkedFiles(last) > len(files)
		p.scans = append(p.scans, s)
	}
}

func (p *sentProgram) record(m *Metadata, fset *token.FileSet) {
	p.spreadAltered()
	for _, s := range p.scans {
		if !s.partial && !s.overwritten {
			p.recordReads(m, s, fset)
		}
	}
}

func (s *sentScan) touch(v *types.Var) {
	if scans := s.program.touched[v]; len(scans) == 0 || scans[len(scans)-1] != s {
		s.program.touched[v] = append(scans, s)
	}
}

func (p *sentProgram) sources(v *types.Var) []sourceExpr {
	return p.gather(v, func(s *sentScan) []ast.Expr { return slices.Concat(s.writes[v], s.handed[v], s.passed[v]) }, p.arguments(v))
}

func (p *sentProgram) changes(v *types.Var) []sourceExpr {
	return p.gather(v, func(s *sentScan) []ast.Expr { return slices.Concat(s.writes[v], s.handed[v]) }, nil)
}

func (p *sentProgram) held(v *types.Var) []sourceExpr {
	return p.gather(v, func(s *sentScan) []ast.Expr { return slices.Concat(s.writes[v], s.passed[v]) }, p.arguments(v))
}

func (p *sentProgram) understood(fn *types.Func) bool {
	if fn.Pkg() == nil || fn.Pkg().Path() == "net/http" {
		return true
	}
	return slices.ContainsFunc(p.implementations(fn), func(f *types.Func) bool { return p.bodies[f].decl != nil })
}

func (p *sentProgram) implementations(fn *types.Func) []*types.Func {
	if recv := fn.Signature().Recv(); recv == nil || !types.IsInterface(recv.Type()) {
		return []*types.Func{fn}
	}
	var out []*types.Func
	for _, method := range p.methods[fn.Name()] {
		if answersFor(method, fn) {
			out = append(out, method)
		}
	}
	return out
}

func (p *sentProgram) gather(v *types.Var, values func(*sentScan) []ast.Expr, out []sourceExpr) []sourceExpr {
	for _, s := range p.touched[v] {
		for _, value := range values(s) {
			out = append(out, sourceExpr{scan: s, expr: value})
		}
	}
	return out
}

func (p *sentProgram) arguments(v *types.Var) []sourceExpr {
	param, ok := p.params[v]
	if !ok || param.fn.Signature().Recv() == nil {
		return nil
	}
	var out []sourceExpr
	for _, at := range p.abstract[param.fn.Name()] {
		if !answersFor(param.fn, at.scan.callee(at.call)) {
			continue
		}
		on, args := at.scan.receiver(at.call)
		if param.index == receiverIndex && on != nil {
			out = append(out, sourceExpr{scan: at.scan, expr: on})
			continue
		}
		for i, arg := range args {
			if i == param.index || param.index != receiverIndex && i > param.index && param.fn.Signature().Variadic() {
				out = append(out, sourceExpr{scan: at.scan, expr: arg})
			}
		}
	}
	return out
}

func (p *sentProgram) returned(fn *types.Func) []sourceExpr {
	var out []sourceExpr
	for _, candidate := range p.implementations(fn) {
		body := p.bodies[candidate]
		if body.decl == nil || body.decl.Body == nil {
			continue
		}
		ast.Inspect(body.decl.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				for _, value := range n.Results {
					out = append(out, sourceExpr{scan: body.scan, expr: value, in: candidate})
				}
			}
			return true
		})
		for result := range candidate.Signature().Results().Variables() {
			for _, value := range body.scan.writes[result] {
				out = append(out, sourceExpr{scan: body.scan, expr: value, in: candidate})
			}
		}
	}
	return out
}

func (p *sentProgram) spreadAltered() {
	type item struct {
		sourceExpr
		returned bool
	}
	seen := map[types.Object]bool{}
	var pending []item
	for _, s := range p.scans {
		for _, expr := range s.changed {
			pending = append(pending, item{sourceExpr{scan: s, expr: expr}, false})
		}
		for _, over := range s.handedOn {
			if !p.understood(over.fn) {
				pending = append(pending, item{sourceExpr{scan: s, expr: over.part}, false})
			}
		}
	}
	for len(pending) > 0 {
		next := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		v, call := next.scan.path(next.expr)
		var from []sourceExpr
		returned := next.returned
		switch {
		case call != nil:
			if fn := next.scan.callee(call); fn != nil && !seen[fn] {
				seen[fn] = true
				from, returned = p.returned(fn), true
			}
		case v == nil || p.altered[v]:
		case returned && !v.IsField():
			if !seen[v] {
				seen[v] = true
				from = p.held(v)
			}
		default:
			p.altered[v] = true
			from, returned = p.held(v), false
		}
		for _, source := range from {
			if source.expr != nil && source.scan.isPart(source.expr) {
				pending = append(pending, item{source, returned})
			}
		}
	}
}

func (p *sentProgram) urlTypes(s *sentScan, calls []*ast.CallExpr) ([]string, bool) {
	found := map[string]bool{}
	for _, call := range calls {
		if _, ok := p.urls[call]; !ok {
			p.urls[call] = p.typesBehind(s, call)
		}
		if p.urls[call] == nil {
			return nil, false
		}
		maps.Copy(found, p.urls[call])
	}
	return slices.Sorted(maps.Keys(found)), true
}

func (p *sentProgram) typesBehind(s *sentScan, call *ast.CallExpr) map[string]bool {
	w := urlSources{program: p, seen: map[sourceStep]bool{}, found: map[string]bool{}}
	if url := s.urlArgument(call); url >= 0 && url < len(call.Args) {
		w.next = []sourceExpr{{scan: s, expr: call.Args[url]}}
	}
	for hop := 0; hop < maxSourceHops && len(w.next) > 0; hop++ {
		current := w.next
		w.next = nil
		for _, source := range current {
			w.expr(source)
		}
	}
	if w.unread || len(w.next) > 0 {
		return nil
	}
	return w.found
}

const maxSourceHops = 16

type urlSources struct {
	program *sentProgram
	seen    map[sourceStep]bool
	found   map[string]bool
	next    []sourceExpr
	// unread is set by a source nothing here can follow: a function value's
	// result, or what a channel delivers.
	unread bool
}

type sourceStep struct {
	at     types.Object
	inside *types.Func
}

func (w *urlSources) expr(source sourceExpr) {
	if source.expr == nil {
		return
	}
	s := source.scan
	ast.Inspect(source.expr, func(n ast.Node) bool {
		if value, ok := n.(ast.Expr); ok && !holdsText(s.info.TypeOf(value)) {
			return false
		}
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.SelectorExpr:
			w.typed(s, n)
			if field := s.field(n); field != nil {
				w.variable(field, nil)
				return !s.declared(field)
			}
		case *ast.CallExpr:
			w.typed(s, n)
			switch fn := s.callee(n); {
			case fn == nil:
				called := s.info.Types[n.Fun]
				w.unread = w.unread || !called.IsType() && !called.IsBuiltin()
			case w.enter(fn, nil):
				w.next = append(w.next, w.program.returned(fn)...)
			}
		case *ast.UnaryExpr:
			w.unread = w.unread || n.Op == token.ARROW
		case *ast.Ident:
			w.typed(s, n)
			if v, ok := s.info.Uses[n].(*types.Var); ok && !v.IsField() {
				w.variable(v.Origin(), source.in)
			}
		}
		return true
	})
}

func holdsText(t types.Type) bool {
	return t == nil || !types.Identical(t, types.Universe.Lookup("error").Type()) && !types.Identical(t.Underlying(), types.Typ[types.Bool])
}

func (w *urlSources) typed(s *sentScan, expr ast.Expr) {
	t := types.Unalias(s.info.TypeOf(expr))
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	if named, ok := t.(*types.Named); ok {
		w.found[types.TypeString(named, nil)] = true
	}
}

func (w *urlSources) variable(v *types.Var, inside *types.Func) {
	param, isParam := w.program.params[v]
	bound := isParam && param.fn == inside
	if v.IsField() || isParam && !bound || v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
		inside = nil
	}
	if !w.enter(v, inside) {
		return
	}
	sources := w.program.sources
	if bound {
		sources = w.program.changes
	}
	for _, value := range sources(v) {
		value.in = inside
		w.next = append(w.next, value)
	}
}

func (w *urlSources) enter(at types.Object, inside *types.Func) bool {
	step := sourceStep{at, inside}
	if w.seen[step] {
		return false
	}
	w.seen[step] = true
	return true
}

func (s *sentScan) alter(target, value ast.Expr) {
	var part ast.Expr
	switch target := target.(type) {
	case *ast.SelectorExpr:
		part = target.X
		if isRequestValue(s.info.TypeOf(part)) && target.Sel.Name != "URL" && target.Sel.Name != "Header" {
			return
		}
	case *ast.IndexExpr:
		part = target.X
	}
	if sel, ok := target.(*ast.SelectorExpr); !ok || !s.declared(s.field(sel)) {
		s.handTo(part, value)
	}
	if s.isPart(part) {
		s.changed = append(s.changed, part)
	}
}

func (s *sentScan) hand(call *ast.CallExpr) {
	var parts []ast.Expr
	for _, arg := range call.Args {
		if s.isPart(arg) {
			parts = append(parts, arg)
		}
	}
	if len(parts) > 1 {
		s.changed = append(s.changed, parts...)
	}
	fn := s.callee(call)
	if fn == nil {
		if !s.info.Types[call.Fun].IsType() && !s.info.Types[call.Fun].IsBuiltin() {
			s.changed = append(s.changed, parts...)
		}
		return
	}
	if len(parts) == 1 && slices.ContainsFunc(call.Args, func(arg ast.Expr) bool { return arg != parts[0] && s.info.Types[arg].Value == nil }) {
		s.handedOn = append(s.handedOn, sentHandOver{fn: fn, part: parts[0]})
	}
	recv := fn.Signature().Recv()
	if recv != nil && types.IsInterface(recv.Type()) {
		s.program.abstract[fn.Name()] = append(s.program.abstract[fn.Name()], sentCall{s, call})
	}
	args := call.Args
	if recv != nil {
		var on ast.Expr
		if on, args = s.receiver(call); on != nil {
			s.pass(recv, on)
		}
	}
	params := fn.Signature().Params()
	for i, arg := range args {
		if at := min(i, params.Len()-1); at >= 0 {
			s.pass(params.At(at), arg)
		}
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && fn.Pkg() != s.pkg && recv != nil {
		s.handTo(sel.X, call.Args...)
	}
}

func (s *sentScan) receiver(call *ast.CallExpr) (ast.Expr, []ast.Expr) {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil, call.Args
	}
	if selection := s.info.Selections[sel]; selection != nil && selection.Kind() == types.MethodExpr {
		if len(call.Args) == 0 {
			return nil, nil
		}
		return call.Args[0], call.Args[1:]
	}
	return sel.X, call.Args
}

func (s *sentScan) pass(param *types.Var, value ast.Expr) {
	s.touch(param)
	s.passed[param] = append(s.passed[param], value)
}

func (s *sentScan) handTo(target ast.Expr, values ...ast.Expr) {
	if v, _ := s.path(target); v != nil {
		s.touch(v)
		s.handed[v] = append(s.handed[v], values...)
	}
}

func (s *sentScan) path(expr ast.Expr) (*types.Var, *ast.CallExpr) {
	for {
		switch e := ast.Unparen(expr).(type) {
		case *ast.SelectorExpr:
			if field := s.field(e); s.declared(field) {
				return field, nil
			}
			expr = e.X
		case *ast.StarExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.UnaryExpr:
			expr = e.X
		case *ast.CallExpr:
			return nil, e
		case *ast.Ident:
			if v, ok := s.info.ObjectOf(e).(*types.Var); ok {
				return v.Origin(), nil
			}
			return nil, nil
		default:
			return nil, nil
		}
	}
}

func (s *sentScan) declare(fn *types.Func, decl *ast.FuncDecl) {
	s.decls[fn] = decl
	s.program.bodies[fn] = sentBody{s, decl}
	if fn.Signature().Recv() != nil {
		s.program.methods[fn.Name()] = append(s.program.methods[fn.Name()], fn)
		s.program.params[fn.Signature().Recv()] = sentParam{fn: fn, index: receiverIndex}
	}
	index := 0
	for param := range fn.Signature().Params().Variables() {
		s.program.params[param] = sentParam{fn: fn, index: index}
		index++
	}
}

func answersFor(method, abstract *types.Func) bool {
	recv := abstract.Signature().Recv()
	return recv != nil && types.IsInterface(recv.Type()) && method.Signature().Recv() != nil &&
		method.Name() == abstract.Name() && method.Signature().Params().Len() == abstract.Signature().Params().Len()
}

func (s *sentScan) declared(field *types.Var) bool {
	return field != nil && field.Pkg() == s.pkg
}

func (s *sentScan) isPart(expr ast.Expr) bool {
	if sel, ok := ast.Unparen(expr).(*ast.SelectorExpr); ok {
		if field := s.field(sel); field != nil && !s.declared(field) && !isRequestValue(s.info.TypeOf(sel.X)) && !isResponseRequest(field) {
			return false
		}
	}
	return isRequestPart(s.info.TypeOf(expr))
}

func isRequestValue(t types.Type) bool {
	return t != nil && (isRequestPointer(t) || isHTTPType(t, "Request"))
}

func isRequestPart(t types.Type) bool {
	if t == nil {
		return false
	}
	if isRequestValue(t) || isHTTPType(t, "Header") {
		return true
	}
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "net/url" && named.Obj().Name() == "URL"
}
