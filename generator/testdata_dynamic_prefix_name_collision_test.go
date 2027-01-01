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
	"regexp"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

var templateNameRe = regexp.MustCompile(`\{([^}]+)\}`)

// TestTestdata_DynamicPrefixNameCollision pins issue #687: an unresolvable
// group prefix is a synthesized {path}, which used to repeat when the route
// declared its own `path` param, giving a template with a duplicate name and
// one parameter for two segments. The synthesized name yields; the route's own
// never changes, because handlers read it by that name.
func TestTestdata_DynamicPrefixNameCollision(t *testing.T) {
	out := loadTestdata(t, "dynamic_prefix_name_collision", spec.DefaultGinConfig())
	noDanglingRefs(t, out)

	want := map[string]bool{
		"/{path2}/a/folders/import/{path}":     true,
		"/{path2}/b/items/{path}":              true,
		"/{path}/c/{path2}/inner/leaf":         true, // nested unresolved groups: one segment each (#690)
		"/{path}/g/{path2}/g2/{path3}/g3/deep": true, // three deep
		"/v1/v1/twice":                         true, // a literal segment repeated by a nested group (#690)
		"/api/v1/v1/tail":                      true, // inner group repeating the outer prefix's last segment
		"/e/{path}/{path2}/x":                  true, // real prefix :path, synthesized route path
		"/{path2}/f/{path}/y":                  true, // synthesized outer group, real inner :path
		"/{path}/d/things/{id}":                true, // control: no clash, unchanged
	}
	if len(out.Paths) != len(want) {
		t.Errorf("paths = %v, want %d", mapPathKeys(out.Paths), len(want))
	}
	for p := range want {
		if !hasPath(out, p) {
			t.Errorf("missing %s; have %v", p, mapPathKeys(out.Paths))
		}
	}

	assertPlaceholderParams(t, out)

	// The route's own params keep their name and stay inline.
	for _, p := range []string{"/{path2}/a/folders/import/{path}", "/{path2}/b/items/{path}"} {
		op := out.Paths[p].Get
		if op == nil || !hasPathParam(op.Parameters, "path") {
			t.Errorf("%s: the route's own path param must stay inline and named path", p)
		}
	}
}

// assertPlaceholderParams checks that no path template repeats a placeholder
// and that every placeholder has exactly one path parameter, a synthesized one
// ($ref'd) keeping its x-warning.
func assertPlaceholderParams(t *testing.T, out *spec.OpenAPISpec) {
	t.Helper()
	for path, item := range out.Paths {
		seen := map[string]bool{}
		for _, m := range templateNameRe.FindAllStringSubmatch(path, -1) {
			if seen[m[1]] {
				t.Errorf("%s repeats placeholder %q", path, m[1])
			}
			seen[m[1]] = true
		}
		op := firstOperation(&item)
		if op == nil {
			t.Errorf("%s has no operation", path)
			continue
		}
		count := map[string]int{}
		for _, p := range op.Parameters {
			if p.In == "path" {
				count[p.Name]++
			}
			if p.Ref != "" {
				key := strings.TrimPrefix(p.Ref, "#/components/parameters/")
				comp := out.Components.Parameters[key]
				if comp == nil {
					t.Errorf("%s: dangling parameter ref %s", path, p.Ref)
					continue
				}
				count[comp.Name]++
				if _, ok := comp.Extensions["x-warning"]; !ok {
					t.Errorf("%s: synthesized %s lost its x-warning", path, key)
				}
			}
		}
		for name := range seen {
			if count[name] != 1 {
				t.Errorf("%s: placeholder %q has %d path parameters, want 1", path, name, count[name])
			}
		}
	}
}
