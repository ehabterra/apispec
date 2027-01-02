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

// generateHelperStatusSource writes src as a one-file module and returns the
// spec generated for it with the net/http preset.
func generateHelperStatusSource(t *testing.T, src string) *spec.OpenAPISpec {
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

// helperStatusResponse returns whether GET path documents status, and the $ref
// of its JSON body ("" when it has none).
func helperStatusResponse(doc *spec.OpenAPISpec, path, status string) (string, bool) {
	p, found := doc.Paths[path]
	if !found || p.Get == nil || p.Get.Responses == nil {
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

// Issue #1303: a helper that always writes the status, called before the body
// is written, gives that body its status instead of the implicit 200.
func TestHelperStatusBeforeBodyIsPaired(t *testing.T) {
	doc := generateHelperStatusSource(t, "package main\n"+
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
		"func unauthorized(w http.ResponseWriter) { w.WriteHeader(401) }\n"+
		"\n"+
		"func main() {\n"+
		"\thttp.HandleFunc(\"GET /x\", func(w http.ResponseWriter, r *http.Request) {\n"+
		"\t\tunauthorized(w)\n"+
		"\t\t_ = json.NewEncoder(w).Encode(Problem{})\n"+
		"\t})\n"+
		"\t_ = http.ListenAndServe(\":8080\", nil)\n"+
		"}\n")
	want := "#/components/schemas/example_com_r_Problem"
	if ref, ok := helperStatusResponse(doc, "/x", "401"); !ok || ref != want {
		t.Errorf("401: present=%v ref=%q, want %q", ok, ref, want)
	}
	if _, ok := helperStatusResponse(doc, "/x", "200"); ok {
		t.Error("200 documented, but the handler always sends 401")
	}
}

// A helper that does not always run before the body, or does not always write
// its status, must not decide the body's status.
func TestHelperStatusNotAlwaysBeforeBodyKeepsImplicit200(t *testing.T) {
	doc := generateHelperStatusSource(t, "package main\n"+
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
		"func unauthorized(w http.ResponseWriter) { w.WriteHeader(401) }\n"+
		"\n"+
		"func maybe(w http.ResponseWriter, ok bool) {\n"+
		"\tif ok {\n"+
		"\t\tw.WriteHeader(403)\n"+
		"\t}\n"+
		"}\n"+
		"\n"+
		"func early(w http.ResponseWriter, ok bool) {\n"+
		"\tif ok {\n"+
		"\t\treturn\n"+
		"\t}\n"+
		"\tw.WriteHeader(404)\n"+
		"}\n"+
		"\n"+
		"func main() {\n"+
		"\thttp.HandleFunc(\"GET /branch\", func(w http.ResponseWriter, r *http.Request) {\n"+
		"\t\tif r.URL.RawQuery != \"\" {\n"+
		"\t\t\tunauthorized(w)\n"+
		"\t\t\treturn\n"+
		"\t\t}\n"+
		"\t\t_ = json.NewEncoder(w).Encode(Problem{})\n"+
		"\t})\n"+
		"\thttp.HandleFunc(\"GET /maybe\", func(w http.ResponseWriter, r *http.Request) {\n"+
		"\t\tmaybe(w, r.URL.RawQuery != \"\")\n"+
		"\t\t_ = json.NewEncoder(w).Encode(Problem{})\n"+
		"\t})\n"+
		"\thttp.HandleFunc(\"GET /early\", func(w http.ResponseWriter, r *http.Request) {\n"+
		"\t\tearly(w, r.URL.RawQuery != \"\")\n"+
		"\t\t_ = json.NewEncoder(w).Encode(Problem{})\n"+
		"\t})\n"+
		"\thttp.HandleFunc(\"GET /after\", func(w http.ResponseWriter, r *http.Request) {\n"+
		"\t\t_ = json.NewEncoder(w).Encode(Problem{})\n"+
		"\t\tunauthorized(w)\n"+
		"\t})\n"+
		"\t_ = http.ListenAndServe(\":8080\", nil)\n"+
		"}\n")
	want := "#/components/schemas/example_com_r_Problem"
	for _, path := range []string{"/branch", "/maybe", "/early", "/after"} {
		if ref, ok := helperStatusResponse(doc, path, "200"); !ok || ref != want {
			t.Errorf("%s 200: present=%v ref=%q, want %q", path, ok, ref, want)
		}
	}
}

func TestHelperStatusDoesNotOverrideEarlierResponse(t *testing.T) {
	doc := generateHelperStatusSource(t, "package main\n\nimport (\n \"encoding/json\"\n \"net/http\"\n)\n\ntype Problem struct { Reason string }\ntype Other struct { Message string }\n\nfunc unauthorized(w http.ResponseWriter) { w.WriteHeader(401) }\nfunc hints(w http.ResponseWriter) { w.WriteHeader(103) }\n\nfunc main() {\nhttp.HandleFunc(\"GET /ownFirst\", func(w http.ResponseWriter, r *http.Request) {\n w.WriteHeader(len(r.URL.Path) + 200)\n unauthorized(w)\n _ = json.NewEncoder(w).Encode(Problem{})\n})\nhttp.HandleFunc(\"GET /bodyFirst\", func(w http.ResponseWriter, r *http.Request) {\n _ = json.NewEncoder(w).Encode(Problem{})\n unauthorized(w)\n _ = json.NewEncoder(w).Encode(Problem{})\n})\nhttp.HandleFunc(\"GET /earlyHints\", func(w http.ResponseWriter, r *http.Request) {\n hints(w)\n _ = json.NewEncoder(w).Encode(Problem{})\n})\n\n}\n")
	for _, c := range []struct{ path, status, want string }{{"/ownFirst", "default", "#/components/schemas/example_com_r_Problem"}, {"/ownFirst", "401", "absent"}, {"/bodyFirst", "200", "#/components/schemas/example_com_r_Problem"}, {"/bodyFirst", "401", "absent"}, {"/earlyHints", "200", "#/components/schemas/example_com_r_Problem"}, {"/earlyHints", "103", "absent"}} {
		ref, ok := helperStatusResponse(doc, c.path, c.status)
		if c.want == "absent" {
			if ok && ref != "" {
				t.Errorf("%s %s: unexpected body %q", c.path, c.status, ref)
			}
			continue
		}
		want := c.want
		if want == "none" {
			want = ""
		}
		if !ok || ref != want {
			t.Errorf("%s %s: present=%v ref=%q, want %q", c.path, c.status, ok, ref, want)
		}
	}
}
