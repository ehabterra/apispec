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
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

var updateServedGaps = flag.Bool("update-served-gaps", false, "write testdata/served_gaps.txt again")

// servedGapsFile holds every difference between the routes the fixtures of chi,
// echo, fiber, gorilla/mux and net/http really serve (scripts/served-routes.py
// runs them) and the ones we document. gin has the stricter knownRouteGaps.
//
// Most of them are no mistake: a program that stopped early, a second server, a
// value from the environment. The file is there so that a change of any of them
// is seen, in both directions.
const servedGapsFile = "testdata/served_gaps.txt"

const servedGapsHead = `# Where the documents and the running fixtures differ.
#   -  served, not documented
#   +  documented, not served in the one run we made
# Written by: go test ./generator -run TestTestdata_ValidOpenAPIDocument -update-served-gaps
# A new "-" line is a lost route, and a new "+" line may be a wrong one: say why in the pull request.
`

var regexParam = regexp.MustCompile(`\{([^:{}]*):(?:[^{}]|\{[^{}]*\})*\}`)

// servedShape is routeShape for the way each router prints a path.
func servedShape(path string) string {
	if i := strings.IndexByte(path, '/'); i > 0 {
		path = path[i:] // the host of a net/http pattern
	}
	path = strings.ReplaceAll(strings.TrimSuffix(path, "{$}"), "//", "/")
	return routeShape(regexParam.ReplaceAllString(path, "{$1}"))
}

// servedLists reads the lists as fixture -> path shape -> verbs.
func servedLists(t *testing.T) map[string]map[string][]string {
	t.Helper()
	served := map[string]map[string][]string{}
	for _, router := range []string{"chi", "echo", "fiber", "mux", "nethttp"} {
		raw, err := os.ReadFile(filepath.Join("..", "internal", "routermodel", "testdata", router+"_runtime_routes.txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			f := strings.Fields(line)
			if len(f) < 3 || f[0] == "#" || !slices.Contains(append(pathVerbs, "ANY"), f[1]) {
				continue
			}
			if served[f[0]] == nil {
				served[f[0]] = map[string][]string{}
			}
			shape := servedShape(f[2])
			served[f[0]][shape] = append(served[f[0]][shape], f[1])
		}
	}
	return served
}

// servedGaps are the lines of one fixture. A path that takes everything below it is
// documented by the paths below it, and one that takes every verb by any of them.
func servedGaps(served map[string][]string, out *spec.OpenAPISpec) (lines []string) {
	documented := documentedRoutes(out)
	below := func(shape string) bool {
		shape = strings.TrimSuffix(strings.TrimSuffix(shape, "{}"), "/") + "/"
		for doc := range documented {
			if strings.HasPrefix(doc+"/", shape) {
				return true
			}
		}
		return false
	}
	for shape, verbs := range served {
		prefix := strings.HasSuffix(shape, "/") || strings.HasSuffix(shape, "/{}") || slices.Contains(verbs, "ANY")
		for _, verb := range verbs {
			if documented[shape][verb] || verb == "ANY" && len(documented[shape]) > 0 || prefix && len(documented[shape]) == 0 && below(shape) {
				continue
			}
			lines = append(lines, "- "+verb+" "+shape)
		}
	}
	for shape, verbs := range documented {
		at := slices.Concat(served[shape], served[strings.TrimSuffix(shape, "{}")])
		for verb := range verbs {
			if !slices.Contains(at, verb) && !slices.Contains(at, "ANY") {
				lines = append(lines, "+ "+verb+" "+shape)
			}
		}
	}
	slices.Sort(lines)
	return slices.Compact(lines)
}

// readServedGaps reads the file as fixture -> lines.
func readServedGaps(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile(servedGapsFile)
	if err != nil {
		t.Fatal(err)
	}
	known := map[string][]string{}
	fixture := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n") {
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "  "):
			known[fixture] = append(known[fixture], strings.TrimSpace(line))
		default:
			fixture = line
		}
	}
	return known
}

// checkServedGaps compares the lines of a fixture with the ones in the file.
func checkServedGaps(t *testing.T, got, known []string) {
	t.Helper()
	for _, line := range got {
		if !slices.Contains(known, line) {
			t.Errorf("new difference with the running program: %s", line)
		}
	}
	for _, line := range known {
		if !slices.Contains(got, line) {
			t.Errorf("no longer a difference with the running program: %s", line)
		}
	}
	if t.Failed() {
		t.Logf("if this is right, write %s again: see its first lines", servedGapsFile)
	}
}

func writeServedGaps(t *testing.T, gaps map[string][]string) {
	t.Helper()
	var b strings.Builder
	b.WriteString(servedGapsHead)
	names := make([]string, 0, len(gaps))
	for name := range gaps {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if len(gaps[name]) > 0 {
			b.WriteString(name + "\n  " + strings.Join(gaps[name], "\n  ") + "\n")
		}
	}
	if err := os.WriteFile(servedGapsFile, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
