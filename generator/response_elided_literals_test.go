// Copyright 2027 Ehab Terra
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

package generator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResponseElidedCompositeLiterals(t *testing.T) {
	cases := []struct {
		name     string
		elided   string
		explicit string
		members  []string
		wantType string
	}{
		{"map", `map[string]User{"a": {Name: "x"}}`, `map[string]User{"a": User{Name: "x"}}`, []string{"a", "Name"}, "string"},
		{"pointer", `map[string]*User{"a": {Name: "x"}}`, `map[string]*User{"a": &User{Name: "x"}}`, []string{"a", "Name"}, "string"},
		{"alias", `map[string]Alias{"a": {Name: "x"}}`, `map[string]Alias{"a": User{Name: "x"}}`, []string{"a", "Name"}, "string"},
		{"anonymous", `map[string]struct{ Name string }{"a": {Name: "x"}}`, `map[string]struct{ Name string }{"a": struct{ Name string }{Name: "x"}}`, []string{"a", "Name"}, "string"},
		{"generic", `map[string]foreign.Box[User]{"a": {Value: User{}}}`, `map[string]foreign.Box[User]{"a": foreign.Box[User]{Value: User{}}}`, []string{"a", "Value", "Name"}, "string"},
		{"foreign-pointer", `map[string]*foreign.User{"a": {ID: 1}}`, `map[string]*foreign.User{"a": &foreign.User{ID: 1}}`, []string{"a", "ID"}, "integer"},
		{"nested-map", `map[string]map[string]User{"a": {"b": {Name: "x"}}}`, `map[string]map[string]User{"a": map[string]User{"b": User{Name: "x"}}}`, []string{"a", "additionalProperties", "Name"}, "string"},
		{"slice", `map[string][]User{"a": {{Name: "x"}}}`, `map[string][]User{"a": []User{User{Name: "x"}}}`, []string{"a", "items", "Name"}, "string"},
		{"keyed-array", `map[string]UserArray{"a": {1: {Name: "x"}}}`, `map[string]UserArray{"a": UserArray{1: &User{Name: "x"}}}`, []string{"a", "items", "Name"}, "string"},
		{"named-map", `Users{"a": {Name: "x"}}`, `Users{"a": User{Name: "x"}}`, []string{"additionalProperties", "Name"}, "string"},
		{"named-slice", `map[string]UserList{"a": {{Name: "x"}}}`, `map[string]UserList{"a": UserList{User{Name: "x"}}}`, []string{"a", "items", "Name"}, "string"},
		{"variable", `map[string]User{"a": u}`, `map[string]User{"a": User{Name: "x"}}`, []string{"a", "Name"}, "string"},
		{"envelope", `map[string]any{"a": u}`, `map[string]any{"a": User{Name: "x"}}`, []string{"a", "Name"}, "string"},
	}

	var main strings.Builder
	main.WriteString(`package main

import (
	"encoding/json"
	"net/http"

	foreign "example.com/elided/model"
)

type User struct{ Name string }
type Alias = User
type Users map[string]User
type UserList []User
type UserArray [2]*User

func main() {
`)
	for _, tc := range cases {
		for _, variant := range []struct{ name, expr string }{
			{"input", tc.elided},
			{"explicit", tc.explicit},
		} {
			fmt.Fprintf(&main, `http.HandleFunc("GET /%s/%s", func(w http.ResponseWriter, r *http.Request) {
	u := User{Name: "x"}
	_ = u
	_ = json.NewEncoder(w).Encode(%s)
})
`, tc.name, variant.name, variant.expr)
		}
	}
	main.WriteString("}\n")

	dir := t.TempDir()
	for name, source := range map[string]string{
		"go.mod": "module example.com/elided\n\ngo 1.26\n",
		"model/types.go": `package models
type User struct{ ID int }
type Box[T any] struct{ Value T }
`,
		"main.go": main.String(),
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	out, err := NewGenerator(spec.DefaultHTTPConfig()).GenerateFromDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := responseSchemaOf(t, out, "/"+tc.name+"/input", "GET", "200")
			want := responseSchemaOf(t, out, "/"+tc.name+"/explicit", "GET", "200")
			gotJSON, err := json.Marshal(got)
			require.NoError(t, err)
			wantJSON, err := json.Marshal(want)
			require.NoError(t, err)
			assert.JSONEq(t, string(wantJSON), string(gotJSON))
			schema := got
			for _, member := range tc.members {
				if schema.Ref != "" {
					schema = out.Components.Schemas[strings.TrimPrefix(schema.Ref, "#/components/schemas/")]
				}
				switch member {
				case "additionalProperties":
					schema = schema.AdditionalProperties
				case "items":
					schema = schema.Items
				default:
					schema = schema.Properties[member]
				}
				if schema == nil {
					t.Fatalf("missing %q schema along %v", member, tc.members)
				}
			}
			if schema.Type != tc.wantType {
				t.Errorf("type at %v = %q, want %q", tc.members, schema.Type, tc.wantType)
			}
		})
	}
}
