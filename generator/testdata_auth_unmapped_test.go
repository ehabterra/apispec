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

	"github.com/ehabterra/apispec/internal/engine"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_AuthUnmappedReported guards #1202: auth middleware with no
// securityMappings entry has to be reported, and --strict has to fail on it, on
// every framework. gin, fiber and echo reported almost nothing because the
// credential patterns name the receiver in full (`gin\.\*?Context`) and the
// classifier was handed the bare `*Context`.
//
// chi and gorilla/mux are the controls: their forms were already reported, and
// must stay so. The middleware that is not auth (a logger, a request id, CORS,
// a rate limiter's 429, a role check's 403, a plain header or query read, and a
// project type that shares a name with the framework's own) must stay quiet.
func TestTestdata_AuthUnmappedReported(t *testing.T) {
	// The fixtures use the same names for the same forms, so the framework
	// decides only which of them exist.
	common := []string{"cookieAuth", "headerAuth", "jsonAuth", "queryAuth", "statusAuth"}
	// requireKey answers 401 without its key, and so do echo's groupAuth and
	// routeAuth: those document themselves and are not reported (issue #373).
	// The Authorization header of the others has no scheme in the code, so what
	// a client has to write there is not known.
	ginLike := slices.Concat(common, []string{"groupAuth", "routeAuth"})
	// The wrapper types (own Get, own FormValue, an interface) take the
	// credential name as a parameter, so they are reported by their receiver
	// alone. That is also why sameName is reported on chi and mux, which is a
	// false report: the net/http patterns accept the bare type name, and an
	// unrelated type called Header or Request cannot be told apart by name
	// (golden rule 7). Tightening the patterns would silence the wrapper types
	// above, which are real credential reads, so the false report stays and is
	// pinned here. It is quiet on gin, fiber and echo.
	std := slices.Concat(common, []string{"basicAuth", "OwnHeaderAuth", "OwnRequestAuth", "IfaceHeaderAuth", "sameName"})
	quiet := []string{"cors", "logger", "rateLimit", "requestID", "roleCheck", "sameName", "traceHeader"}

	// Every route is a GET; the set is asserted whole, so a dropped route fails.
	ginRoutes := []string{"/use/x", "/cookie/x", "/query/x", "/status/x", "/json/x", "/factory/x", "/group/x", "/route", "/mapped/x", "/quiet/x"}
	stdRoutes := []string{"/use/x", "/cookie/x", "/query/x", "/basic/x", "/status/x", "/json/x", "/wrapped/x", "/mapped/x", "/quiet/x"}

	fixtures := []struct {
		name   string
		cfg    func() *spec.APISpecConfig
		want   []string
		routes []string
	}{
		{"auth_unmapped_gin", spec.DefaultGinConfig, slices.Concat(ginLike, []string{"rawHeaderAuth"}), slices.Concat(ginRoutes, []string{"/raw/x"})},
		{"auth_unmapped_fiber", spec.DefaultFiberConfig, ginLike, ginRoutes},
		{"auth_unmapped_fiber3", spec.DefaultFiberConfig, ginLike, ginRoutes},
		{"auth_unmapped_echo", spec.DefaultEchoConfig, common, ginRoutes},
		{"auth_unmapped_echo5", spec.DefaultEchoConfig, common, ginRoutes},
		{"auth_unmapped_chi", spec.DefaultChiConfig, std, slices.Concat(stdRoutes, []string{"/route"})},
		{"auth_unmapped_mux", spec.DefaultMuxConfig, std, stdRoutes},
	}
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			want := slices.Clone(f.want)
			slices.Sort(want)

			generate := func(mapped string) (*Generator, *spec.OpenAPISpec) {
				cfg := f.cfg()
				// mappedAuth is the control for "already mapped": it is never
				// reported, and its routes carry the scheme.
				cfg.SecurityMappings = append(cfg.SecurityMappings, spec.SecurityMapping{
					FunctionNameRegex: `^(mappedAuth` + mapped + `)$`,
					Schemes:           []spec.SecurityRequirement{{"bearerAuth": {}}},
				})
				g := NewGenerator(cfg)
				out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", f.name))
				if err != nil || out == nil || out.Paths == nil {
					t.Fatalf("GenerateFromDirectory(%s): %v", f.name, err)
				}
				noDanglingRefs(t, out)
				noUnresolvedPlaceholders(t, out)
				return g, out
			}

			g, out := generate("")
			var got []string
			for _, r := range g.engine.GetUnresolvedSecurity() {
				got = append(got, r.FunctionName)
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("reported as auth without a mapping:\n got %v\nwant %v", got, want)
			}
			for _, q := range quiet {
				if q == "sameName" && slices.Contains(std, q) && slices.Equal(f.want, std) {
					continue // known false report, see std above
				}
				if slices.Contains(got, q) {
					t.Errorf("%s is not authentication and must not be reported", q)
				}
			}

			findings := g.engine.StrictFindings([]engine.StrictCategory{engine.StrictSecurity})
			if len(findings) != 1 {
				t.Fatalf("--strict findings: %d, want 1: %v", len(findings), findings)
			}
			for _, name := range want {
				if !strings.Contains(findings[0].Detail, "."+name) {
					t.Errorf("--strict does not name %s: %s", name, findings[0].Detail)
				}
			}

			var routes, others []string
			for path, item := range out.Paths {
				if opFor(item, "GET") != nil {
					routes = append(routes, path)
				}
				for _, m := range []string{"POST", "PUT", "DELETE", "PATCH"} {
					if opFor(item, m) != nil {
						others = append(others, m+" "+path)
					}
				}
			}
			slices.Sort(routes)
			if want := slices.Sorted(slices.Values(f.routes)); !slices.Equal(routes, want) || len(others) != 0 {
				t.Errorf("routes:\n got GET %v and %v\nwant GET %v", routes, others, want)
			}

			// Reporting changes the exit code and the warning, never the
			// document: the mapped routes carry the scheme, the rest stay open.
			run := copiedRun{out: out}
			if ginForms := !slices.Equal(f.want, std); ginForms && run.security(t, "/factory/x") != "apiKeyAuth" {
				t.Errorf("/factory/x security %q, want requireKey's own", run.security(t, "/factory/x"))
			}
			if got := run.security(t, "/mapped/x"); got != "bearerAuth" {
				t.Errorf("/mapped/x security %q, want bearerAuth", got)
			}
			if got := run.security(t, "/quiet/x"); got != "" {
				t.Errorf("/quiet/x security %q, want none", got)
			}

			// Mapping every reported name leaves nothing for --strict to fail on.
			g, _ = generate("|" + strings.Join(want, "|"))
			if left := g.engine.StrictFindings([]engine.StrictCategory{engine.StrictSecurity}); len(left) != 0 {
				t.Errorf("--strict still fails with every name mapped: %v", left)
			}
			if rest := g.engine.GetUnresolvedSecurity(); len(rest) != 0 {
				t.Errorf("still reported with every name mapped: %v", rest)
			}
		})
	}
}
