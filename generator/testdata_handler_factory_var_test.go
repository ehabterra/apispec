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
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_HandlerFactoryVar locks in that a handler factory held in a
// variable is not read as a guard (#1054 review). `factory(db)` takes a
// dependency, so it wraps no handler and nothing is reported; `mw(h)` is handed
// one and, when it cannot be read, is still reported. The rule is the callee's
// signature, never how many arguments the call has.
func TestTestdata_HandlerFactoryVar(t *testing.T) {
	for _, tc := range []struct {
		name     string
		cfg      func() *spec.APISpecConfig
		routes   []string
		reported []string // the lines' @tags, by the variable's use
		get      bool     // every route is registered for GET alone
	}{
		{
			name: "handler_factory_var_http", cfg: spec.DefaultHTTPConfig,
			routes:   []string{"/slice", "/map", "/method", "/param", "/noargs", "/router", "/w-handler", "/w-func", "/w-plain", "/w-dep", "/w-own", "/w-list", "/w-alias"},
			reported: []string{"logging@/w-dep", "mw@/w-alias", "mw@/w-func", "mw@/w-handler", "mw@/w-list", "mw@/w-own", "mw@/w-plain"},
		},
		{
			name: "handler_factory_var_mux", cfg: spec.DefaultMuxConfig,
			routes:   []string{"/slice", "/map", "/param", "/w-handler"},
			reported: []string{"mw@/w-handler"},
			get:      true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGenerator(tc.cfg())
			out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", tc.name))
			if err != nil || out == nil {
				t.Fatalf("GenerateFromDirectory: %v", err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			for _, p := range tc.routes {
				item, ok := out.Paths[p]
				if !ok {
					t.Errorf("%s missing; have %v", p, mapPathKeys(out.Paths))
				}
				if tc.get && item.Get == nil {
					t.Errorf("GET %s is not documented", p)
				}
			}
			var got []string
			for _, r := range g.engine.GetUnreadMiddleware() {
				got = append(got, r.FunctionName+"@"+routeOfUse(t, tc.name, r.Position))
			}
			sort.Strings(got)
			if !slices.Equal(got, tc.reported) {
				t.Errorf("reported as unread: %v, want %v", got, tc.reported)
			}
		})
	}
}

// routeOfUse names the route registered on the line a variable is reported at.
func routeOfUse(t *testing.T, fixture, position string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "testdata", fixture, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(src), "\n")
	parts := strings.Split(position, ":")
	line, err := strconv.Atoi(parts[len(parts)-2])
	if err != nil || line < 1 || line > len(lines) {
		t.Fatalf("no usable position %q", position)
	}
	m := regexp.MustCompile(`"(/[^"]*)"`).FindStringSubmatch(lines[line-1])
	if m == nil {
		t.Fatalf("%s:%d names no route", fixture, line)
	}
	return m[1]
}
