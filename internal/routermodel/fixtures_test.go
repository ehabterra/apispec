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

package routermodel

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

var update = flag.Bool("update", false, "rewrite testdata/fixture_routes.txt")

func fixture(t *testing.T, name string) *Result {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{Dir: filepath.Join("..", "..", "testdata", name), Mode: packages.LoadSyntax}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	return Analyze(pkgs)
}

// anonymous drops the names of parameters: a run and the model may differ there.
func anonymous(path string) string {
	return regexp.MustCompile(`:[^/]+|\*[^/]*`).ReplaceAllString(path, "{}")
}

// Gin prints two kinds of routes that the model leaves out on purpose, with any
// verb: a wildcard that only passes the request on to a mounted router, whose own
// routes are given instead, and the routes of that router without the prefix they
// are served under. generator/runtime_routes_gaps_test.go lists the same.
var mounted = map[string][]string{
	"nested_mount_helper_gin": {"/a/{}", "/inline/{}", "/once/{}", "/v/{}", "/users"},
	"router_wiring_gin":       {"/stripped/{}", "/users"},
	"strip_prefix_mount_gin": {
		"/api/v1/{}", "/deep/{}", "/first/{}", "/inline/{}", "/named/{}", "/one/users", "/outer/{}",
		"/outer2/{}", "/std/{}", "/var/{}", "/v/{}", "/items", "/users", "/orders",
	},
}

// The routes that gin prints when each fixture runs are the truth. The model must
// give every one, or say that it does not know a part of it.
func TestGinServedRoutes(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "generator", "testdata", "gin_runtime_routes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	served := map[string][]string{}
	var names []string
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) != 3 || f[0] == "#" || !strings.HasPrefix(f[2], "/") {
			continue
		}
		if served[f[0]] == nil {
			names = append(names, f[0])
		}
		served[f[0]] = append(served[f[0]], f[1]+" "+anonymous(f[2]))
	}
	if len(names) < 90 {
		t.Fatalf("only %d fixtures in the list", len(names))
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			known := map[string]bool{}
			var unsure []*regexp.Regexp
			for _, r := range fixture(t, name).Routes {
				verbs := r.Verbs
				if len(verbs) == 0 {
					verbs = []string{"ANY"}
				}
				for _, v := range verbs {
					if r.Unknown == "" {
						known[v+" "+anonymous(r.Path)] = true
						continue
					}
					parts := regexp.MustCompile(`\{[^}]*\}|:[^/]+|\*[^/]*`).Split(r.Path, -1)
					for i := range parts {
						parts[i] = regexp.QuoteMeta(parts[i])
					}
					unsure = append(unsure, regexp.MustCompile("^"+v+" "+strings.ReplaceAll(strings.Join(parts, ".*"), "/.*/", "/(.*/)?")+"$"))
				}
			}
			for _, s := range served[name] {
				_, path, _ := strings.Cut(s, " ")
				if known[s] || known["ANY "+path] || slices.Contains(mounted[name], path) {
					continue
				}
				if !slices.ContainsFunc(unsure, func(re *regexp.Regexp) bool { return re.MatchString(s) }) {
					t.Errorf("%s is served, but the model has no such route and does not say so", s)
				}
			}
		})
	}
}

// For the other frameworks there is no list of served routes. This pins what the
// model answers for the fixtures about routers that are passed on, captured,
// mounted and wrapped, so a change is seen.
func TestFixtureRoutes(t *testing.T) {
	golden := filepath.Join("testdata", "fixture_routes.txt")
	dirs, err := os.ReadDir(filepath.Join("..", "..", "testdata"))
	if err != nil {
		t.Fatal(err)
	}
	pick := regexp.MustCompile(`captured|mount|wrapper|multi_value|strip_prefix|middleware_(list|loop|var)`)
	got := map[string]string{}
	var names []string
	for _, d := range dirs {
		if _, err := os.Stat(filepath.Join("..", "..", "testdata", d.Name(), "go.mod")); err != nil || !pick.MatchString(d.Name()) || strings.Contains(d.Name(), "gin") {
			continue
		}
		names = append(names, d.Name())
		got[d.Name()] = "== " + d.Name() + "\n" + strings.Join(lines(fixture(t, d.Name())), "\n") + "\n"
	}
	var all strings.Builder
	for _, n := range names {
		all.WriteString(got[n])
	}
	if *update {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(all.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range strings.SplitAfter(all.String(), "\n== ") {
		if part = strings.TrimSuffix(part, "== "); !strings.Contains(string(b), part) {
			t.Errorf("changed (run with -update to accept):\n%s", part)
		}
	}
	if len(b) != all.Len() {
		t.Errorf("the list has another length: %d, want %d", all.Len(), len(b))
	}
}
