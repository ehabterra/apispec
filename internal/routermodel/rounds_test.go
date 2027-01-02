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
	"slices"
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
	// The program is over the limits, so it is read again and says that routes
	// can be missing. A Cut, an internal error among them, is a failure.
	if res.Cut != "" || !strings.Contains(res.Lost, "calls itself") || len(res.Routes) == 0 {
		t.Errorf("cut %q, lost %q, %d routes", res.Cut, res.Lost, len(res.Routes))
	}
	t.Log(res.Instrs, res.Lost)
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
	"strconv"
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
	for range 20 {
		for i := range 50 {
			for j := range 80 {
				n += len(strconv.Itoa(i + j))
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

// nested is depth loops around body, each of the given number of rounds.
func nested(depth int, rounds, body string) string {
	var b strings.Builder
	for i := range depth {
		v := "i" + strconv.Itoa(i)
		b.WriteString("for " + v + " := 0; " + v + " < " + rounds + "; " + v + "++ {\n")
	}
	return b.String() + body + strings.Repeat("}\n", depth)
}

// A program too large to be read round by round is read again: it ends, what it
// registers is there, and the run says routes can be missing.
func TestProgramsOverTheLimitsAreReadAgain(t *testing.T) {
	const register = "m.HandleFunc(\"GET /x\", func(http.ResponseWriter, *http.Request) {})\n"
	large := "n := i0\n" + strings.Repeat("n += i0*3 + i1 - i2\n", 80) + "_ = n\n"
	for name, body := range map[string]string{
		"loops that only register":    nested(3, "depth", register),
		"a function calling itself":   nested(2, "depth", register+"mount(m, depth-1)\n"),
		"large bodies and recursion":  nested(3, "depth", large+register+"mount(m, depth-1)\n"),
		"large bodies without routes": nested(3, "depth", large) + register,
	} {
		t.Run(name, func(t *testing.T) {
			res := Analyze(loadSource(t, "package main\n\nimport \"net/http\"\n\nfunc mount(m *http.ServeMux, depth int) {\n"+
				body+"}\n\nfunc main() {\n\tm := http.NewServeMux()\n\tmount(m, 1<<20)\n\thttp.ListenAndServe(\":0\", m)\n}\n"))
			if res.Cut != "" || res.Lost == "" || len(res.Routes) == 0 {
				t.Errorf("cut %q, lost %q, %d routes", res.Cut, res.Lost, len(res.Routes))
			}
			t.Log(res.Instrs, res.Lost)
		})
	}
}

// Loops that only count are read in one pass once a program is over the limits,
// so the second reading is cheap and what is behind many of them is found. The
// program is over the limits all the same, and says so (#1326).
func TestCountingLoopsBeforeRoutesLoseNoRoute(t *testing.T) {
	counting := strings.Repeat(nested(2, "250", "n++\n"), 4) + strings.Repeat("for range 2 {\n", 14) + "n++\n" + strings.Repeat("}\n", 14)
	res := Analyze(loadSource(t, "package main\n\nimport \"net/http\"\n\nfunc main() {\n\tm := http.NewServeMux()\n\tn := 0\n"+
		counting+"_ = n\nm.HandleFunc(\"GET /tail\", func(http.ResponseWriter, *http.Request) {})\n\thttp.ListenAndServe(\":0\", m)\n}\n"))
	if res.Cut != "" || res.Lost != tooManyRounds || len(res.Routes) != 1 || res.Instrs > 2_000_000 {
		t.Errorf("cut %q, lost %q, %d routes, %d instructions", res.Cut, res.Lost, len(res.Routes), res.Instrs)
	}
}

// Within the limits a loop that counts is read round by round, so what leaves it
// names and chooses routes. A loop over a map is followed by the code after it.
func TestLoopsWithinTheLimitsKeepWhatTheyCounted(t *testing.T) {
	res := Analyze(loadSource(t, `package main

import (
	"net/http"
	"strconv"
)

func h(http.ResponseWriter, *http.Request) {}

func main() {
	m := http.NewServeMux()
	m.HandleFunc("GET /first", h)
	n := 0
	for i := 0; i < 2; i++ {
		n++
	}
	m.HandleFunc("GET /r"+strconv.Itoa(n), h)
	if n == 2 {
		m.HandleFunc("GET /yes", h)
	} else {
		m.HandleFunc("GET /no", h)
	}
	for range map[string]int{"x": 1} {
	}
	m.HandleFunc("GET /tail", h)
	_ = http.ListenAndServe(":0", m)
}
`))
	var paths []string
	for _, r := range res.Routes {
		paths = append(paths, r.Path)
	}
	slices.Sort(paths)
	if want := []string{"/first", "/r2", "/tail", "/yes"}; res.Cut != "" || res.Lost != "" || !slices.Equal(paths, want) {
		t.Errorf("cut %q, lost %q, routes %v, want %v", res.Cut, res.Lost, paths, want)
	}
}

// A loop over a map, a string or a channel is not read as a whole in one pass,
// so the code after it is read in a program over the limits too.
func TestLoopsOverMapsStringsAndChannelsAreFollowed(t *testing.T) {
	res := Analyze(loadSource(t, "package main\n\nimport \"net/http\"\n\nfunc main() {\n\tm := http.NewServeMux()\n\tc := make(chan int)\n\tn := 0\n"+
		strings.Repeat(nested(2, "250", "n++\n"), 2)+"for range map[string]int{\"x\": 1} {\n}\nfor range \"ab\" {\n}\nfor range c {\n}\n_ = n\nm.HandleFunc(\"GET /tail\", func(http.ResponseWriter, *http.Request) {})\n\thttp.ListenAndServe(\":0\", m)\n}\n"))
	if res.Cut != "" || res.Lost != tooManyRounds || len(res.Routes) != 1 {
		t.Errorf("cut %q, lost %q, %d routes", res.Cut, res.Lost, len(res.Routes))
	}
}

// Loops that make calls are read round by round, so enough of them are over the
// limits, and the run says routes can be missing although the one route is here.
// This records the gap (#1326): it flips when that is no longer said.
func TestCallsInLoopsOverTheLimitsAreStillReported(t *testing.T) {
	res := Analyze(loadSource(t, "package main\n\nimport (\n\t\"net/http\"\n\t\"strconv\"\n)\n\nfunc main() {\n\tm := http.NewServeMux()\n\tn := 0\n"+
		nested(3, "60", "n += len(strconv.Itoa(i0 + i1 + i2))\n")+"_ = n\nm.HandleFunc(\"GET /tail\", func(http.ResponseWriter, *http.Request) {})\n\thttp.ListenAndServe(\":0\", m)\n}\n"))
	if res.Cut != "" || res.Lost != tooManyRounds || len(res.Routes) != 1 {
		t.Errorf("cut %q, lost %q, %d routes", res.Cut, res.Lost, len(res.Routes))
	}
}
