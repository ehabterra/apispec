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
	"maps"
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// Handler-value resolution (issue #204), shared by both tracker engines so they
// cannot drift: a route registered with a handler *value* rather than a func
// names no method anywhere in the registration, so the framework's handler
// interface supplies it.

// ambiguousConcreteSet returns the concrete types assigned to an interface-typed
// body when there is more than one — the case where narrowing is impossible but
// `oneOf` can still say exactly what the payload may be (issue #201).
//
// It mirrors resolveTypeOrigin's argument handling: a request body is decoded
// into a pointer (`Decode(&v)`), so the variable is the unary's operand, while a
// response encodes the value itself.
func (r *BasePatternMatcher) ambiguousConcreteSet(arg *metadata.CallArgument, node TrackerNodeInterface, originalType string) []string {
	if arg == nil || node == nil {
		return nil
	}
	target := arg
	if target.GetKind() == metadata.KindUnary && target.X != nil {
		target = target.X
	}
	if target.GetKind() != metadata.KindIdent && target.GetKind() != metadata.KindFuncLit {
		return nil
	}
	set := r.concreteSetFromEnclosingFunc(target, node.GetEdge(), originalType)
	if len(set) < 2 {
		return nil
	}
	return set
}

// oneOfSchemaFor builds a `oneOf` schema from a set of concrete types, or
// returns nil when there is nothing polymorphic to express (issue #201).
//
// This is the ambiguous branch of interface resolution. When a handler assigns
// more than one concrete type to an interface-typed variable, narrowing to one
// of them would be a guess, but falling back to the bare interface emits
// `{type: object}` — a schema that describes nothing. `oneOf: [Cat, Dog]` states
// exactly what is known, so it is the stronger form of "honest over wrong"
// (golden rule #7), not a relaxation of it.
//
// The set is the types assigned *in this handler*, deliberately not every
// recorded implementer of the interface: enumerating implementers the handler
// never assigns would over-claim.
//
// Each member is mapped through mapGoTypeToOpenAPISchema so it registers as a
// component and the `$ref`s resolve; a member that maps to nothing is dropped,
// and if fewer than two survive there is no polymorphism to express.
func oneOfSchemaFor(usedTypes map[string]*Schema, concretes []string, meta *metadata.Metadata, cfg *APISpecConfig) *Schema {
	if len(concretes) < 2 {
		return nil
	}
	members := make([]*Schema, 0, len(concretes))
	for _, ct := range concretes {
		schema := mapGoTypeForRoute(usedTypes, ct, meta, cfg)
		if schema == nil || isEmptySchema(schema) {
			// A member that constrains nothing makes the oneOf say less, not
			// more: "any of these, or anything at all". Skipped like the nil
			// this used to receive (issue #395).
			continue
		}
		members = append(members, schema)
	}
	if len(members) < 2 {
		return nil
	}
	return &Schema{OneOf: members}
}

// handlerMethodKeys returns the base IDs ("pkg.Type.Method") of the configured
// handler methods declared by the type (pkg, name), fanning an interface out to
// its implementers.
//
// Resolution is honest in both directions: a concrete type contributes a key
// only for a method it actually declares, and an interface contributes only its
// recorded implementers — never a same-named method picked from elsewhere
// (golden rules #7/#9). Frameworks whose handlers are plain func types pass no
// methods and get no keys.
//
// pointer says whether the value is a *T rather than a T, because the two have
// different method sets: a T carries only its value-receiver methods, so a
// pointer-receiver ServeHTTP does not serve a T value (issue #783). An
// implementer reached through an interface is passed as pointer: the recorded
// Implements fact already decided which form satisfies the interface.
//
// A true alias (`type A = health`) is followed to the type it stands for, whose
// methods it has; a defined type (`type A health`) is not, having none of them.
// The two names denote one type, but metadata files a method under the name its
// receiver spells, so `func (A) ServeHTTP` sits on A's record, not health's:
// every alias walked is asked for the method too, under its own name, which is
// the identity the method's body is recorded by.
func handlerMethodKeys(meta *metadata.Metadata, handlerMethods []string, pkg, name string, pointer bool) []string {
	if meta == nil || len(handlerMethods) == 0 || pkg == "" || name == "" {
		return nil
	}
	var hops [maxAliasHops]aliasHop
	pkg, name, pointer, typ, n, ok := unaliasType(meta, pkg, name, pointer, &hops)
	if !ok {
		return nil
	}
	if typ == nil {
		// An interface declared outside the analyzed set (net/http.Handler) has
		// no Type entry to carry ImplementedBy, so the relation is read from the
		// concrete side — the Implements facts recorded by
		// analyzeExternalInterfaceImplementations (issue #178).
		var out []string
		for _, impl := range implementersOfExternal(meta, pkg+"."+name) {
			implPkg, implName, ok := splitTypeKey(impl)
			if !ok {
				continue
			}
			out = append(out, handlerMethodKeys(meta, handlerMethods, implPkg, implName, true)...)
		}
		return out
	}
	if getStringFromPool(meta, typ.Kind) == "interface" {
		var out []string
		for _, implIdx := range typ.ImplementedBy {
			implPkg, implName, ok := splitTypeKey(getStringFromPool(meta, implIdx))
			if !ok {
				continue
			}
			out = append(out, handlerMethodKeys(meta, handlerMethods, implPkg, implName, true)...)
		}
		return out
	}
	hops[n] = aliasHop{pkg: pkg, name: name, typ: typ}
	var out []string
	for _, method := range handlerMethods {
		if key := declaredMethodKey(meta, hops[:n+1], method, pointer); key != "" {
			out = append(out, key)
		}
	}
	return out
}

// aliasHop is one name of an aliased type, with the Type record filed under it.
type aliasHop struct {
	pkg, name string
	typ       *metadata.Type
}

// declaredMethodKey looks method up on each name of one type — the aliases
// walked to reach it, then the type itself — and returns its base ID under the
// name that declares it, or "" when none does or the declaration is a
// pointer-receiver method, which a T value does not have. A method is declared
// once per type, so at most one name can carry it.
func declaredMethodKey(meta *metadata.Metadata, hops []aliasHop, method string, pointer bool) string {
	if hop, _ := declaredMethod(meta, hops, method, pointer); hop != nil {
		return hop.pkg + "." + hop.name + "." + method
	}
	return ""
}

// declaredMethod is declaredMethodKey's lookup, returning the method itself
// and the name that declares it.
func declaredMethod(meta *metadata.Metadata, hops []aliasHop, method string, pointer bool) (*aliasHop, *metadata.Method) {
	for h := range hops {
		hop := &hops[h]
		for i := range hop.typ.Methods {
			if getStringFromPool(meta, hop.typ.Methods[i].Name) != method {
				continue
			}
			if !pointer && isPointerRef(meta.TypeRefOf(hop.typ.Methods[i].Receiver)) {
				return nil, nil
			}
			return hop, &hop.typ.Methods[i]
		}
	}
	return nil, nil
}

// handlerValueRef is the named type of a handler value written as a composite
// literal (`health{}`, `&phealth{}`), taken from the argument's recorded
// TypeRef. A literal renders as its package-qualified type, which names no
// declaration, so the summary reads the fact the body expansion already uses
// instead of the rendering (issue #792).
type handlerValueRef struct {
	pkg, name string
	pointer   bool
}

// literalHandlerValue returns the type of a handler argument that is a
// composite literal or the address of one, and false for every other shape
// (variables resolve through their rendered name).
func literalHandlerValue(arg *metadata.CallArgument) (handlerValueRef, bool) {
	lit := arg
	if lit != nil && lit.GetKind() == metadata.KindUnary && lit.GetValue() == "&" && lit.X != nil {
		lit = lit.X
	}
	if lit == nil || lit.GetKind() != metadata.KindCompositeLit {
		return handlerValueRef{}, false
	}
	pkg, name, pointer := handlerValueTypeOf(arg)
	if name == "" {
		return handlerValueRef{}, false
	}
	return handlerValueRef{pkg: pkg, name: name, pointer: pointer}, true
}

// handlerTypeMethodDecl resolves the declaration of the first configured
// handler method the concrete type (pkg, name) has, following aliases as
// handlerMethodKeys does. An interface or an undeclared type yields nil: a
// summary cannot choose between implementers (golden rule #7).
func handlerTypeMethodDecl(meta *metadata.Metadata, handlerMethods []string, v handlerValueRef) *metadata.Method {
	if meta == nil || len(handlerMethods) == 0 {
		return nil
	}
	var hops [maxAliasHops]aliasHop
	pkg, name, pointer, typ, n, ok := unaliasType(meta, v.pkg, v.name, v.pointer, &hops)
	if !ok || typ == nil || getStringFromPool(meta, typ.Kind) == "interface" {
		return nil
	}
	hops[n] = aliasHop{pkg: pkg, name: name, typ: typ}
	for _, hm := range handlerMethods {
		if _, m := declaredMethod(meta, hops[:n+1], hm, pointer); m != nil {
			return m
		}
	}
	return nil
}

// handlerValueMethodKeys is handlerMethodKeys for a registration's handler
// argument, narrowed to the value a local holds at the call. edge is the call
// the argument is passed to, in the function the local lives in.
//
// An interface-typed local (`var h http.Handler = health{}; mux.Handle("/x",
// h)`) names no concrete type, so on its type alone it fans out to every
// recorded implementer, and the route documented whichever implementer's body
// sorted first (issue #793). The assignment that reaches the call is the fact
// that settles it: localAt pins a value only when every assignment to the name
// sits above the call, dominates it and is in scope there. A handler chosen on
// a branch, or a value no assignment in the function supplies (a parameter, a
// field, a call's result), keeps the fan-out — every candidate, never one
// picked by order (golden rule #7) — and the extractor composes the
// candidates' bodies (handlerAlternatives). So does a local whose address the
// function hands out (addressedLocal): a write through the pointer is no
// assignment to the name, so the assignments no longer say what it holds.
//
// It reads nothing but the call and the argument, so it is safe in a plan,
// which is shared by every path to the node. A parameter's binding is per
// path, so the extractor follows it before asking here.
//
// The lookup runs only for an identifier of interface type with more than one
// candidate, so the per-argument cost of the common shapes is unchanged.
func handlerValueMethodKeys(meta *metadata.Metadata, cp ContextProvider, handlerMethods []string, edge *metadata.CallGraphEdge, arg *metadata.CallArgument) []string {
	pkg, name, pointer := handlerValueTypeOf(arg)
	keys := handlerMethodKeys(meta, handlerMethods, pkg, name, pointer)
	if !narrowableHandlerValue(meta, keys, arg, pkg, name) || edge == nil {
		return keys
	}
	value, _ := localAt(cp, edge, arg.GetName(), callPoint(edge))
	if value == nil {
		return keys
	}
	vpkg, vname, vpointer := handlerValueTypeOf(value)
	if vname == "" || handlerInterfaceType(meta, vpkg, vname) {
		// Another interface value, a func, or a value whose type is not
		// recorded: the assignment narrows nothing.
		return keys
	}
	if addressedLocal(cp, edge, arg.GetName()) {
		return keys
	}
	// A concrete value serves through its own methods only. One that declares
	// no configured handler method (an embedded http.Handler supplies it) has
	// no body to document, which is honest; the fan-out would not be.
	return handlerMethodKeys(meta, handlerMethods, vpkg, vname, vpointer)
}

// narrowableHandlerValue reports whether a handler argument is an identifier
// of interface type that fanned out to more than one candidate: the only shape
// a value's assignment or binding can narrow.
func narrowableHandlerValue(meta *metadata.Metadata, keys []string, arg *metadata.CallArgument, pkg, name string) bool {
	return arg.GetKind() == metadata.KindIdent && ambiguousHandlerValue(meta, keys, pkg, name)
}

// ambiguousHandlerValue reports whether a handler value of type (pkg, name)
// fanned out to more than one candidate because the type is an interface —
// whatever expression supplies it. A call's result or a field names no
// assignment that could narrow it, but its candidates are still alternatives.
func ambiguousHandlerValue(meta *metadata.Metadata, keys []string, pkg, name string) bool {
	return len(keys) > 1 && handlerInterfaceType(meta, pkg, name)
}

// addressedLocal reports whether the function a call is written in takes the
// address of a local (`replace(&h)`, `p := &h`), in its own body or in a
// closure it declares. The assignment map records writes to the NAME; a write
// through the pointer (`*p = other{}`) is not one, so for an addressed local
// the assignments that reach the call no longer pin its value.
//
// Read from the recorded call arguments and assignment values, the only places
// an address can be handed out from. Keyed by name like the assignment map, so
// a shadowing local of the same name in an inner block also counts: that
// keeps a fan-out it did not need, never a narrowing that is wrong.
func addressedLocal(cp ContextProvider, edge *metadata.CallGraphEdge, name string) bool {
	impl, ok := cp.(*ContextProviderImpl)
	if !ok || impl.meta == nil || edge == nil || name == "" {
		return false
	}
	meta := impl.meta
	scopes := []string{edge.Caller.BaseID()}
	if edge.ParentFunction != nil {
		scopes = append(scopes, edge.ParentFunction.ID())
	}
	for _, scope := range scopes {
		for _, edges := range [][]*metadata.CallGraphEdge{meta.Callers[scope], meta.ParentFunctions[scope]} {
			for _, e := range edges {
				for _, a := range e.Args {
					if takesAddressOf(a, name) {
						return true
					}
				}
			}
		}
	}
	for _, as := range callerAssignmentMap(impl, edge, name) {
		for i := range as {
			if takesAddressOf(&as[i].Value, name) {
				return true
			}
		}
	}
	return false
}

// takesAddressOf reports whether an expression contains `&name`, or `&name.f`
// / `&name[i]`, which address part of the same variable.
func takesAddressOf(arg *metadata.CallArgument, name string) bool {
	if arg == nil {
		return false
	}
	if arg.GetKind() == metadata.KindUnary && arg.GetValue() == "&" && rootIdentIs(arg.X, name) {
		return true
	}
	if takesAddressOf(arg.X, name) || takesAddressOf(arg.Fun, name) {
		return true
	}
	for _, a := range arg.Args {
		if takesAddressOf(a, name) {
			return true
		}
	}
	return false
}

// rootIdentIs reports whether an operand is the identifier name, or a field or
// element selected from it.
func rootIdentIs(arg *metadata.CallArgument, name string) bool {
	for arg != nil {
		switch arg.GetKind() {
		case metadata.KindIdent:
			return arg.GetName() == name
		case metadata.KindSelector, metadata.KindIndex:
			arg = arg.X
		default:
			return false
		}
	}
	return false
}

// handlerInterfaceType reports whether (pkg, name) is an interface type, read
// from facts: the Type record's kind, or — for an interface declared outside
// the analyzed set (net/http.Handler), which has no record — the Implements
// facts recorded against it. Only an interface has implementers.
//
// An alias of an interface is the interface; an alias of a pointer type is not
// one, whatever it points to.
func handlerInterfaceType(meta *metadata.Metadata, pkg, name string) bool {
	if meta == nil || pkg == "" || name == "" {
		return false
	}
	pkg, name, pointer, typ, _, ok := unaliasType(meta, pkg, name, false, nil)
	if !ok || pointer {
		return false
	}
	if typ != nil {
		return getStringFromPool(meta, typ.Kind) == "interface"
	}
	return len(implementersOfExternal(meta, pkg+"."+name)) > 0
}

// maxAliasHops bounds unaliasType. Metadata records an alias's target with
// the whole chain already followed, so one hop is the most a real record
// needs; the bound only keeps a malformed or cyclic record from looping.
const maxAliasHops = 8

// unaliasType follows (pkg, name) through the true aliases recorded for it to
// the type it denotes, returning that type's package, name and Type record
// (nil when it is declared outside the analyzed set, like net/http.Handler).
// pointer is the caller's: whether the value is a *T. An alias of a pointer
// type makes the value a pointer, so it is or-ed in.
//
// ok is false when nothing sensible is denoted: a pointer to an alias of a
// pointer type is a **T, which has no methods, and a chain longer than
// maxAliasHops is not followed to a guess.
//
// When hops is non-nil, the aliases walked are recorded in it, n of them, so a
// caller can find the methods declared through an alias receiver
// (`func (A) ServeHTTP`), which metadata files under the alias's name.
func unaliasType(meta *metadata.Metadata, pkg, name string, pointer bool, hops *[maxAliasHops]aliasHop) (string, string, bool, *metadata.Type, int, bool) {
	for n := range maxAliasHops {
		typ := findType(meta, pkg, name)
		if typ == nil || typ.AliasOf == nil {
			return pkg, name, pointer, typ, n, true
		}
		if pointer && typ.AliasOf.Pointer {
			return "", "", false, nil, 0, false
		}
		if hops != nil {
			hops[n] = aliasHop{pkg: pkg, name: name, typ: typ}
		}
		pkg = getStringFromPool(meta, typ.AliasOf.Pkg)
		name = getStringFromPool(meta, typ.AliasOf.Name)
		pointer = pointer || typ.AliasOf.Pointer
		if pkg == "" || name == "" {
			return "", "", false, nil, 0, false
		}
	}
	return "", "", false, nil, 0, false
}

// handlerValueTypeOf returns the named type of an argument that is a handler
// *value*, and whether the value is a pointer to it, or ("", "", false) when
// the argument is a func/method value (whose type is a signature, resolved by
// the method-value paths instead), is untyped, or is not a T or *T at all.
//
// Every shape a handler value is written in resolves here (issue #783): a
// variable (`h`, `p`), a composite literal (`health{}`, `handlers.Ping{}`),
// whose type metadata records as a fact, and the address of one (`&phealth{}`),
// whose type is the operand's behind a pointer.
func handlerValueTypeOf(arg *metadata.CallArgument) (pkg, name string, pointer bool) {
	if arg == nil {
		return "", "", false
	}
	if arg.GetKind() == metadata.KindUnary && arg.GetValue() == "&" && arg.X != nil {
		pkg, name, pointer = handlerValueTypeOf(arg.X)
		if pointer || name == "" {
			// &p of a pointer is a **T, which has no methods at all.
			return "", "", false
		}
		return pkg, name, true
	}
	// A func signature has to be rejected up front: the type model has no
	// function kind (a signature is "otherwise opaque" KindNamed), so TypeRef
	// splits "func(w http.ResponseWriter, r *http.Request)" at its last dot and
	// yields a plausible-looking but meaningless pkg/name pair. findType would
	// then simply miss, but resolving a garbage type is not something to rely on.
	// The prefix check is how classifyArgument already distinguishes the two.
	if strings.HasPrefix(arg.GetType(), "func(") || strings.HasPrefix(arg.GetType(), "func[") {
		return "", "", false
	}
	ref := arg.TypeRef()
	if isPointerRef(ref) {
		pointer = true
		ref = ref.Elem
	}
	// Only a T or a *T carries T's methods; a []T or chan T carries none, so the
	// element's ServeHTTP must not be read through the container.
	if !ref.IsNamed() || ref.Name == "" || metadata.IsPrimitiveType(ref.Name) {
		return "", "", false
	}
	pkg = ref.Pkg
	if pkg == "" && arg.GetKind() == metadata.KindIdent {
		// A variable's type is recorded relative to the variable's own package
		// when the two match (handleIdent trims that qualifier), so the
		// unqualified name is declared in arg's package.
		pkg = arg.GetPkg()
	}
	if pkg == "" {
		return "", "", false
	}
	return pkg, ref.Name, pointer
}

func isPointerRef(ref *typemodel.TypeRef) bool {
	return ref != nil && ref.Kind == typemodel.KindPointer
}

// splitTypeKey splits an "import/path.Type" key. Package paths contain dots
// (github.com/...), so the split is on the LAST dot, which is the type boundary.
func splitTypeKey(key string) (pkg, name string, ok bool) {
	i := strings.LastIndexByte(key, '.')
	if i < 0 {
		return "", "", false
	}
	return key[:i], key[i+1:], true
}

// Interfaces declared outside the analyzed set never become Type entries, so
// they carry no ImplementedBy list to read the relation from — the concrete
// types are the only place the fact is recorded. Results are sorted: they feed
// tree expansion, whose order must not vary between runs (golden rule #1).
func implementersOfExternal(meta *metadata.Metadata, ifaceKey string) []string {
	if meta == nil || ifaceKey == "" {
		return nil
	}
	// Memoized on the metadata: the scan below is over every package and type,
	// and handler-value resolution asks for it per node.
	return meta.ImplementersOf(ifaceKey)
}

// handlerAlternatives partitions a route's response candidates by the handler
// an interface-typed handler value may hold, or returns nil when the route has
// no such value and its candidates pair as one handler.
//
// The tracker fans such a value out to every implementer its plan cannot rule
// out, and before this the candidates of all of them were paired as ONE
// handler's: their bodies all claimed the implicit 200, which composes only
// stated statuses, so one body — the lexically first type — won the slot and
// was documented as if it were the handler's (issue #793). They are
// alternatives instead: each implementer is paired on its own and the results
// compose (pairHandlerAlternatives).
//
// The plan is shared by every path to the argument, so it cannot follow a
// parameter to what one invocation bound (`register(mux, "/a", health{})`).
// The walk has the path, and here the value is followed the way the route's
// identity follows it (resolveArgThroughParams from the route node), so the
// body documented is the handler named: a candidate of an implementer the
// binding rules out is dropped. Candidates outside the value's subtree belong
// to every alternative.
//
// Groups are ordered by handler key, so the composition is deterministic
// (golden rule #1).
func (e *Extractor) handlerAlternatives(routeNode TrackerNodeInterface, candidates []responseCandidate) [][]responseCandidate {
	handlerMethods := e.cfg.Framework.HandlerInterfaceMethods
	if routeNode == nil || len(handlerMethods) == 0 || len(candidates) == 0 {
		return nil
	}
	var (
		argNode  TrackerNodeInterface
		fanned   []string
		selected []string
	)
	for _, child := range routeNode.GetChildren() {
		arg := child.GetArgument()
		// An argument node carries the route's call, or — for a call's result
		// (`mux.Handle("/x", pick())`) — that nested call's own edge.
		if arg == nil || (child.GetEdge() != routeNode.GetEdge() && (arg.Edge == nil || child.GetEdge() != arg.Edge)) {
			continue
		}
		pkg, name, pointer := handlerValueTypeOf(arg)
		keys := handlerMethodKeys(arg.Meta, handlerMethods, pkg, name, pointer)
		if !ambiguousHandlerValue(arg.Meta, keys, pkg, name) {
			continue
		}
		argNode, fanned, selected = child, keys, keys
		if !narrowableHandlerValue(arg.Meta, keys, arg, pkg, name) {
			break
		}
		value, edge := e.handlerValueThroughParams(arg, routeNode)
		selected = handlerValueMethodKeys(arg.Meta, e.contextProvider, handlerMethods, edge, value)
		break
	}
	if argNode == nil {
		return nil
	}
	selected = slices.Clone(selected)
	slices.Sort(selected)
	selected = slices.Compact(selected)

	var shared []responseCandidate
	own := make([][]responseCandidate, len(selected))
	for _, cand := range candidates {
		impl := alternativeOf(cand.node, argNode, routeNode)
		if impl == "" || !slices.Contains(fanned, impl) {
			shared = append(shared, cand)
			continue
		}
		if i, ok := slices.BinarySearch(selected, impl); ok {
			own[i] = append(own[i], cand)
		}
		// Otherwise the implementer is one the binding rules out.
	}
	if len(selected) < 2 {
		group := shared
		for _, o := range own {
			group = append(group, o...)
		}
		return [][]responseCandidate{group}
	}
	groups := make([][]responseCandidate, len(selected))
	for i, o := range own {
		groups[i] = append(slices.Clone(shared), o...)
	}
	return groups
}

// handlerValueThroughParams follows a handler value up the parameters it was
// bound through, as resolveValueThroughParams does, and returns it with the
// call it is read at.
//
// Value-preserving only: a function that overwrites the parameter before
// registering it (`h = other{}`) serves what it wrote, which its own
// assignments settle — not what its caller passed. Nor does a function that
// hands out the parameter's address (`replace(&h)`), registering it or
// forwarding it: a write through the pointer is no assignment, so
// overwritesParam cannot see it, and the caller's argument is then one value
// the parameter may hold rather than the one it holds (addressedLocal). The
// walk stops below it and the parameter keeps its fan-out.
func (e *Extractor) handlerValueThroughParams(arg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, *metadata.CallGraphEdge) {
	value, at := arg, node
	for i := 0; i < paramHopLimit && value.GetKind() == metadata.KindIdent; i++ {
		if addressedLocal(e.contextProvider, at.GetEdge(), value.GetName()) {
			break
		}
		next, nextNode := paramViaParent(value, at, true)
		if next == nil || nextNode == nil {
			break
		}
		value, at = next, nextNode
	}
	if edge := at.GetEdge(); edge != nil {
		return value, edge
	}
	return value, node.GetEdge()
}

// alternativeOf returns the handler method whose body a candidate was reached
// through below a handler value's argument node — the function the call
// directly under that node is written in — or "" when the candidate is not
// below it.
func alternativeOf(node, argNode, routeNode TrackerNodeInterface) string {
	prev := node
	for p := node.GetParent(); p != nil && prev != routeNode; prev, p = p, p.GetParent() {
		if p == argNode {
			if edge := prev.GetEdge(); edge != nil {
				return edge.Caller.BaseID()
			}
			return ""
		}
	}
	return ""
}

// pairHandlerAlternatives pairs each alternative handler's candidates on its
// own and composes the results: a status any of them sends is documented, and
// where two send different bodies under one status the response alternates
// between them (mergeResponseAlternatives) — which handler the value holds is
// not known, so neither body alone is the route's.
func (e *Extractor) pairHandlerAlternatives(route *RouteInfo, groups [][]responseCandidate) {
	base := route.Response
	var merged map[string]*ResponseInfo
	for _, group := range groups {
		route.Response = make(map[string]*ResponseInfo, len(base))
		maps.Copy(route.Response, base)
		e.pairAndFillResponses(route, group)
		merged = composeAlternativeResponses(merged, route.Response)
	}
	route.Response = merged
}

// composeAlternativeResponses folds one alternative handler's responses into
// the accumulated set, slot by slot.
func composeAlternativeResponses(acc, next map[string]*ResponseInfo) map[string]*ResponseInfo {
	if acc == nil {
		acc = make(map[string]*ResponseInfo, len(next))
	}
	for _, slot := range slices.Sorted(maps.Keys(next)) {
		acc[slot] = composeAlternativeResponse(acc[slot], next[slot])
	}
	return acc
}

// composeAlternativeResponse is what one status carries when either of two
// handlers may serve it.
//
// Each side is a whole handler's pairing — already composed, possibly under
// several media types — not one fragment, so the merge is member by member:
// two handlers answering anyOf[A,B] and anyOf[A,C] carry A, B and C, and an
// XML body of one sits beside the JSON of the other rather than under it. A
// side whose body is unresolved adds nothing to a resolved one, as in pairing
// (preferResponseInfo); a bare scalar or a typed map is resolved
// (alternativeBodyResolved).
//
// Headers merge apart from the body: whichever handler serves sets its own,
// so every header either sets is documented, and an example survives only
// where both set the same value (addResponseHeader).
func composeAlternativeResponse(cur, next *ResponseInfo) *ResponseInfo {
	if cur == nil {
		return next
	}
	if next == nil {
		return cur
	}
	var merged ResponseInfo
	switch curResolved, nextResolved := alternativeBodyResolved(cur), alternativeBodyResolved(next); {
	case curResolved && nextResolved:
		merged = *cur
		mergeRepresentations(&merged, cur, next)
	case curResolved:
		merged = *cur
	case nextResolved:
		merged = *next
	default:
		merged = *preferResponseInfo(cur, next)
	}
	merged.Headers = nil
	for _, side := range []*ResponseInfo{cur, next} {
		for _, key := range sortedKeys(side.Headers) {
			addResponseHeader(&merged, key, side.Headers[key])
		}
	}
	merged.EntrySites = appendUniqueSites(appendUniqueSites(nil, cur.EntrySites), next.EntrySites)
	return &merged
}

// alternativeBodyResolved reports whether a side's body names what it sends:
// anything but the generic `object` fallback (isGenericObjectResponse) or a
// schema-less side — so a bare scalar (`type: string`, as a text or opaque body
// or an encoded string documents) and a typed map (`additionalProperties`)
// count beside a named type. responseIsConcrete stays as it is — pairing
// within one handler leans on it — but between two handlers either is as much
// an answer as a named type: dropping it drops that handler's body.
func alternativeBodyResolved(r *ResponseInfo) bool {
	return r != nil && r.Schema != nil && !isGenericObjectResponse(r)
}

// mergeRepresentations adds next's bodies, per media type, to merged — a copy
// of cur, whose primary media type stays primary.
func mergeRepresentations(merged, cur, next *ResponseInfo) {
	reps := make(map[string]*Schema, len(cur.Alternates)+1)
	reps[cur.ContentType] = cur.Schema
	maps.Copy(reps, cur.Alternates)
	add := func(ct string, s *Schema) {
		members := []*Schema{s}
		if isPureAnyOf(s) {
			members = s.AnyOf
		}
		for _, m := range members {
			addAlternateSchema(reps, ct, m)
		}
	}
	add(next.ContentType, next.Schema)
	for _, ct := range sortedKeys(next.Alternates) {
		add(ct, next.Alternates[ct])
	}
	merged.Schema = reps[cur.ContentType]
	delete(reps, cur.ContentType)
	merged.Alternates = nil
	if len(reps) > 0 {
		merged.Alternates = reps
	}
	if isPureAnyOf(merged.Schema) || len(merged.Alternates) > 0 {
		// Component collection reads OneOfTypes, never the member schemas, so
		// every type either side resolves to is listed or its $ref dangles.
		merged.OneOfTypes = appendUniqueStrings(appendUniqueStrings(nil, bodyTypesOf(cur)...), bodyTypesOf(next)...)
	}
}

// bodyTypesOf lists the Go types a response's bodies resolve to: the composed
// ones when it lists them, its own type otherwise.
func bodyTypesOf(r *ResponseInfo) []string {
	if len(r.OneOfTypes) > 0 {
		return r.OneOfTypes
	}
	if r.BodyType != "" {
		return []string{r.BodyType}
	}
	return nil
}
