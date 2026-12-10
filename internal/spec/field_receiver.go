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

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// routerRecv names the router a call is made on: a variable, or one field of a
// variable (`p.Admin`). The zero value names none and decides nothing.
type routerRecv struct {
	// name is the variable, with a copy followed to the one it copies
	// (receiverIdent); "" when it cannot be pinned.
	name string
	// field is the field selected from name, "" for the variable itself.
	field string
}

// freshValueDepth bounds how far freshValue follows a value into the
// functions that return it.
const freshValueDepth = 3

// receiverOf names the router node's call is made on, a chained call's being
// the one its chain starts from (`admin.With(mw).Get(...)` is on admin). A
// call on a field names the variable and the field, for a field selected
// straight from a variable only: `p.Admin`, not `s.routers.Admin`.
func (e *Extractor) receiverOf(node TrackerNodeInterface) routerRecv {
	if node == nil || node.GetEdge() == nil {
		return routerRecv{}
	}
	head := node.GetEdge()
	for hops := 0; head.ChainParent != nil && hops < maxChainHops; hops++ {
		head = head.ChainParent
	}
	impl, ok := e.contextProvider.(*ContextProviderImpl)
	if head.ChainParent != nil || !ok {
		return routerRecv{}
	}
	if head.CalleeVarName != "" {
		return routerRecv{name: impl.receiverIdent(head, head.CalleeVarName)}
	}
	root, path := selectorPath(head.Receiver)
	if root == nil || len(path) != 1 {
		return routerRecv{}
	}
	if name := impl.receiverIdent(head, root.GetName()); name != "" {
		return routerRecv{name: name, field: path[0]}
	}
	return routerRecv{}
}

// recvApart reports whether the routers a and b name are two routers at
// node's call. Two variables are (issue #718). Two fields of one variable are
// when nothing can put one router in both (fieldsApart). Anything else — a
// variable and a field, fields of two variables — may be one router.
func (e *Extractor) recvApart(node TrackerNodeInterface, a, b routerRecv) bool {
	switch {
	case a.name == "" || b.name == "":
		return false
	case a.field == "" && b.field == "":
		return a.name != b.name
	case a.field == "" || b.field == "" || a.name != b.name || a.field == b.field:
		return false
	}
	return e.fieldsApart(node, a.name, a.field, b.field)
}

// passesRecv reports whether node's call may be handed the router r as an
// argument: for a field, the field itself (`pub.Mount("/admin", p.Admin)`),
// the variable holding it, or a variable that cannot be pinned to another
// one. A field of another variable is not the router; see passesVar for a
// variable.
func (e *Extractor) passesRecv(node TrackerNodeInterface, r routerRecv) bool {
	if r.field == "" {
		return e.passesVar(node, r.name)
	}
	edge := node.GetEdge()
	if edge == nil {
		return false
	}
	impl, _ := e.contextProvider.(*ContextProviderImpl)
	for _, arg := range edge.Args {
		root, path := selectorPath(arg)
		if root == nil {
			continue
		}
		v := impl.receiverIdent(edge, root.GetName())
		if v == "" || (v == r.name && (len(path) == 0 || path[0] == r.field)) {
			return true
		}
	}
	return false
}

// fieldsApart reports whether fields a and b of the value name holds at node's
// call hold two routers (issue #740). Two fields are two places, not two
// routers: `Pair{Public: r, Admin: r}`, `p.Admin = p.Public` or a field set
// from a parameter put one router in both, and a Use on either then guards
// the routes of both. So the fields are apart only when every value either can
// hold is one that no other place holds:
//
//   - the value name holds is followed back, through copies and the parameter
//     or receiver each enclosing call binds it to, to the composite literal
//     that made it (producerLiteral); its type declares both fields itself,
//     not through an embedded struct (declaresFields); and it sets each
//     field, by key, to a fresh value (freshValue) or leaves it unset;
//   - every other write to a field of either name anywhere in the program —
//     `x.Admin = …`, or a keyed element of a composite literal written to a
//     variable — writes a fresh value too (fieldWritesFresh). The writes are
//     keyed by field name alone, whatever type they write, so an unrelated
//     type's write can only keep the fields undecided.
//
// A write that replaces the whole value — `*p = Pair{r, r}`, `*p = *q`,
// `*p = mk(r)` — counts as a write to both fields. Not seen: a value moved
// by `copy` or through a slice element, and writes through reflection or
// unsafe.
func (e *Extractor) fieldsApart(node TrackerNodeInterface, name, a, b string) bool {
	if !e.fieldWritesFresh(a) || !e.fieldWritesFresh(b) {
		return false
	}
	lit := e.producerLiteral(node, name)
	if lit == nil || !e.declaresFields(lit, a, b) {
		return false
	}
	for _, el := range lit.Args {
		if el == nil || el.GetKind() != metadata.KindKeyValue || el.X == nil {
			return false
		}
		if k := el.X.GetName(); (k == a || k == b) && !e.freshValue(el.Fun, 0) {
			return false
		}
	}
	return true
}

// producerLiteral returns the composite literal that made the value name holds
// at node's call: the one write of a local (through its copies), or the
// argument or receiver the enclosing call binds a parameter or receiver to,
// climbing the frames node sits in until one of the two is reached. nil when
// any step is not proven — a local written twice or read from elsewhere, a
// binding that is not a plain variable, a frame entered without one, or a
// closure's frame (followCopies).
func (e *Extractor) producerLiteral(node TrackerNodeInterface, name string) *metadata.CallArgument {
	impl, ok := e.contextProvider.(*ContextProviderImpl)
	edge := node.GetEdge()
	if !ok || edge == nil {
		return nil
	}
	at := node
	for range paramHopLimit {
		v, end := impl.followCopies(edge, name)
		switch end {
		case copyProduced:
			w := impl.aliasWriteOf(edge, edge.Caller.BaseID(), v)
			return compositeOf(&w.assign.Value)
		case copyVariable:
		default:
			return nil
		}
		enc := enclosingFrame(at, edge.Caller.BaseID(), false)
		if enc == nil || enc.GetEdge() == nil {
			return nil
		}
		into := enc.GetEdge()
		var bound *metadata.CallArgument
		if arg, ok := into.ParamArgMap[v]; ok {
			bound = &arg
		} else if v == e.calleeRecvName(into) {
			bound = receiverExpr(into)
		}
		if lit := compositeOf(bound); lit != nil {
			return lit
		}
		root, path := selectorPath(bound)
		if root == nil || len(path) != 0 {
			return nil
		}
		name, edge, at = root.GetName(), into, enc
	}
	return nil
}

// declaresFields reports whether the struct lit makes is a type of the program
// that declares every one of fields itself. A field promoted from an embedded
// struct is not read off the literal: the literal keys the embedded value
// (`&Server{Routers: rs}`), and whatever rs holds — `Routers{Public: r, Admin:
// r}` passed straight in, which no assignment records — sits in both fields
// unseen. A type metadata does not declare, an anonymous struct among them, is
// not known either.
func (e *Extractor) declaresFields(lit *metadata.CallArgument, fields ...string) bool {
	if lit.X == nil {
		return false
	}
	return e.typeDeclares(lit.X, lit.X.TypeRef(), fields...)
}

// typeDeclares reports whether ref, the type of the expression at, is a named
// type of the program that declares every one of fields itself; see
// declaresFields.
func (e *Extractor) typeDeclares(at *metadata.CallArgument, ref *typemodel.TypeRef, fields ...string) bool {
	meta := e.tree.GetMetadata()
	if meta == nil || meta.StringPool == nil || !ref.IsNamed() {
		return false
	}
	pkg := ref.Pkg
	if pkg == "" {
		pkg = at.GetPkg()
	}
	typ := meta.TypeInPackage(pkg, ref.Name)
	if typ == nil {
		return false
	}
	for _, f := range fields {
		if !slices.ContainsFunc(typ.Fields, func(d metadata.Field) bool { return meta.StringPool.GetString(d.Name) == f }) {
			return false
		}
	}
	return true
}

// compositeOf returns the composite literal v is, or takes the address of.
func compositeOf(v *metadata.CallArgument) *metadata.CallArgument {
	if v != nil && v.GetKind() == metadata.KindUnary && v.X != nil {
		v = v.X
	}
	if v == nil || v.GetKind() != metadata.KindCompositeLit {
		return nil
	}
	return v
}

// freshValue reports whether v makes a value at the point it is written, so
// that no other place can hold it unless copied from there: a composite
// literal or its address holding only fresh values (literalHoldsFresh), or a
// call to a package function handed nothing it could return (literal
// arguments only) — `chi.NewRouter()`, `gin.New()`.
//
// A method call or a call through a function value is not fresh: it may hand
// back what it holds (`s.Router()`, `r.Group("")` on a framework that returns
// the receiver). Neither is a call handed a variable, which it may return
// (`same(admin)`). A function declared in the program is fresh only when every
// return makes a fresh value, as read off its body; a function declared
// elsewhere, whose body is not loaded, is taken to make what it returns — the
// one value this does not see is a package-level router such a function
// returns as is.
func (e *Extractor) freshValue(v *metadata.CallArgument, depth int) bool {
	if lit := compositeOf(v); lit != nil {
		return e.literalHoldsFresh(lit, depth)
	}
	if v == nil || v.GetKind() != metadata.KindCall || v.Fun == nil || depth >= freshValueDepth {
		return false
	}
	for _, arg := range v.Args {
		if !inertArg(arg) {
			return false
		}
	}
	fun, name := v.Fun, ""
	switch fun.GetKind() {
	case metadata.KindIdent:
		name = fun.GetName()
	case metadata.KindSelector:
		// A package-qualified function: the selector's base is the package,
		// which has no type, and the selected function has no receiver.
		if fun.ReceiverType != nil || fun.Sel == nil || fun.X == nil || fun.X.GetKind() != metadata.KindIdent || fun.X.GetType() != "" {
			return false
		}
		name = fun.Sel.GetName()
	default:
		return false
	}
	meta := e.tree.GetMetadata()
	if meta == nil {
		return false
	}
	if fn := meta.FunctionInPackage(fun.GetPkg(), name); fn != nil {
		return e.returnsFresh(fn, depth+1)
	}
	// An identifier that names no function of the program is a function
	// value or a builtin, both unknown.
	return fun.GetKind() == metadata.KindSelector
}

// literalHoldsFresh reports whether every element of the composite literal
// lit is fresh, or a literal, nil or basic value that cannot hold a router.
// The literal is a new value, but not a new router when it holds one: two
// `&Wrapped{Router: r}` made from one r forward every call to r.
func (e *Extractor) literalHoldsFresh(lit *metadata.CallArgument, depth int) bool {
	for _, el := range lit.Args {
		if el == nil {
			continue
		}
		val := el
		if el.GetKind() == metadata.KindKeyValue {
			val = el.Fun
		}
		if inertArg(val) || basicValue(val) {
			continue
		}
		if depth >= freshValueDepth || !e.freshValue(val, depth+1) {
			return false
		}
	}
	return true
}

// basicTypes are the predeclared types whose values hold no reference.
var basicTypes = map[string]bool{
	"bool": true, "string": true, "byte": true, "rune": true,
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true,
	"float32": true, "float64": true, "complex64": true, "complex128": true,
}

// basicValue reports whether v is nil, or of a predeclared type that holds
// no reference — a router can sit in neither.
func basicValue(v *metadata.CallArgument) bool {
	if v == nil {
		return false
	}
	if v.GetKind() == metadata.KindIdent && v.GetName() == "nil" {
		return true
	}
	ref := v.TypeRef()
	return ref.IsNamed() && ref.Pkg == "" && basicTypes[ref.Name]
}

// returnsFresh reports whether every return of fn makes a fresh value in its
// first result, directly or in a local written once with one. A bare `nil`
// (an error path) is skipped; a function returning nothing else is not fresh,
// and neither is one returning its named results bare, which Returns does not
// hold.
func (e *Extractor) returnsFresh(fn *metadata.Function, depth int) bool {
	if fn.NakedReturn {
		return false
	}
	seen := false
	for _, ret := range fn.Returns {
		if len(ret) == 0 {
			continue
		}
		v := &ret[0]
		if v.GetKind() == metadata.KindIdent {
			if v.GetName() == "nil" {
				continue
			}
			assigns := fn.AssignmentMap[v.GetName()]
			if len(assigns) != 1 {
				return false
			}
			v = &assigns[0].Value
		}
		if !e.freshValue(v, depth) {
			return false
		}
		seen = true
	}
	return seen
}

// inertArg reports whether a call argument is a literal that holds no
// variable, so the call cannot hand back a value taken from it.
func inertArg(arg *metadata.CallArgument) bool {
	if arg == nil {
		return false
	}
	switch arg.GetKind() {
	case metadata.KindLiteral:
		return true
	case metadata.KindUnary:
		return compositeOf(arg) != nil && inertArg(arg.X)
	case metadata.KindKeyValue:
		return inertArg(arg.Fun)
	case metadata.KindCompositeLit:
		for _, el := range arg.Args {
			if !inertArg(el) {
				return false
			}
		}
		return true
	}
	return false
}

// fieldWritesFresh reports whether every write the program records to a field
// named field stores a fresh value (freshValue): a selector assignment
// (`x.Admin = …`, including the store a struct literal's call element is
// recorded as), a keyed element of a composite literal anywhere in an assigned
// value, or a positional literal of a type declaring field. A write of a whole
// value through a pointer (`*p = Pair{r, r}`, `*p = *q`) to a type declaring
// field replaces the field too, so it must be fresh as a whole. Memoized by
// field name; the answer is one conjunction over every write, so the order the
// scopes are read in cannot reach it.
func (e *Extractor) fieldWritesFresh(field string) bool {
	if fresh, ok := e.freshFields[field]; ok {
		return fresh
	}
	fresh := true
	if meta := e.tree.GetMetadata(); meta != nil {
		visit := func(am map[string][]metadata.Assignment) {
			for _, assigns := range am {
				for i := range assigns {
					if !fresh {
						return
					}
					a := &assigns[i]
					switch {
					case a.Lhs.GetKind() == metadata.KindSelector && a.Lhs.Sel != nil && a.Lhs.Sel.GetName() == field:
						fresh = e.freshValue(&a.Value, 0)
					case compositeOf(&a.Value) == nil && e.wholeValueWrite(a, field):
						fresh = e.freshValue(&a.Value, 0)
					default:
						fresh = e.literalFieldsFresh(&a.Value, field, 0)
					}
				}
			}
		}
		for _, pkg := range meta.Packages {
			if pkg == nil {
				continue
			}
			for _, file := range pkg.Files {
				if file == nil {
					continue
				}
				for _, fn := range file.Functions {
					if fn != nil {
						visit(fn.AssignmentMap)
					}
				}
				for _, typ := range file.Types {
					if typ == nil {
						continue
					}
					for i := range typ.Methods {
						visit(typ.Methods[i].AssignmentMap)
					}
				}
			}
		}
	}
	if e.freshFields == nil {
		e.freshFields = map[string]bool{}
	}
	e.freshFields[field] = fresh
	return fresh
}

// wholeValueWrite reports whether a writes a whole value through a pointer
// (`*p = …`) to a type that declares field.
func (e *Extractor) wholeValueWrite(a *metadata.Assignment, field string) bool {
	if a.Lhs.GetKind() != metadata.KindStar || a.Lhs.X == nil {
		return false
	}
	ref := a.Lhs.X.TypeRef()
	if ref != nil && ref.Kind == typemodel.KindPointer {
		ref = ref.Elem
	}
	return e.typeDeclares(a.Lhs.X, ref, field)
}

// literalFieldsFresh reports whether every composite literal in v — v itself,
// its address, or one nested in its elements — that keys field sets it to a
// fresh value. A positional literal of a type declaring field sets it to one
// of its elements, so all of them must be fresh.
func (e *Extractor) literalFieldsFresh(v *metadata.CallArgument, field string, depth int) bool {
	lit := compositeOf(v)
	if lit == nil {
		return true
	}
	if depth >= wrapperExprDepth {
		return false
	}
	if len(lit.Args) > 0 && lit.Args[0] != nil && lit.Args[0].GetKind() != metadata.KindKeyValue &&
		lit.X != nil && e.typeDeclares(lit.X, lit.X.TypeRef(), field) && !e.literalHoldsFresh(lit, 0) {
		return false
	}
	for _, el := range lit.Args {
		if el == nil {
			continue
		}
		val := el
		if el.GetKind() == metadata.KindKeyValue {
			val = el.Fun
			if el.X != nil && el.X.GetName() == field && !e.freshValue(val, 0) {
				return false
			}
		}
		if !e.literalFieldsFresh(val, field, depth+1) {
			return false
		}
	}
	return true
}

// calleeRecvName returns the receiver name of the method edge calls, "" for a
// function or an unnamed receiver.
func (e *Extractor) calleeRecvName(edge *metadata.CallGraphEdge) string {
	meta := e.tree.GetMetadata()
	if meta == nil || meta.StringPool == nil {
		return ""
	}
	recvType := meta.StringPool.GetString(edge.Callee.RecvType)
	if recvType == "" {
		return ""
	}
	if m := findMethodByName(meta, meta.StringPool.GetString(edge.Callee.Pkg), recvType, meta.StringPool.GetString(edge.Callee.Name)); m != nil {
		return m.RecvName
	}
	return ""
}
