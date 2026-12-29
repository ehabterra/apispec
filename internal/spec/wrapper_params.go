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

package spec

import (
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// paramIndex answers the question wrapper detection turns on: does this argument
// come from one of the enclosing method's own PARAMETERS, and which one?
//
// That is the whole distinction between a router wrapper and an ordinary
// registration helper. `r.chiRouter.Method(methods, r.getPattern(pattern), h)`
// forwards `methods`, `pattern` and `h` — so the method is a registrar whose
// caller supplies the route. `r.Get("/users", listUsers)` names them, and
// describes one route rather than a way of registering routes (issue #235).
type paramIndex struct {
	meta *metadata.Metadata
	// byMethod caches a method's parameter names in declaration order.
	byMethod map[string][]string
	// variadicAt caches, per method, whether each parameter position is
	// variadic — see isVariadic.
	variadic map[string][]bool
}

func newParamIndex(meta *metadata.Metadata) *paramIndex {
	return &paramIndex{
		meta:     meta,
		byMethod: map[string][]string{},
		variadic: map[string][]bool{},
	}
}

// isVariadic reports whether the wrapper method's parameter at idx is declared
// `...T` rather than `[]T`.
//
// The two are a genuinely different fact and the derivation turns on it: a
// wrapper forwarding a variadic chain — `func (r *Router) Get(path string,
// handlers ...gin.HandlerFunc)` calling `r.engine.GET(path, handlers...)` —
// derives from an inner call of exactly TWO arguments, so the handler's position
// is recorded as a fixed index 1. A later three-argument call through the wrapper
// then reads index 1 and finds the MIDDLEWARE, documenting the whole operation
// from it: the middleware's doc comment as the summary, its parameter reads as
// the operation's, and the real handler's body and responses missing
// (issues #416, #386).
//
// Issue #416 filed this as blocked on a metadata gap, on the grounds that
// `...T` collapses to `[]T` in the type model and survives only in the rendered
// signature string — which golden rule #2 forbids parsing. That is true of
// TypeRef, and it is not the whole picture: the parameter's own CallArgument in
// the recorded signature keeps KindEllipsis, distinct from the KindArrayType a
// `[]T` parameter gets. The fact is already recorded, on the parameter rather
// than on the type, which is where the issue itself guessed it would belong.
func (p *paramIndex) isVariadic(w *wrapperMethod, idx int) bool {
	if p == nil || w == nil || idx < 0 {
		return false
	}
	key := w.fqRecv() + "." + w.name
	flags, ok := p.variadic[key]
	if !ok {
		if m := p.methodOf(w); m != nil {
			flags = make([]bool, 0, len(m.Signature.Args))
			for _, param := range m.Signature.Args {
				flags = append(flags, param.GetKind() == metadata.KindEllipsis)
			}
		}
		p.variadic[key] = flags
	}
	return idx < len(flags) && flags[idx]
}

// wrapperExprDepth bounds the walk over one argument expression. Real forwarding
// is shallow (`r.getPattern(pattern)`, `h[len(h)-1]`); the bound only stops a
// pathological expression.
const wrapperExprDepth = 6

// wrapperAssignHops bounds how far a local is followed back towards a parameter.
// A wrapper that unwraps a variadic `...any` needs two — gitea's does
// `fn := h[len(h)-1].(type)` and then `handlerFunc = fn` — and a few more cost
// nothing, since each hop is a map lookup on assignments already recorded.
const wrapperAssignHops = 4

// indexOf returns the parameter position an argument comes from.
//
// Three shapes count, all of them "the caller supplied this value":
//
//	Get(pattern, h...)          -> the argument IS the parameter
//	r.getPattern(pattern)       -> the parameter is passed through a call
//	h[len(h)-1] via a local var -> the parameter reaches it by assignment
//
// A value the method made up itself resolves to nothing, which is what keeps an
// ordinary registration helper from being read as a wrapper.
func (p *paramIndex) indexOf(w *wrapperMethod, arg *metadata.CallArgument) (int, bool) {
	if p == nil || w == nil || arg == nil {
		return 0, false
	}
	params := p.paramsOf(w)
	if len(params) == 0 {
		return 0, false
	}

	// Directly, through the expression the argument is built from, and then back
	// through the assignments that produced any local it mentions. A wrapper that
	// unwraps a variadic handler takes two hops to reach the parameter:
	// `handlerFunc = fn`, `fn = h[len(h)-1].(T)`.
	//
	// A local sharing a parameter's name matches only when it was made from that
	// parameter (madeFromParam). What else it was made from is followed as for
	// any local, except a field or a function that shares a parameter's name.
	idents := namedIn(arg, wrapperExprDepth)
	seen := map[string]bool{}
	for hop := 0; hop < wrapperAssignHops && len(idents) > 0; hop++ {
		for _, ident := range idents {
			i := slices.Index(params, ident.GetName())
			if i >= 0 && (!ident.Local || madeFromParam(p.writesOf(w, ident.GetName()), ident.GetName())) {
				return i, true
			}
		}
		var next []*metadata.CallArgument
		for _, ident := range idents {
			name := ident.GetName()
			if seen[name] {
				continue
			}
			seen[name] = true
			shadows := slices.Contains(params, name)
			for _, assign := range p.writesOf(w, name) {
				// What a range variable is an element of is several values, so it
				// is followed only to tell a local from the parameter it is named
				// like.
				if (shadows && !assign.Shadow) || (!shadows && assign.Range) {
					continue
				}
				value := assign.Value
				for _, from := range namedIn(&value, wrapperExprDepth) {
					if shadows && (from.GetName() == name || (slices.Contains(params, from.GetName()) && !from.Param && !from.Local)) {
						continue
					}
					next = append(next, from)
				}
			}
		}
		idents = next
	}
	return 0, false
}

// valueIndexOf returns the parameter position an argument IS, where indexOf
// settles for one it mentions.
//
// indexOf's rule — any identifier in the expression, through any assignment —
// is right for the roles a caller's value merely flows into: the path reaches
// the inner call through `r.getPattern(pattern)`, the handler through
// `h[len(h)-1]` and two locals, and a status through whatever the method computes
// from it (an error mapper's `api.Status` is resolved from the caller's error at
// the call site). It is wrong for a VALUE role, where the call site substitutes
// its own argument for the inner one wholesale:
//
//	func (rt *R) normalize(w http.ResponseWriter, req *http.Request) {
//		p := req.URL.Path
//		http.Error(w, "bad "+p, http.StatusBadRequest)
//	}
//
// The body mentions `req`, so the derived pattern read every caller's request as
// the response body, and a large real project documented *http.Request under
// three of its operations (issue #659). A message built from a parameter, a
// field of it, or a call over it is a value the method made; only the parameter
// itself — directly, through a plain local, its address or dereference, a type
// assertion or a conversion — is one the caller supplies.
//
// A local qualifies only when EVERY assignment to it does, and to the same
// parameter. One branch that builds its own value (`v := http.StatusText(code)`
// beside `v = contents[0]`) leaves the body undecidable from the signature, and
// declining it is the honest answer (golden rule #7).
func (p *paramIndex) valueIndexOf(w *wrapperMethod, arg *metadata.CallArgument) (int, bool) {
	if p == nil || w == nil || arg == nil {
		return 0, false
	}
	params := p.paramsOf(w)
	if len(params) == 0 {
		return 0, false
	}
	return p.identityOf(w, params, arg, wrapperAssignHops, map[string]bool{})
}

// identityOf resolves one value expression for valueIndexOf, against the
// wrapper method's own assignments (see paramIdentity for the rule).
func (p *paramIndex) identityOf(w *wrapperMethod, params []string, arg *metadata.CallArgument, hops int, onPath map[string]bool) (int, bool) {
	return paramIdentity(func(name string, _ *metadata.Assignment) []metadata.Assignment { return p.assignmentsOf(w, name) },
		params, arg, nil, hops, onPath)
}

// paramIdentity resolves which of params a value expression IS, following the
// locals it names back through assignmentsOf, the assignments of the function
// it is written in. onPath holds the locals on the current assignment path, so
// a cycle (`a = b; b = a`) stops while two branches through the same local both
// still resolve.
//
// A parameter is a local whose first assignment is the caller's argument, and
// it is held to the same rule as any other: the method may overwrite it.
// `v = map[string]any{"data": v}; Encode(v)` sends the map, and returning the
// parameter on its name alone documented the caller's bare value as the body
// (CodeRabbit on #660). So a reassigned parameter qualifies only while every
// assignment hands on the parameter itself — a cycle back to its own name is
// that — and a conditional default (`if v == nil { v = []T{} }`) declines like
// any local with one branch that builds its own value.
//
// An identifier that names a local declared under a parameter's name is not
// that parameter (CallArgument.Local), and it declines: assignments are keyed
// by name, so the shadow's own writes cannot be told apart from the
// parameter's. `{ v := map[string]any{"data": v}; out = v }; v = out` hands
// on the map, and reading the inner v as the parameter took it for the
// caller's value.
//
// reader is the assignment whose right-hand side arg is, or nil for a value
// read at the call itself; assignmentsOf receives it with each name, so a
// caller that knows positions can keep only the writes that reach the point
// the local is read at (overwritesParam does).
//
// The rule is shared: the derived wrapper patterns ask it which parameter a
// body role is, and the walk from a parameter to its caller's argument
// (argViaParent) asks it whether the parameter still holds that argument.
func paramIdentity(assignmentsOf func(name string, reader *metadata.Assignment) []metadata.Assignment, params []string, arg *metadata.CallArgument, reader *metadata.Assignment, hops int, onPath map[string]bool) (int, bool) {
	ident := valueOperand(arg)
	if ident == nil {
		return 0, false
	}
	name := ident.GetName()
	param := slices.Index(params, name)
	if param >= 0 && ident.Local {
		return 0, false
	}
	if onPath[name] {
		return param, param >= 0
	}
	assigns := assignmentsOf(name, reader)
	if len(assigns) == 0 {
		return param, param >= 0
	}
	if hops <= 0 {
		return 0, false
	}
	onPath[name] = true
	defer delete(onPath, name)
	found := param
	for k := range assigns {
		value := assigns[k].Value
		i, ok := paramIdentity(assignmentsOf, params, &value, &assigns[k], hops-1, onPath)
		if !ok || (found >= 0 && i != found) {
			return 0, false
		}
		found = i
	}
	return found, true
}

// valueOperand returns the identifier an expression passes on unchanged, and
// nil for one that computes a new value. `&v`, `*v`, `(v)`, `v.(T)` and `T(v)`
// all hand on v itself; a selector into v, an index into it, arithmetic or a
// call over it do not.
func valueOperand(arg *metadata.CallArgument) *metadata.CallArgument {
	for depth := 0; arg != nil && depth < wrapperExprDepth; depth++ {
		switch arg.GetKind() {
		case metadata.KindIdent:
			return arg
		case metadata.KindUnary:
			if arg.GetValue() != "&" {
				return nil
			}
			arg = arg.X
		case metadata.KindStar, metadata.KindParen, metadata.KindTypeAssert:
			arg = arg.X
		case metadata.KindTypeConversion:
			inner, ok := conversionOperand(arg)
			if !ok {
				return nil
			}
			arg = inner
		default:
			return nil
		}
	}
	return nil
}

// paramsOf returns a method's parameter names in declaration order.
func (p *paramIndex) paramsOf(w *wrapperMethod) []string {
	key := w.fqRecv() + "." + w.name
	if cached, ok := p.byMethod[key]; ok {
		return cached
	}

	var names []string
	if m := p.methodOf(w); m != nil {
		for _, param := range m.Signature.Args {
			names = append(names, param.GetName())
		}
	}
	p.byMethod[key] = names
	return names
}

// assignmentsOf returns the assignments to a local inside the wrapper method.
//
// A method's assignments are recorded on the METHOD, not on a function of the
// same name, so the type's method list is where to look; the function table is a
// fallback for the shapes recorded there instead.
func (p *paramIndex) assignmentsOf(w *wrapperMethod, name string) []metadata.Assignment {
	if name == "" {
		return nil
	}
	if m := p.methodOf(w); m != nil {
		if assigns := m.AssignmentMap[name]; len(assigns) > 0 {
			return assigns
		}
	}
	if fn := findFunctionByName(p.meta, w.pkg, w.name); fn != nil {
		return fn.AssignmentMap[name]
	}
	return nil
}

// writesOf is assignmentsOf with the declarations it leaves out of a local that
// shares a parameter's name (Function.ShadowDecls).
func (p *paramIndex) writesOf(w *wrapperMethod, name string) []metadata.Assignment {
	writes := p.assignmentsOf(w, name)
	if m := p.methodOf(w); m != nil {
		return slices.Concat(writes, m.ShadowDecls[name])
	}
	if fn := findFunctionByName(p.meta, w.pkg, w.name); fn != nil {
		return slices.Concat(writes, fn.ShadowDecls[name])
	}
	return writes
}

// localsOf is localWrites for the wrapper w.
func (p *paramIndex) localsOf(w *wrapperMethod) localWrites {
	if m := p.methodOf(w); m != nil {
		return methodLocals(m)
	}
	if fn := findFunctionByName(p.meta, w.pkg, w.name); fn != nil {
		return functionLocals(fn)
	}
	return functionLocals(&metadata.Function{})
}

// methodOf finds the declaration of the wrapper method.
func (p *paramIndex) methodOf(w *wrapperMethod) *metadata.Method {
	pkg, ok := p.meta.Packages[w.pkg]
	if !ok {
		return nil
	}
	bare := strings.TrimPrefix(w.recvType, "*")
	for _, fileName := range p.meta.SortedFileNames(w.pkg) {
		file := pkg.Files[fileName]
		if file == nil {
			continue
		}
		typ, ok := file.Types[bare]
		if !ok {
			continue
		}
		for i := range typ.Methods {
			if p.meta.StringPool.GetString(typ.Methods[i].Name) == w.name {
				return &typ.Methods[i]
			}
		}
	}
	return nil
}

// madeFromParam reports whether a local that shares a parameter's name
// (CallArgument.Local) holds what the caller passed for that parameter, given
// the writes its function records under the name:
//
//	if h, ok := h.(http.HandlerFunc); ok { r.Post(p, h) }   // the caller's
//	if h := wrap(h); h != nil { r.Post(p, h) }              // the caller's, wrapped
//	if h := handlers[key]; h != nil { r.Post(p, h) }        // another handler
//
// Bindings are keyed by parameter name, so this is what tells the first two
// from the third. Every write to the local has to be made from the parameter,
// or from the local itself: one that is not leaves two candidates (golden rule
// #7). A slice is made from what it ends with, where a chain has its handler:
// `append(chain, hs...)` is, `append(hs, last)` is not. A write to the
// parameter (not a Shadow) says nothing about the local. Writes are known by
// name, so two locals of one name answer for each other. A local with no
// recorded write is not known to hold the parameter, and answers false.
func madeFromParam(writes []metadata.Assignment, name string) bool {
	found := false
	for i := range writes {
		if !writes[i].Shadow {
			continue
		}
		value := appendedSlice(&writes[i].Value)
		if isBuiltinAppend(value) {
			return false
		}
		made := false
		for _, ident := range namedIn(value, wrapperExprDepth) {
			if ident.GetName() == name {
				made = made || ident.Param || ident.Local
				found = found || ident.Param
			}
		}
		if !made {
			return false
		}
	}
	return found
}

// namesParam reports whether value, written in frame, is an identifier the
// binding of frame's parameter of that name answers for: the parameter, or a
// local made from it (madeFromParam).
func namesParam(value *metadata.CallArgument, frame metadata.Call) bool {
	if value == nil || value.GetKind() != metadata.KindIdent || value.GetName() == "" {
		return false
	}
	if !value.Local {
		return true
	}
	name := value.GetName()
	return madeFromParam(frameWrites(frame, name), name)
}

// frameWrites returns the writes frame's function records under name, with the
// declarations that shadow a parameter (Function.ShadowDecls).
func frameWrites(frame metadata.Call, name string) []metadata.Assignment {
	if fn, m := frameDecl(frame); fn != nil {
		return slices.Concat(fn.AssignmentMap[name], fn.ShadowDecls[name])
	} else if m != nil {
		return slices.Concat(m.AssignmentMap[name], m.ShadowDecls[name])
	}
	return nil
}

// routerIsParam reports whether root, the variable a mounted router is part
// of, can hold what the caller passed for the parameter it is named like. A
// local of that name is another router (issue #877) only when every value it
// can hold is known, and each is known to be one, in a function that does not
// use the parameter:
//
//	if sub := other(); sub != nil { r.Mount(p, sub) }              // another router
//	c := sub; if c == nil { c = other() }; { sub := c; … }         // may be either
//	c := sub; { q := &sub; *q = c; r.Mount(p, sub) }               // written unseen
//	c := sub; { sub := other(); sub.Mount("/", c); r.Mount(p, sub) } // mounted inside it
//
// The caller's router is dropped only where it is certain not to be mounted:
// dropping it where it may be loses the prefix its routes are served at. So
// this lists what is known to be another router, and never what may be the
// parameter: that list has no end.
func routerIsParam(root *metadata.CallArgument, vars localWrites) bool {
	name := root.GetName()
	return !root.Local || slices.Contains(vars.readParams, name) || !vars.allOther(name, map[string]bool{})
}

// localWrites answers for the local variables of one function body.
type localWrites struct {
	// writes returns the writes recorded under a name, and decl what the
	// body's declarations say about it.
	writes func(name string) []metadata.Assignment
	decl   func(name string) metadata.LocalDecl
	// readParams names the parameters the body uses (Function.ReadParams).
	readParams []string
	// calls is how many calls deep this body is read, see makesOther.
	calls int
}

// allOther reports whether every value the locals called name hold is known,
// and none is, or is made from, a value the function was given.
//
// seen holds the locals met so far: false while one is being read, true once it
// is known. The first value that is not known ends the whole question, so each
// local is read once, however often the others copy it.
func (l localWrites) allOther(name string, seen map[string]bool) bool {
	if known, met := seen[name]; met {
		return known // false: only copied from each other, no known value
	}
	seen[name] = false
	decl := l.decl(name)
	if decl.Addressed {
		return false // a write through the address is not recorded
	}
	declared := 0
	for _, w := range l.writes(name) {
		if w.Decl {
			declared++
		}
		if !l.isOther(&w.Value, seen, false) {
			return false
		}
	}
	// LocalDecls lists a name only when there is something to say about it.
	// Without a recorded write for every declaration, a value is missing.
	seen[name] = declared >= max(decl.Decls, 1) && !decl.Unset
	return seen[name]
}

// isOther reports whether value is known not to be, or hold, anything the
// function was given: a literal, a local that holds only such values, or what a
// declared function returns that was handed nothing else. A local counts only as
// a plain copy, not as an argument or a receiver: what a call can reach through
// it (`o.R = sub; pick(o)`) is no write to the local.
func (l localWrites) isOther(value *metadata.CallArgument, seen map[string]bool, inCall bool) bool {
	if value == nil {
		return false
	}
	switch value.GetKind() {
	case metadata.KindLiteral, metadata.KindString, metadata.KindInt:
		return true
	case metadata.KindIdent:
		if value.GetName() == "nil" && !value.Local && !value.Param {
			return true
		}
		return value.Local && !value.Param && !inCall && l.allOther(value.GetName(), seen)
	case metadata.KindParen:
		return l.isOther(value.X, seen, inCall)
	case metadata.KindCall:
		return l.callsDeclared(value.Fun, seen) && !slices.ContainsFunc(value.Args, func(a *metadata.CallArgument) bool {
			return !l.isOther(a, seen, true)
		})
	}
	return false
}

// callsDeclared reports whether fun, what a call calls, is a function that hands
// back a router of its own, or a method of a value that is known to be one:
// `chi.NewRouter()`, `other().With()`. A function value or a literal can hand
// back anything it saw.
func (l localWrites) callsDeclared(fun *metadata.CallArgument, seen map[string]bool) bool {
	if fun == nil {
		return false
	}
	switch fun.GetKind() {
	case metadata.KindIdent:
		return l.makesOther(fun)
	case metadata.KindSelector:
		x := fun.X
		if x == nil {
			return false
		}
		if x.GetKind() == metadata.KindIdent && !x.Local && !x.Param {
			// `chi.NewRouter`: a package has no type, a package variable has.
			return x.GetType() == "" && l.makesOther(fun.Sel)
		}
		// A library's method is taken like its functions (makesOther). One that
		// was analysed can return a package variable, and is not read here.
		return isLibraryCallee(fun.Sel) && l.isOther(x, seen, true)
	}
	return false
}

// isLibraryCallee reports whether ident names something declared in a package
// that was not analysed.
func isLibraryCallee(ident *metadata.CallArgument) bool {
	if ident == nil || ident.Meta == nil || ident.GetPkg() == "" {
		return false
	}
	_, analysed := ident.Meta.Packages[ident.GetPkg()]
	return !analysed
}

// makesOther reports whether ident names a declared function that returns only
// values of its own making. One that returns a package variable (`return reg`)
// may hand back what the caller stored there. The body of a package that was
// not analysed is not known, and a constructor is what one offers here.
func (l localWrites) makesOther(ident *metadata.CallArgument) bool {
	if ident == nil || ident.Meta == nil || ident.Local || ident.Param || ident.GetPkg() == "" {
		return false
	}
	if isLibraryCallee(ident) {
		return true
	}
	fn := ident.Meta.FunctionInPackage(ident.GetPkg(), ident.GetName())
	if fn == nil || fn.NakedReturn || fn.ResultDefer || len(fn.Returns) == 0 || l.calls >= wrapperExprDepth {
		return false
	}
	body := functionLocals(fn)
	body.calls = l.calls + 1
	for _, values := range fn.Returns {
		for i := range values {
			if !body.isOther(&values[i], map[string]bool{}, false) {
				return false
			}
		}
	}
	return true
}

func functionLocals(fn *metadata.Function) localWrites {
	return localWrites{
		writes: func(name string) []metadata.Assignment {
			return slices.Concat(fn.AssignmentMap[name], fn.ShadowDecls[name])
		},
		decl:       func(name string) metadata.LocalDecl { return fn.LocalDecls[name] },
		readParams: fn.ReadParams,
	}
}

func methodLocals(m *metadata.Method) localWrites {
	return localWrites{
		writes: func(name string) []metadata.Assignment {
			return slices.Concat(m.AssignmentMap[name], m.ShadowDecls[name])
		},
		decl:       func(name string) metadata.LocalDecl { return m.LocalDecls[name] },
		readParams: m.ReadParams,
	}
}

// frameLocals is localWrites for the function frame calls from. With no
// declaration found it knows nothing, and every local may hold anything.
func frameLocals(frame metadata.Call) localWrites {
	if fn, m := frameDecl(frame); fn != nil {
		return functionLocals(fn)
	} else if m != nil {
		return methodLocals(m)
	}
	return functionLocals(&metadata.Function{})
}

// identsIn collects the identifier names an expression mentions, outermost
// first — enough to see the parameter inside `r.getPattern(pattern)` or
// `h[len(h)-1]` without interpreting either.
func identsIn(arg *metadata.CallArgument, depth int) []string {
	var out []string
	for _, ident := range namedIn(arg, depth) {
		out = append(out, ident.GetName())
	}
	return out
}

// namedIn is identsIn for a caller that needs the identifiers themselves.
func namedIn(arg *metadata.CallArgument, depth int) []*metadata.CallArgument {
	if arg == nil || depth <= 0 {
		return nil
	}
	var out []*metadata.CallArgument
	if arg.GetName() != "" {
		out = append(out, arg)
	}
	for _, child := range []*metadata.CallArgument{arg.X, arg.Sel, arg.Fun} {
		out = append(out, namedIn(child, depth-1)...)
	}
	for _, a := range arg.Args {
		out = append(out, namedIn(a, depth-1)...)
	}
	return out
}
