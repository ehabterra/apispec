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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
)

// Issue #1204: MaxChildrenPerNode cut a function's calls without a word, so
// routes went missing (or, for a dropped Group call, were documented without
// its prefix) and --strict passed. These tests build the big programs in a
// temp dir rather than committing them.

const childLimitHeader = "package main\n\nimport \"net/http\"\n\nfunc h(w http.ResponseWriter, r *http.Request) {}\n\n"

// childLimitProgram writes a net/http module whose body is the given source.
func childLimitProgram(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":  "module childlimit\n\ngo 1.22\n",
		"main.go": childLimitHeader + body,
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func routeLines(prefix string, from, to int) string {
	var b strings.Builder
	for i := from; i < to; i++ {
		fmt.Fprintf(&b, "\tmux.HandleFunc(\"GET /%s%d\", h)\n", prefix, i)
	}
	return b.String()
}

func mainWith(body string) string {
	return "func main() {\n\tmux := http.NewServeMux()\n" + body + "\t_ = http.ListenAndServe(\":8080\", mux)\n}\n"
}

type childLimitRun struct {
	paths    int
	count    int
	names    []string
	findings []engine.StrictFinding
}

func runChildLimit(t *testing.T, dir string, maxChildren int) childLimitRun {
	t.Helper()
	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = dir
	if maxChildren > 0 {
		cfg.MaxChildrenPerNode = maxChildren
	}
	eng := engine.NewEngine(cfg)
	out, err := eng.GenerateOpenAPI()
	if err != nil {
		t.Fatalf("GenerateOpenAPI: %v", err)
	}
	st := eng.GetExpansionStats()
	return childLimitRun{
		paths:    len(out.Paths),
		count:    st.ChildLimitCount,
		names:    st.ChildLimitNames,
		findings: eng.StrictFindings(engine.StrictCategories()),
	}
}

func hasTruncationFinding(fs []engine.StrictFinding) *engine.StrictFinding {
	for i := range fs {
		if fs[i].Category == engine.StrictTruncation && strings.Contains(fs[i].Detail, "--max-children") {
			return &fs[i]
		}
	}
	return nil
}

func TestChildLimitIsReported(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		max       int
		wantPaths int
		wantFuncs int
	}{
		{"just under", mainWith(routeLines("r", 0, 499)), 0, 499, 0},
		{"at the limit", mainWith(routeLines("r", 0, 500)), 0, 500, 0},
		{"over the limit", mainWith(routeLines("r", 0, 501)), 0, 500, 1},
		{"raised limit", mainWith(routeLines("r", 0, 600)), 1000, 600, 0},
		// Two routers of 300 each: the limit is per router or function, not per file.
		{"two functions under it", "func a() {\n\tmux := http.NewServeMux()\n" + routeLines("a", 0, 300) + "}\n" +
			mainWith("\ta()\n"+routeLines("b", 0, 300)), 0, 600, 0},
		// The control: the same 600 routes through two helpers are complete.
		{"two helpers", "func a(mux *http.ServeMux) {\n" + routeLines("a", 0, 300) + "}\n\nfunc b(mux *http.ServeMux) {\n" + routeLines("b", 0, 300) + "}\n" +
			mainWith("\ta(mux)\n\tb(mux)\n"), 0, 600, 0},
		// Handler bodies with very many calls lose no route and fail nothing.
		{"600 writes in a handler", "func big(w http.ResponseWriter, r *http.Request) {\n" + strings.Repeat("\tw.Write([]byte(\"x\"))\n", 600) + "}\n\n" +
			mainWith("\tmux.HandleFunc(\"GET /big\", big)\n"), 0, 1, 0},
		{"600 error branches in a handler", "func bad(w http.ResponseWriter, m string) { http.Error(w, m, 400) }\n\nfunc big(w http.ResponseWriter, r *http.Request) {\n" +
			strings.Repeat("\tif r.URL.Path == \"x\" {\n\t\tbad(w, \"no\")\n\t\treturn\n\t}\n", 600) + "}\n\n" +
			mainWith("\tmux.HandleFunc(\"GET /big\", big)\n"), 0, 1, 0},
		// One router fed by two functions counts together: 300 + 300 on one mux
		// drops 100 routes, and that is reported.
		{"one router, two functions", "func a(mux *http.ServeMux) {\n" + routeLines("a", 0, 300) + "}\n" +
			mainWith("\ta(mux)\n"+routeLines("b", 0, 300)), 0, 500, 1},
		// 600 calls that reach no route, then one route: nothing was lost.
		{"harmless calls", "func noop() {}\n\n" + mainWith(strings.Repeat("\tnoop()\n", 600)+routeLines("r", 0, 1)), 0, 1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runChildLimit(t, childLimitProgram(t, tc.body), tc.max)
			if r.paths != tc.wantPaths {
				t.Errorf("paths = %d, want %d", r.paths, tc.wantPaths)
			}
			if r.count != tc.wantFuncs {
				t.Errorf("functions reported = %d (%v), want %d", r.count, r.names, tc.wantFuncs)
			}
			f := hasTruncationFinding(r.findings)
			if (f != nil) != (tc.wantFuncs > 0) {
				t.Errorf("strict truncation finding = %v, want present=%v", f, tc.wantFuncs > 0)
			}
			if f != nil && !strings.Contains(f.Detail, "childlimit.") {
				t.Errorf("finding does not name the function: %s", f.Detail)
			}
		})
	}
}

// A helper that registers routes takes a slot too; left out, all its routes go.
func TestChildLimitHelperCall(t *testing.T) {
	body := "func reg(mux *http.ServeMux) {\n\tmux.HandleFunc(\"GET /helper\", h)\n}\n\n" +
		mainWith(routeLines("r", 0, 499)+"\treg(mux)\n"+routeLines("z", 0, 1))
	dir := childLimitProgram(t, body)
	r := runChildLimit(t, dir, 0)
	if r.count != 1 || hasTruncationFinding(r.findings) == nil {
		t.Fatalf("not reported: count=%d findings=%v", r.count, r.findings)
	}
	if r.paths != 500 {
		t.Errorf("paths = %d, want 500 (the last route is left out)", r.paths)
	}
	// Raised, nothing is lost and nothing is said.
	r = runChildLimit(t, dir, 1000)
	if r.paths != 501 || r.count != 0 || hasTruncationFinding(r.findings) != nil {
		t.Errorf("raised limit: paths=%d count=%d", r.paths, r.count)
	}
}

// A shared helper over the limit, called twice, is one finding.
func TestChildLimitSharedHelperIsOneFinding(t *testing.T) {
	body := "func reg(mux *http.ServeMux, p string) {\n" + routeLines("s", 0, 501) + "}\n\n" +
		mainWith("\treg(mux, \"a\")\n\treg(mux, \"b\")\n")
	r := runChildLimit(t, childLimitProgram(t, body), 0)
	if r.count != 1 {
		t.Fatalf("functions reported = %d (%v), want 1", r.count, r.names)
	}
	if !strings.Contains(r.names[0], "reg") {
		t.Errorf("first name = %q, want the helper", r.names[0])
	}
}

// --strict=paths alone must not trip on it: it is a truncation finding.
func TestChildLimitOnlyInTruncationCategory(t *testing.T) {
	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = childLimitProgram(t, mainWith(routeLines("r", 0, 501)))
	eng := engine.NewEngine(cfg)
	if _, err := eng.GenerateOpenAPI(); err != nil {
		t.Fatal(err)
	}
	if got := eng.StrictFindings([]engine.StrictCategory{engine.StrictPaths}); len(got) != 0 {
		t.Errorf("--strict=paths reported %v", got)
	}
	if got := eng.StrictFindings([]engine.StrictCategory{engine.StrictTruncation}); len(got) == 0 {
		t.Error("--strict=truncation did not report the cut")
	}
}

// The wrong-path form: a dropped Group call leaves its routes without the
// prefix. 60 helpers each return a chain of 20 groups, all called from main.
func TestChildLimitDroppedGroupIsReported(t *testing.T) {
	dir := t.TempDir()
	fixture := filepath.Join("..", "testdata", "group_arg_inline")
	for _, f := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join(fixture, f))
		if err != nil {
			t.Fatal(err)
		}
		if f == "go.mod" {
			b = []byte(strings.Replace(string(b), "module github.com/ehabterra/apispec/testdata/group_arg_inline", "module childgroups", 1))
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var b strings.Builder
	b.WriteString("package main\n\nimport \"github.com/gin-gonic/gin\"\n\nfunc h(c *gin.Context) {}\n\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "func chain%d(r gin.IRouter) {\n\tg := r.Group(\"/x%d\")\n", i, i)
		for j := 0; j < 20; j++ {
			fmt.Fprintf(&b, "\tg = g.Group(\"/g%d\")\n", j)
		}
		b.WriteString("\tg.GET(\"/y\", h)\n}\n\n")
	}
	b.WriteString("func main() {\n\tr := gin.New()\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "\tchain%d(r)\n", i)
	}
	b.WriteString("\t_ = r.Run()\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	// A low limit stands in for the 500-call program: 60 calls in main, 20
	// groups per chain, so 25 cuts some of the Group calls.
	r := runChildLimit(t, dir, 25)
	if r.count == 0 || hasTruncationFinding(r.findings) == nil {
		t.Fatalf("a cut Group chain was not reported: %+v", r)
	}
	if !strings.Contains(hasTruncationFinding(r.findings).Detail, "wrong path") {
		t.Errorf("finding does not say routes may be at a wrong path")
	}
	if r = runChildLimit(t, dir, 5000); r.count != 0 || r.paths != 60 {
		t.Errorf("raised limit: count=%d paths=%d, want 0 and 60", r.count, r.paths)
	}
}

// A chi Route callback is wiring too: 501 routes inside it are reported, and
// the same program at a raised limit is complete.
func TestChildLimitChiRouteCallback(t *testing.T) {
	dir := t.TempDir()
	fixture := filepath.Join("..", "testdata", "another_chi_router")
	for _, f := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join(fixture, f))
		if err != nil {
			t.Fatal(err)
		}
		if f == "go.mod" {
			b = []byte(strings.Replace(string(b), "module another-chi-router", "module chicb", 1))
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var b strings.Builder
	b.WriteString("package main\n\nimport (\n\t\"net/http\"\n\n\t\"github.com/go-chi/chi/v5\"\n)\n\nfunc h(w http.ResponseWriter, r *http.Request) {}\n\nfunc main() {\n\tr := chi.NewRouter()\n\tr.Route(\"/api\", func(r chi.Router) {\n")
	for i := 0; i < 501; i++ {
		fmt.Fprintf(&b, "\t\tr.Get(\"/r%d\", h)\n", i)
	}
	b.WriteString("\t})\n\t_ = http.ListenAndServe(\":8080\", r)\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := runChildLimit(t, dir, 0); r.count == 0 || hasTruncationFinding(r.findings) == nil {
		t.Errorf("chi callback over the limit not reported: %+v", r)
	}
	if r := runChildLimit(t, dir, 1000); r.count != 0 || r.paths != 501 {
		t.Errorf("raised limit: count=%d paths=%d, want 0 and 501", r.count, r.paths)
	}
}
