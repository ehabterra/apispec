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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

func TestResponseMapTypes(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"go.mod": "module example.com/maptypes\n\ngo 1.24\n",
		"model/types.go": `package models
type User struct {
	ForeignID int
}
type Env[T any] struct {
	Data T
}
`,
		"main.go": `package main

import (
	"encoding/json"
	"net/http"
	"time"

	foreign "example.com/maptypes/model"
)

type User struct {
	Name string
}
type Env[T any] struct {
	Data T
}
type Holder struct {
	Pointers map[string]*User
	Generics map[string]*Env[User]
}
type Recursive[T any] struct {
	Data T
	Next *Recursive[T]
}

func main() {
	http.HandleFunc("GET /pointer", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]*User{})
	})
	http.HandleFunc("GET /primitive", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]*int{})
	})
	http.HandleFunc("GET /generic", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]Env[User]{})
	})
	http.HandleFunc("GET /generic-pointer-map", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Env[map[string]*User]{})
	})
	http.HandleFunc("GET /nested", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Env[map[string]map[string]*foreign.Env[User]]{})
	})
	http.HandleFunc("GET /assigned", func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]*foreign.Env[foreign.User]{}
		json.NewEncoder(w).Encode(payload)
	})
	http.HandleFunc("GET /assigned-envelope", func(w http.ResponseWriter, r *http.Request) {
		payload := Env[map[string]*foreign.User]{}
		json.NewEncoder(w).Encode(payload)
	})
	http.HandleFunc("GET /plain-map", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]User{})
	})
	http.HandleFunc("GET /external-map", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]time.Time{})
	})
	http.HandleFunc("GET /generic-map", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Env[map[string]User]{})
	})
	http.HandleFunc("GET /generic-slice-map", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Env[map[string][]User]{})
	})
	http.HandleFunc("GET /slice", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]Env[User]{})
	})
	http.HandleFunc("GET /holder", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(&Holder{})
	})
	http.HandleFunc("GET /recursive", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Recursive[map[string]*User]{})
	})
	_ = http.ListenAndServe(":8080", nil)
}
`,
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

	external := responseSchemaOf(t, out, "/external-map", "GET", "200").AdditionalProperties
	if external == nil || external.Type != "string" || external.Format != "date-time" {
		t.Errorf("GET /external-map: want date-time values, got %+v", external)
	}

	const (
		prefix = "#/components/schemas/"
		user   = prefix + "example_com_maptypes_User"
		env    = prefix + "example_com_maptypes_Env_User"
	)
	for _, tc := range []struct {
		path    string
		members []string
		wantRef string
		want    string
	}{
		{"/pointer", []string{"additionalProperties"}, user, "object"},
		{"/primitive", []string{"additionalProperties"}, "", "integer"},
		{"/generic", []string{"additionalProperties"}, env, "object"},
		{"/generic", []string{"additionalProperties", "Data"}, user, "object"},
		{"/generic-pointer-map", []string{"Data", "additionalProperties"}, user, "object"},
		{"/nested", []string{"Data", "additionalProperties", "additionalProperties", "Data"}, user, "object"},
		{"/assigned", []string{"additionalProperties", "Data", "ForeignID"}, "", "integer"},
		{"/assigned-envelope", []string{"Data", "additionalProperties"}, prefix + "example_com_maptypes_model_User", "object"},
		{"/plain-map", []string{"additionalProperties"}, user, "object"},
		{"/generic-map", []string{"Data", "additionalProperties"}, user, "object"},
		{"/generic-slice-map", []string{"Data", "additionalProperties", "items"}, user, "object"},
		{"/slice", []string{"items"}, env, "object"},
		{"/holder", []string{"Pointers", "additionalProperties"}, user, "object"},
		{"/holder", []string{"Generics", "additionalProperties"}, env, "object"},
		{"/recursive", []string{"Next", "Data", "additionalProperties"}, user, "object"},
	} {
		t.Run(tc.path+"/"+strings.Join(tc.members, "/"), func(t *testing.T) {
			schema := responseSchemaOf(t, out, tc.path, "GET", "200")
			for _, member := range tc.members {
				if schema.Ref != "" {
					schema = out.Components.Schemas[strings.TrimPrefix(schema.Ref, prefix)]
				}
				if schema == nil {
					t.Fatalf("missing parent schema for %s", member)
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
					t.Fatalf("missing schema for %s", member)
				}
			}
			if tc.wantRef != "" && schema.Ref != tc.wantRef {
				t.Errorf("reference = %q, want %q", schema.Ref, tc.wantRef)
			}
			if schema.Ref != "" {
				schema = out.Components.Schemas[strings.TrimPrefix(schema.Ref, prefix)]
			}
			if schema == nil {
				t.Fatal("missing referenced schema")
			}
			if schema.Type != tc.want {
				t.Errorf("type = %q, want %q", schema.Type, tc.want)
			}
		})
	}
}
