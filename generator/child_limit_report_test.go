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
	pathSet  map[string]bool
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
	set := map[string]bool{}
	for p := range out.Paths {
		set[p] = true
	}
	return childLimitRun{
		paths:    len(out.Paths),
		pathSet:  set,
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
		// Left out by the walk and reported; the router model still knows the route.
		{"over the limit", mainWith(routeLines("r", 0, 501)), 0, 501, 1},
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
		// leaves 100 calls out, and that is reported.
		{"one router, two functions", "func a(mux *http.ServeMux) {\n" + routeLines("a", 0, 300) + "}\n" +
			mainWith("\ta(mux)\n"+routeLines("b", 0, 300)), 0, 600, 1},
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
		mainWith(routeLines("r", 0, 500)+"\treg(mux)\n")
	dir := childLimitProgram(t, body)
	r := runChildLimit(t, dir, 0)
	if r.count != 1 || hasTruncationFinding(r.findings) == nil {
		t.Fatalf("not reported: count=%d findings=%v", r.count, r.findings)
	}
	// reg(mux) is the 501st call: it is the one left out, and the router model
	// knows its route.
	if r.paths != 501 || !r.pathSet["/helper"] {
		t.Errorf("paths = %d, /helper present = %v; want 501 with /helper", r.paths, r.pathSet["/helper"])
	}
	if f := hasTruncationFinding(r.findings); f == nil || !strings.Contains(f.Detail, "reg") {
		t.Errorf("finding must name reg, where the left-out registration is: %v", f)
	}
	// Raised, nothing is lost and nothing is said.
	r = runChildLimit(t, dir, 1000)
	if r.paths != 501 || !r.pathSet["/helper"] || r.count != 0 || hasTruncationFinding(r.findings) != nil {
		t.Errorf("raised limit: paths=%d count=%d /helper=%v", r.paths, r.count, r.pathSet["/helper"])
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

// copyModule copies a fixture's go.mod and go.sum into dir under a new module
// name, so a generated program can use its dependencies.
func copyModule(t *testing.T, dir, fixture, oldName, newName string) {
	t.Helper()
	for _, f := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join("..", "testdata", fixture, f))
		if err != nil {
			t.Fatal(err)
		}
		if f == "go.mod" {
			b = []byte(strings.Replace(string(b), "module "+oldName, "module "+newName, 1))
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// A dropped Group call is reported, and the router model still knows the prefix
// of the routes registered on it (the form with a mounted engine is covered by TestChildLimitGinMountedUnderHTTP). reg makes 30 Group calls on one engine, so at a limit of 25 the last
// five Group calls are the ones left out; main itself makes three calls and
// loses nothing.
func TestChildLimitDroppedGroupIsReported(t *testing.T) {
	dir := t.TempDir()
	copyModule(t, dir, "group_arg_inline", "github.com/ehabterra/apispec/testdata/group_arg_inline", "childgroups")
	var b strings.Builder
	b.WriteString("package main\n\nimport \"github.com/gin-gonic/gin\"\n\nfunc h(c *gin.Context) {}\n\nfunc reg(r *gin.Engine) {\n")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "\tg%d := r.Group(\"/x%d\")\n\tg%d.GET(\"/y\", h)\n", i, i, i)
	}
	b.WriteString("}\n\nfunc main() {\n\tr := gin.New()\n\treg(r)\n\t_ = r.Run()\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	r := runChildLimit(t, dir, 25)
	f := hasTruncationFinding(r.findings)
	if r.count != 1 || f == nil {
		t.Fatalf("a cut Group call was not reported once: %+v", r)
	}
	if !strings.Contains(f.Detail, "reg") || strings.Contains(f.Detail, "main") {
		t.Errorf("finding must name reg only: %s", f.Detail)
	}
	if !r.pathSet["/x29/y"] || r.paths != 30 {
		t.Errorf("a Group call over the limit lost its route: %v", r.pathSet)
	}
	if !r.pathSet["/x0/y"] {
		t.Errorf("a Group call under the limit lost its prefix: %v", r.pathSet)
	}
	r = runChildLimit(t, dir, 5000)
	if r.count != 0 || !r.pathSet["/x29/y"] || r.paths != 30 {
		t.Errorf("raised limit: count=%d paths=%d, want 0 and 30 with /x29/y", r.count, r.paths)
	}
}

// A sub-router built below a Handle is wiring too: Handle is a route to the
// tree, and what the sub-router registers is built beneath it. Left out, the
// routes were missing without a word. The assigned form (`s := sub()`) was
// always reported, so it is the control.
func TestChildLimitSubRouterBelowHandle(t *testing.T) {
	sub := "func sub() *http.ServeMux {\n\tmux := http.NewServeMux()\n" + routeLines("r", 0, 600) + "\treturn mux\n}\n\n"
	for name, mount := range map[string]string{
		"inline":   "\troot.Handle(\"/v/\", http.StripPrefix(\"/v\", sub()))\n",
		"assigned": "\ts := sub()\n\troot.Handle(\"/v/\", s)\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := childLimitProgram(t, sub+"func main() {\n\troot := http.NewServeMux()\n"+mount+"\t_ = http.ListenAndServe(\":8080\", root)\n}\n")
			r := runChildLimit(t, dir, 0)
			if r.count == 0 || hasTruncationFinding(r.findings) == nil {
				t.Fatalf("not reported: %+v", r)
			}
			// Without StripPrefix nothing below /v/ is served, so the router model
			// has no route to give.
			if want := map[string]int{"inline": 600, "assigned": 500}[name]; r.paths != want {
				t.Errorf("paths = %d, want %d", r.paths, want)
			}
			if r = runChildLimit(t, dir, 1000); r.count != 0 || r.paths != 600 {
				t.Errorf("raised limit: count=%d paths=%d, want 0 and 600", r.count, r.paths)
			}
		})
	}
}

// The sub-router reached through a function VALUE (a local variable, or a
// parameter) is reported too.
func TestChildLimitSubRouterViaFunctionValue(t *testing.T) {
	sub := "func sub() *http.ServeMux {\n\tmux := http.NewServeMux()\n" + routeLines("r", 0, 600) + "\treturn mux\n}\n\n"
	for name, main := range map[string]string{
		"variable":  "func main() {\n\troot := http.NewServeMux()\n\tmk := sub\n\troot.Handle(\"/v/\", http.StripPrefix(\"/v\", mk()))\n\t_ = http.ListenAndServe(\":8080\", root)\n}\n",
		"parameter": "func mount(root *http.ServeMux, f func() *http.ServeMux) {\n\troot.Handle(\"/v/\", http.StripPrefix(\"/v\", f()))\n}\n\nfunc main() {\n\troot := http.NewServeMux()\n\tmount(root, sub)\n\t_ = http.ListenAndServe(\":8080\", root)\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := childLimitProgram(t, sub+main)
			if r := runChildLimit(t, dir, 0); r.count == 0 || r.paths != 600 || hasTruncationFinding(r.findings) == nil {
				t.Errorf("not reported, or routes are missing: count=%d paths=%d", r.count, r.paths)
			}
			if r := runChildLimit(t, dir, 1000); r.count != 0 || r.paths != 600 {
				t.Errorf("raised limit: count=%d paths=%d, want 0 and 600", r.count, r.paths)
			}
		})
	}
}

// The same under gorilla/mux's PathPrefix(p).Handler.
func TestChildLimitGorillaPathPrefixHandler(t *testing.T) {
	dir := t.TempDir()
	copyModule(t, dir, "mux_path_prefix_handler", "mux-path-prefix-handler", "childmux")
	var b strings.Builder
	b.WriteString("package main\n\nimport (\n\t\"net/http\"\n\n\t\"github.com/gorilla/mux\"\n)\n\nfunc h(w http.ResponseWriter, r *http.Request) {}\n\nfunc sub() *mux.Router {\n\tm := mux.NewRouter()\n")
	for i := 0; i < 600; i++ {
		fmt.Fprintf(&b, "\tm.HandleFunc(\"/v/r%d\", h).Methods(\"GET\")\n", i)
	}
	b.WriteString("\treturn m\n}\n\nfunc main() {\n\tr := mux.NewRouter()\n\tr.PathPrefix(\"/v\").Handler(sub())\n\t_ = http.ListenAndServe(\":8080\", r)\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := runChildLimit(t, dir, 0); r.count == 0 || hasTruncationFinding(r.findings) == nil {
		t.Errorf("not reported: %+v", r)
	}
	if r := runChildLimit(t, dir, 1000); r.count != 0 || r.paths != 600 {
		t.Errorf("raised limit: count=%d paths=%d, want 0 and 600", r.count, r.paths)
	}
}

// A gin engine mounted under net/http, whose Group calls are left out: routes
// at a wrong path, which is why this must be reported.
func TestChildLimitGinMountedUnderHTTP(t *testing.T) {
	dir := t.TempDir()
	copyModule(t, dir, "group_arg_inline", "github.com/ehabterra/apispec/testdata/group_arg_inline", "childginmount")
	var b strings.Builder
	b.WriteString("package main\n\nimport (\n\t\"net/http\"\n\n\t\"github.com/gin-gonic/gin\"\n)\n\nfunc h(c *gin.Context) {}\n\n")
	for i := 0; i < 600; i++ {
		fmt.Fprintf(&b, "func f%d(r *gin.Engine) *gin.RouterGroup {\n\tg := r.Group(\"/k%d_0\")", i, i)
		for j := 1; j < 2; j++ {
			fmt.Fprintf(&b, ".Group(\"/k%d_%d\")", i, j)
		}
		b.WriteString("\n\treturn g\n}\n\n")
	}
	b.WriteString("func eng() *gin.Engine {\n\tr := gin.New()\n")
	for i := 0; i < 600; i++ {
		fmt.Fprintf(&b, "\tf%d(r).GET(\"/y%d\", h)\n", i, i)
	}
	b.WriteString("\treturn r\n}\n\nfunc main() {\n\tm := http.NewServeMux()\n\tm.Handle(\"/v/\", http.StripPrefix(\"/v\", eng()))\n\t_ = http.ListenAndServe(\":8080\", m)\n}\n")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	cut := runChildLimit(t, dir, 0)
	raised := runChildLimit(t, dir, 5000)

	if raised.count != 0 {
		t.Fatalf("raised limit still reports: %+v", raised)
	}
	if raised.paths != 600 {
		t.Fatalf("raised limit has %d paths, want 600", raised.paths)
	}
	want := map[string]bool{}
	for i := 0; i < 600; i++ {
		want[fmt.Sprintf("/v/k%d_0/k%d_1/y%d", i, i, i)] = true
	}
	for p := range want {
		if !raised.pathSet[p] {
			t.Errorf("raised limit lost %s", p)
		}
	}
	if cut.count == 0 {
		t.Fatalf("the default limit does not cut this program (paths %d vs %d), the case tests nothing", cut.paths, raised.paths)
	}
	if hasTruncationFinding(cut.findings) == nil {
		t.Errorf("cut but not reported as a truncation finding: %+v", cut)
	}
	// A cut leaves routes out; it must not document one without its groups.
	for p := range cut.pathSet {
		if !want[p] {
			t.Errorf("%s is documented at the default limit, and is not a route", p)
		}
	}
}

// A chi Route callback is wiring too: 501 routes inside it are reported, and
// the same program at a raised limit is complete.
func TestChildLimitChiRouteCallback(t *testing.T) {
	dir := t.TempDir()
	copyModule(t, dir, "another_chi_router", "another-chi-router", "chicb")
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

// Registrations written through function values inside the sub-router: each
// call is `f := regN; f(m)`, so the dropped call is a call of a variable.
func TestChildLimitRegistrationViaFunctionValues(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 501; i++ {
		fmt.Fprintf(&src, "func reg%d(m *http.ServeMux) { m.HandleFunc(\"GET /r%d\", h) }\n", i, i)
	}
	src.WriteString("\nfunc sub() *http.ServeMux {\n\tm := http.NewServeMux()\n")
	for i := 0; i < 501; i++ {
		fmt.Fprintf(&src, "\tf%d := reg%d\n\tf%d(m)\n", i, i, i)
	}
	src.WriteString("\treturn m\n}\n\nfunc main() {\n\troot := http.NewServeMux()\n\troot.Handle(\"/v/\", sub())\n\t_ = http.ListenAndServe(\":8080\", root)\n}\n")
	dir := childLimitProgram(t, src.String())

	// The calls through variables are counted apart from NewServeMux, so the
	// router is read and its 501st route is found beneath it. The call left
	// out of sub is still reported.
	cut := runChildLimit(t, dir, 500)
	if cut.paths != 501 || cut.count != 1 || hasTruncationFinding(cut.findings) == nil {
		t.Errorf("limit 500: %+v", cut)
	}
	raised := runChildLimit(t, dir, 1000)
	if raised.paths != 501 || raised.count != 0 {
		t.Errorf("limit 1000: %+v", raised)
	}
}

// A call through a function variable is judged by what the variable holds, not
// by a package function that happens to share its name. `reg` below is a local
// that holds a writer, while the package-level reg registers a route; 600 calls
// of the local lose nothing, so nothing is reported.
func TestChildLimitVariableCalleeShadowsRegistrar(t *testing.T) {
	var b strings.Builder
	b.WriteString("func reg(m *http.ServeMux) { m.HandleFunc(\"GET /elsewhere\", h) }\n\n")
	b.WriteString("func write(w http.ResponseWriter) { w.WriteHeader(200) }\n\n")
	b.WriteString("func big(w http.ResponseWriter, r *http.Request) {\n\treg := write\n")
	b.WriteString(strings.Repeat("\treg(w)\n", 600))
	b.WriteString("}\n\n")
	b.WriteString(mainWith("\tmux.HandleFunc(\"GET /big\", big)\n\treg(mux)\n"))
	r := runChildLimit(t, childLimitProgram(t, b.String()), 0)
	if r.count != 0 || hasTruncationFinding(r.findings) != nil {
		t.Errorf("a variable holding a writer was reported as registering routes: %+v", r)
	}
}

// A call through a function variable does not take a place from the calls on
// the same router, nor lose its own to them (MaxChildrenPerNode counts the two
// apart). `f := regA; f(mux)` puts regA's route among the calls on mux, and
// `hf := mux.HandleFunc` is such a call itself.
func TestChildLimitThroughVariableCountsApart(t *testing.T) {
	const regA = "func regA(mux *http.ServeMux) {\n\tmux.HandleFunc(\"GET /deep\", h)\n}\n\n"
	const viaRegA = "\tf := regA\n\tf(mux)\n"
	const viaHandleFunc = "\thf := mux.HandleFunc\n\thf(\"GET /deep\", h)\n"
	lines := routeLines("r", 0, 500)
	for name, body := range map[string]string{
		"helper first": regA + mainWith(viaRegA+lines),
		"helper last":  regA + mainWith(lines+viaRegA),
		"method first": mainWith(viaHandleFunc + lines),
		"method last":  mainWith(lines + viaHandleFunc),
	} {
		t.Run(name, func(t *testing.T) {
			r := runChildLimit(t, childLimitProgram(t, body), 0)
			if r.paths != 501 || !r.pathSet["/deep"] || r.count != 0 {
				t.Errorf("paths=%d /deep=%v reported=%v, want all 501 and no report", r.paths, r.pathSet["/deep"], r.names)
			}
		})
	}
}

// Two routers of one helper are two: an ordinary call on b does not make the
// same function, called through a variable on a, take a place among a's routes.
func TestChildLimitThroughVariablePerRouter(t *testing.T) {
	src := "func mk() *http.ServeMux { return http.NewServeMux() }\n\n" +
		"func deep(mux *http.ServeMux) { mux.HandleFunc(\"GET /deep\", h) }\n\n" +
		"func own(mux *http.ServeMux) {\n" + routeLines("r", 0, 500) + "}\n\n" +
		"func main() {\n\ta, b := mk(), mk()\n\town(a)\n\tf := deep\n\tf(a)\n\tdeep(b)\n\troot := http.NewServeMux()\n" +
		"\troot.Handle(\"/a/\", http.StripPrefix(\"/a\", a))\n\troot.Handle(\"/b/\", http.StripPrefix(\"/b\", b))\n" +
		"\t_ = http.ListenAndServe(\":8080\", root)\n}\n"
	r := runChildLimit(t, childLimitProgram(t, src), 0)
	if r.paths != 502 || !r.pathSet["/a/deep"] || !r.pathSet["/b/deep"] || r.count != 0 {
		t.Errorf("paths=%d /a/deep=%v /b/deep=%v reported=%v, want all 502 and no report", r.paths, r.pathSet["/a/deep"], r.pathSet["/b/deep"], r.names)
	}
}
