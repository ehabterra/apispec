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
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// chiOnly lists what the model gives and the chi router of the fixture, run once,
// does not: a branch that run did not take, or a route of a net/http mux in front.
var chiOnly = map[string][]string{
	"branch_func_var_chi": {
		"GET /checked/B", "GET /fwd/fwd-b", "GET /overwritten/C", "GET /private", "GET /rb/other",
		"GET /sub/sub-b", "GET /var/B", "POST /args/item/b", "POST /verb",
	},
	"head_response_body":    {"GET /bin/{}", "HEAD /bin/{}", "HEAD /only"},
	"mixed_chi_nethttp":     {"ANY /ops/status", "GET /ops/version"},
	"multi_value_return":    {"GET /bb", "GET /mx", "GET /nb", "GET /pa", "GET /tb", "GET /tbx"},
	"package_var_group_chi": {"GET /secret"},
	"returned_group_chi":    {"GET /notmounted"},
	// Routers the callers passed and nothing mounts (#877).
	"mount_param_shadow_chi": {"GET /f", "GET /fields", "GET /m", "GET /n", "GET /y"},
	"router_wiring_chi": {
		"GET /branch/second", "GET /switch/second", "GET /as-handler/x", "GET /as-mux/{}", "GET /as-mux/x",
	},
	// A wrapper around the mounted router: chi lists it as one handler.
	"chi_mount_through_middleware": {"GET /api/users", "GET /ls/items"},
	"placed_guard_chi":             {"GET /gated/status"},
	// The program stops before it registers these.
	"router_security_receiver": {"GET /x/adm", "GET /x/pub"},
	// On a router that is made and never served.
	"chi_with_variable_cycles": {"GET /a_twice"},
}

// chiUnseen lists what chi gives and the model does not, for the same wrapper.
var chiUnseen = map[string][]string{
	"chi_mount_through_middleware": {"ANY /api/{}", "ANY /ls/{}"},
	"placed_guard_chi":             {"ANY /gated/{}"},
}

// closure is what the compiler puts behind the name of a function literal.
var closure = regexp.MustCompile(`(\.func\d+|\.\d+|-fm|-range\d+|\[\.\.\.\])+$`)

// chiPath drops the names and patterns of parameters.
func chiPath(p string) string {
	var out strings.Builder
	for i, s := range parts(p) {
		if i > 0 {
			out.WriteByte('/')
		}
		for depth := 0; s != ""; s = s[1:] {
			switch {
			case s[0] == '{':
				if depth++; depth == 1 {
					out.WriteString("{}")
				}
			case s[0] == '}':
				depth--
			case depth == 0 && s[0] == '*':
				out.WriteString("{}")
				s = "*"
			case depth == 0:
				out.WriteByte(s[0])
			}
		}
	}
	return out.String()
}

// TestChiServedRoutes holds the model to what the chi fixtures serve when they
// run (scripts/chi-runtime-routes.py): every route, nothing else, and behind the
// middleware that is really in front of it.
func TestChiServedRoutes(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "chi_runtime_routes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	served := map[string]map[string][][]string{}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || f[0] == "#" || len(f) > 4 {
			continue
		}
		if served[f[0]] == nil {
			served[f[0]] = map[string][][]string{}
		}
		mw := []string{}
		if len(f) == 4 {
			for _, m := range strings.Split(f[3], ",") {
				m = closure.ReplaceAllString(m, "")
				m = m[strings.LastIndexByte(m, '/')+1:]
				mw = append(mw, m[strings.LastIndexByte(m, '.')+1:])
			}
		}
		key := f[1] + " " + chiPath(f[2])
		served[f[0]][key] = append(served[f[0]][key], mw)
	}
	if len(served) < 80 {
		t.Fatalf("only %d fixtures in the list", len(served))
	}
	for name, routes := range served {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			model := map[string][][]string{}
			var unsure []*regexp.Regexp
			for _, r := range fixture(t, name).Routes {
				if r.Framework != "chi" && r.Framework != "net/http" {
					continue
				}
				verbs := r.Verbs
				if len(verbs) == 0 {
					verbs = []string{"ANY"}
				}
				for _, v := range verbs {
					if r.Unknown != "" {
						at := regexp.QuoteMeta(strings.TrimSuffix(r.Path, "/*"))
						at = regexp.MustCompile(`/\\\{[^/]*?\\\}`).ReplaceAllString(at, "(/.*)?") // it can be empty
						at = regexp.MustCompile(`\\\{[^/]*?\\\}`).ReplaceAllString(at, ".*")
						unsure = append(unsure, regexp.MustCompile("^"+v+" "+at+"(/.*)?$"))
						continue
					}
					key := v + " " + chiPath(strings.ReplaceAll(r.Path, "{$}", ""))
					model[key] = append(model[key], r.Middleware...)
				}
			}
			for key, real := range routes {
				lists, ok := model[key]
				if !ok {
					if !slices.Contains(chiUnseen[name], key) && !slices.ContainsFunc(unsure, func(re *regexp.Regexp) bool { return re.MatchString(key) }) {
						t.Errorf("%s is served, but the model has no such route and does not say so", key)
					}
					continue
				}
				for _, mw := range real {
					if !slices.ContainsFunc(lists, func(l []string) bool { return stands(l, mw) }) {
						t.Errorf("%s has the middleware %v, the model says %v", key, mw, lists)
					}
				}
			}
			for key := range model {
				if _, ok := routes[key]; !ok && !slices.Contains(chiOnly[name], key) {
					t.Errorf("the model has %s, which is not served", key)
				}
			}
		})
	}
}

// stands reports whether a list of the model stands for the middleware of a run,
// both outermost first. The model names one middleware once, names both sides of a
// branch (A|B), and also sees a function that is wrapped around the handler.
func stands(model, real []string) bool {
	for _, m := range real {
		if !slices.ContainsFunc(model, func(s string) bool {
			return slices.ContainsFunc(strings.Split(s, "|"), func(one string) bool {
				return one[strings.LastIndexByte(one, '.')+1:] == m
			})
		}) {
			return false
		}
	}
	extra := len(model) - len(real)
	return extra <= 1
}
