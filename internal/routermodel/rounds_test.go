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
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
)

// mounting is a function that mounts itself from two nested loops (#1308).
const mounting = `package main

import "net/http"

func mount(m *http.ServeMux, depth int) {
	for i := 0; i < depth; i++ {
		sub := http.NewServeMux()
		for j := 0; j < depth; j++ {
			mount(sub, depth-1)
		}
		m.Handle("/a/", http.StripPrefix("/a", sub))
		m.Handle("/b/", sub)
		m = sub
	}
	m.HandleFunc("GET /x", func(http.ResponseWriter, *http.Request) {})
}

func main() {
	m := http.NewServeMux()
	mount(m, DEPTH)
	http.ListenAndServe(":0", m)
}
`

func loadSource(t *testing.T, source string) []*packages.Package {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"go.mod": "module probe\n\ngo 1.24\n", "main.go": source} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pkgs, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	return pkgs
}

// The rounds of nested and recursive loops are counted together, so the work
// stops growing with the bound of the loops.
func TestNestedRecursiveLoopsAreBounded(t *testing.T) {
	res := Analyze(loadSource(t, strings.Replace(mounting, "DEPTH", "1<<20", 1)))
	// Without the count depth 16 alone reads more than five million
	// instructions, and this one runs into maxInstrs.
	if res.Instrs > 2_500_000 {
		t.Errorf("read %d instructions", res.Instrs)
	}
	// So many depths are then found that one route is served at too many
	// places, and the run says it was not read to the end.
	if res.Cut == "" {
		t.Errorf("nothing says the program was not read to the end: %q", res.Lost)
	}
	t.Log(res.Instrs, res.Cut)
}

// Once the count is spent a long loop and iterator are read as a whole, and what
// they register is still found.
func TestSpentRoundsReadLoopsAsAWhole(t *testing.T) {
	pkgs := loadSource(t, `package main

import (
	"net/http"
	"slices"
)

func main() {
	m := http.NewServeMux()
	for range 10 {
		m.HandleFunc("GET /loop", func(http.ResponseWriter, *http.Request) {})
	}
	for range slices.Values([]string{"a", "b", "c", "d", "e", "f"}) {
		m.HandleFunc("GET /iterator", func(http.ResponseWriter, *http.Request) {})
	}
	http.ListenAndServe(":0", m)
}
`)
	sl := newSlicer(pkgs, newTable(), nil)
	sl.unrolled = maxUnrolled
	main := sl.module[pkgs[0].Types].Func("main")
	sl.build(main.Pkg)
	in := readOnce(sl, []*ssa.Function{main}, nil)
	var paths []string
	for _, r := range in.routes() {
		paths = append(paths, r.Path)
	}
	got := strings.Join(paths, " ")
	if !strings.Contains(got, "/loop") || !strings.Contains(got, "/iterator") {
		t.Errorf("routes: %q", got)
	}
	if in.lost() == "" {
		t.Error("nothing says that loops were read as a whole")
	}
}

// With the rounds spent, short loops inside each other cost what their rounds
// do, and loops that only count leave nothing out.
func TestSpentRoundsKeepShortLoopsCheap(t *testing.T) {
	const levels = 14
	pkgs := loadSource(t, "package main\n\nimport \"net/http\"\n\nfunc main() {\n\tm := http.NewServeMux()\n\tn := 0\n"+
		strings.Repeat("for range 2 {\n", levels)+"n++\n"+strings.Repeat("}\n", levels)+
		"\t_ = n\n\tm.HandleFunc(\"GET /tail\", func(http.ResponseWriter, *http.Request) {})\n\thttp.ListenAndServe(\":0\", m)\n}\n")
	sl := newSlicer(pkgs, newTable(), nil)
	sl.unrolled = maxUnrolled
	main := sl.module[pkgs[0].Types].Func("main")
	sl.build(main.Pkg)
	in := readOnce(sl, []*ssa.Function{main}, nil)
	if routes := in.routes(); len(routes) != 1 || routes[0].Path != "/tail" {
		t.Errorf("routes: %v", routes)
	}
	if in.instrs > 1_000_000 || in.cut != "" || in.lost() != "" {
		t.Errorf("read %d instructions, cut %q, lost %q", in.instrs, in.cut, in.lost())
	}
}

// What is not run is not counted: an iterator left at once, and a reading that
// is read again.
func TestOnlyWhatIsKeptIsCounted(t *testing.T) {
	rounds := maxUnrolled / 100
	res := Analyze(loadSource(t, `package main

import (
	"net/http"
	"strings"
)

var base string

func setup() { base = "/api" }

func routes(m *http.ServeMux) {
	m.HandleFunc("GET "+base+"/x", func(http.ResponseWriter, *http.Request) {})
}

func main() {
	m := http.NewServeMux()
	for range `+strconv.Itoa(rounds/10)+` {
		for range strings.FieldsSeq("`+strings.Repeat("a ", 1000)+`") {
			break
		}
	}
	// One reading is under the bound, two together would be over it.
	n := 0
	for range 30 {
		for i := range 50 {
			for j := range 80 {
				n += i + j
			}
		}
	}
	routes(m)
	setup()
	http.ListenAndServe(":0", m)
}
`))
	if res.Cut != "" || res.Lost != "" {
		t.Errorf("cut %q, lost %q", res.Cut, res.Lost)
	}
}
