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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_GroupPrefixMethodCall locks in issue #686: a group prefix built
// by a method that hands back its argument, optionally behind a configured
// deployment base path —
//
//	APIv1 = r.Group(conf.BaseUri(api.ApiUri))
//
// — documents its routes under the argument. Every route under such a group
// used to sit at `/{path}/…`, a placeholder standing in for the whole prefix.
//
// The positive shapes cover the call across packages (method in config, const
// in api), the same call assigned to a variable first, a same-package method,
// the call written straight into a registration, as one operand of a
// concatenation, passed to a helper that groups on its parameter, and behind a
// package-level group registered on from another package. The argument is read
// where the call is made, so a variable written again before the group is
// registered does not change the prefix.
//
// The negative shapes must stay placeholders, each named after the method that
// builds the prefix (issue #692): a method returning two different
// literals, one returning a runtime value unrelated to its argument, one that
// always prepends a runtime value, and one that prepends a constant in one
// branch, bare or parenthesized. So must a method whose parameter's address
// escapes, to a function or to a pointer method, since a write through it
// changes what is returned, and one that converts an integer argument to its
// code point's character. Each would document a path the server may not serve.
func TestTestdata_GroupPrefixMethodCall(t *testing.T) {
	out := loadTestdata(t, "group_prefix_method_call", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	assertPlaceholderParams(t, out)

	want := map[string]string{
		"/api/v1/l":            "GET", // cross-package method, const from a third package
		"/static/s":            "GET", // the same call assigned to a variable first
		"/local/x":             "GET", // same-package method, literal argument
		"/direct":              "GET", // the call is the registration's whole path
		"/api/v1/cat":          "GET", // the call is one operand of a concatenation
		"/helper/h":            "GET", // the call is passed to a helper that groups on it
		"/api/v2/albums/{uid}": "GET", // package-level group, registered on elsewhere
		"/old/o":               "GET", // the argument as it was when the call was made
		"/{Pick}/p":            "GET", // negative: two different literals
		"/{Prefix}/f":          "GET", // negative: a runtime value unrelated to the argument
		"/{OnlyDyn}/d":         "GET", // negative: no branch returns the bare argument
		"/{Fixed}/c":           "GET", // negative: a constant prefix in one branch
		"/{Paren}/q":           "GET", // negative: the same, in parentheses
		"/{Escaped}/e":         "GET", // negative: the parameter's address escapes
		"/{Method}/m":          "GET", // negative: a pointer method takes its address
		"/{Rune}/r":            "GET", // negative: string(rune(47)) is "/", not "47"
		"/{Shadow}/sh":         "GET", // negative: a local shadows the parameter
		"/{Ranged}/rg":         "GET", // negative: a range variable shadows the parameter
	}
	for path, method := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if opFor(item, method) == nil {
			t.Errorf("%s %s: operation missing", method, path)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("got %d paths, want %d: %v", len(out.Paths), len(want), mapPathKeys(out.Paths))
	}

	// None of the negatives may adopt a literal from the callee's body or the
	// call's argument: that is the guess the rule exists to refuse.
	for path := range out.Paths {
		for _, guess := range []string{"/a/", "/b/", "/ignored", "/only", "/fixed", "/v0", "/paren", "/new", "/escaped", "/normalized", "/method", "/cleaned", "/47", "/shadow", "/ranged"} {
			if strings.HasPrefix(path, guess) {
				t.Errorf("path %q adopted %q from a callee whose result is ambiguous", path, guess)
			}
		}
	}
}

// TestTestdata_GroupPrefixMethodCallChi is the same rule on chi's two prefix
// shapes, Route and Mount (golden rule #5): the resolution lives in the path
// ladder, not in any one framework's group matcher.
func TestTestdata_GroupPrefixMethodCallChi(t *testing.T) {
	out := loadTestdata(t, "group_prefix_method_call_chi", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	assertPlaceholderParams(t, out)

	want := map[string]string{
		"/api/v1/l": "GET", // Route prefix from a cross-package method and const
		"/sub/m":    "GET", // Mount prefix from the call assigned to a variable
		"/{Pick}/p": "GET", // negative: two different literals
	}
	for path, method := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if opFor(item, method) == nil {
			t.Errorf("%s %s: operation missing", method, path)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("got %d paths, want %d: %v", len(out.Paths), len(want), mapPathKeys(out.Paths))
	}
}
