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

// overrideFieldPathModule registers UserHandler.List through a struct field
// named Handler, next to a plain Handler.List, so the field path
// (Deps.Handler.List) ends in the other handler's Type.Method name.
var overrideFieldPathModule = map[string]string{
	"go.mod": "module ovfield\n\ngo 1.22\n",
	"main.go": `package main

import "net/http"

type Handler struct{}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }

type UserHandler struct{}

func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) }

type Deps struct{ Handler *UserHandler }

func main() {
	mux := http.NewServeMux()
	deps := Deps{Handler: &UserHandler{}}
	plain := &Handler{}
	mux.HandleFunc("GET /field", deps.Handler.List)
	mux.HandleFunc("GET /plain", plain.List)
	_ = http.ListenAndServe(":8080", mux)
}
`,
}

// TestOverrideFieldPathHandler checks that a Type.Method override targets the
// handler's declared receiver, not a struct field that happens to share the
// type's name, while the full field path still names the field route.
func TestOverrideFieldPathHandler(t *testing.T) {
	generate := func(t *testing.T, yamlBody string) *spec.OpenAPISpec {
		t.Helper()
		dir := t.TempDir()
		for name, body := range overrideFieldPathModule {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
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
		return out
	}
	summaries := func(t *testing.T, out *spec.OpenAPISpec) (field, plain string) {
		t.Helper()
		f, p := opFor(out.Paths["/field"], "GET"), opFor(out.Paths["/plain"], "GET")
		if f == nil || p == nil {
			t.Fatalf("missing operations: /field=%v /plain=%v", f, p)
		}
		return f.Summary, p.Summary
	}

	cases := []struct {
		name, functionName, wantField, wantPlain string
	}{
		{"Type.Method skips a field of that name", "Handler.List", "", "picked"},
		{"declaring Type.Method matches the field route", "UserHandler.List", "picked", ""},
		{"full field path matches the field route", "ovfield.Deps.Handler.List", "picked", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := generate(t, "overrides:\n  - functionName: "+tc.functionName+"\n    summary: picked\n")
			field, plain := summaries(t, out)
			if field != tc.wantField || plain != tc.wantPlain {
				t.Fatalf("%s: /field summary = %q, /plain summary = %q; want %q, %q",
					tc.functionName, field, plain, tc.wantField, tc.wantPlain)
			}
		})
	}
}
