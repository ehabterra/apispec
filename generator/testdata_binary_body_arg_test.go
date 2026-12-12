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
	"sort"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

// A body argument that is a binary expression is documented by the type
// go/types gives the expression (issue #661):
//
//	http.Error(w, "bad path "+r.URL.Path, http.StatusBadRequest)
//
// documented its 400 with no content, while the literal `"nope"` beside it
// documented text/plain string. The sum is a string either way; a comparison
// or an arithmetic result is its own type, never a string because its
// operands were. And a `+` in a registration path still composes the path.
func TestTestdata_BinaryBodyArg(t *testing.T) {
	out := loadTestdata(t, "binary_body_arg", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	// bodyTypes returns the schema type of every media type documented on the
	// status, sorted; nil when the status has no content.
	bodyTypes := func(path, status string) map[string]string {
		t.Helper()
		item, ok := out.Paths[path]
		if !ok {
			t.Fatalf("%s missing; have %v", path, mapPathKeys(out.Paths))
		}
		op := opFor(item, "GET")
		if op == nil {
			t.Fatalf("%s: no GET operation", path)
		}
		resp, ok := op.Responses[status]
		if !ok {
			t.Fatalf("%s: no %s response; have %v", path, status, sortedStatusKeys(op))
		}
		got := map[string]string{}
		for ct, mt := range resp.Content {
			if mt.Schema != nil {
				got[ct] = mt.Schema.Type
			}
		}
		return got
	}
	wantText := func(path, status string) {
		t.Helper()
		got := bodyTypes(path, status)
		if len(got) == 0 {
			t.Errorf("%s %s documents no content — http.Error writes its message as text/plain", path, status)
			return
		}
		for ct, typ := range got {
			if ct != "text/plain; charset=utf-8" || typ != "string" {
				t.Errorf("%s %s = %s %q, want text/plain string", path, status, ct, typ)
			}
		}
	}

	wantText("/plain", "404")
	wantText("/built", "400")     // the issue's shape
	wantText("/nested", "409")    // a parenthesised sum inside a sum
	wantText("/wrapped", "410")   // the whole sum parenthesised
	wantText("/formatted", "422") // regression guard: a call's return type

	// A comparison is a bool and int arithmetic an int: the result's own type,
	// never the operands' string, and never an empty object.
	// A quoted literal is a string whatever it spells; only an unquoted one is
	// a number, and every Go spelling of an integer (hex, digit separators) is
	// an integer.
	for path, want := range map[string]string{
		"/compared": "boolean", "/wrapped-compared": "boolean", "/summed": "integer",
		"/quoted-number": "string", "/wrapped-quoted-number": "string", "/bare-number": "integer",
		"/hex-number": "integer", "/separated-number": "integer", "/separated-fraction": "number",
	} {
		got := bodyTypes(path, "200")
		if got["application/json"] != want {
			t.Errorf("%s 200 = %v, want application/json %s", path, got, want)
		}
	}

	// `"GET "+prefix+"/x"` and `"GET /api"+"/y"` still compose their paths.
	for _, path := range []string{"/api/x", "/api/y"} {
		wantText(path, "404")
	}
	var paths []string
	for p := range out.Paths {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	want := []string{
		"/api/x", "/api/y", "/bare-number", "/built", "/compared", "/formatted", "/hex-number",
		"/nested", "/plain", "/quoted-number", "/separated-fraction", "/separated-number", "/summed", "/wrapped", "/wrapped-compared", "/wrapped-quoted-number",
	}
	if len(paths) != len(want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Errorf("paths = %v, want %v", paths, want)
			break
		}
	}
}
