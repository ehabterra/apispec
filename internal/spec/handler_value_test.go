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
