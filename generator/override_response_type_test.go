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

package generator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// overrideTypesModule declares User in two packages, so a bare `User` in an
// override is ambiguous program-wide and resolves only against the route's
// package, and an Envelope whose field is a User.
var overrideTypesModule = map[string]string{
	"go.mod": "module ovtypes\n\ngo 1.21\n",
	"main.go": `package main

import (
	"encoding/json"
	"net/http"

	"ovtypes/admin"
)

type User struct {
	Name string ` + "`json:\"name\"`" + `
}

type Envelope struct {
	Data User   ` + "`json:\"data\"`" + `
	Meta string ` + "`json:\"meta\"`" + `
}

func loadUser() User { return User{Name: "x"} }

func getUser(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(loadUser()) }

func listUsers(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode([]User{}) }

func getAdmin(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(admin.User{}) }

func main() {
	http.HandleFunc("GET /user", getUser)
	http.HandleFunc("GET /users", listUsers)
	http.HandleFunc("GET /admin", getAdmin)
	_ = http.ListenAndServe(":8080", nil)
}
`,
	"admin/admin.go": `package admin

type User struct {
	Role string ` + "`json:\"role\"`" + `
}
`,
}

// TestOverrideResponseTypeComponents covers responseType overrides whose type
// is a map of a named type, or a struct that embeds the replaced type as a
// field: both must keep referencing the route package's real User component.
func TestOverrideResponseTypeComponents(t *testing.T) {
	generate := func(t *testing.T, yamlBody string) *spec.OpenAPISpec {
		t.Helper()
		dir := t.TempDir()
		for name, body := range overrideTypesModule {
			p := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
				t.Fatalf("write %s: %v", name, err)
			}
		}
		cfgPath := filepath.Join(t.TempDir(), "overrides.yaml")
		if err := os.WriteFile(cfgPath, []byte(yamlBody), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		cfg, err := spec.LoadAPISpecConfigOnto(cfgPath, spec.DefaultHTTPConfig())
		if err != nil {
			t.Fatalf("LoadAPISpecConfigOnto: %v", err)
		}
		out, err := NewGenerator(cfg).GenerateFromDirectory(dir)
		if err != nil {
			t.Fatalf("GenerateFromDirectory: %v", err)
		}
		noDanglingRefs(t, out)
		noUnresolvedPlaceholders(t, out)
		return out
	}
	const userRef = "#/components/schemas/ovtypes_User"

	t.Run("map value type resolves in the route's package", func(t *testing.T) {
		out := generate(t, `overrides:
  - functionName: listUsers
    responseType: map[string]User
`)
		s := opFor(out.Paths["/users"], "GET").Responses["200"].Content["application/json"].Schema
		if s == nil || s.Type != "object" || s.AdditionalProperties == nil || s.AdditionalProperties.Ref != userRef {
			t.Fatalf("GET /users 200 schema = %+v, want object with additionalProperties $ref %s", s, userRef)
		}
	})

	t.Run("replaced type stays when the new type depends on it", func(t *testing.T) {
		out := generate(t, `overrides:
  - functionName: getUser
    responseType: Envelope
  - functionName: listUsers
    responseType: string
`)
		s := opFor(out.Paths["/user"], "GET").Responses["200"].Content["application/json"].Schema
		if s == nil || s.Ref != "#/components/schemas/ovtypes_Envelope" {
			t.Fatalf("GET /user 200 schema = %+v, want $ref to ovtypes_Envelope", s)
		}
		user := out.Components.Schemas["ovtypes_User"]
		if user == nil || user.Properties["name"] == nil {
			t.Fatalf("ovtypes_User component = %+v, want the declared struct with a name property", user)
		}
	})
}
