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

// TestDiscardOverwrite covers issue #1042: an unconditional reassignment to
// io.Discard hides the earlier response-writer assignment, while a conditional
// reassignment still keeps the response documented.
func TestDiscardOverwrite(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/disc\n\ngo 1.24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := `package main

import (
	"encoding/json"
	"io"
	"net/http"
)

type ErrBody struct {
	Message string ` + "`json:\"message\"`" + `
}

func overwritten(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	dst = io.Discard
	_ = json.NewEncoder(dst).Encode(ErrBody{})
	w.WriteHeader(204)
}

func conditional(w http.ResponseWriter, r *http.Request) {
	var dst io.Writer = w
	if r.URL.Query().Get("quiet") == "1" {
		dst = io.Discard
	}
	_ = json.NewEncoder(dst).Encode(ErrBody{})
	w.WriteHeader(204)
}

func main() {
	http.HandleFunc("/overwritten", overwritten)
	http.HandleFunc("/conditional", conditional)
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
	opOver := doc.Paths["/overwritten"].Post
	if opOver == nil {
		t.Fatalf("missing POST /overwritten in %+v", doc.Paths)
	}
	if _, ok := opOver.Responses["200"]; ok {
		t.Errorf("/overwritten must not document 200 after unconditional overwrite with io.Discard (got %+v)", opOver.Responses)
	}
	if _, ok := opOver.Responses["204"]; !ok {
		t.Errorf("/overwritten missing 204 (got %+v)", opOver.Responses)
	}

	opCond := doc.Paths["/conditional"].Post
	if opCond == nil {
		t.Fatalf("missing POST /conditional in %+v", doc.Paths)
	}
	if resp, ok := opCond.Responses["200"]; !ok || len(resp.Content) == 0 {
		t.Errorf("/conditional must keep 200 with body (got %+v)", opCond.Responses)
	}
}
