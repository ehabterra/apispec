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
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_GinOverrides covers issue #892 on testdata/gin: matching
// overrides by bare handler name, pkg.Handler and full import path, setting
// description, adding a response via responseStatus, and setting the body of
// the named response (or the 2xx response when responseStatus is omitted) via
// responseType.
func TestTestdata_GinOverrides(t *testing.T) {
	loadWithYAML := func(t *testing.T, yamlBody string) *spec.OpenAPISpec {
		t.Helper()
		cfgPath := filepath.Join(t.TempDir(), "overrides.yaml")
		if err := os.WriteFile(cfgPath, []byte(yamlBody), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		cfg, err := spec.LoadAPISpecConfigOnto(cfgPath, spec.DefaultGinConfig())
		if err != nil {
			t.Fatalf("LoadAPISpecConfigOnto: %v", err)
		}
		out := loadTestdata(t, "gin", cfg)
		noDanglingRefs(t, out)
		noUnresolvedPlaceholders(t, out)
		return out
	}

	statusesOf := func(t *testing.T, out *spec.OpenAPISpec, path, method string) []string {
		t.Helper()
		op := opFor(out.Paths[path], method)
		if op == nil {
			t.Fatalf("%s %s missing", method, path)
		}
		var got []string
		for k := range op.Responses {
			got = append(got, k)
		}
		slices.Sort(got)
		return got
	}

	t.Run("bare and package-qualified handler names", func(t *testing.T) {
		out := loadWithYAML(t, `overrides:
  - functionName: GetUser
    summary: Fetch a user by ID
    description: Returns the user record for the given ID.
    responseStatus: 401
  - functionName: CreateUser
    responseType: string
  - functionName: gin.DeleteUser
    responseStatus: 200
    responseType: User
`)

		getUser := opFor(out.Paths["/users/{id}"], "GET")
		if getUser.Summary != "Fetch a user by ID" {
			t.Errorf("GET /users/{id} summary = %q, want %q", getUser.Summary, "Fetch a user by ID")
		}
		if getUser.Description != "Returns the user record for the given ID." {
			t.Errorf("GET /users/{id} description = %q, want %q", getUser.Description, "Returns the user record for the given ID.")
		}
		if got := statusesOf(t, out, "/users/{id}", "GET"); !slices.Equal(got, []string{"200", "400", "401", "404"}) {
			t.Fatalf("GET /users/{id} statuses = %v, want [200 400 401 404]", got)
		}
		if len(getUser.Responses["401"].Content) != 0 {
			t.Errorf("GET /users/{id} 401 content = %v, want bodyless response", getUser.Responses["401"].Content)
		}
		if s := getUser.Responses["200"].Content["application/json"].Schema; s == nil || s.Ref == "" {
			t.Errorf("GET /users/{id} 200 lost its User $ref: %+v", s)
		}

		createUser := opFor(out.Paths["/users/"], "POST")
		if got := statusesOf(t, out, "/users/", "POST"); !slices.Equal(got, []string{"201", "400"}) {
			t.Fatalf("POST /users/ statuses = %v, want [201 400]", got)
		}
		if s := createUser.Responses["201"].Content["application/json"].Schema; s == nil || s.Type != "string" {
			t.Errorf("POST /users/ 201 schema = %+v, want string", s)
		}
		if s := createUser.Responses["400"].Content["application/json"].Schema; s == nil || s.Type == "string" {
			t.Errorf("POST /users/ 400 error schema was overwritten: %+v", s)
		}

		deleteUser := opFor(out.Paths["/users/{id}"], "DELETE")
		if s := deleteUser.Responses["200"].Content["application/json"].Schema; s == nil || s.Ref != "#/components/schemas/github_com_ehabterra_apispec_testdata_gin_User" {
			t.Errorf("DELETE /users/{id} 200 schema = %+v, want $ref to gin User component", s)
		}
	})

	t.Run("full import-path handler with typed added status", func(t *testing.T) {
		out := loadWithYAML(t, `overrides:
  - functionName: "github.com/ehabterra/apispec/testdata/gin.GetUser"
    summary: OVERRIDDEN
    tags: [ovtag]
    description: Returns the user record.
    responseStatus: 401
    responseType: string
`)

		getUser := opFor(out.Paths["/users/{id}"], "GET")
		if getUser.Summary != "OVERRIDDEN" {
			t.Errorf("summary = %q, want OVERRIDDEN", getUser.Summary)
		}
		if getUser.Description != "Returns the user record." {
			t.Errorf("description = %q, want %q", getUser.Description, "Returns the user record.")
		}
		if !slices.Equal(getUser.Tags, []string{"ovtag"}) {
			t.Errorf("tags = %v, want [ovtag]", getUser.Tags)
		}
		if got := statusesOf(t, out, "/users/{id}", "GET"); !slices.Equal(got, []string{"200", "400", "401", "404"}) {
			t.Fatalf("statuses = %v, want [200 400 401 404]", got)
		}
		if s := getUser.Responses["401"].Content["application/json"].Schema; s == nil || s.Type != "string" {
			t.Errorf("401 schema = %+v, want string", s)
		}
		if s := getUser.Responses["200"].Content["application/json"].Schema; s == nil || s.Ref == "" {
			t.Errorf("200 lost its User $ref: %+v", s)
		}
	})
}
