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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

func TestSplitTypeKey(t *testing.T) {
	for _, tc := range []struct {
		in, pkg, name string
		ok            bool
	}{
		// Package paths contain dots, so the split is on the LAST dot.
		{"net/http.Handler", "net/http", "Handler", true},
		{"github.com/acme/svc/internal/api.Handler", "github.com/acme/svc/internal/api", "Handler", true},
		{"app.H", "app", "H", true},
		{"Handler", "", "", false},
		{"", "", "", false},
	} {
		t.Run(tc.in, func(t *testing.T) {
			pkg, name, ok := splitTypeKey(tc.in)
			if pkg != tc.pkg || name != tc.name || ok != tc.ok {
				t.Errorf("splitTypeKey(%q) = (%q, %q, %v), want (%q, %q, %v)",
					tc.in, pkg, name, ok, tc.pkg, tc.name, tc.ok)
			}
		})
	}
}

func TestHandlerValueTypeOf(t *testing.T) {
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	newArg := func(kind, name, typ, pkg string) *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(kind)
		if name != "" {
			a.SetName(name)
		}
		if typ != "" {
			a.SetType(typ)
		}
		if pkg != "" {
			a.SetPkg(pkg)
		}
		return a
	}
	addr := func(x *metadata.CallArgument) *metadata.CallArgument {
		a := newArg(metadata.KindUnary, "", "", "")
		a.SetValue("&")
		a.X = x
		return a
	}

	named := newArg(metadata.KindIdent, "h", "*app.H", "app")
	// handleIdent trims the variable's own package off its type, so a value
	// variable of a same-package type records a bare name (issue #783).
	valueVar := newArg(metadata.KindIdent, "h", "health", "app")
	foreignVar := newArg(metadata.KindIdent, "h", "lib.Ping", "app")
	lit := newArg(metadata.KindCompositeLit, "", "app.health", "")
	pkgLit := newArg(metadata.KindCompositeLit, "", "github.com/acme/handlers.Ping", "")
	// A composite has no package of its own, so an unqualified type cannot be
	// placed and is declined rather than guessed.
	bareLit := newArg(metadata.KindCompositeLit, "", "health", "")
	slice := newArg(metadata.KindIdent, "hs", "[]app.H", "app")
	prim := newArg(metadata.KindIdent, "n", "int", "app")
	neg := newArg(metadata.KindUnary, "", "", "")
	neg.SetValue("-")
	neg.X = newArg(metadata.KindIdent, "h", "health", "app")

	// A method value's type is a signature, not a named type: those resolve via
	// the method-value paths, so this must decline them.
	fn := newArg(metadata.KindSelector, "", "func(w net/http.ResponseWriter, r *net/http.Request)", "")
	untyped := newArg(metadata.KindIdent, "x", "", "")

	for _, tc := range []struct {
		name       string
		arg        *metadata.CallArgument
		pkg, tname string
		pointer    bool
	}{
		{"named pointer type", named, "app", "H", true},
		{"value variable of a same-package type", valueVar, "app", "health", false},
		{"value variable of a foreign type", foreignVar, "lib", "Ping", false},
		{"composite literal", lit, "app", "health", false},
		{"cross-package composite literal", pkgLit, "github.com/acme/handlers", "Ping", false},
		{"address of a literal", addr(lit), "app", "health", true},
		{"address of a value variable", addr(valueVar), "app", "health", true},
		{"address of a pointer declines", addr(named), "", "", false},
		{"unqualified literal declines", bareLit, "", "", false},
		{"slice of handlers declines", slice, "", "", false},
		{"primitive declines", prim, "", "", false},
		{"non-address unary declines", neg, "", "", false},
		{"func signature declines", fn, "", "", false},
		{"untyped declines", untyped, "", "", false},
		{"nil declines", nil, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pkg, name, pointer := handlerValueTypeOf(tc.arg)
			if pkg != tc.pkg || name != tc.tname || pointer != tc.pointer {
				t.Errorf("got (%q, %q, %v), want (%q, %q, %v)", pkg, name, pointer, tc.pkg, tc.tname, tc.pointer)
			}
		})
	}
}

// TestHandlerMethodKeys covers the shared resolution both tracker engines use,
// including the guards that keep it honest: a type contributes a key only for a
// handler method it actually declares (golden rules #7/#9).
func TestHandlerMethodKeys(t *testing.T) {
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	h := &metadata.Type{
		Name: meta.StringPool.Get("H"),
		Methods: []metadata.Method{
			{Name: meta.StringPool.Get("ServeHTTP"), Receiver: meta.StringPool.Get("*H")},
			{Name: meta.StringPool.Get("Other"), Receiver: meta.StringPool.Get("*H")},
		},
	}
	// Serves through a value receiver: in the method set of V and of *V.
	v := &metadata.Type{
		Name:       meta.StringPool.Get("V"),
		Implements: []int{meta.StringPool.Get("net/http.Handler")},
		Methods: []metadata.Method{
			{Name: meta.StringPool.Get("ServeHTTP"), Receiver: meta.StringPool.Get("V")},
		},
	}
	// Serves through a pointer receiver: only *P is a handler.
	p := &metadata.Type{
		Name:       meta.StringPool.Get("P"),
		Implements: []int{meta.StringPool.Get("net/http.Handler")},
		Methods: []metadata.Method{
			{Name: meta.StringPool.Get("ServeHTTP"), Receiver: meta.StringPool.Get("*P")},
		},
	}
	// Declares no handler method at all.
	plain := &metadata.Type{
		Name:    meta.StringPool.Get("Plain"),
		Methods: []metadata.Method{{Name: meta.StringPool.Get("Nope")}},
	}
	// A LOCAL interface, which carries ImplementedBy directly.
	local := &metadata.Type{
		Name:          meta.StringPool.Get("Local"),
		Kind:          meta.StringPool.Get("interface"),
		ImplementedBy: []int{meta.StringPool.Get("app.H")},
	}
	types := map[string]*metadata.Type{"H": h, "V": v, "P": p, "Plain": plain, "Local": local}
	meta.Packages = map[string]*metadata.Package{
		"app": {Types: types, Files: map[string]*metadata.File{"app.go": {Types: types}}},
	}

	methods := []string{"ServeHTTP"}
	for _, tc := range []struct {
		name, pkg, tname string
		pointer          bool
		methods          []string
		want             []string
	}{
		{"concrete type declaring the method", "app", "H", true, methods, []string{"app.H.ServeHTTP"}},
		{"value receiver serves a value", "app", "V", false, methods, []string{"app.V.ServeHTTP"}},
		{"value receiver serves a pointer", "app", "V", true, methods, []string{"app.V.ServeHTTP"}},
		{"pointer receiver serves a pointer", "app", "P", true, methods, []string{"app.P.ServeHTTP"}},
		// A P value's method set lacks (*P).ServeHTTP: resolving it would
		// widen the lookup past what the value can call (golden rule #7).
		{"pointer receiver does not serve a value", "app", "P", false, methods, nil},
		{"type declaring no handler method", "app", "Plain", true, methods, nil},
		{"local interface fans out to implementers", "app", "Local", false, methods, []string{"app.H.ServeHTTP"}},
		// Both implementers, the pointer-receiver one included: an interface
		// value is never narrowed to one of them.
		{"external interface fans out to every implementer", "net/http", "Handler", false, methods, []string{"app.P.ServeHTTP", "app.V.ServeHTTP"}},
		{"no configured methods", "app", "H", true, nil, nil},
		{"unknown type", "app", "Missing", true, methods, nil},
		{"empty package", "", "H", true, methods, nil},
		{"empty name", "app", "", true, methods, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := handlerMethodKeys(meta, tc.methods, tc.pkg, tc.tname, tc.pointer)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}

	if got := handlerMethodKeys(nil, methods, "app", "H", true); got != nil {
		t.Errorf("nil metadata: got %v, want nil", got)
	}
}

// aliasHandlerMeta is TestHandlerMethodKeys's package with true aliases added
// (issue #794): metadata records the type an alias stands for in AliasOf,
// which a defined type over the same RHS lacks.
func aliasHandlerMeta() *metadata.Metadata {
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	pool := meta.StringPool
	alias := func(name, pkg, target string, pointer bool) *metadata.Type {
		return &metadata.Type{
			Name:    pool.Get(name),
			Kind:    pool.Get("alias"),
			Target:  pool.Get(target),
			AliasOf: &metadata.AliasTarget{Pkg: pool.Get(pkg), Name: pool.Get(target), Pointer: pointer},
		}
	}
	v := &metadata.Type{
		Name:       pool.Get("V"),
		Implements: []int{pool.Get("net/http.Handler")},
		Methods:    []metadata.Method{{Name: pool.Get("ServeHTTP"), Receiver: pool.Get("V")}},
	}
	p := &metadata.Type{
		Name:       pool.Get("P"),
		Implements: []int{pool.Get("net/http.Handler")},
		Methods:    []metadata.Method{{Name: pool.Get("ServeHTTP"), Receiver: pool.Get("*P")}},
	}
	local := &metadata.Type{
		Name:          pool.Get("Local"),
		Kind:          pool.Get("interface"),
		ImplementedBy: []int{pool.Get("app.V")},
	}
	// A defined type over V: same Kind and Target as an alias, no AliasOf, and
	// none of V's methods.
	defined := &metadata.Type{Name: pool.Get("D"), Kind: pool.Get("alias"), Target: pool.Get("V")}
	types := map[string]*metadata.Type{
		"V": v, "P": p, "Local": local, "D": defined,
		"A":      alias("A", "app", "V", false),
		"PA":     alias("PA", "app", "P", false),
		"PtrA":   alias("PtrA", "app", "P", true),
		"IA":     alias("IA", "net/http", "Handler", false),
		"LA":     alias("LA", "app", "Local", false),
		"Remote": alias("Remote", "other", "R", false),
		// Metadata records a chain already followed to its end; a hand-built
		// one, and a cycle go/types would reject, must still terminate.
		"Chain":  alias("Chain", "app", "A", false),
		"Cycle1": alias("Cycle1", "app", "Cycle2", false),
		"Cycle2": alias("Cycle2", "app", "Cycle1", false),
		// `type WA = W; func (WA) ServeHTTP` and `type XA = X; func (*XA)
		// ServeHTTP`: metadata files a method declared through an alias
		// receiver under the alias, not the target.
		"W":      {Name: pool.Get("W")},
		"WA":     alias("WA", "app", "W", false),
		"WChain": alias("WChain", "app", "WA", false),
		"X":      {Name: pool.Get("X")},
		"XA":     alias("XA", "app", "X", false),
	}
	types["WA"].Methods = []metadata.Method{{Name: pool.Get("ServeHTTP"), Receiver: pool.Get("WA")}}
	types["XA"].Methods = []metadata.Method{{Name: pool.Get("ServeHTTP"), Receiver: pool.Get("*XA")}}
	r := &metadata.Type{
		Name:    pool.Get("R"),
		Methods: []metadata.Method{{Name: pool.Get("ServeHTTP"), Receiver: pool.Get("R")}},
	}
	otherTypes := map[string]*metadata.Type{"R": r}
	meta.Packages = map[string]*metadata.Package{
		"app":   {Types: types, Files: map[string]*metadata.File{"app.go": {Types: types}}},
		"other": {Types: otherTypes, Files: map[string]*metadata.File{"other.go": {Types: otherTypes}}},
	}
	return meta
}

// TestHandlerMethodKeysFollowsAliases pins issue #794: a variable of a true
// alias is a value of the type the alias stands for, with its method set; a
// defined type over the same type has none of those methods and stays
// unresolved (golden rule #7).
func TestHandlerMethodKeysFollowsAliases(t *testing.T) {
	meta := aliasHandlerMeta()
	methods := []string{"ServeHTTP"}
	for _, tc := range []struct {
		name, tname string
		pointer     bool
		want        []string
	}{
		{"alias of a value-receiver type", "A", false, []string{"app.V.ServeHTTP"}},
		{"pointer to an alias", "A", true, []string{"app.V.ServeHTTP"}},
		// `type PA = P; v := PA{}`: a P value, whose method set lacks
		// (*P).ServeHTTP (#783).
		{"alias of a pointer-receiver type as a value", "PA", false, nil},
		{"pointer to an alias of a pointer-receiver type", "PA", true, []string{"app.P.ServeHTTP"}},
		// `type PtrA = *P`: a value of PtrA is a *P.
		{"alias of a pointer type", "PtrA", false, []string{"app.P.ServeHTTP"}},
		{"pointer to an alias of a pointer type", "PtrA", true, nil},
		{"alias of an external interface fans out", "IA", false, []string{"app.P.ServeHTTP", "app.V.ServeHTTP"}},
		{"alias of a local interface fans out", "LA", false, []string{"app.V.ServeHTTP"}},
		{"alias of a type in another package", "Remote", false, []string{"other.R.ServeHTTP"}},
		{"chain of aliases", "Chain", false, []string{"app.V.ServeHTTP"}},
		{"alias cycle terminates", "Cycle1", false, nil},
		{"defined type is not followed", "D", false, nil},
		// A method declared through the alias receiver is keyed by the alias,
		// the identity its body is recorded under.
		{"method declared on the alias", "WA", false, []string{"app.WA.ServeHTTP"}},
		{"method declared on an alias the chain walks", "WChain", false, []string{"app.WA.ServeHTTP"}},
		{"pointer-receiver method declared on the alias, as a value", "XA", false, nil},
		{"pointer-receiver method declared on the alias, as a pointer", "XA", true, []string{"app.XA.ServeHTTP"}},
		// The target's own record lacks the method: a known metadata gap,
		// pinned so it flips when the method is filed under the target.
		{"target of an alias-declared method", "W", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := handlerMethodKeys(meta, methods, "app", tc.tname, tc.pointer)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestHandlerInterfaceTypeFollowsAliases: an alias of an interface is the
// interface, so a value of it may hold any implementer; an alias of a pointer
// type, or of a concrete type, is not one.
func TestHandlerInterfaceTypeFollowsAliases(t *testing.T) {
	meta := aliasHandlerMeta()
	for name, want := range map[string]bool{
		"IA": true, "LA": true, "Local": true,
		"A": false, "PtrA": false, "D": false, "Cycle1": false,
	} {
		if got := handlerInterfaceType(meta, "app", name); got != want {
			t.Errorf("handlerInterfaceType(app.%s) = %v, want %v", name, got, want)
		}
	}
}

// TestOneOfSchemaFor covers the polymorphic schema builder (issue #201): it
// emits `oneOf` only when there is genuine polymorphism to express, and each
// member registers as a component so the refs resolve.
func TestOneOfSchemaFor(t *testing.T) {
	meta := sweepInterfaceMeta()
	cfg := &APISpecConfig{}

	t.Run("fewer than two yields nothing", func(t *testing.T) {
		for _, in := range [][]string{nil, {}, {"app.Dog"}} {
			if got := oneOfSchemaFor(map[string]*Schema{}, in, meta, cfg); got != nil {
				t.Errorf("oneOfSchemaFor(%v) = %+v, want nil", in, got)
			}
		}
	})

	t.Run("two concretes yield oneOf and register components", func(t *testing.T) {
		used := map[string]*Schema{}
		got := oneOfSchemaFor(used, []string{"app.Cat", "app.Dog"}, meta, cfg)
		if got == nil {
			t.Fatal("got nil, want a oneOf schema")
		}
		if len(got.OneOf) != 2 {
			t.Fatalf("oneOf has %d members, want 2: %+v", len(got.OneOf), got.OneOf)
		}
		// Order follows the input, which the resolver sorts — the output must
		// not vary between runs (golden rule #1).
		for i, want := range []string{"Cat", "Dog"} {
			if !strings.HasSuffix(got.OneOf[i].Ref, want) {
				t.Errorf("oneOf[%d] ref = %q, want it to end %q", i, got.OneOf[i].Ref, want)
			}
		}
		// A polymorphic schema states one thing; it must not also carry a $ref.
		if got.Ref != "" {
			t.Errorf("oneOf schema also carries $ref %q", got.Ref)
		}
	})
}

// A handler written as a composite literal renders as its package-qualified
// type, which names no declaration; its summary comes from the recorded type
// instead (issue #792). The rendered name is wrong on purpose here: only the
// type may decide.
func TestResolveHandlerDeclLiteral(t *testing.T) {
	meta := aliasHandlerMeta()
	types := meta.Packages["app"].Types
	types["V"].Methods[0].Comments = meta.StringPool.Get("doc of V")
	types["P"].Methods[0].Comments = meta.StringPool.Get("doc of P")
	methods := []string{"ServeHTTP"}
	for _, tc := range []struct {
		name  string
		lit   handlerValueRef
		want  string
		found bool
	}{
		{"value literal", handlerValueRef{pkg: "app", name: "V"}, "doc of V", true},
		{"pointer literal", handlerValueRef{pkg: "app", name: "P", pointer: true}, "doc of P", true},
		{"alias literal", handlerValueRef{pkg: "app", name: "A"}, "doc of V", true},
		// A P value lacks the pointer-receiver method: no summary, not P's.
		{"value of a pointer-receiver type", handlerValueRef{pkg: "app", name: "P"}, "", false},
		{"interface is never chosen between", handlerValueRef{pkg: "app", name: "Local"}, "", false},
		{"defined type has no methods", handlerValueRef{pkg: "app", name: "D"}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			route := &RouteInfo{Metadata: meta, Package: "app", Function: "*example.com/app.V", HandlerLiteral: tc.lit}
			d := resolveHandlerDecl(route, methods...)
			if (d != nil) != tc.found {
				t.Fatalf("decl found = %v, want %v", d != nil, tc.found)
			}
			if got := handlerComments(route, methods...); got != tc.want {
				t.Errorf("comments %q, want %q", got, tc.want)
			}
		})
	}
	route := &RouteInfo{Metadata: meta, Package: "app", Function: "*example.com/app.V", HandlerLiteral: handlerValueRef{pkg: "app", name: "V"}}
	if d := resolveHandlerDecl(route); d != nil {
		t.Error("no configured handler method must resolve nothing")
	}
}
