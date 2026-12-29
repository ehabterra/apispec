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
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// runtimeRoutesFile holds what the gin fixtures really serve. It is written by
// scripts/runtime-routes.py, which runs each one; tests only read it.
const runtimeRoutesFile = "testdata/gin_runtime_routes.txt"

// pathParam matches a path parameter or wildcard as either side writes it: gin's
// :name and *name, and OpenAPI's {name}.
var pathParam = regexp.MustCompile(`:[^/]+|\*[^/]*|\{[^}]*\}`)

// routeShape is the one rule for comparing a path: parameter names and the
// parameter/wildcard distinction are ignored, and so is a trailing slash.
func routeShape(path string) string {
	path = pathParam.ReplaceAllString(path, "{}")
	if len(path) > 1 {
		path = strings.TrimSuffix(path, "/")
	}
	return path
}

// runtimeRoutes reads the file as fixture -> path shape -> verbs.
func runtimeRoutes(t *testing.T) map[string]map[string][]string {
	t.Helper()
	raw, err := os.ReadFile(runtimeRoutesFile)
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]map[string][]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r") // a Windows checkout may add it
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.SplitN(line, " ", 3)
		if len(f) != 3 {
			t.Fatalf("%s: malformed line %q", runtimeRoutesFile, line)
		}
		if routes[f[0]] == nil {
			routes[f[0]] = map[string][]string{}
		}
		shape := routeShape(f[2])
		if !slices.Contains(routes[f[0]][shape], f[1]) {
			routes[f[0]][shape] = append(routes[f[0]][shape], f[1])
		}
	}
	return routes
}

// documentedRoutes lists a spec's operations as path shape -> verbs.
func documentedRoutes(out *spec.OpenAPISpec) map[string]map[string]bool {
	documented := map[string]map[string]bool{}
	for path, item := range out.Paths {
		shape := routeShape(path)
		for _, verb := range pathVerbs {
			if opFor(item, verb) == nil {
				continue
			}
			if documented[shape] == nil {
				documented[shape] = map[string]bool{}
			}
			documented[shape][verb] = true
		}
	}
	return documented
}

// pathVerbs are the verbs a path item holds. Routes under any other (CONNECT,
// TRACE, PROPFIND) are never required.
var pathVerbs = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"}

// anyVerbs is what gin registers for one Any call.
var anyVerbs = append([]string{"CONNECT", "TRACE"}, pathVerbs...)

// missedRoutes returns the served routes a spec does not document, as
// "VERB shape" (or "ANY shape"), sorted.
//
// Beside routeShape and pathVerbs there is one rule: a path served under all of
// gin's Any verbs is one registration, found when the path is documented under
// at least one verb.
func missedRoutes(served map[string][]string, documented map[string]map[string]bool) []string {
	var missed []string
	for shape, verbs := range served {
		isAny := !slices.ContainsFunc(anyVerbs, func(v string) bool { return !slices.Contains(verbs, v) })
		if isAny {
			if len(documented[shape]) == 0 {
				missed = append(missed, "ANY "+shape)
			}
			continue
		}
		for _, verb := range verbs {
			if slices.Contains(pathVerbs, verb) && !documented[shape][verb] {
				missed = append(missed, verb+" "+shape)
			}
		}
	}
	sort.Strings(missed)
	return missed
}

// checkRuntimeRoutes fails when a fixture's spec lacks a route the running
// program serves, unless knownRouteGaps says why, and when a route listed there
// is now documented. Routes we document and the run did not show are only
// logged: one run takes one branch of each `if`.
func checkRuntimeRoutes(t *testing.T, fixture string, served map[string][]string, out *spec.OpenAPISpec) {
	t.Helper()
	if served == nil {
		return
	}
	documented := documentedRoutes(out)

	known := map[string]bool{}
	for _, gap := range knownRouteGaps[fixture] {
		for _, r := range gap.routes {
			known[r] = false
		}
	}
	for _, m := range missedRoutes(served, documented) {
		if _, ok := known[m]; !ok {
			t.Errorf("served but not documented: %s", m)
			continue
		}
		known[m] = true
	}
	for r, stillMissed := range known {
		if !stillMissed {
			t.Errorf("%s is documented now (or no longer served): remove it from knownRouteGaps[%q]", r, fixture)
		}
	}

	var extra []string
	for shape, verbs := range documented {
		for verb := range verbs {
			if !slices.Contains(served[shape], verb) {
				extra = append(extra, verb+" "+shape)
			}
		}
	}
	if len(extra) > 0 {
		sort.Strings(extra)
		t.Logf("documented, not served in one run: %s", strings.Join(extra, ", "))
	}
}

// TestRuntimeRoutesFileIsCurrent catches a gin fixture with no lines in the file,
// which would go unchecked, and entries left behind by a fixture that was
// renamed or removed.
func TestRuntimeRoutesFileIsCurrent(t *testing.T) {
	routes := runtimeRoutes(t)
	for fixture := range routes {
		if _, err := os.Stat(filepath.Join("..", "testdata", fixture, "go.mod")); err != nil {
			t.Errorf("%s lists %q, which is not a fixture: run scripts/runtime-routes.py", runtimeRoutesFile, fixture)
		}
	}
	for _, fixture := range ginFixtures(t) {
		if routes[fixture] == nil {
			t.Errorf("%s has no routes in %s: run scripts/runtime-routes.py %s", fixture, runtimeRoutesFile, fixture)
		}
	}
	for fixture := range knownRouteGaps {
		if routes[fixture] == nil {
			t.Errorf("knownRouteGaps lists %q, which %s does not", fixture, runtimeRoutesFile)
		}
	}
}

// ginFixtures lists the fixtures that import gin, as the script selects them.
func ginFixtures(t *testing.T) []string {
	t.Helper()
	mods, err := filepath.Glob(filepath.Join("..", "testdata", "*", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, mod := range mods {
		dir := filepath.Dir(mod)
		usesGin := false
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || usesGin || !strings.HasSuffix(path, ".go") {
				return err
			}
			src, err := os.ReadFile(path)
			usesGin = bytes.Contains(src, []byte(`"github.com/gin-gonic/gin"`))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if usesGin {
			names = append(names, filepath.Base(dir))
		}
	}
	return names
}
