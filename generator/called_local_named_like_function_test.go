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

// TestCalledLocalNamedLikeFunction guards issue #1038: calling a local variable
// or parameter whose name matches a package function must not document that
// function's body unless the local's target is proven.
func TestCalledLocalNamedLikeFunction(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/shadowcall\n\ngo 1.24\n"
	mainGo := `package main

import (
	"encoding/json"
	"net/http"
	"os"
)

type User struct {
	ID string
}

type Order struct {
	ID string
}

func create(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(User{})
}

func order(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Order{})
}

func makePayload(w http.ResponseWriter) any {
	_ = json.NewEncoder(w).Encode(User{})
	return nil
}

var handlers = map[string]http.HandlerFunc{"order": order}
var payloadMakers = map[string]func(http.ResponseWriter) any{}

func shadowedLocal(w http.ResponseWriter, r *http.Request) {
	create := handlers[os.Getenv("H")]
	create(w, r)
}

func knownLocal(w http.ResponseWriter, r *http.Request) {
	create := create
	create(w, r)
}

func nestedShadowedArg(w http.ResponseWriter, r *http.Request) {
	makePayload := payloadMakers[os.Getenv("H")]
	_ = json.NewEncoder(w).Encode(makePayload(w))
}

func shadowedParam(create http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		create(w, r)
	}
}

func realCall(w http.ResponseWriter, r *http.Request) {
	create(w, r)
}

func main() {
	http.HandleFunc("GET /shadowed-local", shadowedLocal)
	http.HandleFunc("GET /known-local", knownLocal)
	http.HandleFunc("GET /nested-shadowed-arg", nestedShadowedArg)
	http.HandleFunc("GET /shadowed-param", shadowedParam(handlers[os.Getenv("H")]))
	http.HandleFunc("GET /shadowed-param-known", shadowedParam(order))
	http.HandleFunc("GET /real", realCall)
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

	if op := opFor(pathItem(t, out, "/real"), "GET"); op == nil || !responseRefsType(op.Responses, "User") {
		t.Errorf("GET /real: want User response, got %+v", op)
	}
	if op := opFor(pathItem(t, out, "/known-local"), "GET"); op == nil || !responseRefsType(op.Responses, "User") {
		t.Errorf("GET /known-local: want User response when local holds package function create, got %+v", op)
	}
	if op := opFor(pathItem(t, out, "/shadowed-param-known"), "GET"); op == nil || !responseRefsType(op.Responses, "Order") {
		t.Errorf("GET /shadowed-param-known: want Order response from caller's argument, got %+v", op)
	}
	if op := opFor(pathItem(t, out, "/shadowed-local"), "GET"); op == nil {
		t.Errorf("GET /shadowed-local: route missing")
	} else if responseRefsType(op.Responses, "User") {
		t.Errorf("GET /shadowed-local: must not document shadowed package function create (User)")
	}
	if op := opFor(pathItem(t, out, "/nested-shadowed-arg"), "GET"); op == nil {
		t.Errorf("GET /nested-shadowed-arg: route missing")
	} else if responseRefsType(op.Responses, "User") {
		t.Errorf("GET /nested-shadowed-arg: must not expand shadowed package function makePayload (User) inside argument call")
	}
	if op := opFor(pathItem(t, out, "/shadowed-param"), "GET"); op == nil {
		t.Errorf("GET /shadowed-param: route missing")
	} else if responseRefsType(op.Responses, "User") {
		t.Errorf("GET /shadowed-param: must not document shadowed package function create (User)")
	}
}
