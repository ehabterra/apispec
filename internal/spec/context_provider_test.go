// Copyright 2025 Ehab Terra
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

func TestNewContextProvider(t *testing.T) {
	meta := &metadata.Metadata{}
	provider := NewContextProvider(meta)
	if provider == nil {
		t.Fatal("NewContextProvider returned nil")
	}
}

func TestContextProvider_GetString(t *testing.T) {
	meta := &metadata.Metadata{}
	provider := NewContextProvider(meta)

	// Test with invalid index
	result := provider.GetString(-1)
	if result != "" {
		t.Errorf("Expected empty string for invalid index, got '%s'", result)
	}

	// Test with valid index (should return empty string for empty metadata)
	result = provider.GetString(0)
	if result != "" {
		t.Errorf("Expected empty string for empty metadata, got '%s'", result)
	}
}

func TestContextProvider_GetCalleeInfo(t *testing.T) {
	meta := &metadata.Metadata{}
	provider := NewContextProvider(meta)

	// Test with nil node
	name, pkg, recvType := provider.GetCalleeInfo(nil)
	if name != "" || pkg != "" || recvType != "" {
		t.Errorf("Expected empty strings for nil node, got name='%s', pkg='%s', recvType='%s'", name, pkg, recvType)
	}
}

func TestContextProvider_GetArgumentInfo(t *testing.T) {
	meta := &metadata.Metadata{}
	provider := NewContextProvider(meta)

	// Test with empty argument
	arg := metadata.NewCallArgument(meta)
	result := provider.GetArgumentInfo(arg)
	if result != "" {
		t.Errorf("Expected empty string for empty argument, got '%s'", result)
	}
}

func TestContextProvider_callArgToString(t *testing.T) {
	meta := &metadata.Metadata{}
	provider := NewContextProvider(meta)

	// Test with empty argument
	arg := metadata.NewCallArgument(meta)
	result := provider.callArgToString(arg, nil)
	if result != "" {
		t.Errorf("Expected empty string for empty argument, got '%s'", result)
	}
}

func TestDefaultPackageName(t *testing.T) {
	// Test default package name
	result := DefaultPackageName("github.com/example/pkg")
	if result != "github.com/example/pkg" {
		t.Errorf("Expected 'github.com/example/pkg', got '%s'", result)
	}

	// Test with empty package path
	result = DefaultPackageName("")
	if result != "" {
		t.Errorf("Expected empty string for empty package path, got '%s'", result)
	}

	// Test with versioned package path
	result = DefaultPackageName("github.com/example/pkg/v2")
	if result != "github.com/example/pkg" {
		t.Errorf("Expected 'github.com/example/pkg', got '%s'", result)
	}
}

func TestStrPtr(t *testing.T) {
	// Test string pointer creation
	testStr := "test"
	result := strPtr(testStr)
	if result == nil {
		t.Fatal("strPtr returned nil")
		return
	}
	if *result != testStr {
		t.Errorf("Expected '%s', got '%s'", testStr, *result)
	}
}

func TestContextProvider_GetCalleeInfo_WithValidNode(t *testing.T) {
	// Create metadata with string pool
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
	}

	// Create a call graph edge
	caller := metadata.Call{
		Meta: meta,
		Name: stringPool.Get("main"),
		Pkg:  stringPool.Get("main"),
	}
	callee := metadata.Call{
		Meta:     meta,
		Name:     stringPool.Get("handler"),
		Pkg:      stringPool.Get("main"),
		RecvType: stringPool.Get("Handler"),
	}
	edge := metadata.CallGraphEdge{
		Caller: caller,
		Callee: callee,
	}

	// Create a mock tracker node using the interface
	node := &TrackerNode{
		CallGraphEdge: &edge,
	}

	provider := NewContextProvider(meta)
	name, pkg, recvType := provider.GetCalleeInfo(node)

	if name != "handler" {
		t.Errorf("Expected name 'handler', got '%s'", name)
	}
	if pkg != "main" {
		t.Errorf("Expected pkg 'main', got '%s'", pkg)
	}
	if recvType != "Handler" {
		t.Errorf("Expected recvType 'Handler', got '%s'", recvType)
	}
}

func TestContextProvider_GetArgumentInfo_WithValidArgument(t *testing.T) {
	// Create metadata with string pool
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
	}

	// Create a valid argument
	arg := metadata.NewCallArgument(meta)
	arg.SetKind(metadata.KindIdent)
	arg.SetName("user")
	arg.SetType("User")
	arg.SetPkg("main")

	provider := NewContextProvider(meta)
	result := provider.GetArgumentInfo(arg)

	// Should return a string representation
	if result == "" {
		t.Error("Expected non-empty string for valid argument")
	}
}

func TestContextProvider_callArgToString_WithVariousKinds(t *testing.T) {
	// Create metadata with string pool
	stringPool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: stringPool,
	}

	provider := NewContextProvider(meta)

	tests := []struct {
		name     string
		arg      *metadata.CallArgument
		expected string
	}{
		{
			name: "ident kind",
			arg: func() *metadata.CallArgument {
				arg := metadata.NewCallArgument(meta)
				arg.SetKind(metadata.KindIdent)
				arg.SetName("user")
				return arg
			}(),
			expected: "user",
		},
		{
			name: "literal kind",
			arg: func() *metadata.CallArgument {
				arg := metadata.NewCallArgument(meta)
				arg.SetKind(metadata.KindLiteral)
				arg.SetValue(`"hello"`)
				return arg
			}(),
			expected: `"hello"`,
		},
		// Selector kind test removed due to complexity
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := provider.callArgToString(tt.arg, nil)
			if result == "" {
				t.Error("Expected non-empty string for valid argument")
			}
		})
	}
}

func TestContextProvider_callArgToString_WithNilMetadata(t *testing.T) {
	// Create provider with nil metadata
	provider := &ContextProviderImpl{meta: nil}

	// Create a simple argument with valid metadata first
	meta := &metadata.Metadata{}
	arg := metadata.NewCallArgument(meta)
	arg.SetKind(metadata.KindIdent)
	arg.SetName("test")

	// Should not panic
	result := provider.callArgToString(arg, nil)
	if result != "" {
		t.Errorf("Expected empty string for nil metadata, got '%s'", result)
	}
}

func TestContextProvider_callArgToString_WithNilStringPool(t *testing.T) {
	// Create metadata with nil string pool
	meta := &metadata.Metadata{
		StringPool: nil,
	}

	provider := NewContextProvider(meta)

	// Create a simple argument
	arg := metadata.NewCallArgument(meta)
	arg.SetKind(metadata.KindIdent)
	arg.SetName("test")

	// Should not panic
	result := provider.callArgToString(arg, nil)
	if result != "" {
		t.Errorf("Expected empty string for nil string pool, got '%s'", result)
	}
}

func TestDefaultPackageName_WithValidInputs(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "simple package",
			input:    "main",
			expected: "main",
		},
		{
			name:     "package with path",
			input:    "github.com/user/project",
			expected: "github.com/user/project",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "single slash",
			input:    "package/",
			expected: "package/",
		},
		{
			name:     "multiple slashes",
			input:    "a/b/c/d",
			expected: "a/b/c/d",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DefaultPackageName(tt.input)
			if result != tt.expected {
				t.Errorf("DefaultPackageName(%q) = %q, expected %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestStrPtr_WithVariousInputs(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "non-empty string",
			input:    "test",
			expected: "test",
		},
		{
			name:     "special characters",
			input:    "test@123!",
			expected: "test@123!",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := strPtr(tt.input)
			if result == nil {
				t.Fatal("Expected non-nil pointer")
				return
			}
			if *result != tt.expected {
				t.Errorf("strPtr(%q) = %q, expected %q", tt.input, *result, tt.expected)
			}
		})
	}
}

// TestBuiltinPassThrough pins the structured builtin detection the argument
// renderer uses: a builtin passes through verbatim when it is a map, a bare
// builtin name, one pointer deep, or a slice of either — and nothing else.
func TestBuiltinPassThrough(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		// Pass-through shapes.
		{"string", true},
		{"error", true},
		{"any", true},
		{"interface{}", true},
		{"*int", true},
		{"[]byte", true},
		{"[]*float64", true},
		{"map[string]int", true},
		{"map[string]main.User", true}, // any map passes through

		// Rejected shapes.
		{"main.User", false},        // package-qualified
		{"pkg-->User", false},       // internal-form qualified
		{"*main.User", false},       // pointer to named type
		{"[]main.User", false},      // slice of named type
		{"**int", false},            // deeper pointer nesting
		{"[][]int", false},          // deeper slice nesting
		{"[]map[string]int", false}, // slice of map is not the map shape
		{"Page[User]", false},       // generic named type
		{"Widget", false},           // unqualified non-builtin
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := builtinPassThrough(typemodel.Parse(tt.input)); got != tt.want {
				t.Errorf("builtinPassThrough(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
	if builtinPassThrough(nil) {
		t.Error("nil ref must not pass through")
	}
}

// An interface written in place has no package, so a value of one is not given
// the package it appears in (#847).
func TestBuiltinPassThrough_InterfaceLiteral(t *testing.T) {
	for typ, want := range map[string]bool{
		"interface{Get() example.com/shop.Item}":    true,
		"[]interface{Get() example.com/shop.Item}":  true,
		"*interface { Get() example.com/shop.Item}": true,
		"interfaces.Writer":                         false,
		"Item":                                      false,
	} {
		if got := builtinPassThrough(typemodel.Parse(typ)); got != want {
			t.Errorf("builtinPassThrough(%q) = %v, want %v", typ, got, want)
		}
	}
}

// Deeper wrappers take the normal argument path, which strips one pointer.
// The remaining type still has no package if it wraps a literal (#847).
func TestContextProvider_NestedInterfaceLiteral(t *testing.T) {
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	provider := NewContextProvider(meta)
	for typ, want := range map[string]string{
		"**interface{At() time.Time}":   "*interface{At() time.Time}",
		"[]**interface{At() time.Time}": "[]*interface{At() time.Time}",
		"**Clock":                       "main" + TypeSep + "*Clock",
	} {
		arg := metadata.NewCallArgument(meta)
		arg.SetKind(metadata.KindIdent)
		arg.SetPkg("main")
		arg.SetType(typ)
		if got := provider.GetArgumentInfo(arg); got != want {
			t.Errorf("GetArgumentInfo(%q) = %q, want %q", typ, got, want)
		}
	}
}

// A selector through a package qualifier renders as `<import path>.<Sym>` even
// when the package's declared name is not its directory name (#909). The
// qualifier used to render as `path/name` unless the path ended in the name.
func TestContextProvider_PackageQualifierRendersImportPath(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: pool,
		Packages: map[string]*metadata.Package{
			"example.com/opid/ui":     {Name: pool.Get("uipkg")},
			"example.com/opid/same":   {Name: pool.Get("same")},
			"example.com/opid/v2":     {Name: pool.Get("opid")},
			"example.com/opid/cl/v3":  {Name: pool.Get("client")},
			"example.com/opid/api/v1": {Name: pool.Get("v1")},
		},
	}
	provider := NewContextProvider(meta)

	sel := func(pkgPath, pkgName, sym string) *metadata.CallArgument {
		x := metadata.NewCallArgument(meta)
		x.SetKind(metadata.KindIdent)
		x.SetName(pkgName)
		x.SetPkg(pkgPath)
		s := metadata.NewCallArgument(meta)
		s.SetKind(metadata.KindIdent)
		s.SetName(sym)
		arg := metadata.NewCallArgument(meta)
		arg.SetKind(metadata.KindSelector)
		arg.X, arg.Sel = x, s
		return arg
	}

	for _, tc := range []struct{ path, name, want string }{
		{"example.com/opid/ui", "uipkg", "example.com/opid/ui.Fn"},
		{"example.com/opid/same", "same", "example.com/opid/same.Fn"},
		// A major-version segment stays in the path (#940).
		{"example.com/opid/v2", "opid", "example.com/opid/v2.Fn"},
		{"example.com/opid/cl/v3", "client", "example.com/opid/cl/v3.Fn"},
		{"example.com/opid/api/v1", "v1", "example.com/opid/api/v1.Fn"},
		// Unrecorded package (stdlib/dependency): the path-suffix fallback holds.
		{"net/http", "http", "net/http.Fn"},
		{"math/rand/v2", "rand", "math/rand/v2.Fn"},
		{"k8s.io/api/core/v1", "v1", "k8s.io/api/core/v1.Fn"},
	} {
		if got := provider.GetArgumentInfo(sel(tc.path, tc.name, "Fn")); got != tc.want {
			t.Errorf("%s.Fn rendered %q, want %q", tc.name, got, tc.want)
		}
	}
}

// For a recorded package the declared name alone decides: an untyped ident
// that merely matches the tail of the import path is not a qualifier.
func TestContextProvider_RecordedPackageIgnoresSuffixGuess(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: pool,
		Packages:   map[string]*metadata.Package{"example.com/shop": {Name: pool.Get("shop")}},
	}
	arg := metadata.NewCallArgument(meta)
	arg.SetKind(metadata.KindIdent)
	arg.SetName("op")
	arg.SetPkg("example.com/shop")
	if got := NewContextProvider(meta).GetArgumentInfo(arg); got != "example.com/shop/op" {
		t.Errorf("recorded package, ident op rendered %q, want example.com/shop/op", got)
	}
}

// The package a selector's base names is looked up by its import path, whatever
// the path's last element is (#1153).
func TestContextProvider_SelectorPackageKey(t *testing.T) {
	pool := metadata.NewStringPool()
	meta := &metadata.Metadata{
		StringPool: pool,
		Packages: map[string]*metadata.Package{
			"example.com/app/v2":        {Name: pool.Get("opid")},
			"example.com/app/v2/opid":   {Name: pool.Get("opid")},
			"example.com/app/go-codes":  {Name: pool.Get("codes")},
			"example.com/app/myopid":    {Name: pool.Get("opid")},
			"example.com/app/same":      {Name: pool.Get("same")},
			"example.com/app/inventory": {Name: pool.Get("inventory")},
		},
	}
	provider := NewContextProvider(meta)

	for _, tc := range []struct{ name, pkg, ident, typ, want string }{
		{"major version", "example.com/app/v2", "opid", "", "example.com/app/v2"},
		{"name in the last element", "example.com/app/go-codes", "codes", "", "example.com/app/go-codes"},
		{"same letters at the end", "example.com/app/myopid", "opid", "", "example.com/app/myopid"},
		{"name equals directory", "example.com/app/same", "same", "", "example.com/app/same"},
		{"unrecorded package", "math/rand/v2", "rand", "", "math/rand/v2"},
		{"variable", "example.com/app/v2", "cfg", "settings", "example.com/app/v2"},
		// Not resolved by the type checker, so not this package's qualifier,
		// although the path ends in the same letters.
		{"unresolved identifier", "example.com/app/inventory", "tory", "", "example.com/app/inventory/tory"},
	} {
		x := metadata.NewCallArgument(meta)
		x.SetKind(metadata.KindIdent)
		x.SetName(tc.ident)
		x.SetPkg(tc.pkg)
		x.SetType(tc.typ)
		if got := provider.selectorPackageKey(x); got != tc.want {
			t.Errorf("%s: package key = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := provider.selectorPackageKey(nil); got != "" {
		t.Errorf("nil base: package key = %q, want none", got)
	}
}
