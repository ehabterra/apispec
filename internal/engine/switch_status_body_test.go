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

package engine

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSwitchCaseMultiStatusBody verifies that every status in a multi-value
// switch case receives the body written right after WriteHeader (issue #1041).
func TestSwitchCaseMultiStatusBody(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/sw\n\ngo 1.24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := `package main

import (
	"encoding/json"
	"net/http"
)

type ErrBody struct {
	Message string ` + "`json:\"message\"`" + `
}

func fail(w http.ResponseWriter, code int) {
	switch code {
	case 401, 403:
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(ErrBody{})
	default:
		w.WriteHeader(500)
	}
}

func handle(w http.ResponseWriter, r *http.Request) {
	fail(w, len(r.URL.Path))
}

func main() {
	http.HandleFunc("/items", handle)
	_ = http.ListenAndServe(":8080", nil)
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := NewEngine(&EngineConfig{InputDir: dir}).GenerateOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	item, ok := doc.Paths["/items"]
	if !ok {
		t.Fatalf("missing /items in %+v", doc.Paths)
	}
	op := item.Get
	if op == nil {
		op = item.Post
	}
	if op == nil {
		t.Fatalf("missing GET/POST /items in %+v", item)
	}
	for _, code := range []string{"401", "403"} {
		resp, ok := op.Responses[code]
		if !ok {
			t.Fatalf("missing response %s (got %+v)", code, op.Responses)
		}
		if len(resp.Content) == 0 {
			t.Errorf("response %s has no content (got %+v)", code, resp)
		}
	}
	if resp500, ok := op.Responses["500"]; ok && len(resp500.Content) != 0 {
		t.Errorf("response 500 should have no content (got %+v)", resp500)
	}
}
