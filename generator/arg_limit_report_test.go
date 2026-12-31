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
	"reflect"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
	"github.com/ehabterra/apispec/spec"
)

// Issue #1212: the arguments of one call after the 100th were ignored without a
// word, so a gin route lost its handler and --strict passed. The programs are
// built in a temp dir, like those of the child limit.

type argLimitRun struct {
	doc      *spec.OpenAPISpec
	names    []string
	finding  *engine.StrictFinding
	findings []engine.StrictFinding
}

func runArgLimit(t *testing.T, dir string, maxArgs int) argLimitRun {
	t.Helper()
	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = dir
	if maxArgs > 0 {
		cfg.MaxArgsPerFunction = maxArgs
	}
	eng := engine.NewEngine(cfg)
	doc, err := eng.GenerateOpenAPI()
	if err != nil {
		t.Fatalf("GenerateOpenAPI: %v", err)
	}
	st := eng.GetExpansionStats()
	r := argLimitRun{doc: doc, names: st.ArgLimitNames, findings: eng.StrictFindings(engine.StrictCategories())}
	for i, f := range r.findings {
		if f.Category == engine.StrictTruncation && strings.Contains(f.Detail, "--max-args") {
			r.finding = &r.findings[i]
		}
	}
	if (st.ArgLimitCount > 0) != (r.finding != nil) {
		t.Errorf("count = %d, but strict finding = %v", st.ArgLimitCount, r.finding)
	}
	if r.finding != nil && r.finding.Count != st.ArgLimitCount {
		t.Errorf("finding count = %d, want %d", r.finding.Count, st.ArgLimitCount)
	}
	return r
}

// ginProgram writes a gin module with `mw`, a handler `h` that answers 200 with
// an Item, and the given body for main.
func ginProgram(t *testing.T, decls, body string) string {
	t.Helper()
	dir := t.TempDir()
	copyModule(t, dir, "gin", "github.com/ehabterra/apispec/testdata/gin", "arglimit")
	src := "package main\n\nimport \"github.com/gin-gonic/gin\"\n\n" +
		"type Item struct {\n\tName string `json:\"name\"`\n}\n\n" +
		"func mw(c *gin.Context) { c.Next() }\n\n" +
		"func h(c *gin.Context) { c.JSON(200, Item{}) }\n\n" + decls +
		"func main() {\n\tr := gin.New()\n" + body + "\t_ = r.Run()\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestArgLimitIsReported(t *testing.T) {
	mws := func(n int) string { return strings.Repeat("mw, ", n) }
	const reg = "func reg(g *gin.RouterGroup, n ...int) { g.GET(\"/late\", h) }\n\n"
	cases := []struct {
		name  string
		decls string
		body  string
		max   int
		want  []string // what each reported call is, before " at "
	}{
		// The path is an argument too: 98 middleware and the handler are 100.
		{"at the limit", "", "\tr.GET(\"/x\", " + mws(98) + "h)\n", 0, nil},
		{"handler cut off", "", "\tr.GET(\"/x\", " + mws(99) + "h)\n", 0, []string{"arglimit.main calls GET"}},
		{"raised limit", "", "\tr.GET(\"/x\", " + mws(109) + "h)\n", 200, nil},
		{"handler literal cut off", "", "\tr.GET(\"/x\", " + mws(109) + "func(c *gin.Context) { c.JSON(200, Item{}) })\n", 0, []string{"arglimit.main calls GET"}},
		{"handler from a factory cut off", "func mk() gin.HandlerFunc { return func(c *gin.Context) { c.JSON(200, Item{}) } }\n\n",
			"\tr.GET(\"/x\", " + mws(109) + "mk())\n", 0, []string{"arglimit.main calls GET"}},
		{"two calls", "", "\tr.GET(\"/x\", " + mws(99) + "h)\n\tr.POST(\"/x\", " + mws(99) + "h)\n", 0,
			[]string{"arglimit.main calls GET", "arglimit.main calls POST"}},
		// One call in a helper that runs twice is one finding.
		{"shared helper", "func both(g *gin.RouterGroup) { g.GET(\"/x\", " + mws(99) + "h) }\n\n",
			"\tboth(r.Group(\"/a\"))\n\tboth(r.Group(\"/b\"))\n", 0, []string{"arglimit.both calls GET"}},
		{"parameter read in a cut argument", "func many(args ...any) {}\n\nfunc p(c *gin.Context) {\n\tmany(" +
			strings.Repeat("1, ", 100) + "c.Query(\"q\"))\n\tc.JSON(200, Item{})\n}\n\n",
			"\tr.GET(\"/p\", p)\n", 0, []string{"arglimit.p calls many"}},
		{"the same, two helpers below the handler", "func many(args ...any) {}\n\nfunc in(c *gin.Context) {\n\tmany(" +
			strings.Repeat("1, ", 100) + "c.Query(\"q\"))\n}\n\nfunc out(c *gin.Context) { in(c) }\n\n",
			"\tr.GET(\"/p\", func(c *gin.Context) { out(c) })\n", 0, []string{"arglimit.in calls many"}},
		// The document is the same without these, so nothing is said.
		{"handler in a variable cut off", "", "\th2 := h\n\tr.GET(\"/x\", " + mws(99) + "h2)\n", 0, nil},
		{"routes in a cut function literal", "func run(args ...any) { args[len(args)-1].(func())() }\n\n",
			"\trun(" + strings.Repeat("1, ", 100) + "func() { r.GET(\"/late\", h) })\n", 0, nil},
		{"only literals cut off", reg, "\treg(r.Group(\"/v1\"), " + strings.Repeat("1, ", 150) + "1)\n", 0, nil},
		{"literals in a response call", "func f(c *gin.Context) {\n\tc.String(200, \"%d\", " + strings.Repeat("1, ", 150) + "1)\n}\n\n",
			"\tr.GET(\"/f\", f)\n", 0, nil},
		// The routes of a helper follow the group it is passed, at any position.
		{"group cut off", "func reg2(" + strings.Repeat("_, ", 100) + "_ int, g *gin.RouterGroup) { g.GET(\"/late\", h) }\n\n",
			"\tg := r.Group(\"/v1\")\n\treg2(" + strings.Repeat("1, ", 101) + "g)\n", 0, nil},
		// The call loses a parameter, but no route runs it.
		{"function no route runs", "func many(args ...any) {}\n\nfunc unused(c *gin.Context) {\n\tmany(" +
			strings.Repeat("1, ", 100) + "c.Query(\"q\"))\n}\n\n", "\tr.GET(\"/x\", h)\n", 0, nil},
		{"harmless middleware cut off", "", "\tr.Use(" + mws(150) + "mw)\n\tr.GET(\"/x\", h)\n", 0, nil},
	}
	cases = append(cases, []struct {
		name  string
		decls string
		body  string
		max   int
		want  []string
	}{
		{"handler passed through a helper",
			"func reg(g *gin.Engine, f gin.HandlerFunc) { g.GET(\"/fwd\", " + mws(99) + "f) }\n\n",
			"\treg(r, h)\n", 0, []string{"arglimit.reg calls GET"}},
		{"two chained calls", "",
			"\tr.GET(\"/a\", " + mws(99) + "h).GET(\"/b\", " + mws(99) + "h)\n", 0,
			[]string{"arglimit.main calls GET", "arglimit.main calls GET"}},
		// A cut call inside a cut argument is never expanded, so the outer call is
		// the one that is named (issue #1262).
		{"cut call in a cut argument",
			"func wrap(f func(gin.HandlerFunc) gin.HandlerFunc, n gin.HandlerFunc) gin.HandlerFunc { return f(n) }\n\n" +
				"func id(n gin.HandlerFunc) gin.HandlerFunc { return n }\n\n",
			"\tr.GET(\"/x\", wrap(id, h))\n", 1, []string{"arglimit.main calls GET"}},
		{"cut calls three deep",
			"func wrap(f func(gin.HandlerFunc) gin.HandlerFunc, n gin.HandlerFunc) gin.HandlerFunc { return f(n) }\n\n" +
				"func id(n gin.HandlerFunc) gin.HandlerFunc { return n }\n\n",
			"\tr.GET(\"/x\", wrap(id, wrap(id, h)))\n", 1, []string{"arglimit.main calls GET"}},
		// The inner call is expanded too here, and planned before the outer one.
		{"cut call in a cut argument and on its own",
			"func many(args ...any) int { return 0 }\n\nfunc in(c *gin.Context) int {\n\treturn many(" +
				strings.Repeat("1, ", 100) + "c.Query(\"q\"))\n}\n\nfunc p(c *gin.Context) {\n\tin(c)\n\tmany(" +
				strings.Repeat("1, ", 100) + "in(c))\n\tc.JSON(200, Item{})\n}\n\n",
			"\tr.GET(\"/p\", p)\n", 0, []string{"arglimit.in calls many", "arglimit.p calls many"}},
		{"harmless cut call in a cut argument",
			"func first(f ...gin.HandlerFunc) gin.HandlerFunc { return f[0] }\n\n",
			"\tr.Use(" + mws(100) + "first(" + mws(100) + "mw))\n\tr.GET(\"/x\", h)\n", 0, nil},
	}...)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := ginProgram(t, tc.decls, tc.body)
			r := runArgLimit(t, dir, tc.max)
			// What is reported is exactly what raising the limit changes.
			full := runArgLimit(t, dir, 1000)
			if len(full.names) != 0 {
				t.Errorf("reported with a raised limit: %q", full.names)
			}
			if changed := !reflect.DeepEqual(r.doc.Paths, full.doc.Paths); changed != (len(tc.want) > 0) {
				t.Errorf("document changes with a raised limit = %v, want %v", changed, len(tc.want) > 0)
			}
			var got []string
			for _, n := range r.names {
				call, at, ok := strings.Cut(n, " at ")
				if !ok || !strings.Contains(at, "main.go:") {
					t.Errorf("%q does not say where the call is", n)
				}
				got = append(got, call)
			}
			if strings.Join(got, "; ") != strings.Join(tc.want, "; ") {
				t.Errorf("reported %q, want %q", got, tc.want)
			}
		})
	}
}

// A child that is built only for the report must not use up --max-children: the
// response written after many such calls stays in the document.
func TestArgLimitReportKeepsLaterResponses(t *testing.T) {
	call := "\tmany(" + strings.Repeat("1, ", 100) + "c.Query(\"q\"))\n"
	decls := "func many(args ...any) {}\n\nfunc p(c *gin.Context) {\n" +
		strings.Repeat(call, 505) + "\tc.JSON(200, Item{})\n}\n\n"
	r := runArgLimit(t, ginProgram(t, decls, "\tr.GET(\"/p\", p)\n"), 0)
	item, ok := r.doc.Paths["/p"]
	if !ok || item.Get == nil {
		t.Fatal("GET /p is not documented")
	}
	if _, ok := item.Get.Responses["200"]; !ok {
		t.Errorf("the 200 response is gone; responses = %v", item.Get.Responses)
	}
	if r.finding == nil {
		t.Error("the cut calls were not reported")
	}
}

// Issue #1262: wrap is an argument --max-args leaves out, and so is the handler
// that wrap is given. Nothing said so, and --strict passed.
func TestArgLimitNestedCutIsReported(t *testing.T) {
	dir := t.TempDir()
	const src = `package main

import "net/http"

func h(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("q"); w.WriteHeader(204) }

func mw(n http.HandlerFunc) http.HandlerFunc { return n }

func wrap(f func(http.HandlerFunc) http.HandlerFunc, n http.HandlerFunc) http.HandlerFunc {
	return f(n)
}

func main() {
	http.HandleFunc("/x", wrap(mw, h))
	http.ListenAndServe(":0", nil)
}
`
	for name, content := range map[string]string{"go.mod": "module arglimit\n\ngo 1.26\n", "main.go": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cut := runArgLimit(t, dir, 1)
	if cut.finding == nil {
		t.Error("--strict has no truncation finding for the cut call")
	}
	if len(cut.names) != 1 || !strings.HasPrefix(cut.names[0], "arglimit.main calls HandleFunc at ") {
		t.Errorf("reported %q, want the HandleFunc call alone", cut.names)
	}

	full := runArgLimit(t, dir, 100)
	if len(full.findings) != 0 {
		t.Errorf("strict findings with every argument read: %v", full.findings)
	}
	item, ok := full.doc.Paths["/x"]
	if !ok {
		t.Fatal("/x is not documented")
	}
	op := item.Get
	if op == nil {
		op = item.Post
	}
	if op == nil {
		t.Fatal("/x has no operation")
	}
	if len(op.Parameters) != 1 || op.Parameters[0].Name != "q" {
		t.Errorf("parameters = %v, want q", op.Parameters)
	}
	if _, ok := op.Responses["204"]; !ok {
		t.Errorf("responses = %v, want 204", op.Responses)
	}
}

// A nested cut is reported only when the ignored argument changes the document.
// Here the handler also calls Get("q") itself, so both limits document q and 204.
func TestArgLimitNestedCutAlreadyDocumentedIsNotReported(t *testing.T) {
	dir := t.TempDir()
	zeros := strings.Repeat("0, ", 100)
	src := `package main

import "net/http"

func many(args ...any) int { return 0 }

func h(w http.ResponseWriter, r *http.Request) {
	many(` + zeros + `many(` + zeros + `r.URL.Query().Get("q")))
	w.WriteHeader(204)
}

func main() {
	http.HandleFunc("/x", h)
	http.ListenAndServe(":0", nil)
}
`
	for name, content := range map[string]string{"go.mod": "module arglimit\n\ngo 1.26\n", "main.go": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cut := runArgLimit(t, dir, 100)
	full := runArgLimit(t, dir, 1000)
	if !reflect.DeepEqual(cut.doc.Paths, full.doc.Paths) {
		t.Fatal("raising --max-args changed the document")
	}
	if len(cut.names) != 0 || cut.finding != nil {
		t.Errorf("reported %q, want no --max-args finding", cut.names)
	}
	item, ok := cut.doc.Paths["/x"]
	if !ok || (item.Post == nil && item.Get == nil) {
		t.Fatal("/x is not documented")
	}
	op := item.Get
	if op == nil {
		op = item.Post
	}
	if len(op.Parameters) != 1 || op.Parameters[0].Name != "q" {
		t.Errorf("parameters = %v, want q", op.Parameters)
	}
	if _, ok := op.Responses["204"]; !ok {
		t.Errorf("responses = %v, want 204", op.Responses)
	}
}

// Reporting a nested cut must not spend the route budget that later calls need.
// The same nested calls leave the document unchanged, so they stay unreported.
func TestArgLimitNestedCutKeepsLaterRouteDetail(t *testing.T) {
	dir := t.TempDir()
	zeros := strings.Repeat("0, ", 100)
	var body strings.Builder
	for i := 0; i < 40; i++ {
		body.WriteString("\tmany(" + zeros + "many(" + zeros + "r.URL.Query().Get(\"q\")))\n")
	}
	src := `package main

import "net/http"

func many(args ...any) int { return 0 }

func tail(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("later")
	w.WriteHeader(204)
}

func h(w http.ResponseWriter, r *http.Request) {
` + body.String() + `	tail(w, r)
}

func main() {
	http.HandleFunc("/x", h)
	http.ListenAndServe(":0", nil)
}
`
	for name, content := range map[string]string{"go.mod": "module arglimit\n\ngo 1.26\n", "main.go": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = dir
	cfg.MaxArgsPerFunction = 100
	cfg.MaxNodesPerRoute = 150
	eng := engine.NewEngine(cfg)
	doc, err := eng.GenerateOpenAPI()
	if err != nil {
		t.Fatalf("GenerateOpenAPI: %v", err)
	}
	item, ok := doc.Paths["/x"]
	if !ok {
		t.Fatal("/x is not documented")
	}
	op := item.Get
	if op == nil {
		op = item.Post
	}
	if op == nil {
		t.Fatal("/x has no operation")
	}
	var names []string
	for _, p := range op.Parameters {
		names = append(names, p.Name)
	}
	if !strings.Contains(strings.Join(names, ","), "later") {
		t.Errorf("parameters = %v, want later", names)
	}
	if _, ok := op.Responses["204"]; !ok {
		t.Errorf("responses = %v, want 204", op.Responses)
	}
	if n := eng.GetExpansionStats().ArgLimitNames; len(n) != 0 {
		t.Errorf("reported %q, want no --max-args finding", n)
	}
}
