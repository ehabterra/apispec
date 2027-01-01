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
	"path/filepath"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
	intspec "github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_ChiWithReport: the routes of a chi router made by With and held in
// a variable, a field or a result have its middleware (#1169), and nothing is
// left to report. A With with no authentication in it, and one whose name or call
// an open router shares, guard nothing.
func TestTestdata_ChiWithReport(t *testing.T) {
	cfg := intspec.DefaultChiConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings, intspec.SecurityMapping{
		FunctionNameRegex: `^(guard|mapped)$`,
		Schemes:           []intspec.SecurityRequirement{{"bearerAuth": {}}},
	}, intspec.SecurityMapping{FunctionNameRegex: `^skipped$`, Skip: true},
		intspec.SecurityMapping{FunctionNameRegex: `^anyone$`, Public: true})
	g := NewGenerator(cfg)
	dir := filepath.Join("..", "testdata", "chi_with_report")
	out, err := g.GenerateFromDirectory(dir)
	if err != nil || out == nil || out.Paths == nil {
		t.Fatalf("GenerateFromDirectory: %v", err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	open := []string{"/logged", "/pub", "/second", "/fourth", "/skipped", "/public"}
	guarded := []string{"/direct", "/chain", "/covered", "/inside", "/used/plain", "/quiet/first", "/quiet/third", "/quiet/priv",
		"/var", "/decl", "/arg", "/rt/in", "/grp", "/m/in", "/reassign", "/two", "/returned",
		"/handed/iface", "/handed/spot", "/handed/asserted", "/copied"}
	for _, p := range slices.Concat(open, guarded) {
		if opFor(out.Paths[p], "GET") == nil {
			t.Errorf("GET %s: expected operation, missing", p)
		}
	}
	for _, p := range open {
		if op := opFor(out.Paths[p], "GET"); op != nil && hasSecurityScheme(op.Security, "bearerAuth") {
			t.Errorf("GET %s: it has no guard, got security %v", p, *op.Security)
		}
	}
	for _, p := range guarded {
		if op := opFor(out.Paths[p], "GET"); op == nil || !hasSecurityScheme(op.Security, "bearerAuth") {
			t.Errorf("GET %s: expected bearerAuth security, got %+v", p, op)
		}
	}

	if findings := g.engine.StrictFindings([]engine.StrictCategory{engine.StrictSecurity}); len(findings) != 0 {
		t.Errorf("expected no security finding, got %+v", findings)
	}
}
