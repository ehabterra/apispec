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
	"go/token"
	"go/types"
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// resolveTypeParam substitutes a TYPE PARAMETER with the type bound to it at
// this instantiation, and reports whether the type was a type parameter at all.
//
// A generic handler adapter — `HandleJSON[Req, Res any](fn func(context.Context,
// Req) (Res, error)) http.HandlerFunc`, the shape several Go HTTP toolkits ship
// and many projects hand-roll — writes its response by encoding a value whose
// declared type is the parameter `Res`. The request side already resolved,
// because `in` is a DECLARED VARIABLE of type Req; `out` is the result of
// calling a func-typed parameter, and nothing applied the binding to it. The
// type parameter's own name then reached the schema mapper, which emitted a
// component named after it: `..._Res`, `type: object`, "unresolved type" — and
// EVERY operation built through the adapter referenced that one component, so
// two endpoints with entirely different response types claimed the same schema
// (issue #367).
//
// The binding was never missing. At each registration the node's type-parameter
// map holds exactly the right instantiation — {Res: pkg.User} under one route,
// {Res: pkg.ListResponse} under the next — which is also why the operationId
// could print it. All that was needed was to look.
//
// Substitution is structural, through the type model rather than by string
// surgery (golden rule #2), so constructors survive on BOTH sides: `[]Res`
// becomes `[]pkg.User` rather than `pkg.User`, and a `Res` bound to `[]User` —
// the ordinary list endpoint — stays an array rather than collapsing to the
// element.
func resolveTypeParam(goType string, node TrackerNodeInterface, meta *metadata.Metadata) (string, bool) {
	if goType == "" || node == nil {
		return goType, false
	}
	ref := typemodel.Parse(goType)
	core := paramOccurrence(ref)
	if core == nil || core.Name == "" {
		return goType, false
	}

	// An instance over the parameters (`Env[T]`) is not one itself: what they
	// were given goes into its arguments (issue #1192).
	if len(core.Args) > 0 {
		out := ref.Clone()
		if !fillTypeArgs(paramOccurrence(out), node, meta) {
			return goType, false
		}
		return out.String(), true
	}

	// Read where it was written: another function on the way here can have a
	// parameter of the same name.
	bound, ok := writerBinding(core.Pkg, core.Name, node, meta)
	if ok && bound == "" {
		return substituteCore(ref, typemodel.Parse(unresolvedTypeParamType)), true
	}
	if !ok {
		// A type that its package declares is no parameter, whatever a caller
		// calls one of its own.
		if core.Pkg != "" && meta != nil && meta.TypeInPackage(core.Pkg, core.Name) != nil {
			return goType, false
		}
		bound, ok = node.GetTypeParamMap()[core.Name]
	}
	if !ok {
		// Not bound here. It is still a type parameter if the function that
		// wrote this value declares it as one, and that case must not reach the
		// mapper either — see unresolvedTypeParamType.
		if isDeclaredTypeParam(core.Name, node, meta) {
			return substituteCore(ref, typemodel.Parse(unresolvedTypeParamType)), true
		}
		return goType, false
	}
	if bound == "" || bound == goType {
		return goType, false
	}

	boundRef := typemodel.Parse(bound)
	if c := paramOccurrence(boundRef); c == nil || c.Name == "" {
		return goType, false
	}
	return substituteCore(ref, boundRef), true
}

// paramOccurrence returns the node a type parameter would occupy: the type with
// its constructors peeled off.
//
// typemodel's own Core() stops at a map, and the map case is not exotic — a
// handler answering `map[string]Res` is one `additionalProperties` away from
// the same defect, emitting a `$ref` to a component named after the parameter.
// The VALUE type is followed rather than the key, because a parameter used as a
// map key cannot reach an OpenAPI schema anyway: property names are strings.
func paramOccurrence(t *typemodel.TypeRef) *typemodel.TypeRef {
	for t != nil {
		switch t.Kind {
		case typemodel.KindPointer, typemodel.KindSlice, typemodel.KindArray,
			typemodel.KindChan, typemodel.KindMap:
			t = t.Elem
		default:
			return t
		}
	}
	return nil
}

// substituteCore replaces the type-parameter node inside ref with the WHOLE
// bound type, so constructors on both sides survive.
//
// Each side can carry its own, and grafting the binding's core alone dropped
// them: `Res` bound to `[]User` — an ordinary list endpoint — came out as
// `User`, documenting an object where the handler sends an array, and `[]Res`
// bound to `[]User` came out as `[]User` rather than `[][]User`. Core() returns
// a pointer INTO the tree, so overwriting the node it names keeps whatever the
// occurrence wrapped it in.
func substituteCore(ref, bound *typemodel.TypeRef) string {
	// Clone both: TypeRefs are shared, and the graft mutates (golden rule #2).
	out := ref.Clone()
	*paramOccurrence(out) = *bound.Clone()
	return out.String()
}

// unresolvedTypeParamType is what an unresolved type parameter becomes: the
// general type, which the mapper renders inline as `{}` with no $ref.
//
// A shared bogus $ref is strictly worse than an inline unknown, because it does
// not merely fail to describe the body — it asserts that two operations return
// the same type when they do not, and a consumer generating clients from that
// document gets one wrong Go type for both (golden rule #7).
const unresolvedTypeParamType = "any"

// isDeclaredTypeParam reports whether name is a type parameter declared by the
// function this node is expanding, or by one of its callers.
//
// The chain is walked because the value can be written deeper than the generic
// function itself: the adapter's `Res` is written inside the closure it returns,
// whose own record declares no type parameters at all.
func isDeclaredTypeParam(name string, node TrackerNodeInterface, meta *metadata.Metadata) bool {
	if name == "" || meta == nil {
		return false
	}
	for cur := node; cur != nil; cur = cur.GetParent() {
		edge := cur.GetEdge()
		if edge == nil {
			continue
		}
		for _, call := range []*metadata.Call{&edge.Caller, &edge.Callee} {
			fn := meta.FunctionInPackage(getString(meta, call.Pkg), getString(meta, call.Name))
			if fn == nil {
				continue
			}
			for _, tp := range fn.TypeParams {
				if tp == name {
					return true
				}
			}
		}
	}
	return false
}

// fillTypeArgs replaces, in the type arguments of t and at any depth, each type
// parameter of the function that wrote the type with what it was given, and
// reports whether there was one. All are read from the same bindings, so
// `Pair[B, A]` does not feed on its own output.
func fillTypeArgs(t *typemodel.TypeRef, node TrackerNodeInterface, meta *metadata.Metadata) bool {
	changed := false
	for _, arg := range t.Args {
		changed = fillTypeArg(arg, t.Pkg, node, meta) || changed
	}
	return changed
}

// fillTypeArg does that for one argument of a type declared in genericPkg: the
// names inside its constructors, a map's key as well as its value.
func fillTypeArg(c *typemodel.TypeRef, genericPkg string, node TrackerNodeInterface, meta *metadata.Metadata) bool {
	switch {
	case c == nil:
		return false
	case c.Kind == typemodel.KindMap:
		key := fillTypeArg(c.Key, genericPkg, node, meta)
		return fillTypeArg(c.Elem, genericPkg, node, meta) || key
	case c.Kind != typemodel.KindNamed:
		return fillTypeArg(c.Elem, genericPkg, node, meta)
	case len(c.Args) > 0:
		return fillTypeArgs(c, node, meta)
	}

	// A qualified name that its package declares is left alone. A type string
	// does not say whether it was written here: `makeEnv()` returning
	// `Env[User]` means the declared User, also inside a function whose own
	// parameter is called User.
	pkg := c.Pkg
	if pkg != "" && meta != nil && meta.TypeInPackage(pkg, c.Name) != nil {
		return false
	}
	// A type string built from the source (a local's `lib.Env[T]`) writes its
	// arguments bare. Such a name is read where it was written, unless the
	// generic type's own package declares a type called that.
	if pkg == "" && meta != nil && meta.TypeInPackage(genericPkg, c.Name) != nil {
		pkg = genericPkg
	}
	bound, ok := writerBinding(pkg, c.Name, node, meta)
	if !ok {
		return false
	}
	ref := typemodel.Parse(bound)
	// An anonymous struct has no component of its own, and the mapper documents
	// an instance over one as the struct alone, without its envelope.
	if bound == "" || isAnonStructLiteral(bound) || namesTypeParam(ref) {
		ref = typemodel.Parse(unresolvedTypeParamType)
	}
	*c = *ref.Clone()
	return true
}

// writerBinding reports whether pkg.name is a type parameter of the function the
// node's call is written in, and what the call that entered that function gave
// it ("" when no such call is above the node).
//
// Neither the name nor the node's merged bindings are enough. A caller's
// parameter called User does not make a helper's `Env[User]` generic, and a
// generic helper between the function and the write (`run[Order](func() {…})`)
// has a binding of its own for the same name `T`.
//
// What the call gave can name a parameter of the function that call is written in
// (`dec[T]` in `body[T]`), and is then read from the call that entered that one.
func writerBinding(pkg, name string, node TrackerNodeInterface, meta *metadata.Metadata) (string, bool) {
	return givens{}.binding(pkg, name, node, meta)
}

// givens holds the type arguments already read in one lookup. Two parameters that
// are both handed on in both (`Pair[A, B]` and `Pair[B, A]`) ask for the same ones
// again at every call, which doubles the work with each.
type givens map[givenKey]string

type givenKey struct {
	given string
	node  TrackerNodeInterface
}

func (g givens) binding(pkg, name string, node TrackerNodeInterface, meta *metadata.Metadata) (string, bool) {
	edge := node.GetEdge()
	if edge == nil || meta == nil || name == "" {
		return "", false
	}
	writer := bodyOwner(edge)
	declares := func() bool {
		// A method has no type parameters of its own, and its receiver's are
		// filled by receiverInstance.
		if getString(meta, writer.RecvType) != "" || pkg != "" && pkg != getString(meta, writer.Pkg) {
			return false
		}
		fn := meta.FunctionInPackage(getString(meta, writer.Pkg), getString(meta, writer.Name))
		return fn != nil && slices.Contains(fn.TypeParams, name)
	}
	for cur := node.GetParent(); cur != nil; cur = cur.GetParent() {
		e := cur.GetEdge()
		if e == nil || !sameFunction(meta, &e.Callee, writer) {
			continue
		}
		// A literal that is called where it is written is its own callee: the
		// function is the one around the call.
		if strings.HasPrefix(getString(meta, writer.Name), metadata.FuncLitPrefix) {
			writer = bodyOwner(e)
			continue
		}
		if !declares() {
			return "", false
		}
		return g.at(e.TypeParamMap[name], cur, meta), true
	}
	return "", declares()
}

// maxGivenType bounds the types that go into one binding. Helpers that hand on
// `Pair[T, T]` double it with every call.
const maxGivenType = 64

// at reads a type argument of node's call with the type parameters in it
// replaced by what the function around the call was given (issue #1150). It is ""
// when nothing is known: a parameter that is not given anywhere above, or a type
// that grows too large.
func (g givens) at(given string, node TrackerNodeInterface, meta *metadata.Metadata) string {
	key := givenKey{given, node}
	if known, ok := g[key]; ok {
		return known
	}
	ref := typemodel.Parse(given)
	if !namesTypeParam(ref) {
		return given
	}
	g[key] = g.fill(ref, node, meta)
	return g[key]
}

func (g givens) fill(ref *typemodel.TypeRef, node TrackerNodeInterface, meta *metadata.Metadata) string {
	out := ref.Clone()
	known := map[string]string{}
	eachTypeParam(out, func(t *typemodel.TypeRef) {
		bound, read := known[t.Name]
		if !read {
			bound, _ = g.binding("", t.Name, node, meta)
			known[t.Name] = bound
		}
		if bound == "" {
			bound = unresolvedTypeParamType
		}
		*t = *typemodel.Parse(bound).Clone()
	})
	if len(known) == 1 && ref.Kind == typemodel.KindNamed && len(ref.Args) == 0 {
		return known[ref.Name]
	}
	if typeNodes(out) > maxGivenType {
		return ""
	}
	return out.String()
}

// eachTypeParam calls f for every type parameter in t. f may replace it, and what
// it puts there is not read again.
func eachTypeParam(t *typemodel.TypeRef, f func(*typemodel.TypeRef)) {
	if t == nil {
		return
	}
	if isBareParam(t) {
		f(t)
		return
	}
	eachTypeParam(t.Key, f)
	eachTypeParam(t.Elem, f)
	for _, a := range t.Args {
		eachTypeParam(a, f)
	}
}

func typeNodes(t *typemodel.TypeRef) int {
	if t == nil {
		return 0
	}
	n := 1 + typeNodes(t.Key) + typeNodes(t.Elem)
	for _, a := range t.Args {
		n += typeNodes(a)
	}
	return n
}

// isBareParam reports whether t is a type parameter's name: see namesTypeParam.
func isBareParam(t *typemodel.TypeRef) bool {
	return t.Kind == typemodel.KindNamed && t.Pkg == "" && len(t.Args) == 0 &&
		token.IsIdentifier(t.Name) && types.Universe.Lookup(t.Name) == nil
}

// namesTypeParam reports whether t still holds a type parameter. go/types writes
// every declared type with its package, so a bare name that is not predeclared
// is a parameter that was handed on (`helper[U]` called with the caller's T).
func namesTypeParam(t *typemodel.TypeRef) bool {
	if t == nil {
		return false
	}
	if t.Kind == typemodel.KindNamed && t.Pkg == "" && token.IsIdentifier(t.Name) &&
		types.Universe.Lookup(t.Name) == nil {
		return true
	}
	return namesTypeParam(t.Key) || namesTypeParam(t.Elem) || slices.ContainsFunc(t.Args, namesTypeParam)
}
