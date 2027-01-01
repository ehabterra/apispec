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
	"fmt"
	"reflect"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// typeParamNode is a node whose only interesting property is its bindings.
type typeParamNode struct {
	TrackerNodeInterface
	bindings map[string]string
	parent   TrackerNodeInterface
	edge     *metadata.CallGraphEdge
}

func (n *typeParamNode) GetTypeParamMap() map[string]string { return n.bindings }
func (n *typeParamNode) GetParent() TrackerNodeInterface    { return n.parent }
func (n *typeParamNode) GetEdge() *metadata.CallGraphEdge   { return n.edge }

func TestResolveTypeParam(t *testing.T) {
	node := &typeParamNode{bindings: map[string]string{
		"Res": "example.com/app.User",
		"Req": "example.com/app.CreateUserRequest",
	}}

	cases := []struct {
		name, in, want string
		isParam        bool
	}{
		// The bare parameter, in both the internal and the go/types spelling.
		{"bound parameter", "example.com/app-->Res", "example.com/app.User", true},
		{"bare name", "Res", "example.com/app.User", true},
		{"the other parameter", "Req", "example.com/app.CreateUserRequest", true},

		// Substitution is structural, so a parameter under a constructor comes
		// out whole rather than being flattened to its core.
		{"slice of the parameter", "[]Res", "[]example.com/app.User", true},
		{"pointer to the parameter", "*Res", "*example.com/app.User", true},
		// Through a map's VALUE too: typemodel's Core() stops at a map, and a
		// handler answering map[string]Res is one additionalProperties away
		// from the same bogus $ref.
		{"map value", "map[string]Res", "map[string]example.com/app.User", true},

		// Not a type parameter: returned unchanged, and reported as such so the
		// caller does not discard what it already resolved.
		{"a real type", "example.com/app.User", "example.com/app.User", false},
		{"a primitive", "string", "string", false},
		{"empty", "", "", false},
		// A name that merely LOOKS like one is not treated as one — only a
		// binding (or a declaration, see below) makes it a parameter.
		{"unbound name", "Other", "Other", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, isParam := resolveTypeParam(tc.in, node, nil)
			if got != tc.want || isParam != tc.isParam {
				t.Errorf("resolveTypeParam(%q) = (%q, %v), want (%q, %v)",
					tc.in, got, isParam, tc.want, tc.isParam)
			}
		})
	}

	// The BINDING can carry constructors of its own, which is the ordinary list
	// endpoint: `func listUsers(ctx) ([]User, error)` binds Res to []User.
	// Grafting only the binding's core dropped them and documented an object
	// where the handler sends an array.
	sliceBound := &typeParamNode{bindings: map[string]string{"Res": "[]example.com/app.User"}}
	sliceCases := []struct{ in, want string }{
		{"Res", "[]example.com/app.User"},
		{"[]Res", "[][]example.com/app.User"}, // both sides' constructors survive
		{"*Res", "*[]example.com/app.User"},
	}
	for _, tc := range sliceCases {
		got, isParam := resolveTypeParam(tc.in, sliceBound, nil)
		if got != tc.want || !isParam {
			t.Errorf("with Res bound to a slice, resolveTypeParam(%q) = (%q, %v), want (%q, true)",
				tc.in, got, isParam, tc.want)
		}
	}

	// A nil node has no bindings to read and must not panic.
	if got, isParam := resolveTypeParam("Res", nil, nil); got != "Res" || isParam {
		t.Errorf("with no node: (%q, %v), want (\"Res\", false)", got, isParam)
	}
}

// An unresolved type parameter must never reach the mapper as a NAME: a
// component named after it describes nothing and is shared by every operation
// the adapter builds, which asserts that unrelated endpoints return the same
// type. The honest general type maps inline, with no $ref (issue #367,
// golden rule #7).
func TestResolveTypeParamFallsBackToTheGeneralType(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: pool,
		Packages: map[string]*metadata.Package{
			"example.com/app": {Files: map[string]*metadata.File{
				"f.go": {Functions: map[string]*metadata.Function{
					"HandleJSON": {TypeParams: []string{"Req", "Res"}},
				}},
			}},
		},
	}
	edge := &metadata.CallGraphEdge{
		Caller: metadata.Call{Meta: meta, Pkg: pool.Get("example.com/app"), Name: pool.Get("HandleJSON")},
		Callee: metadata.Call{Meta: meta, Pkg: pool.Get("example.com/app"), Name: pool.Get("Encode")},
	}
	// No bindings at all: the instantiation could not be recovered.
	node := &typeParamNode{bindings: map[string]string{}, edge: edge}

	// An unresolved parameter under a constructor keeps it: []Res becomes
	// []any, an array of unknowns, not a bare object.
	if got, isParam := resolveTypeParam("[]Res", node, meta); !isParam || got != "[]"+unresolvedTypeParamType {
		t.Errorf("unresolved []Res = (%q, %v), want an array of the general type", got, isParam)
	}

	got, isParam := resolveTypeParam("Res", node, meta)
	if !isParam {
		t.Fatal("Res is declared as a type parameter of the enclosing function, so it must be " +
			"recognised as one even with no binding")
	}
	if got != unresolvedTypeParamType {
		t.Errorf("unresolved type parameter = %q, want %q — a $ref to the parameter's name is worse "+
			"than an inline unknown, because it claims unrelated operations share a type",
			got, unresolvedTypeParamType)
	}

	// A name the enclosing function does NOT declare is left alone, so this
	// fallback cannot swallow a real type whose binding is simply absent.
	if got, isParam := resolveTypeParam("example.com/app.User", node, meta); isParam || got != "example.com/app.User" {
		t.Errorf("a declared type came back as (%q, %v), want it untouched", got, isParam)
	}

	// The declaration is looked up through the chain, because the value is
	// written inside the closure the generic function returns — whose own
	// record declares no type parameters.
	child := &typeParamNode{bindings: map[string]string{}, parent: node}
	if got, isParam := resolveTypeParam("Res", child, meta); !isParam || got != unresolvedTypeParamType {
		t.Errorf("from a child node: (%q, %v), want the fallback — the declaration is an ancestor's",
			got, isParam)
	}
}

// The general type must map to an inline schema and never to a $ref, or the
// fallback above would trade one bogus component for another.
func TestUnresolvedTypeParamTypeMapsInline(t *testing.T) {
	schema := mapGoTypeForRoute(map[string]*Schema{}, unresolvedTypeParamType, nil, &APISpecConfig{})
	if schema == nil {
		t.Fatal("the fallback type mapped to no schema at all")
	}
	if schema.Ref != "" {
		t.Errorf("the fallback type mapped to a $ref (%q); it must be inline", schema.Ref)
	}
	if !reflect.DeepEqual(schema, &Schema{}) {
		t.Errorf("the fallback schema is %+v, want the empty schema", schema)
	}
}

// genericWriteNodes builds the call chain `main -> outer[User] -> helper`, with
// the node of a write inside helper, for the rules of issue #1192.
func genericWriteNodes(helperParams []string, outerBinding, helperBinding map[string]string) (TrackerNodeInterface, *metadata.Metadata) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: pool,
		Packages: map[string]*metadata.Package{
			"example.com/app": {Files: map[string]*metadata.File{
				"f.go": {
					Types: map[string]*metadata.Type{"Env": {}},
					Functions: map[string]*metadata.Function{
						"outer":  {TypeParams: []string{"User"}},
						"helper": {TypeParams: helperParams},
					},
				},
			}},
			"example.com/app/dto": {Files: map[string]*metadata.File{
				"d.go": {Types: map[string]*metadata.Type{"Env": {}, "Declared": {}}},
			}},
		},
	}
	call := func(name string) metadata.Call {
		return metadata.Call{Meta: meta, Pkg: pool.Get("example.com/app"), Name: pool.Get(name), RecvType: -1}
	}
	chain := func(caller, callee string, binding map[string]string, parent TrackerNodeInterface) *typeParamNode {
		return &typeParamNode{
			bindings: binding, parent: parent,
			edge: &metadata.CallGraphEdge{Caller: call(caller), Callee: call(callee), TypeParamMap: binding},
		}
	}
	outer := chain("main", "outer", outerBinding, nil)
	helper := chain("outer", "helper", helperBinding, outer)
	return chain("helper", "Encode", outerBinding, helper), meta
}

// Only the function that writes a type gives its argument names a meaning, and
// an unknown argument is the general type.
func TestResolveTypeParamInTypeArguments(t *testing.T) {
	const env = "example.com/app.Env["
	caller := map[string]string{"User": "example.com/app.Order"}
	cases := []struct {
		name          string
		params        []string
		helperBinding map[string]string
		in, want      string
	}{
		{"a caller's parameter is not visible in a helper", nil, nil, env + "User]", env + "User]"},
		{"the writer's binding, not the nearest one", []string{"T"}, map[string]string{"T": "example.com/app.User"},
			env + "example.com/app.T]", env + "example.com/app.User]"},
		{"a slice of an instance", []string{"T"}, map[string]string{"T": "example.com/app.User"},
			"[]" + env + "T]", "[]" + env + "example.com/app.User]"},
		{"swapped", []string{"A", "B"}, map[string]string{"A": "x.User", "B": "x.Order"},
			env + "B, A]", env + "x.Order, x.User]"},
		{"a map's key and value", []string{"K", "T"}, map[string]string{"K": "string", "T": "x.User"},
			env + "[]map[K]T]", env + "[]map[string]x.User]"},
		{"a name its package declares as a type", []string{"Env"}, map[string]string{"Env": "x.User"},
			env + "example.com/app.Env]", env + "example.com/app.Env]"},
		{"nothing given", []string{"T"}, nil, env + "T]", env + "any]"},
		{"a parameter handed on", []string{"T"}, map[string]string{"T": "[]U"}, env + "T]", env + "[]any]"},
		{"a parameter of another package", []string{"T"}, map[string]string{"T": "x.User"},
			env + "example.com/app/dto.T]", env + "example.com/app/dto.T]"},
		{"a bare name the generic type's package declares", []string{"Declared"}, map[string]string{"Declared": "x.User"},
			"example.com/app/dto.Env[Declared]", "example.com/app/dto.Env[Declared]"},
		{"a bare name it does not declare", []string{"T"}, map[string]string{"T": "x.User"},
			"example.com/app/dto.Env[T]", "example.com/app/dto.Env[x.User]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			node, meta := genericWriteNodes(tc.params, caller, tc.helperBinding)
			if got, _ := resolveTypeParam(tc.in, node, meta); got != tc.want {
				t.Errorf("resolveTypeParam(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// A chain of helpers in which each hands both its parameters on twice: every
// argument is read once, or the work would double with each of the 200 calls.
func TestWriterBindingLongChain(t *testing.T) {
	pool := metadata.NewStringPool()
	functions := map[string]*metadata.Function{}
	meta := &metadata.Metadata{StringPool: pool, Packages: map[string]*metadata.Package{
		"example.com/app": {Files: map[string]*metadata.File{"f.go": {Functions: functions}}},
	}}
	call := func(name string) metadata.Call {
		return metadata.Call{Meta: meta, Pkg: pool.Get("example.com/app"), Name: pool.Get(name), RecvType: -1}
	}
	given := map[string]string{"A": "x.User", "B": "x.Order"}
	caller, swapped := "main", TrackerNodeInterface(nil)
	node := TrackerNodeInterface(nil)
	for i := range 200 {
		callee := fmt.Sprintf("s%d", i)
		functions[callee] = &metadata.Function{TypeParams: []string{"A", "B"}}
		doubled := &metadata.CallGraphEdge{Caller: call(caller), Callee: call(callee), TypeParamMap: given}
		node = &typeParamNode{edge: doubled, parent: node}
		given = map[string]string{"A": "x.Pair[A, B]", "B": "x.Pair[B, A]"}
		if i == 1 {
			swapped = node
		}
		caller = callee
	}
	write := func(from string, parent TrackerNodeInterface) TrackerNodeInterface {
		return &typeParamNode{edge: &metadata.CallGraphEdge{Caller: call(from), Callee: call("Encode")}, parent: parent}
	}

	if got, ok := writerBinding("", "B", write("s1", swapped), meta); !ok || got != "x.Pair[x.Order, x.User]" {
		t.Errorf("B after two calls = %q, %v", got, ok)
	}
	got, ok := writerBinding("", "A", write(caller, node), meta)
	if !ok || len(got) > 64*len("x.Order, ") {
		t.Errorf("A after 200 calls has %d characters, %v", len(got), ok)
	}
}
