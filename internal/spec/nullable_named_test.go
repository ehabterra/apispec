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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// nullableTestMeta builds the declarations the named-nullability cases read:
// one in-module package with named containers, basics, an interface, a struct
// and self-marshaling type, plus external-type facts for the out-of-module
// shapes (issue #948).
func nullableTestMeta() *metadata.Metadata {
	pool := metadata.NewStringPool()
	// Pool index 0 is a real string, and an unset pooled field is 0: burn it on
	// a sentinel so every recorded Name/Pkg/Kind below is non-zero.
	_ = pool.Get("<unset-sentinel>")
	m := &metadata.Metadata{
		StringPool: pool,
		Packages:   map[string]*metadata.Package{},
		ExternalTypes: map[string]metadata.ExternalTypeFact{
			"ext.ExternalSlice":                 {Underlying: "[]int"},
			"ext.ExternalInt":                   {Underlying: "int"},
			"ext.ExternalJSON":                  {Marshaler: metadata.MarshalerJSON, Underlying: "[]byte"},
			"example.com/ext.CustomSlice":       {Underlying: "[]string"},
			"example.com/other/pkg.Slice":       {Underlying: "[]string"},
			"pkg.Slice":                         {Underlying: "[]string"},
			"ext.ExternalInterface":             {Underlying: "interface{ M(example.com/pkg.Value) }"},
			"ext.ExternalFunc":                  {Underlying: "func(int) error"},
			"ext.ExternalChan":                  {Underlying: "chan int"},
			"example.com/ext.ExternalMarshaler": {Marshaler: metadata.MarshalerText, Underlying: "[]string"},
		},
	}
	typ := func(name, kind, target string, methods ...string) *metadata.Type {
		t := &metadata.Type{
			Name: pool.Get(name),
			Pkg:  pool.Get("example.com/mod/models"),
			Kind: pool.Get(kind),
		}
		if target != "" {
			t.Target = pool.Get(target)
		}
		for _, n := range methods {
			t.Methods = append(t.Methods, metadata.Method{Name: pool.Get(n)})
		}
		return t
	}
	alias := func(name, pkg, target string, pointer bool) *metadata.Type {
		t := typ(name, "alias", "")
		t.AliasOf = &metadata.AliasTarget{
			Pkg:     pool.Get(pkg),
			Name:    pool.Get(target),
			Pointer: pointer,
		}
		return t
	}
	// A true alias whose target is written through a selector (`type A =
	// other.B`) is recorded with Kind "other" and the selector target, with
	// AliasOf set.
	selectorAlias := func(name, pkg, target string, pointer bool) *metadata.Type {
		t := typ(name, "other", pkg+"."+target)
		t.AliasOf = &metadata.AliasTarget{
			Pkg:     pool.Get(pkg),
			Name:    pool.Get(target),
			Pointer: pointer,
		}
		return t
	}

	types := []*metadata.Type{
		typ("Reactions", "other", "[]Reaction"),
		typ("Lookup", "other", "map[string]int"),
		typ("Ptr", "other", "*Reaction"),
		typ("Stream", "other", "chan int"),
		typ("Callback", "other", "func(int) error"),
		typ("Point", "other", "[2]int"),
		typ("Count", "alias", "int"),
		typ("Label", "alias", "string"),
		typ("AnyAlias", "alias", "any"),
		typ("Wrapped", "alias", "Reactions"),
		typ("XpkgSlice", "other", "ext-->ExternalSlice"),
		typ("XpkgInt", "alias", "models-->Count"),
		typ("UnknownAlias", "alias", "NoSuchType"),
		typ("Handler", "interface", ""),
		typ("Reaction", "struct", ""),
		typ("Custom", "other", "[]Reaction", "MarshalJSON"),
		typ("TextSlice", "other", "[]string", "MarshalText"),
		typ("DerivedFromCustom", "alias", "Custom"),
		typ("DerivedExternalMarshal", "other", "example.com/ext-->ExternalMarshaler"),
		typ("CrossPkg", "other", "ext-->ExternalSlice"),
		typ("CrossInt", "other", "ext-->ExternalInt"),
		typ("CrossJSON", "other", "ext-->ExternalJSON"),
		typ("CrossChan", "other", "ext-->ExternalChan"),
		typ("CrossMissing", "other", "ext-->NoSuchType"),
		typ("Weird", "", "[]Reaction"),
		alias("AliasToSlice", "example.com/mod/models", "Reactions", false),
		alias("AliasPtr", "example.com/mod/models", "Reaction", true),
		alias("AliasExternal", "example.com/ext", "CustomSlice", false),
		alias("AliasExternalMarshal", "example.com/ext", "ExternalMarshaler", false),
		selectorAlias("SelectorAliasSlice", "example.com/ext", "CustomSlice", false),
		selectorAlias("SelectorAliasExternalMarshal", "example.com/ext", "ExternalMarshaler", false),
		selectorAlias("SelectorAliasPtr", "example.com/mod/models", "Reaction", true),
		typ("SelectorDefinedExternalMarshal", "other", "example.com/ext-->ExternalMarshaler"),
	}

	// TypeInPackage reads a package's declarations from its Files.
	file := &metadata.File{Types: map[string]*metadata.Type{}}
	for _, t := range types {
		file.Types[pool.GetString(t.Name)] = t
	}
	pkg := &metadata.Package{Files: map[string]*metadata.File{"models.go": file}, Name: pool.Get("models")}
	m.Packages["example.com/mod/models"] = pkg

	// A second package declaring a type literally named `string` — an
	// unqualified `string` in a type expression is still the builtin.
	evil := &metadata.Type{Name: pool.Get("string"), Pkg: pool.Get("example.com/mod/evil"), Kind: pool.Get("other"), Target: pool.Get("[]byte")}
	m.Packages["example.com/mod/evil"] = &metadata.Package{
		Files: map[string]*metadata.File{"evil.go": {Types: map[string]*metadata.Type{"string": evil}}},
		Name:  pool.Get("evil"),
	}
	return m
}

func TestRefEncodesAsNullWhenUnset_NamedTypes(t *testing.T) {
	meta := nullableTestMeta()

	cases := []struct {
		typeStr string
		want    bool
		why     string
	}{
		// Unnamed shapes keep their syntax-only answer.
		{"*string", true, "a pointer is nilable"},
		{"[]string", true, "a slice is nilable"},
		{"map[string]int", true, "a map is nilable"},
		{"[2]string", false, "a fixed array is never nil"},
		{"string", false, "a string is never null"},
		{"any", true, "an empty interface holds nil"},
		{"interface{}", true, "an empty interface holds nil"},
		{"complex64", false, "a predeclared basic is never null"},
		{"uintptr", false, "a predeclared basic is never null"},
		{"Reactions", true, "an unqualified name in the declaring package resolves"},

		// Named containers and interfaces admit null; structs and basics do not.
		{"models-->Reactions", true, "named slice"},
		{"models-->Lookup", true, "named map"},
		{"models-->Ptr", true, "named pointer"},
		{"models-->Stream", false, "named chan is unsupported"},
		{"models-->Callback", false, "named func is unsupported"},
		{"models-->Handler", true, "named interface"},
		{"models-->Reaction", false, "named struct"},
		{"models-->Point", false, "named array"},
		{"models-->Count", false, "named int"},
		{"models-->Label", false, "named string"},
		{"models-->AnyAlias", true, "defined type over any"},
		{"models-->Wrapped", true, "defined type over a named slice"},
		{"models-->XpkgSlice", true, "defined type over a foreign named slice"},
		{"models-->XpkgInt", false, "defined type over a foreign named int"},
		{"models-->UnknownAlias", false, "defined type over an unknown name"},
		{"models-->Weird", false, "a declaration with no kind says nothing"},

		// A type with its own JSON encoding (MarshalJSON or MarshalText)
		// decides its encoding.
		{"models-->Custom", false, "MarshalJSON slice"},
		{"models-->TextSlice", false, "MarshalText slice"},
		{"models-->AliasExternalMarshal", false, "alias of a self-marshaling external type"},
		// A defined type does not inherit the methods of its target.
		{"models-->DerivedFromCustom", true, "defined type over a MarshalJSON slice"},
		{"models-->DerivedExternalMarshal", true, "defined type over a self-marshaling external type"},

		// Aliases resolved through go/types.
		{"models-->AliasToSlice", true, "true alias of a named slice"},
		{"models-->AliasPtr", true, "true alias of a pointer"},
		{"models-->AliasExternal", true, "true alias of an external slice"},
		{"models-->SelectorAliasSlice", true, "selector alias of an external slice"},
		{"models-->SelectorAliasExternalMarshal", false, "selector alias of a self-marshaling external type"},
		{"models-->SelectorAliasPtr", true, "selector alias of a pointer"},
		{"models-->SelectorDefinedExternalMarshal", true, "defined type over a self-marshaling external type: methods not inherited"},

		// Types from outside the module read the recorded external facts.
		{"models-->CrossPkg", true, "external slice fact"},
		{"models-->CrossInt", false, "external int fact"},
		{"models-->CrossJSON", true, "defined type over an external MarshalJSON type: methods not inherited"},
		{"models-->CrossChan", false, "external chan fact is unsupported"},
		{"ext-->ExternalFunc", false, "external func fact is unsupported"},
		{"ext-->ExternalInterface", true, "external interface fact admits null"},
		{"models-->CrossMissing", false, "no fact: left alone"},
		{"models-->NoSuchType", false, "unknown named type: left alone"},
	}
	for _, tc := range cases {
		t.Run(tc.typeStr, func(t *testing.T) {
			got := refEncodesAsNullWhenUnset(meta, typemodel.Parse(tc.typeStr), "example.com/mod/models", 0)
			if got != tc.want {
				t.Errorf("refEncodesAsNullWhenUnset(%s) = %v, want %v — %s", tc.typeStr, got, tc.want, tc.why)
			}
		})
	}

	if refEncodesAsNullWhenUnset(meta, typemodel.Parse("Reactions"), "example.com/mod/evil", 0) {
		t.Error("a bare name must not resolve to a declaration in another package")
	}
	if refEncodesAsNullWhenUnset(meta, typemodel.Parse("Reactions"), "", 0) {
		t.Error("a bare name without a declaring package must not resolve globally")
	}
	// A same-package declaration that shadows a predeclared name is the field's
	// real type, so it is resolved before the builtin name is left alone.
	if !refEncodesAsNullWhenUnset(meta, typemodel.Parse("string"), "example.com/mod/evil", 0) {
		t.Error("a same-package declaration named string should admit null")
	}

	// A full import path qualifies a name too.
	if got := refEncodesAsNullWhenUnset(meta, typemodel.Parse("example.com/mod/models-->Reactions"), "example.com/mod/models", 0); !got {
		t.Error("import-path qualified Reactions should admit null")
	}
}

func TestRefEncodesAsNullWhenUnset_Guards(t *testing.T) {
	if refEncodesAsNullWhenUnset(nil, nil, "example.com/mod/models", 0) {
		t.Error("nil ref must not admit null")
	}
	if !refEncodesAsNullWhenUnset(nil, typemodel.Parse("*string"), "example.com/mod/models", 0) {
		t.Error("a pointer needs no metadata")
	}
	if refEncodesAsNullWhenUnset(nil, typemodel.Parse("models-->Reactions"), "example.com/mod/models", 0) {
		t.Error("a named type without metadata must not admit null")
	}
	if refEncodesAsNullWhenUnset(nullableTestMeta(), typemodel.Parse("models-->Reactions"), "example.com/mod/models", 9) {
		t.Error("a cycle guard at depth > 8 must stop the walk")
	}
	if declaredTypeEncodesAsNull(nil, nil, 0, true) || declaredTypeEncodesAsNull(nullableTestMeta(), nil, 0, true) {
		t.Error("declaredTypeEncodesAsNull with no declaration must be false")
	}
	meta := nullableTestMeta()
	if declaredTypeEncodesAsNull(meta, &metadata.Type{}, 9, true) {
		t.Error("declaredTypeEncodesAsNull at depth > 8 must be false")
	}
	if typeControlsEncoding(nil, nil) || typeControlsEncoding(meta, nil) {
		t.Error("typeControlsEncoding with no declaration must be false")
	}
}

func TestUnderlyingEncodesAsNull(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"[]Reaction", true},
		{"map[string]int", true},
		{"*Reaction", true},
		{"chan int", false},
		{"chan<- int", false},
		{"<-chan int", false},
		{"chan", false},
		{"func(int) error", false},
		{"func", false},
		{"interface{ M() }", false},
		{"any", true},
		{"int", false},
		{"string", false},
		{"[2]int", false},
		{"struct{}", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := underlyingEncodesAsNull(typemodel.Parse(tc.text)); got != tc.want {
			t.Errorf("underlyingEncodesAsNull(%q) = %v, want %v", tc.text, got, tc.want)
		}
	}
}

func TestExternalNamedEncodesAsNull(t *testing.T) {
	meta := nullableTestMeta()
	if externalNamedEncodesAsNull(nil, &typemodel.TypeRef{Name: "X"}, true) {
		t.Error("no metadata: must be false")
	}
	if externalNamedEncodesAsNull(meta, nil, true) {
		t.Error("nil ref: must be false")
	}
	// External facts are recorded under the full import path as well as the
	// short pkg.Type key, so a short-only fact is not matched by a full path:
	// the old fallback could only find a different package's type.
	if externalNamedEncodesAsNull(meta, &typemodel.TypeRef{Pkg: "example.com/different/pkg", Name: "Slice"}, true) {
		t.Error("a short-only fact must not be matched across packages")
	}
	if externalNamedEncodesAsNull(meta, &typemodel.TypeRef{Pkg: "example.com/other/pkg", Name: "Missing"}, true) {
		t.Error("missing fact must be false")
	}
	// A self-marshaling external type is excluded only when it is the value's
	// own type, not when a defined type merely took it as its target.
	if externalNamedEncodesAsNull(meta, &typemodel.TypeRef{Pkg: "example.com/ext", Name: "ExternalMarshaler"}, true) {
		t.Error("a Marshaler fact excludes the type itself")
	}
	if !externalNamedEncodesAsNull(meta, &typemodel.TypeRef{Pkg: "example.com/ext", Name: "ExternalMarshaler"}, false) {
		t.Error("a defined type over that target inherits no methods")
	}
}
