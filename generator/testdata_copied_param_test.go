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
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// documented renders what each path's GET documents: its parameter names,
// then its statuses.
func documented(out *spec.OpenAPISpec) map[string]string {
	got := map[string]string{}
	for path, item := range out.Paths {
		op := opFor(item, "GET")
		if op == nil {
			continue
		}
		var params []string
		for _, p := range op.Parameters {
			params = append(params, p.Name)
		}
		slices.Sort(params)
		got[path] = strings.Join(params, ",") + " " + strings.Join(slices.Sorted(maps.Keys(op.Responses)), ",")
	}
	return got
}

// A variable that stores the function's own parameter holds one value the call
// passed. It used to stand for everything the call was given, the router
// included, so a route with `mw := p` documented the header and the 401 of the
// middleware on the router's other routes, and `parent.Mount("/copy", c)`
// mounted the parent's own routes under /copy (#1060).
func TestTestdata_CopiedParameter(t *testing.T) {
	const open = " 200"
	for _, tc := range []struct {
		name string
		cfg  *spec.APISpecConfig
		want map[string]string
	}{
		{"copied_param_mw_gin", spec.DefaultGinConfig(), map[string]string{
			"/param-copy":            open,
			"/param-direct":          open,
			"/param-copy-twice":      open,
			"/param-copy-var":        open,
			"/param-copy-reassigned": open,
			"/method-copy":           open,
			"/closure-copy":          open,
			"/captured-copy":         open,
			"/group/copy":            open,
			"/field-store":           open,
			"/forwarded-copy":        open,
			// Two calls pass different middleware: neither is documented (#1044).
			"/site-a": open,
			"/site-b": open,
			// The one middleware that is passed is documented.
			"/param-copy-auth": "Authorization 200,401",
			"/same-a":          "Authorization 200,401",
			"/same-b":          "Authorization 200,401",
			"/bearer":          "Authorization 200,401",
			"/tenant":          "X-Tenant 200,403",
		}},
		{"copied_param_mount_chi", spec.DefaultChiConfig(), map[string]string{
			"/copy/a":   " 204",
			"/direct/b": " 204",
			"/top":      " 204",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := loadTestdata(t, tc.name, tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			got := documented(out)
			for _, path := range slices.Sorted(maps.Keys(tc.want)) {
				if doc, ok := got[path]; !ok {
					t.Errorf("%s is missing", path)
				} else if doc != tc.want[path] {
					t.Errorf("%s documents %q, want %q", path, doc, tc.want[path])
				}
			}
			for _, path := range slices.Sorted(maps.Keys(got)) {
				if _, ok := tc.want[path]; !ok {
					t.Errorf("%s is documented but not registered", path)
				}
			}
		})
	}
}
