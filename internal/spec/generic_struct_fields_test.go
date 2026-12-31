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

package spec_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/generator"
	"github.com/ehabterra/apispec/spec"
	"github.com/stretchr/testify/require"
)

// Exercise component generation for generic fields and promoted embeds (#1219).
func TestGenericStructFields(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "models"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/generic\n\ngo 1.26\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "models", "models.go"), []byte(`package models

type T struct { Label string }
type User struct { Remote bool }
type Index string
type Page[Item any] struct {
	Items []Item
	Local T
}
type Middle[T any] struct { Page[T] }
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte(`package main

import (
	"encoding/json"
	"net/http"

	"example.com/generic/models"
)

type User struct { Name string }
type Order struct { ID int }
type Page[T any] struct { Items []T }
type Result[T any] struct {
	Page Page[T]
	Refs map[string]*T
	One T
	Pointer *T
	List []T
	Remote models.Page[T]
	Inline struct { Value T }
}
type Tree[T any] struct {
	Value T
	Kids []*Tree[T]
}
type Mut[A, B any] struct {
	First A
	Second B
	Next *Mut[B, A]
}
type Key[K comparable] [1]K
func (Key[K]) MarshalText() ([]byte, error) { return []byte("key"), nil }
type Lookup[K comparable, T any] struct {
	Fixed [2]*T
	Nested []map[K][2][]*Page[T]
	Composite map[Key[K]]T
}
type Listing[T any] struct {
	Page[T]
	Total int
}
type Chained[T any] struct { *models.Middle[[]T] }
type Base struct { Code int }
type Plain struct { Base }

func main() {
	http.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Result[User]{}) })
	http.HandleFunc("GET /order", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Result[Order]{}) })
	http.HandleFunc("GET /tree", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Tree[User]{}) })
	http.HandleFunc("GET /remote-tree", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Tree[models.User]{}) })
	http.HandleFunc("GET /map-tree", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Tree[map[string]User]{}) })
	http.HandleFunc("GET /mut", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Mut[User, Order]{}) })
	http.HandleFunc("GET /lookup", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Lookup[models.Index, models.User]{}) })
	http.HandleFunc("GET /listing", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Listing[User]{}) })
	http.HandleFunc("GET /chained", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Chained[User]{}) })
	http.HandleFunc("GET /plain", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Plain{}) })
	http.ListenAndServe(":8080", nil)
}
`), 0o600))

	cfg := spec.DefaultHTTPConfig()
	cfg.Schema.RequiredFromJSONTags = true
	out, err := generator.NewGenerator(cfg).GenerateFromDirectory(dir)
	require.NoError(t, err)

	const refPrefix = "#/components/schemas/"
	const pkgPrefix = refPrefix + "example_com_generic_"
	deref := func(t *testing.T, s *spec.Schema) *spec.Schema {
		t.Helper()
		require.NotNil(t, s)
		require.True(t, strings.HasPrefix(s.Ref, refPrefix), "schema: %+v", s)
		target := out.Components.Schemas[strings.TrimPrefix(s.Ref, refPrefix)]
		require.NotNil(t, target, "missing %s", s.Ref)
		return target
	}
	response := func(t *testing.T, path string) *spec.Schema {
		t.Helper()
		op := out.Paths[path].Get
		require.NotNil(t, op, "GET %s", path)
		return op.Responses["200"].Content["application/json"].Schema
	}
	for _, tc := range []struct{ path, arg, field string }{
		{"/user", "User", "Name"},
		{"/order", "Order", "ID"},
	} {
		t.Run(tc.arg, func(t *testing.T) {
			props := deref(t, response(t, tc.path)).Properties
			require.Equal(t, pkgPrefix+"Page_"+tc.arg, props["Page"].Ref)
			require.Equal(t, pkgPrefix+tc.arg, deref(t, props["Page"]).Properties["Items"].Items.Ref)
			require.Equal(t, pkgPrefix+tc.arg, props["Refs"].AdditionalProperties.Ref)
			require.Equal(t, pkgPrefix+tc.arg, props["One"].Ref)
			require.Equal(t, pkgPrefix+tc.arg, props["Pointer"].Ref)
			require.Equal(t, pkgPrefix+tc.arg, props["List"].Items.Ref)
			require.Equal(t, pkgPrefix+tc.arg, props["Inline"].Properties["Value"].Ref)
			remoteItem := deref(t, props["Remote"]).Properties["Items"].Items
			require.NotNil(t, deref(t, remoteItem).Properties[tc.field])
		})
	}
	t.Run("recursive", func(t *testing.T) {
		for _, tc := range []struct{ path, arg string }{
			{"/tree", "User"},
			{"/remote-tree", "models_User"},
			{"/map-tree", "User"},
		} {
			root := response(t, tc.path)
			props := deref(t, root).Properties
			require.Equal(t, root.Ref, props["Kids"].Items.Ref, tc.path)
			value := props["Value"]
			if value.AdditionalProperties != nil {
				value = value.AdditionalProperties
			}
			require.Equal(t, pkgPrefix+tc.arg, value.Ref, tc.path)
		}
	})
	t.Run("swapped", func(t *testing.T) {
		root := response(t, "/mut")
		first := deref(t, root).Properties
		require.Equal(t, pkgPrefix+"User", first["First"].Ref)
		require.Equal(t, pkgPrefix+"Order", first["Second"].Ref)
		require.Equal(t, pkgPrefix+"Mut_Order-User", first["Next"].Ref)
		swapped := deref(t, first["Next"]).Properties
		require.Equal(t, pkgPrefix+"Order", swapped["First"].Ref)
		require.Equal(t, pkgPrefix+"User", swapped["Second"].Ref)
		require.Equal(t, root.Ref, swapped["Next"].Ref)
	})
	t.Run("containers", func(t *testing.T) {
		props := deref(t, response(t, "/lookup")).Properties
		fixed := props["Fixed"]
		require.NotNil(t, fixed.Items)
		require.Equal(t, pkgPrefix+"models_User", fixed.Items.Ref)
		require.NotNil(t, fixed.MinItems)
		require.Equal(t, 2, *fixed.MinItems)
		require.NotNil(t, fixed.MaxItems)
		require.Equal(t, 2, *fixed.MaxItems)
		require.NotNil(t, props["Composite"].AdditionalProperties)
		require.Equal(t, pkgPrefix+"models_User", props["Composite"].AdditionalProperties.Ref)
		require.NotNil(t, props["Nested"].Items)
		nested := props["Nested"].Items.AdditionalProperties
		require.NotNil(t, nested)
		require.NotNil(t, nested.MinItems)
		require.Equal(t, 2, *nested.MinItems)
		page := deref(t, nested.Items.Items)
		require.Equal(t, pkgPrefix+"models_User", page.Properties["Items"].Items.Ref)
	})
	t.Run("embeds", func(t *testing.T) {
		listing := deref(t, response(t, "/listing")).Properties
		require.NotNil(t, listing["Items"])
		require.Equal(t, pkgPrefix+"User", listing["Items"].Items.Ref)
		require.Equal(t, "integer", listing["Total"].Type)
		chained := deref(t, response(t, "/chained"))
		require.NotNil(t, chained.Properties["Items"])
		require.Equal(t, pkgPrefix+"User", chained.Properties["Items"].Items.Items.Ref)
		require.Equal(t, "string", deref(t, chained.Properties["Local"]).Properties["Label"].Type)
		require.Empty(t, chained.Required)
		require.Equal(t, "integer", deref(t, response(t, "/plain")).Properties["Code"].Type)
	})
}
