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

// ambiguousHandlerValue reports whether a handler value of type (pkg, name)
// fanned out to more than one candidate because the type is an interface —
// whatever expression supplies it. Only then is there a set of values to
// resolve (handlerValueMethodKeys).
func ambiguousHandlerValue(meta *metadata.Metadata, keys []string, pkg, name string) bool {
	return len(keys) > 1 && handlerInterfaceType(meta, pkg, name)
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

// handlerSelection is what the interface-typed handler values met on one
// route's walk may hold, against what the tracker hung beneath them: the
// handler argument itself, the handlers a wrapping call is given inside it
// (`mux.Handle("/x", logging(h))`), and those the wrapper hands on in its own
// body (`func (s server) guard(next http.Handler) http.Handler { return
// logging(next) }`).
//
// The plan beneath an argument is shared by every path to it, so it cannot
// follow a parameter to what one invocation bound (`register(mux, "/a",
// health{})`), and it keeps the fan-out to every implementer for a value whose
// set is not known, since code only an implementer reaches may register routes
// of its own. The walk has the path, so here each value is resolved on it, and
// an implementer it cannot hold — every one, when the set is unbounded — is
// walked past: its parameters and request body are no more the route's than
// its responses are (issue #814).
type handlerSelection struct {
	route TrackerNodeInterface
	// held is every implementer some interface-typed value may hold, sorted
	// once the walk is done (alternatives).
	held []string
}

// selectedValue is one handler value of a selection.
type selectedValue struct {
	// fanned is every handler method the value's type offers, selected the
	// ones the value may hold. They differ only for an interface; selected is
	// then empty for an unbounded set.
	fanned, selected []string
	// registered reports that the value is written in the registration's own
	// statement, so its body is the route's.
	registered bool
}

// handlerFan is what a handler argument's type alone offers.
type handlerFan struct {
	keys        []string
	ofInterface bool
}

// handlerFanOf returns the handler methods arg's type offers, memoized per
// argument: the walk asks at every argument it enters.
func (e *Extractor) handlerFanOf(arg *metadata.CallArgument) handlerFan {
	if fan, ok := e.handlerFans[arg]; ok {
		return fan
	}
	pkg, name, pointer := handlerValueTypeOf(arg)
	fan := handlerFan{keys: handlerMethodKeys(arg.Meta, e.cfg.Framework.HandlerInterfaceMethods, pkg, name, pointer)}
	fan.ofInterface = len(fan.keys) > 0 && handlerInterfaceType(arg.Meta, pkg, name)
	if e.handlerFans == nil {
		e.handlerFans = map[*metadata.CallArgument]handlerFan{}
	}
	e.handlerFans[arg] = fan
	return fan
}

// selectValue resolves the handler value an argument node passes, or returns
// nil when the node passes none.
func (e *Extractor) selectValue(sel *handlerSelection, node TrackerNodeInterface) *selectedValue {
	arg := node.GetArgument()
	if arg == nil || node.GetEdge() == nil || len(e.cfg.Framework.HandlerInterfaceMethods) == 0 {
		return nil
	}
	fan := e.handlerFanOf(arg)
	if len(fan.keys) == 0 {
		return nil
	}
	statement := statementOf(node)
	value := &selectedValue{fanned: fan.keys, selected: fan.keys, registered: statement == sel.route}
	if fan.ofInterface {
		value.selected, _ = handlerValueMethodKeys(arg.Meta, e.contextProvider, e.cfg.Framework.HandlerInterfaceMethods, node.GetEdge(), statement, arg)
		if len(fan.keys) > 1 {
			sel.held = append(sel.held, value.selected...)
		}
	}
	return value
}

// statementOf returns the node of the outermost call an argument is written
// in: above it, the path leads out of the function the statement is in.
func statementOf(node TrackerNodeInterface) TrackerNodeInterface {
	frame := node.GetEdge().Caller.BaseID()
	for node.GetArgument() != nil {
		p := node.GetParent()
		if p == nil || p.GetEdge() == nil || p.GetEdge().Caller.BaseID() != frame {
			break
		}
		node = p
	}
	return node
}

// judge reports what is known about a node found under the value: that it
// opens the body of a handler the registration was given, or of an implementer
// the value rules out. Neither holds for any other node.
func (v *selectedValue) judge(child TrackerNodeInterface) (opens, ruledOut bool) {
	if v == nil {
		return false, false
	}
	impl := bodyAmong(v.fanned, child)
	if impl == "" {
		return false, false
	}
	held := slices.Contains(v.selected, impl)
	return held && v.registered, !held
}

// bodyAmong returns the handler method, of the given ones, whose body a node
// directly under an argument is a call of — written in it, or in a closure it
// declares — or "" for any other node there, such as the arguments of a
// wrapping call.
func bodyAmong(impls []string, node TrackerNodeInterface) string {
	edge := node.GetEdge()
	if edge == nil || node.GetArgument() != nil {
		return ""
	}
	if caller := edge.Caller.BaseID(); slices.Contains(impls, caller) {
		return caller
	}
	if edge.ParentFunction != nil {
		if caller := edge.ParentFunction.BaseID(); slices.Contains(impls, caller) {
			return caller
		}
	}
	return ""
}

// alternatives partitions a route's response candidates by the handlers its
// values may hold, or returns nil when there is at most one and the candidates
// pair as one handler's.
//
// Paired together, the bodies of several handlers all claimed the implicit
// 200, which composes only stated statuses, so one body — the lexically first
// type — won the slot and was documented as if it were the handler's (issue
// #793). They are alternatives instead: each implementer is paired on its own
// and the results compose (pairHandlerAlternatives). Candidates outside the
// implementers' bodies, a wrapper's own included, belong to every alternative.
//
// Groups are ordered by handler key, so the composition is deterministic
// (golden rule #1).
func (s *handlerSelection) alternatives(routeNode TrackerNodeInterface, candidates []responseCandidate) [][]responseCandidate {
	slices.Sort(s.held)
	s.held = slices.Compact(s.held)
	if len(s.held) < 2 || len(candidates) == 0 {
		return nil
	}
	var shared []responseCandidate
	own := make([][]responseCandidate, len(s.held))
	for _, cand := range candidates {
		if i, ok := slices.BinarySearch(s.held, s.alternativeOf(cand.node, routeNode)); ok {
			own[i] = append(own[i], cand)
		} else {
			shared = append(shared, cand)
		}
	}
	groups := make([][]responseCandidate, len(s.held))
	for i, o := range own {
		groups[i] = append(slices.Clone(shared), o...)
	}
	return groups
}

// alternativeOf returns the implementer whose body a candidate was reached
// through, or "" when it is in none. The body may hang beneath any argument of
// the registration, not only the value that resolved to it: `same(h)` lists
// the handler h holds under its own argument first, and a statement reached
// twice is one candidate, found where it was reached first. The outermost body
// is the handler; one below it is something that handler calls.
func (s *handlerSelection) alternativeOf(node, routeNode TrackerNodeInterface) string {
	impl := ""
	prev := node
	for p := node.GetParent(); p != nil && prev != routeNode; prev, p = p, p.GetParent() {
		if p.GetArgument() == nil {
			continue
		}
		if body := bodyAmong(s.held, prev); body != "" {
			impl = body
		}
	}
	return impl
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
	mergeHeaders(&merged, cur, next)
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
