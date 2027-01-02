// Copyright 2027 Ehab Terra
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

package routermodel

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	runguard "github.com/ehabterra/apispec/internal/guard"
	"golang.org/x/tools/go/packages"
)

// blocks are the ways a router of a program's own can be built. Each program of
// the test below puts some of them together.
type blocks struct {
	list    bool // routes are kept in a list, not given to a mux at once
	copied  bool // a group starts from a copy of the middleware
	loop    bool // for _, m := range mws { h = m(h) }
	closure bool // a group wraps with a function that calls its parent's
	groups  bool // groups inside groups
	recurse bool // a function that calls itself for the next group
	nested  bool // routes registered in a loop inside a loop
	wrapped bool // the handler is wrapped again by the standard library
	either  bool // one of two middlewares, by a value that is not known
	// turned writes the same program in another order: the middleware declared
	// from the last, and the arms of an either the other way round.
	turned   bool
	together []string
}

func (b blocks) String() string { return strings.Join(b.together, "+") }

func combined(names ...string) blocks {
	b := blocks{together: names}
	for _, n := range names {
		switch n {
		case "list":
			b.list = true
		case "copied":
			b.copied = true
		case "loop":
			b.loop = true
		case "closure":
			b.closure = true
		case "groups":
			b.groups = true
		case "recurse":
			b.recurse = true
		case "nested":
			b.nested = true
		case "wrapped":
			b.wrapped = true
		case "either":
			b.either = true
		}
	}
	return b
}

// program writes the program that puts b together, n of each.
func (b blocks) program(n int) string {
	var s strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&s, format+"\n", a...) }
	p("package main\n")
	p("import (\n\"net/http\"\n\"os\"\n\"time\"\n)\n")
	p("var _ = os.Args\nvar _ = time.Second\n")
	p("type mw func(http.Handler) http.Handler\n")
	p("type entry struct{ path string; h http.Handler }\n")
	p("type router struct {\nmux *http.ServeMux\nlist *[]entry\nprefix string\nmws []mw\nwrap mw\n}\n")
	p("func (r *router) use(m mw) {\nr.mws = append(r.mws, m)")
	if b.closure {
		p("before := r.wrap\nr.wrap = func(h http.Handler) http.Handler { return before(m(h)) }")
	}
	p("}\n")
	p("func (r *router) group(prefix string) *router {")
	if b.copied {
		p("mws := append([]mw{}, r.mws...)")
	} else {
		p("mws := r.mws")
	}
	p("return &router{mux: r.mux, list: r.list, prefix: r.prefix + prefix, mws: mws, wrap: r.wrap}\n}\n")
	p("func (r *router) get(path string, h http.Handler) {")
	if b.loop {
		p("for _, m := range r.mws {\nh = m(h)\n}")
	}
	if b.closure {
		p("h = r.wrap(h)")
	}
	if b.wrapped {
		p("for range r.mws {\nh = http.TimeoutHandler(h, time.Second, \"late\")\n}")
	}
	if b.list {
		p("*r.list = append(*r.list, entry{r.prefix + path, h})\n}\n")
		p("func (r *router) ServeHTTP(w http.ResponseWriter, q *http.Request) {\nfor _, e := range *r.list {\nif e.path == q.URL.Path {\ne.h.ServeHTTP(w, q)\nreturn\n}\n}\n}\n")
	} else {
		p("r.mux.Handle(r.prefix+path, h)\n}\n")
		p("func (r *router) ServeHTTP(w http.ResponseWriter, q *http.Request) { r.mux.ServeHTTP(w, q) }\n")
	}
	p("func ok(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }\n")
	for at := range n {
		i := at
		if b.turned {
			i = n - 1 - at
		}
		p("func m%d(next http.Handler) http.Handler {\nreturn http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {\nif r.Header.Get(\"h%d\") == \"\" {\nreturn\n}\nnext.ServeHTTP(w, r)\n})\n}\n", i, i)
	}
	use := func(on string, i int) {
		switch {
		case b.either && b.turned:
			p("if len(os.Args) <= %d {\n%s.use(m%d)\n} else {\n%s.use(m%d)\n}", i, on, (i+1)%n, on, i)
		case b.either:
			p("if len(os.Args) > %d {\n%s.use(m%d)\n} else {\n%s.use(m%d)\n}", i, on, i, on, (i+1)%n)
		default:
			p("%s.use(m%d)", on, i)
		}
	}
	if b.recurse {
		p("func register(r *router, depth int) {\nif depth == 0 {\nreturn\n}\nr.use(m0)\nr.get(\"/deep\", http.HandlerFunc(ok))\nregister(r.group(\"/d\"), depth-1)\n}\n")
	}
	p("func main() {")
	p("r := &router{mux: http.NewServeMux(), list: &[]entry{}, wrap: func(h http.Handler) http.Handler { return h }}")
	p("r.get(\"/start\", http.HandlerFunc(ok))")
	last := "r"
	for i := range n {
		if b.groups {
			next := fmt.Sprintf("g%d", i)
			p("%s := %s.group(\"/g%d\")", next, last, i)
			last = next
		}
		use(last, i)
		p("%s.get(\"/p%d\", http.HandlerFunc(ok))", last, i)
	}
	if b.recurse {
		p("register(%s, %d)", last, n)
	}
	if b.nested {
		names := make([]string, n)
		for i := range n {
			names[i] = fmt.Sprintf("\"/n%d\"", i)
		}
		list := "[]string{" + strings.Join(names, ", ") + "}"
		p("for _, a := range %s {\nfor _, c := range %s {\n%s.get(a+c, http.HandlerFunc(ok))\n}\n}", list, list, last)
	}
	p("_ = http.ListenAndServe(\":8080\", r)\n}")
	return s.String()
}

// No small program makes the model read for ever: the work it does on one grows
// with the size of the program, not with the number of ways through it (issues
// #1308 and #1342). Work is counted, not timed, so the test says the same on a
// slow machine.
func TestWorkGrowsWithTheProgram(t *testing.T) {
	all := []blocks{
		combined("list", "copied", "loop", "groups"),
		combined("list", "copied", "loop", "groups", "either"),
		combined("list", "loop", "groups", "recurse"),
		combined("list", "copied", "closure", "groups"),
		combined("list", "copied", "loop", "nested"),
		combined("list", "closure", "either"),
		combined("copied", "loop", "groups"),
		combined("copied", "closure", "recurse", "either"),
		combined("loop", "nested", "either"),
		combined("list", "copied", "wrapped", "groups"),
		combined("wrapped", "groups", "either"),
		combined("list", "copied", "loop", "closure", "groups", "recurse", "nested", "wrapped", "either"),
	}
	sizes := []int{2, 4, 8, 16}
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module probe\n\ngo 1.24\n")
	for i, b := range all {
		for _, n := range sizes {
			write(fmt.Sprintf("p%02d_%02d/main.go", i, n), b.program(n))
		}
	}
	pkgs, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(pkgs, func(a, b *packages.Package) int { return strings.Compare(a.PkgPath, b.PkgPath) })
	if len(pkgs) != len(all)*len(sizes) {
		t.Fatalf("%d programs loaded of %d", len(pkgs), len(all)*len(sizes))
	}
	// The size at which the model gives a shape up as a whole: the walk of the
	// call graph documents it alone. A size may only get larger, and an entry
	// only go.
	givenUp := map[string]int{
		"copied+loop+groups":     16,
		"loop+nested+either":     16,
		all[len(all)-1].String(): 8,
	}
	for i, b := range all {
		before := 0
		for j, n := range sizes {
			pkg := pkgs[i*len(sizes)+j]
			if len(pkg.Errors) > 0 {
				t.Fatalf("%s %d: %v", b, n, pkg.Errors[0])
			}
			// The budget of the smallest program: what these are read within is
			// what any program is.
			res, stopped := analyzeWithin(pkg, &meter{limit: budgetBase}, time.Minute)
			if stopped {
				t.Fatalf("%s, %d: did not end", b, n)
			}
			work := res.Spent
			t.Logf("%s, %d: %d routes, %d instructions, %d of %d steps, %q %q", b, n, len(res.Routes), res.Instrs, res.Spent, res.Budget, res.Cut, res.Lost)
			if res.Cut != "" {
				if at := givenUp[b.String()]; at == 0 || n < at || len(res.Routes) != 0 {
					t.Errorf("%s, %d: %d routes, cut: %s", b, n, len(res.Routes), res.Cut)
				}
				before = 0
				continue
			}
			// Twice the size may be sixteen times the work: routes in a loop inside
			// a loop, each behind every middleware of a list that grows too. A walk
			// of every path is far beyond.
			if before > 0 && work > 16*before+10_000 {
				t.Errorf("%s: %d at size %d, %d at size %d", b, before, n/2, work, n)
			}
			before = work
		}
	}
}

// A model given a budget it cannot keep is left as a whole, with the reason, and
// the same way each time.
func TestOverBudgetLeavesTheWholeModel(t *testing.T) {
	pkgs, err := packages.Load(&packages.Config{Dir: filepath.Join("..", "..", "testdata", "own_router_wrapped"), Mode: packages.LoadSyntax}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	whole := Analyze(pkgs)
	if whole.Cut != "" || whole.Spent > whole.Budget/10 {
		t.Fatalf("cut %q after %d of %d steps", whole.Cut, whole.Spent, whole.Budget)
	}
	for _, limit := range []int{1, 100, whole.Spent / 2, whole.Spent - 1} {
		res := analyzeWithBudget(pkgs, nil, &meter{limit: limit})
		again := analyzeWithBudget(pkgs, nil, &meter{limit: limit})
		if res.Cut == "" || len(res.Routes)+len(res.Mounts) > 0 || res.Cut != again.Cut {
			t.Errorf("%d steps: %d routes, cut %q then %q", limit, len(res.Routes), res.Cut, again.Cut)
		}
	}
	if res := analyzeWithBudget(pkgs, nil, &meter{limit: whole.Spent}); res.Cut != "" || len(res.Routes) != len(whole.Routes) {
		t.Errorf("all %d steps: %d routes, cut %q", whole.Spent, len(res.Routes), res.Cut)
	}
}

// analyzeWithin reads one program and stops when it does not end in time.
func analyzeWithin(pkg *packages.Package, m *meter, limit time.Duration) (res *Result, stopped bool) {
	run := runguard.Start(context.Background(), runguard.Limits{Timeout: limit})
	defer run.Close()
	defer func() {
		if r := recover(); r != nil {
			if !runguard.Is(r) {
				panic(r)
			}
			stopped = true
		}
	}()
	return analyzeWithBudget([]*packages.Package{pkg}, run, m), false
}

// The ordinary service with a router of its own: groups that copy the list of
// middleware, and each handler wrapped in a loop before it is given to the
// standard mux. Its handlers lead back to each other, and it is read all the
// same, every route behind the middleware of its group and of those above it.
func TestGroupsThatWrapInALoopAreRead(t *testing.T) {
	b := combined("copied", "loop", "groups")
	for _, n := range []int{1, 2, 4, 8} {
		dir := t.TempDir()
		for name, content := range map[string]string{"go.mod": "module probe\n\ngo 1.24\n", "main.go": b.program(n)} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		pkgs, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax}, "./...")
		if err != nil {
			t.Fatal(err)
		}
		res := Analyze(pkgs)
		if res.Cut != "" || len(res.Routes) != n+1 {
			t.Fatalf("size %d: %d routes after %d of %d steps, cut %q", n, len(res.Routes), res.Spent, res.Budget, res.Cut)
		}
		guards := map[string]string{}
		for _, r := range res.Routes {
			guards[r.Path] = fmt.Sprint(r.Middleware)
		}
		// Each list is from the outermost: the router's own ServeHTTP, then the
		// middleware, the last one added wrapping the others.
		path, behind := "", []string{"ServeHTTP"}
		want := map[string]string{"/start": fmt.Sprint([][]string{behind})}
		for i := range n {
			path += fmt.Sprintf("/g%d", i)
			behind = slices.Insert(behind, 1, fmt.Sprintf("m%d", i))
			want[fmt.Sprintf("%s/p%d", path, i)] = fmt.Sprint([][]string{behind})
		}
		if !maps.Equal(guards, want) {
			t.Errorf("size %d: guards %v, want %v", n, guards, want)
		}
	}
}

// The order in which the handlers of a ring are come to says nothing about what
// they hand on: the same program written in another order gives every route the
// same lists of middleware.
func TestOrderOfTheFunctionsChangesNothing(t *testing.T) {
	for _, b := range []blocks{
		combined("copied", "loop", "groups"),
		combined("copied", "loop", "groups", "either"),
		combined("loop", "nested", "either"),
		combined("wrapped", "groups", "either"),
	} {
		read := func(b blocks) map[string]string {
			dir := t.TempDir()
			for name, content := range map[string]string{"go.mod": "module probe\n\ngo 1.24\n", "main.go": b.program(4)} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			pkgs, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax}, "./...")
			if err != nil {
				t.Fatal(err)
			}
			res := Analyze(pkgs)
			if res.Cut != "" || len(res.Routes) == 0 {
				t.Fatalf("%s: %d routes, cut %q", b, len(res.Routes), res.Cut)
			}
			routes := map[string]string{}
			for _, r := range res.Routes {
				var lists []string
				for _, l := range r.Middleware {
					lists = append(lists, strings.Join(l, " "))
				}
				slices.Sort(lists)
				routes[r.Path] += strings.Join(lists, " | ") + ";"
			}
			return routes
		}
		turned := b
		turned.turned = true
		if first, second := read(b), read(turned); !maps.Equal(first, second) {
			t.Errorf("%s: %v in one order, %v in the other", b, first, second)
		}
	}
}
