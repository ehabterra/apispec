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
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

func TestTestdata_AuthLiteralMiddleware(t *testing.T) {
	fixtures := []struct {
		name            string
		cfg             func() *spec.APISpecConfig
		guarded, open   []string
		byPackage       []string
		unmapped, quiet int
	}{
		{"auth_literal_mw_gin", spec.DefaultGinConfig,
			[]string{"/inline", "/inline-conv", "/inline-nested", "/variable", "/returned", "/returned-call", "/use/x", "/group/x", "/listed/x", "/method", "/guest/inline", "/guest/variable", "/guest/named"},
			[]string{"/inline-log", "/inline-header", "/inline-sibling", "/variable-log", "/use-log/x", "/inline-helper", "/recv-inline", "/recv-variable", "/recv-named"},
			[]string{"/variable-log", "/recv-variable", "/recv-named"}, 1, 5},
		{"auth_literal_mw_echo", spec.DefaultEchoConfig,
			[]string{"/inline", "/variable", "/returned", "/use/x", "/group/x"},
			[]string{"/inline-log", "/inline-sibling"}, nil, 0, 1},
		{"auth_literal_mw_chi", spec.DefaultChiConfig,
			[]string{"/inline", "/variable", "/returned", "/use/x", "/group/x"},
			[]string{"/inline-log", "/inline-sibling"}, nil, 0, 1},
		{"auth_literal_mw_fiber", spec.DefaultFiberConfig,
			[]string{"/inline", "/variable", "/returned", "/use/x", "/group/x"},
			[]string{"/inline-log", "/inline-sibling"}, nil, 0, 1},
		{"auth_literal_mw_mux", spec.DefaultMuxConfig,
			[]string{"/use/x", "/conv/x", "/variable/x", "/wrapped", "/returned/x"},
			[]string{"/use-log/x", "/open"}, nil, 0, 1},
		{"auth_literal_mw_http", spec.DefaultHTTPConfig,
			[]string{"/inline", "/variable", "/returned"},
			[]string{"/inline-log", "/variable-log", "/open"}, []string{"/inline-log", "/variable-log"}, 0, 0},
	}
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			generate := func(cfg *spec.APISpecConfig) (copiedRun, *Generator) {
				g := NewGenerator(cfg)
				out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", f.name))
				if err != nil || out == nil || out.Paths == nil {
					t.Fatalf("GenerateFromDirectory(%s): %v", f.name, err)
				}
				noDanglingRefs(t, out)
				noUnresolvedPlaceholders(t, out)
				return copiedRun{out: out}, g
			}
			check := func(run copiedRun, guarded []string) {
				for _, p := range slices.Concat(f.guarded, f.open) {
					want := ""
					if slices.Contains(guarded, p) {
						want = "bearerAuth"
					}
					if got := run.security(t, p); got != want {
						t.Errorf("%s: security %q, want %q", p, got, want)
					}
				}
			}
			byPosition := func(what string, refs []intspec.MiddlewareRef, want int) {
				got := 0
				for _, r := range refs {
					if strings.HasPrefix(r.FunctionName, "FuncLit:main.go:") {
						got++
					}
				}
				if got != want {
					t.Errorf("literals %s by position: %d, want %d; have %v", what, got, want, refs)
				}
			}

			run, g := generate(f.cfg())
			check(run, f.guarded)
			byPosition("reported as auth", g.engine.GetUnresolvedSecurity(), f.unmapped)
			byPosition("listed as unclassified", g.engine.GetUnclassifiedMiddleware(), f.quiet)

			cfg := f.cfg()
			cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
				PkgRegex: `^` + strings.ReplaceAll(f.name, "_", "-") + `$`,
				Schemes:  []spec.SecurityRequirement{{"bearerAuth": {}}},
			})
			run, _ = generate(cfg)
			check(run, slices.Concat(f.guarded, f.byPackage))
		})
	}
}

func TestTestdata_AuthLiteralMiddlewareReceiverMapping(t *testing.T) {
	cfg := spec.DefaultGinConfig()
	cfg.SecurityMappings = append(cfg.SecurityMappings,
		spec.SecurityMapping{RecvTypeRegex: `Auth$`, Schemes: []spec.SecurityRequirement{{"bearerAuth": {}}}},
		spec.SecurityMapping{RecvTypeRegex: `Guest$`, Public: true})
	out, err := NewGenerator(cfg).GenerateFromDirectory(filepath.Join("..", "testdata", "auth_literal_mw_gin"))
	if err != nil || out == nil || out.Paths == nil {
		t.Fatalf("GenerateFromDirectory: %v", err)
	}
	run := copiedRun{out: out}
	for path, want := range map[string]string{
		"/recv-inline": "bearerAuth", "/recv-variable": "bearerAuth", "/recv-named": "bearerAuth",
		"/guest/inline": "public", "/guest/variable": "public", "/guest/named": "public",
	} {
		if got := run.security(t, path); got != want {
			t.Errorf("%s: security %q, want %q", path, got, want)
		}
	}
}
