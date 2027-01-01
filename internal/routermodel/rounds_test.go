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
	var instrs []int
	for _, depth := range []string{"8", "1<<20"} {
		res := Analyze(loadSource(t, strings.Replace(mounting, "DEPTH", depth, 1)))
		// Without the count, depth 8 reads 1.1 million instructions and depth
		// 16 more than five million; 1<<20 runs into maxInstrs.
		if res.Instrs > 600_000 {
			t.Errorf("depth %s read %d instructions", depth, res.Instrs)
		}
		if res.Lost == "" {
			t.Errorf("depth %s: nothing says that routes can be missing", depth)
		}
		if len(res.Routes) == 0 {
			t.Errorf("depth %s: the routes that were read are gone", depth)
		}
		instrs = append(instrs, res.Instrs)
	}
	t.Log(instrs)
}

// Once the count is spent a loop and an iterator are read as a whole, and what
// they register is still found.
func TestSpentRoundsReadLoopsAsAWhole(t *testing.T) {
	pkgs := loadSource(t, `package main

import (
	"net/http"
	"slices"
)

func main() {
	m := http.NewServeMux()
	for range 3 {
		m.HandleFunc("GET /loop", func(http.ResponseWriter, *http.Request) {})
	}
	for range slices.Values([]string{"a", "b", "c"}) {
		m.HandleFunc("GET /iterator", func(http.ResponseWriter, *http.Request) {})
	}
	http.ListenAndServe(":0", m)
}
`)
	sl := newSlicer(pkgs, newTable())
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
