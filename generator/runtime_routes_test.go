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
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"maps"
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

// refreshHelp is what every failure that needs a new file says.
func refreshHelp(fixture string) string {
	return "From the repository root run\n" +
		"\tscripts/runtime-routes.py " + fixture + "\n" +
		"and commit generator/" + runtimeRoutesFile + " (never edit it by hand).\n" +
		"The script needs macOS (sandbox-exec) or Linux (unshare). On Windows, or if neither works,\n" +
		"say so in your pull request and a maintainer will refresh the file."
}

// pathParam matches a path parameter or wildcard as either side writes it: gin's
// :name and *name, and OpenAPI's {name}.
var pathParam = regexp.MustCompile(`:[^/]+|\*[^/]*|\{[^}]*\}`)

// routeShape is the one rule for comparing a path: parameter names and the
// parameter/wildcard distinction are ignored. A trailing slash is not: gin
// routes /a and /a/ apart, and only redirects from one to the other.
func routeShape(path string) string {
	return pathParam.ReplaceAllString(path, "{}")
}

// sourceVerb marks the line that records which sources a fixture's routes were
// taken from.
const sourceVerb = "SOURCE"

// crashedVerb marks a fixture that panics while it registers, so its routes stop
// there. It is for the reader: the routes that are listed are still checked.
const crashedVerb = "CRASHED"

// runtimeRoutes reads the file as fixture -> path shape -> verbs, and fixture ->
// source hash.
func runtimeRoutes(t *testing.T) (map[string]map[string][]string, map[string]string) {
	t.Helper()
	raw, err := os.ReadFile(runtimeRoutesFile)
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]map[string][]string{}
	sources := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r") // a Windows checkout may add it
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.SplitN(line, " ", 3)
		if len(f) != 3 {
			t.Fatalf("%s: malformed line %q", runtimeRoutesFile, line)
		}
		if f[1] == sourceVerb {
			sources[f[0]] = f[2]
			continue
		}
		if f[1] == crashedVerb {
			continue
		}
		if routes[f[0]] == nil {
			routes[f[0]] = map[string][]string{}
		}
		shape := routeShape(f[2])
		if !slices.Contains(routes[f[0]][shape], f[1]) {
			routes[f[0]][shape] = append(routes[f[0]][shape], f[1])
		}
	}
	return routes, sources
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
			t.Errorf("served but not documented: %s\n"+
				"Fix the detection, or list the route with its reason in knownRouteGaps (runtime_routes_gaps_test.go).\n"+
				"If the fixture no longer serves it, the saved routes are old. %s", m, refreshHelp(fixture))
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

// TestRuntimeRoutesFileIsCurrent catches a gin fixture that was added or changed
// without refreshing the file, which would go unchecked or be checked against
// old routes, and entries left behind by a fixture that was renamed or removed.
func TestRuntimeRoutesFileIsCurrent(t *testing.T) {
	routes, sources := runtimeRoutes(t)
	fixtures := ginFixtures(t)
	for fixture, hash := range fixtures {
		switch sources[fixture] {
		case hash:
		case "":
			t.Errorf("%s is a new gin fixture with no saved routes. %s", fixture, refreshHelp(fixture))
		default:
			t.Errorf("%s changed since its routes were saved. %s", fixture, refreshHelp(fixture))
		}
	}
	for fixture := range sources {
		if _, ok := fixtures[fixture]; !ok {
			t.Errorf("%s lists %q, which is not a gin fixture. %s", runtimeRoutesFile, fixture, refreshHelp(""))
		}
	}
	for fixture := range knownRouteGaps {
		if routes[fixture] == nil {
			t.Errorf("knownRouteGaps lists %q, which has no routes in %s", fixture, runtimeRoutesFile)
		}
	}
}

// ginFixtures maps each fixture that imports gin, as the script selects them, to
// the hash of its Go sources. The script computes the same hash.
func ginFixtures(t *testing.T) map[string]string {
	t.Helper()
	mods, err := filepath.Glob(filepath.Join("..", "testdata", "*", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	fixtures := map[string]string{}
	for _, mod := range mods {
		dir := filepath.Dir(mod)
		files := map[string][]byte{}
		usesGin := false
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, path)
			// A Windows checkout may end lines with \r\n.
			files[filepath.ToSlash(rel)] = bytes.ReplaceAll(src, []byte("\r"), nil)
			usesGin = usesGin || bytes.Contains(src, []byte(`"github.com/gin-gonic/gin"`))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if !usesGin {
			continue
		}
		hash := sha256.New()
		for _, name := range slices.Sorted(maps.Keys(files)) {
			hash.Write([]byte(name + "\x00"))
			hash.Write(files[name])
			hash.Write([]byte{0})
		}
		fixtures[filepath.Base(dir)] = hex.EncodeToString(hash.Sum(nil))[:12]
	}
	return fixtures
}
