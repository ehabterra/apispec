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
	"strconv"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
	intspec "github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_ChiWithReport locks in the report for a chi router made by With
// and held in a variable (#1169). The document is deliberately unchanged: those
// routes are still shown without the middleware, and --strict now says which
// With calls they hang under. A With directly in front of a route, one the
// route is guarded by anyway, one with no authentication in it, and one whose
// name or call an open router shares stay out.
func TestTestdata_ChiWithReport(t *testing.T) {
	cfg := intspec.DefaultChiConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings, intspec.SecurityMapping{
		FunctionNameRegex: `^(guard|mapped)$`,
		Schemes:           []intspec.SecurityRequirement{{"bearerAuth": {}}},
	}, intspec.SecurityMapping{FunctionNameRegex: `^skipped$`, Skip: true},
		intspec.SecurityMapping{FunctionNameRegex: `^anyone$`, Public: true})
	documentWide := *cfg
	g := NewGenerator(cfg)
	dir := filepath.Join("..", "testdata", "chi_with_report")
	out, err := g.GenerateFromDirectory(dir)
	if err != nil || out == nil || out.Paths == nil {
		t.Fatalf("GenerateFromDirectory: %v", err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	// The routes are all there, and none of the held ones gained security.
	open := []string{"/var", "/decl", "/arg", "/rt/in", "/grp", "/m/in", "/reassign", "/two", "/logged", "/returned",
		"/handed/iface", "/handed/value", "/handed/spot", "/handed/asserted", "/pub", "/second", "/fourth", "/skipped", "/public", "/copied"}
	guarded := []string{"/direct", "/chain", "/covered", "/inside", "/used/plain", "/quiet/first", "/quiet/third", "/quiet/priv"}
	for _, p := range slices.Concat(open, guarded) {
		if opFor(out.Paths[p], "GET") == nil {
			t.Errorf("GET %s: expected operation, missing", p)
		}
	}
	for _, p := range open {
		if op := opFor(out.Paths[p], "GET"); op != nil && hasSecurityScheme(op.Security, "bearerAuth") {
			t.Errorf("GET %s: the document must not change, got security %v", p, *op.Security)
		}
	}
	for _, p := range guarded {
		if op := opFor(out.Paths[p], "GET"); op == nil || !hasSecurityScheme(op.Security, "bearerAuth") {
			t.Errorf("GET %s: expected bearerAuth security, got %+v", p, op)
		}
	}

	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for i, line := range strings.Split(string(src), "\n") {
		if strings.HasSuffix(line, "// reported") {
			want = append(want, strconv.Itoa(i+1))
		}
	}

	findings := g.engine.StrictFindings([]engine.StrictCategory{engine.StrictSecurity})
	if len(findings) != 1 {
		t.Fatalf("expected one security finding, got %+v", findings)
	}
	detail := findings[0].Detail
	var got []string
	for _, m := range regexp.MustCompile(`With\(([^)]*)\) at chi_with_report/main\.go:(\d+):\d+`).FindAllStringSubmatch(detail, -1) {
		got = append(got, m[2])
		if !strings.Contains(m[1], "guard") && !strings.Contains(m[1], "mapped") {
			t.Errorf("%s: the report should name the guarding middleware, got %q", m[0], m[1])
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("reported lines\n have %v\n want %v\n%s", got, want, detail)
	}
	if strings.Contains(detail, "logger") {
		t.Errorf("a middleware with no authentication in it must not be named: %s", detail)
	}

	// Security of the whole document covers a route that has none of its own.
	documentWide.Security = []intspec.SecurityRequirement{{"bearerAuth": {}}}
	g = NewGenerator(&documentWide)
	out, err = g.GenerateFromDirectory(dir)
	if err != nil || out == nil || opFor(out.Paths["/var"], "GET") == nil {
		t.Fatalf("expected the same document, got %v, %v", out, err)
	}
	if findings := g.engine.StrictFindings([]engine.StrictCategory{engine.StrictSecurity}); len(findings) != 0 {
		t.Errorf("document-level security already guards every route, got %+v", findings)
	}
}
