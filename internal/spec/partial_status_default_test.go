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
	"testing"

	"github.com/ehabterra/apispec/generator"
	"github.com/ehabterra/apispec/spec"
)

// generateHTTPSource writes src as a one-file module and returns the paths of
// the spec generated for it with the net/http preset.
func generateHTTPSource(t *testing.T, src string) *spec.OpenAPISpec {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/r\n\ngo 1.26\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := generator.NewGenerator(spec.DefaultHTTPConfig()).GenerateFromDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// getResponse returns whether GET path documents status, and the $ref of its
// JSON body ("" when it has none).
func getResponse(doc *spec.OpenAPISpec, path, status string) (string, bool) {
	p, found := doc.Paths[path]
	if !found {
		return "", false
	}
	if p.Get == nil || p.Get.Responses == nil {
		return "", false
	}
	r, ok := p.Get.Responses[status]
	if !ok {
		return "", false
	}
	if mt, ok := r.Content["application/json"]; ok && mt.Schema != nil {
		return mt.Schema.Ref, true
	}
	return "", true
}

// Issue #1304: a status variable with a known value on one path and an
// unreadable one on another documents the known status and a default, both
// with the body written after the status.
func TestPartialStatusVariableKeepsDefault(t *testing.T) {
	paths := generateHTTPSource(t, "package main\n"+
		"\n"+
		"import (\n"+
		"\t\"encoding/json\"\n"+
		"\t\"net/http\"\n"+
		")\n"+
		"\n"+
		"type Problem struct {\n"+
		"\tReason string `json:\"reason\"`\n"+
		"}\n"+
		"\n"+
		"func main() {\n"+
		"\thttp.HandleFunc(\"GET /x\", func(w http.ResponseWriter, r *http.Request) {\n"+
		"\t\tcode := 401\n"+
		"\t\tif r.URL.RawQuery != \"\" {\n"+
		"\t\t\tcode = len(r.URL.Path)\n"+
		"\t\t}\n"+
		"\t\tw.WriteHeader(code)\n"+
		"\t\t_ = json.NewEncoder(w).Encode(Problem{})\n"+
		"\t})\n"+
		"\t_ = http.ListenAndServe(\":8080\", nil)\n"+
		"}\n")
	want := "#/components/schemas/example_com_r_Problem"
	if ref, ok := getResponse(paths, "/x", "401"); !ok || ref != want {
		t.Errorf("401: present=%v ref=%q, want %q", ok, ref, want)
	}
	if ref, ok := getResponse(paths, "/x", "default"); !ok || ref != want {
		t.Errorf("default: present=%v ref=%q, want %q", ok, ref, want)
	}
}

// Issue #840: the same shape without a JSON body still documents the default.
func TestPartialStatusVariableWithoutBodyKeepsDefault(t *testing.T) {
	paths := generateHTTPSource(t, "package main\n"+
		"\n"+
		"import (\n"+
		"\t\"io\"\n"+
		"\t\"net/http\"\n"+
		")\n"+
		"\n"+
		"func residue(w http.ResponseWriter, r *http.Request) {\n"+
		"\tresp, _ := http.Get(\"http://u\")\n"+
		"\tcode := 200\n"+
		"\tif r.URL.Path != \"\" {\n"+
		"\t\tcode = resp.StatusCode\n"+
		"\t}\n"+
		"\tw.WriteHeader(code)\n"+
		"\tio.Copy(w, resp.Body)\n"+
		"}\n"+
		"\n"+
		"func main() {\n"+
		"\thttp.HandleFunc(\"GET /x\", residue)\n"+
		"}\n")
	if _, ok := getResponse(paths, "/x", "200"); !ok {
		t.Error("200 missing")
	}
	if _, ok := getResponse(paths, "/x", "default"); !ok {
		t.Error("default missing")
	}
}
