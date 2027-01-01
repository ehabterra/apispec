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
	"testing"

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
		"/verb/a": get, // #1222: and POST /a, which nothing serves
	})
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
