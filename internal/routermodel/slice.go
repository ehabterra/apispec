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
	runguard "github.com/ehabterra/apispec/internal/guard"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"sort"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
)

// slicer finds the part of the program that has to do with routers, so the rest
// is neither built nor read. What is left out is not forgotten: writers lists
// who may write a field or variable, and a value with a writer that was never
// read is reported as not known.
type slicer struct {
	prog    *ssa.Program
	tab     *table
	module  map[*types.Package]*ssa.Package
	info    map[*types.Package]*packages.Package
	scanned map[*ssa.Package]bool
	failed  bool // a package could not be built
	run     *runguard.Guard
	// unrolled counts the rounds read one by one. Each is read in a context of
	// its own, with what it makes kept apart, and maxRounds bounds only one
	// loop: nested and recursive loops multiply it (#1308).
	unrolled int
	cyclic   map[*ssa.Function]bool // see recursive
	// first marks the reading that is given up at its limits, and whole the one
	// that follows it.
	first, whole bool
	placed       int // places built for all routes, see firstPlaces
	meter        *meter

	funcs   []*ssa.Function
	known   map[*ssa.Function]bool
	callers map[*ssa.Function][]*ssa.Function
	through map[*ssa.Function][]*ssa.Function
	invokes []invoke
	methods map[string][]*ssa.Function
	direct  map[*ssa.Function]bool // makes a framework call itself
	serves  map[*ssa.Function]bool // calls ServeHTTP or another handler itself

	// routing functions reach a framework call; handing functions reach a call
	// of another handler.
	routing map[*ssa.Function]bool
	handing map[*ssa.Function]bool

	writers    map[types.Object][]*types.Func
	extWriters map[*types.TypeName][]*types.Func
	written    map[types.Object][]written
	uses       map[*types.Func]bool // see used
	handler    *types.Interface     // http.Handler
	routerIfcs []types.Type         // the framework types that are loaded
	bearers    []*ssa.Function      // methods in routing
	bearing    map[*types.TypeName]bool
	skipped    []Note // source that could not be read
	unbuilt    string // the first package that could not be read, as a reason

	texts  map[*types.Func][]*string // see constantTexts
	parsed map[string]*parsedFile
}

type invoke struct {
	from *ssa.Function
	ifc  *types.Interface
	name string
}

func newSlicer(pkgs []*packages.Package, tab *table, run *runguard.Guard) *slicer {
	s := &slicer{
		run:    run,
		tab:    tab,
		module: map[*types.Package]*ssa.Package{}, info: map[*types.Package]*packages.Package{}, scanned: map[*ssa.Package]bool{},
		known: map[*ssa.Function]bool{}, callers: map[*ssa.Function][]*ssa.Function{},
		methods: map[string][]*ssa.Function{}, direct: map[*ssa.Function]bool{}, serves: map[*ssa.Function]bool{},
		bearing: map[*types.TypeName]bool{}, writers: map[types.Object][]*types.Func{}, extWriters: map[*types.TypeName][]*types.Func{}, written: map[types.Object][]written{}, texts: map[*types.Func][]*string{}, parsed: map[string]*parsedFile{},
	}
	prog, ssaPkgs := s.createPackages(pkgs)
	s.prog = prog
	for i, p := range ssaPkgs {
		if p != nil {
			s.module[p.Pkg] = p
			s.info[p.Pkg] = pkgs[i]
		}
	}
	if p := prog.ImportedPackage("net/http"); p != nil {
		if o := p.Pkg.Scope().Lookup("Handler"); o != nil {
			s.handler, _ = o.Type().Underlying().(*types.Interface)
		}
	}
	for _, p := range prog.AllPackages() {
		fw := tab.framework(p.Pkg)
		if fw == nil {
			continue
		}
		for name := range fw.Types {
			if o, ok := p.Pkg.Scope().Lookup(name).(*types.TypeName); ok {
				s.routerIfcs = append(s.routerIfcs, types.NewPointer(o.Type()), o.Type())
			}
		}
	}
	for _, p := range pkgs {
		s.scanWrites(p)
		s.scanSettings(p)
	}
	for _, p := range s.routingPackages(pkgs) {
		s.build(p)
	}
	s.closeOver()
	return s
}

// withoutErrors returns the source of a package without the declarations that
// have a type error: a function loses the statement or its whole body, a
// variable loses its first value. Broken says where they are. An error in another package,
// or a missing embedded file, does not matter here, though go/packages marks
// everything above it as ill-typed.
func withoutErrors(p *packages.Package) (files []*ast.File, info *types.Info, broken []token.Pos) {
	var at []token.Pos
	for _, e := range p.TypeErrors {
		if !e.Soft {
			at = append(at, e.Pos)
		}
	}
	if len(at) == 0 {
		return p.Syntax, p.TypesInfo, nil
	}
	// After an import that failed (cgo's C), the uses of its names carry no error
	// of their own; they just mean nothing.
	for _, f := range p.Syntax {
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name != "_" {
				_, def := p.TypesInfo.Defs[id]
				if _, use := p.TypesInfo.Uses[id]; !def && !use {
					at = append(at, id.Pos())
				}
			}
			return true
		})
	}
	hit := func(n ast.Node) bool {
		return slices.ContainsFunc(at, func(pos token.Pos) bool { return n.Pos() <= pos && pos < n.End() })
	}
	for _, f := range p.Syntax {
		c := *f
		c.Decls = slices.Clone(f.Decls)
		for i, d := range c.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && hit(fd) {
				g := *fd
				g.Body = withoutStatements(fd.Body, hit)
				c.Decls[i] = &g
				broken = append(broken, fd.Pos())
			}
		}
		files = append(files, &c)
	}
	in := *p.TypesInfo
	in.InitOrder = slices.DeleteFunc(slices.Clone(in.InitOrder), func(v *types.Initializer) bool {
		if hit(v.Rhs) {
			broken = append(broken, v.Rhs.Pos())
			return true
		}
		return false
	})
	return files, &in, broken
}

// withoutStatements leaves out the statements that are hit. One that declares a
// name cannot be left out alone, because later ones use it: then the whole body is.
func withoutStatements(b *ast.BlockStmt, hit func(ast.Node) bool) *ast.BlockStmt {
	if b == nil || !hit(b) {
		return nil
	}
	c := *b
	c.List = nil
	for _, st := range b.List {
		if !hit(st) {
			c.List = append(c.List, st)
			continue
		}
		switch st := st.(type) {
		case *ast.ExprStmt:
		case *ast.AssignStmt:
			if st.Tok == token.DEFINE {
				return nil
			}
		default:
			return nil
		}
	}
	return &c
}

// createPackages is ssautil.Packages, but it leaves out only the declarations
// that have a type error.
func (s *slicer) createPackages(pkgs []*packages.Package) (*ssa.Program, []*ssa.Package) {
	var fset *token.FileSet
	for _, p := range pkgs {
		if p.Fset != nil {
			fset = p.Fset
		}
	}
	if fset == nil {
		fset = token.NewFileSet()
	}
	prog := ssa.NewProgram(fset, ssa.InstantiateGenerics)
	made := map[*types.Package]bool{}
	out := make([]*ssa.Package, len(pkgs))
	for i, p := range pkgs {
		if p.Types != nil && p.TypesInfo != nil && !made[p.Types] {
			files, info, broken := withoutErrors(p)
			for _, b := range broken {
				s.skipped = append(s.skipped, Note{Pos: fset.Position(b), Text: "a declaration with a type error was not read"})
			}
			made[p.Types] = true
			out[i] = prog.CreatePackage(p.Types, files, info, true)
		}
	}
	var imports func(list []*types.Package)
	imports = func(list []*types.Package) {
		for _, p := range list {
			if !made[p] {
				made[p] = true
				prog.CreatePackage(p, nil, nil, true)
				imports(p.Imports())
			}
		}
	}
	for _, p := range pkgs {
		if p.Types != nil {
			imports(p.Types.Imports())
		}
	}
	return prog, out
}

// routingPackages lists the packages that name a framework call or router type,
// and every package that imports one of them.
func (s *slicer) routingPackages(pkgs []*packages.Package) []*ssa.Package {
	need := map[*types.Package]bool{}
	for _, p := range pkgs {
		if p.Types == nil || p.TypesInfo == nil {
			continue
		}
		for _, o := range p.TypesInfo.Uses {
			if s.namesRouter(o) {
				need[p.Types] = true
				break
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, p := range pkgs {
			if p.Types == nil || need[p.Types] {
				continue
			}
			for _, i := range p.Types.Imports() {
				if need[i] {
					need[p.Types] = true
					changed = true
					break
				}
			}
		}
	}
	var out []*ssa.Package
	for _, p := range pkgs {
		if need[p.Types] && s.module[p.Types] != nil {
			out = append(out, s.module[p.Types])
		}
	}
	return out
}

func (s *slicer) namesRouter(o types.Object) bool {
	fw := s.tab.framework(o.Pkg())
	if fw == nil {
		return false
	}
	switch o := o.(type) {
	case *types.TypeName:
		return fw.Types[o.Name()] != ""
	case *types.Func:
		sig := o.Type().(*types.Signature)
		if sig.Recv() == nil {
			return fw.call("", o.Name()) != nil
		}
		k, ok := s.tab.kindOf(sig.Recv().Type())
		return ok && fw.call(k.kind, o.Name()) != nil
	}
	return false
}

// recursive reports that fn reaches itself over the calls that are known.
func (s *slicer) recursive(fn *ssa.Function) bool {
	if is, done := s.cyclic[fn]; done {
		return is
	}
	if s.cyclic == nil {
		s.cyclic = map[*ssa.Function]bool{}
	}
	seen := map[*ssa.Function]bool{}
	work := slices.Clone(s.callers[fn])
	for len(work) > 0 && !seen[fn] {
		s.run.Check()
		f := work[len(work)-1]
		work = work[:len(work)-1]
		if !seen[f] {
			seen[f] = true
			work = append(work, s.callers[f]...)
		}
	}
	s.cyclic[fn] = seen[fn]
	return seen[fn]
}

// spent reports that no more rounds are read one by one: loops are read as a
// whole, as those whose end is not known are.
func (s *slicer) spent() bool { return s.unrolled >= maxUnrolled }

// unroll counts one round read by itself, and gives the first reading up when
// there are more of them than it reads.
func (s *slicer) unroll() {
	s.unrolled++
	if s.first && s.unrolled > firstRounds {
		panic(overLimit{})
	}
}

// build makes the SSA form of a package and records its calls. It is also used
// later, for a package that turns out to hold a small helper.
func (s *slicer) build(p *ssa.Package) {
	s.run.Check()
	if p == nil || s.scanned[p] || s.failed {
		return
	}
	if !s.buildSSA(p) {
		// Packages wait for each other's generic functions while they are built.
		// After a failure the next one could wait for ever.
		s.failed = true
		return
	}
	s.scanned[p] = true
	// A package that is found while the program is read can hold middleware too.
	marks := len(s.direct) + len(s.serves)
	defer func() {
		if s.routing != nil && len(s.direct)+len(s.serves) > marks {
			s.closeOver()
		}
	}()
	var names []string
	for n := range p.Members {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		switch m := p.Members[n].(type) {
		case *ssa.Function:
			s.add(m)
		case *ssa.Type:
			named, ok := types.Unalias(m.Type()).(*types.Named)
			if !ok {
				continue
			}
			for i := 0; i < named.NumMethods(); i++ {
				s.add(s.prog.FuncValue(named.Method(i)))
			}
		}
	}
}

// buildSSA survives a package the SSA builder cannot handle.
func (s *slicer) buildSSA(p *ssa.Package) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			s.skipped = append(s.skipped, Note{Pos: token.Position{Filename: p.Pkg.Path()}, Text: "the package could not be built and was not read"})
			s.unbuilt = cmp.Or(s.unbuilt, "package "+p.Pkg.Path()+" could not be read")
		}
	}()
	p.Build()
	return true
}

func (s *slicer) add(fn *ssa.Function) {
	s.run.Check()
	if fn == nil || s.known[fn] || len(fn.Blocks) == 0 {
		return
	}
	s.known[fn] = true
	s.funcs = append(s.funcs, fn)
	if fn.Signature.Recv() != nil {
		s.methods[fn.Name()] = append(s.methods[fn.Name()], fn)
	}
	var ops [10]*ssa.Value
	for _, b := range fn.Blocks {
		for _, ins := range b.Instrs {
			for _, op := range ins.Operands(ops[:0]) {
				if g, ok := (*op).(*ssa.Function); ok {
					s.ref(fn, g)
				}
			}
			ci, ok := ins.(ssa.CallInstruction)
			if !ok {
				if st, ok := ins.(*ssa.Store); ok && s.isHandler(st.Val.Type()) {
					if fa, ok := st.Addr.(*ssa.FieldAddr); ok && s.isExternalStruct(fa.X.Type()) {
						s.direct[fn] = true
					}
				}
				continue
			}
			s.addCall(fn, ci.Common())
		}
	}
	for _, a := range fn.AnonFuncs {
		s.add(a)
	}
}

func (s *slicer) ref(from, to *ssa.Function) {
	s.callers[to] = append(s.callers[to], from)
	// An instance of a generic function, or the wrapper of a method value,
	// belongs to no package and is only found where it is used.
	if to.Synthetic != "" {
		s.add(to)
	}
}

func (s *slicer) addCall(fn *ssa.Function, c *ssa.CallCommon) {
	if c.IsInvoke() {
		name := c.Method.Name()
		if name == "ServeHTTP" {
			s.serves[fn] = true
		}
		if k, ok := s.tab.kindOf(c.Value.Type()); ok {
			if k.fw.call(k.kind, name) != nil {
				s.direct[fn] = true
			}
			return
		}
		ifc, ok := c.Value.Type().Underlying().(*types.Interface)
		if !ok {
			return
		}
		s.invokes = append(s.invokes, invoke{fn, ifc, name})
		for _, t := range s.routerIfcs { // an interface of the project a router fits
			if k, _ := s.tab.kindOf(t); k.fw != nil && k.fw.call(k.kind, name) != nil && types.Implements(t, ifc) {
				s.direct[fn] = true
				break
			}
		}
		return
	}
	g := c.StaticCallee()
	if g == nil {
		if s.isHandlerSig(c.Signature()) {
			s.serves[fn] = true
		}
		return
	}
	if g.Name() == "ServeHTTP" {
		s.serves[fn] = true
	}
	if o, ok := g.Object().(*types.Func); ok && s.namesRouter(o) {
		s.direct[fn] = true
	}
	if len(g.Blocks) == 0 && s.source(g) == nil && s.handler != nil { // a server is started
		for i := 0; i < g.Signature.Params().Len(); i++ {
			if types.Identical(g.Signature.Params().At(i).Type().Underlying(), s.handler) {
				s.direct[fn] = true
			}
		}
	}
}

// closeOver finds every function that reaches a framework call, and every one
// that reaches a call of another handler.
func (s *slicer) closeOver() {
	through := map[*ssa.Function][]*ssa.Function{} // callers through an interface
	for _, iv := range s.invokes {
		s.run.Check()
		for _, m := range s.methods[iv.name] {
			if types.Implements(m.Signature.Recv().Type(), iv.ifc) {
				through[m] = append(through[m], iv.from)
			}
		}
	}
	up := func(seed map[*ssa.Function]bool) map[*ssa.Function]bool {
		out := map[*ssa.Function]bool{}
		var work []*ssa.Function
		for f := range seed {
			work = append(work, f)
		}
		for len(work) > 0 {
			s.run.Check()
			f := work[len(work)-1]
			work = work[:len(work)-1]
			if out[f] {
				continue
			}
			out[f] = true
			work = append(work, s.callers[f]...)
			work = append(work, through[f]...)
		}
		return out
	}
	s.routing, s.handing = up(s.direct), up(s.serves)
	s.bearers, s.through = nil, through
	clear(s.bearing)
	for _, fn := range s.funcs {
		if s.routing[fn] && fn.Signature.Recv() != nil {
			s.bearers = append(s.bearers, fn)
		}
	}
}

// bears reports a type with a method that registers routes. What a function of
// such a type returns decides which routes there are, so it is always read.
func (s *slicer) bears(t types.Type) bool {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || s.module[n.Obj().Pkg()] == nil {
		return false
	}
	b, seen := s.bearing[n.Obj()]
	if !seen {
		b = len(s.routingMethods(n, "")) > 0
		s.bearing[n.Obj()] = b
	}
	return b
}

// routingMethods lists the methods that register routes and that a value of type
// t may have; name "" means any.
func (s *slicer) routingMethods(t types.Type, name string) (out []*ssa.Function) {
	ifc, isIfc := t.Underlying().(*types.Interface)
	for _, m := range s.bearers {
		if name != "" && m.Name() != name {
			continue
		}
		recv := m.Signature.Recv().Type()
		if isIfc {
			if o, _, _ := types.LookupFieldOrMethod(t, false, m.Pkg.Pkg, m.Name()); o != nil && types.Implements(recv, ifc) {
				out = append(out, m)
			}
			continue
		}
		if p, ok := types.Unalias(recv).(*types.Pointer); ok {
			recv = p.Elem()
		}
		if types.Identical(recv, t) {
			out = append(out, m)
		}
	}
	return out
}

// source returns the project package a function is written in, or nil.
func (s *slicer) source(fn *ssa.Function) *ssa.Package {
	if fn.Origin() != nil {
		fn = fn.Origin()
	}
	for fn.Parent() != nil {
		fn = fn.Parent()
	}
	if fn.Pkg != nil {
		return s.module[fn.Pkg.Pkg]
	}
	if o := fn.Object(); o != nil {
		return s.module[o.Pkg()]
	}
	return nil
}

func (s *slicer) isExternalStruct(t types.Type) bool {
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && s.module[n.Obj().Pkg()] == nil
}

// isHandler reports whether a value of type t answers requests.
func (s *slicer) isHandler(t types.Type) bool {
	if sig, ok := t.Underlying().(*types.Signature); ok {
		return s.isHandlerSig(sig)
	}
	if s.handler == nil {
		return false
	}
	if i, ok := t.Underlying().(*types.Interface); ok {
		return i.NumMethods() > 0 && types.Implements(t, s.handler)
	}
	return types.Implements(t, s.handler)
}

// isHandlerSig accepts func(http.ResponseWriter, *http.Request), and a function
// of one framework context (gin, echo, fiber).
func (s *slicer) isHandlerSig(sig *types.Signature) bool {
	named := func(t types.Type) (string, *types.Package) {
		if p, ok := types.Unalias(t).(*types.Pointer); ok {
			t = p.Elem()
		}
		if n, ok := types.Unalias(t).(*types.Named); ok {
			return n.Obj().Name(), n.Obj().Pkg()
		}
		return "", nil
	}
	switch sig.Params().Len() {
	case 1:
		name, pkg := named(sig.Params().At(0).Type())
		return (name == "Context" || name == "Ctx") && s.tab.framework(pkg) != nil
	case 2:
		a, pa := named(sig.Params().At(0).Type())
		b, pb := named(sig.Params().At(1).Type())
		return a == "ResponseWriter" && b == "Request" && pa != nil && pb != nil && pa.Path() == "net/http" && pb.Path() == "net/http"
	}
	return false
}

// scanWrites records which declared function writes each field and package
// variable, and which hands a struct of a type to code outside the project. It
// reads the syntax, so it covers packages that are never built.
func (s *slicer) scanWrites(p *packages.Package) {
	if p.TypesInfo == nil {
		return
	}
	for _, file := range p.Syntax {
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			fn, _ := p.TypesInfo.Defs[fd.Name].(*types.Func)
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					if n.Tok != token.DEFINE {
						for _, l := range n.Lhs {
							s.wrote(p.TypesInfo, l, fn)
						}
					}
				case *ast.RangeStmt:
					if n.Tok == token.ASSIGN {
						s.wrote(p.TypesInfo, n.Key, fn)
						s.wrote(p.TypesInfo, n.Value, fn)
					}
				case *ast.UnaryExpr:
					if n.Op == token.AND {
						s.wrote(p.TypesInfo, n.X, fn)
					}
				case *ast.CallExpr:
					s.handedOut(p.TypesInfo, n, fn)
				}
				return true
			})
		}
	}
}

func (s *slicer) wrote(info *types.Info, e ast.Expr, fn *types.Func) {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.IndexExpr:
			e = x.X
			continue
		case *ast.StarExpr:
			e = x.X
			continue
		case *ast.SelectorExpr:
			if sel := info.Selections[x]; sel != nil {
				if sel.Kind() == types.FieldVal {
					s.addWriter(sel.Obj(), fn)
				}
			} else {
				s.addWriter(info.Uses[x.Sel], fn)
			}
		case *ast.Ident:
			s.addWriter(info.Uses[x], fn)
		}
		return
	}
}

func (s *slicer) addWriter(o types.Object, fn *types.Func) {
	v, ok := o.(*types.Var)
	if !ok || !v.IsField() && (v.Pkg() == nil || v.Parent() != v.Pkg().Scope()) {
		return
	}
	o = v.Origin()
	if ws := s.writers[o]; len(ws) == 0 || ws[len(ws)-1] != fn {
		s.writers[o] = append(ws, fn)
	}
}

func (s *slicer) handedOut(info *types.Info, c *ast.CallExpr, fn *types.Func) {
	var o types.Object
	switch f := ast.Unparen(c.Fun).(type) {
	case *ast.Ident:
		o = info.Uses[f]
	case *ast.SelectorExpr:
		o = info.Uses[f.Sel]
	}
	f, ok := o.(*types.Func)
	if !ok || f.Pkg() == nil || s.module[f.Pkg()] != nil || readers[f.Pkg().Path()] || s.tab.framework(f.Pkg()) != nil {
		return
	}
	for _, a := range c.Args {
		p, ok := info.TypeOf(a).(*types.Pointer)
		if !ok {
			continue
		}
		if n, ok := types.Unalias(p.Elem()).(*types.Named); ok && s.module[n.Obj().Pkg()] != nil {
			s.extWriters[n.Obj()] = append(s.extWriters[n.Obj()], fn)
		}
	}
}
