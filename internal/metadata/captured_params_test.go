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

package metadata

import (
	"slices"
	"testing"
)

// TestCapturedParams checks which parameters a call inside a function literal
// is recorded as reading from the function around it (#1086): the helper's
// own, not the literal's, and not a local the literal declares.
func TestCapturedParams(t *testing.T) {
	meta := metadataFor(t, `package p

func use(a, b string) {}

func each(f func(sub string)) { f("") }

func helper(prefix, sub string) {
	each(func(sub string) {
		local := "x"
		use(prefix, sub)
		use(local, "y")
	})
}

func main() { helper("/a", "b") }
`)
	var got [][]string
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		if meta.StringPool.GetString(edge.Callee.Name) == "use" {
			got = append(got, edge.CapturedParams)
		}
	}
	want := [][]string{{"prefix"}, nil}
	if len(got) != 2 || !slices.Equal(got[0], want[0]) || len(got[1]) != 0 {
		t.Errorf("captured params of the two use calls = %v; want %v (sub is the literal's own, local is declared in it)", got, want)
	}
}

// TestCapturedParamsShadowedByOuterLiteral: a name declared by a literal
// between the call and the helper is not the helper's parameter, however many
// literal levels there are (#1086 review).
func TestCapturedParamsShadowedByOuterLiteral(t *testing.T) {
	meta := metadataFor(t, `package p

func use(a ...any) {}

func each(f func(prefix string)) { f("") }

func helper(prefix string, keep int) {
	each(func(prefix string) {
		each(func(string) {
			use(prefix, keep)
		})
	})
}

func main() { helper("/a", 1) }
`)
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		if meta.StringPool.GetString(edge.Callee.Name) == "use" {
			if want := []string{"keep"}; !slices.Equal(edge.CapturedParams, want) {
				t.Errorf("captured params = %v; want %v (prefix belongs to the outer literal)", edge.CapturedParams, want)
			}
			return
		}
	}
	t.Fatal("no use call found")
}

// TestShadowedParamsAreProvedAtTheCall: only a name the call itself reads, that
// is another variable than the helper's parameter of that name, is listed. A
// parameter read only where the value is computed (`path := "/loc"+p` outside
// the literal) stays the helper's even beside a literal parameter called p.
func TestShadowedParamsAreProvedAtTheCall(t *testing.T) {
	meta := metadataFor(t, `package p

func use(a ...string) {}

func each(f func(p string)) { f("") }

func helper(prefix, p string) {
	path := "/loc" + p
	each(func(p string) {
		use(path, prefix)
		use(p, prefix)
		local := "x"
		use(local)
		prefix := "y"
		use(prefix)
	})
}

func main() { helper("/a", "b") }
`)
	var got [][]string
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		if meta.StringPool.GetString(edge.Callee.Name) == "use" {
			got = append(got, edge.ShadowedParams)
		}
	}
	want := [][]string{nil, {"p"}, nil, {"prefix"}}
	if len(got) != len(want) {
		t.Fatalf("got %d use calls: %v", len(got), got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("use call %d: shadowed %v, want %v", i, got[i], want[i])
		}
	}
}
