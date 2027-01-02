// Copyright 2027 Ehab Terra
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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_MuxMatcherBeforePrefix pins the prefix of a gorilla/mux chain that
// starts with another matcher (issue #833): the routes of its subrouter were
// documented without it, and a handler on the prefix itself not at all.
func TestTestdata_MuxMatcherBeforePrefix(t *testing.T) {
	gen := NewGenerator(spec.DefaultMuxConfig())
	out, err := gen.GenerateFromDirectory(filepath.Join("..", "testdata", "mux_matcher_before_prefix"))
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	get := []string{"GET"}
	assertExactOperations(t, out, map[string][]string{
		"/v1/a": get, "/v2/b": get, "/v3/c": get, "/v4/d": get, "/v5/e": get, "/v6/f": get,
		"/v1/nested/n": get, "/p/q/g": get, "/arg/m": get,
		"/files/{wildcard}": get, "/host/{wildcard}": get, "/both/{wildcard}": get,
		"/one/two/{wildcard}": get, "/outer/exact": get, "/v1/sub/{wildcard}": {"GET", "PUT"},
		"/helper/{wildcard}": {"DELETE"}, "/other/{wildcard}": {"PUT"}, "/child/c": get,
		"/x/y/s": get, "/z/w/{wildcard}": get, // #1194: only the first prefix was read
		"/verb/a":                get, // #1222: and POST /a, which nothing serves
		"/typed/{id}/{wildcard}": get, "/unread/{id}/{wildcard}": get,
		"/last/{id}/{wildcard}": get, "/prefix/{id}/{wildcard}": {"POST"},
	})
	for path, want := range map[string]struct {
		typ    string
		warned bool
	}{
		"/typed/{id}/{wildcard}":  {"integer", false},
		"/last/{id}/{wildcard}":   {"integer", false},
		"/unread/{id}/{wildcard}": {"string", true},
	} {
		item, ok := out.Paths[path]
		if !ok || item.Get == nil {
			continue // reported above
		}
		i := slices.IndexFunc(item.Get.Parameters, func(p intspec.Parameter) bool { return p.Name == "id" && p.In == "path" })
		if i < 0 {
			t.Errorf("GET %s: no path parameter id", path)
			continue
		}
		p := item.Get.Parameters[i]
		_, warned := p.Extensions["x-warning"]
		if p.Schema == nil || p.Schema.Type != want.typ || warned != want.warned {
			t.Errorf("GET %s: id is %+v (warned %v), want %s (warned %v)", path, p.Schema, warned, want.typ, want.warned)
		}
		wild := slices.IndexFunc(item.Get.Parameters, func(p intspec.Parameter) bool { return p.Name == "wildcard" })
		if wild < 0 || item.Get.Parameters[wild].Schema == nil || item.Get.Parameters[wild].Schema.Type != "string" {
			t.Errorf("GET %s: the rest of the path is not a string parameter", path)
		}
	}
	if item := out.Paths["/prefix/{id}/{wildcard}"]; item.Post == nil ||
		!slices.ContainsFunc(item.Post.Parameters, func(p intspec.Parameter) bool {
			return p.Name == "id" && p.Schema != nil && p.Schema.Type == "integer"
		}) {
		t.Error("POST /prefix/{id}/{wildcard}: id is not an integer")
	}
	if left := gen.UnresolvedPaths(); len(left) > 0 {
		t.Errorf("reported: %v", left)
	}
}

// TestTestdata_MuxPrefixNames pins that the placeholder of a prefix that is not
// known does not take the name of a parameter the program declares: two in one path
// were both {base}.
func TestTestdata_MuxPrefixNames(t *testing.T) {
	gen := NewGenerator(spec.DefaultMuxConfig())
	out, err := gen.GenerateFromDirectory(filepath.Join("..", "testdata", "mux_prefix_names"))
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	get := []string{"GET"}
	assertExactOperations(t, out, map[string][]string{
		"/a/{base}/{base2}/{wildcard}": get,
		"/b/{base2}/{base}/{wildcard}": get,
		"/c/{base}/{base2}/{wildcard}": get,
		"/d/{base}/{base2}/{wildcard}": get,
	})
	if left := gen.UnresolvedPaths(); len(left) != 1 || left[0].Method != "PUT" {
		t.Errorf("reported %v, want the PUT below two unknown prefixes", left)
	}
}
