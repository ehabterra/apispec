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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestChainedSameVerbRegistrations guards issue #1037: chaining three or more
// registrations with the same verb in one statement must keep every route.
func TestChainedSameVerbRegistrations(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/chainverbs\n\ngo 1.24\n"
	mainGo := `package main

import (
	"encoding/json"
	"net/http"
)

type App struct{}

func (a *App) Get(path string, h http.HandlerFunc) *App  { return a }
func (a *App) Post(path string, h http.HandlerFunc) *App { return a }

type Item struct {
	ID string
}

func h(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{})
}

func main() {
	app := &App{}
	app.Get("/s1", h).Get("/s2", h).Get("/s3", h)
	app.Get("/f1", h).Get("/f2", h).Get("/f3", h).Get("/f4", h)
	app.Get("/m1", h).Post("/m2", h).Get("/m3", h).Post("/m4", h)
}
`
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainGo), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := spec.DefaultHTTPConfig()
	cfg.Framework.RoutePatterns = append(cfg.Framework.RoutePatterns, intspec.RoutePattern{
		CallRegex:       "^(Get|Post)$",
		RecvTypeRegex:   "App$",
		PathFromArg:     true,
		PathArgIndex:    0,
		HandlerFromArg:  true,
		HandlerArgIndex: 1,
		MethodFromCall:  true,
	})

	out, err := NewGenerator(cfg).GenerateFromDirectory(dir)
	if err != nil {
		t.Fatalf("GenerateFromDirectory: %v", err)
	}

	want := []struct {
		path, verb string
	}{
		{"/s1", "GET"}, {"/s2", "GET"}, {"/s3", "GET"},
		{"/f1", "GET"}, {"/f2", "GET"}, {"/f3", "GET"}, {"/f4", "GET"},
		{"/m1", "GET"}, {"/m2", "POST"}, {"/m3", "GET"}, {"/m4", "POST"},
	}
	for _, w := range want {
		op := opFor(pathItem(t, out, w.path), w.verb)
		if op == nil {
			t.Errorf("%s %s missing from spec", w.verb, w.path)
		}
	}
}

// TestChainedInlineHandlerFactory guards linking an inline chained call argument
// (newBuilder().Handler()) back to its call-graph edge so the returned handler's
// response is still documented.
func TestChainedInlineHandlerFactory(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/chainedfactory\n\ngo 1.24\n"
	mainGo := `package main

import (
	"encoding/json"
	"net/http"
)

type Item struct {
	ID string
}

type builder struct{}

func newBuilder() *builder { return &builder{} }

func showItem(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{})
}

func (b *builder) Handler() http.HandlerFunc {
	return showItem
}

func main() {
	http.HandleFunc("GET /items", newBuilder().Handler())
	_ = http.ListenAndServe(":8080", nil)
}
`
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainGo), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := NewGenerator(spec.DefaultHTTPConfig()).GenerateFromDirectory(dir)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	if op := opFor(pathItem(t, out, "/items"), "GET"); op == nil || !responseRefsType(op.Responses, "Item") {
		t.Errorf("GET /items: want Item response from newBuilder().Handler(), got %+v", op)
	}
}
