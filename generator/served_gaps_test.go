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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

var updateServedGaps = flag.Bool("update-served-gaps", false, "write testdata/served_gaps.txt and silent_operations.txt again")

// servedGapsFile holds every difference between the routes the fixtures of chi,
// echo, fiber, gorilla/mux and net/http really serve (scripts/served-routes.py
// runs them) and the ones we document. gin has the stricter knownRouteGaps.
//
// Most of them are no mistake: a program that stopped early, a second server, a
// value from the environment. The file is there so that a change of any of them
// is seen, in both directions.
const servedGapsFile = "testdata/served_gaps.txt"

// silentFile holds the operations of every fixture that say nothing of what their
// handler does: no request body, no response but the default one, no summary. The
// handlers of most of them do nothing. One that was read before, and is not any
// more, is still at its path and behind its guard, so no other list shows it.
const silentFile = "testdata/silent_operations.txt"

const silentHead = `# The operations of each fixture that document nothing of their handler.
# Written by: go test ./generator -run TestTestdata_ValidOpenAPIDocument -update-served-gaps
# A new line under a fixture that was here before is a handler that is not read any more.
`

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

// silentOperations are the lines of one fixture in silentFile.
func silentOperations(out *spec.OpenAPISpec) []string {
	lines := []string{}
	for path, item := range out.Paths {
		for verb, op := range map[string]*intspec.Operation{
			"GET": item.Get, "POST": item.Post, "PUT": item.Put, "DELETE": item.Delete, "PATCH": item.Patch,
			"OPTIONS": item.Options, "HEAD": item.Head,
		} {
			if op == nil || op.RequestBody != nil || op.Summary != "" || len(op.Responses) > 1 {
				continue
			}
			if _, only := op.Responses["default"]; only || len(op.Responses) == 0 {
				lines = append(lines, verb+" "+path)
			}
		}
	}
	slices.Sort(lines)
	return lines
}

// checkSilent compares them with the ones in the file. A fixture that is not in it
// yet is new, and has nothing to lose.
func checkSilent(t *testing.T, got []string, all map[string][]string, fixture string) {
	t.Helper()
	known, ok := all[fixture]
	if !ok {
		return
	}
	for _, line := range got {
		if !slices.Contains(known, line) {
			t.Errorf("%s says nothing of its handler any more", line)
		}
	}
	for _, line := range known {
		if !slices.Contains(got, line) {
			t.Errorf("%s says something of its handler now, or is gone", line)
		}
	}
	if t.Failed() {
		t.Logf("if this is right, write %s again: see its first lines", silentFile)
	}
}

// readGaps reads a file as fixture -> lines.
func readGaps(t *testing.T, file string) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile(file)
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
			known[fixture] = nil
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

func writeGaps(t *testing.T, file, head string, gaps map[string][]string) {
	t.Helper()
	var b strings.Builder
	b.WriteString(head)
	names := make([]string, 0, len(gaps))
	for name := range gaps {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if gaps[name] != nil {
			b.WriteString(name + "\n")
		}
		for _, line := range gaps[name] {
			b.WriteString("  " + line + "\n")
		}
	}
	if err := os.WriteFile(file, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
