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

import "testing"

// A call's resolved type is the type of the call expression, package-qualified
// and instantiated — not the result as written in the callee's signature.
// `*listResponse` with no package keyed a second component next to the one a
// composite literal names `p.listResponse` (issue #908); `T` hid a generic
// method's instantiated result.
func TestCallResultTypeIsQualified(t *testing.T) {
	meta := metadataFor(t, `package p

import "time"

type listResponse struct{ A int }
type box[T any] struct{ V T }

func newList() *listResponse       { return &listResponse{} }
func (box[T]) newResp() listResponse { return listResponse{} }
func names() []string              { return nil }
func bag() map[string]any          { return nil }
func now() time.Time               { return time.Now() }
func fail() error                  { return nil }
func newBox[T any](v T) box[T]     { return box[T]{V: v} }
func (b box[T]) get() T            { return b.V }
func items() []listResponse        { return nil }
func pair() (*listResponse, error) { return nil, nil }

func use(v ...any) {}

func main() {
	var b box[int]
	use(newList())
	use(b.newResp())
	use(names())
	use(bag())
	use(now())
	use(fail())
	use(newBox(1))
	use(b.get())
	use(items())
	use(pair())
}
`)
	want := map[string]string{
		"newList": "*p.listResponse",
		"newResp": "p.listResponse",
		"names":   "[]string",
		"bag":     "map[string]any",
		"now":     "time.Time",
		"fail":    "error",
		"newBox":  "p.box[int]",
		"get":     "int",
		"items":   "[]p.listResponse",
		// A tuple has no single static type, so the signature's first result
		// still answers, as written.
		"pair": "*listResponse",
	}
	got := map[string]string{}
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if meta.StringPool.GetString(e.Callee.Name) != "use" {
			continue
		}
		for _, a := range e.Args {
			if a.GetKind() != KindCall {
				continue
			}
			got[calleeName(a)] = a.GetResolvedType()
			if a.Fun.GetResolvedType() != a.GetResolvedType() {
				t.Errorf("%s: Fun resolved %q, call resolved %q", calleeName(a), a.Fun.GetResolvedType(), a.GetResolvedType())
			}
		}
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s(): resolved type %q, want %q", name, got[name], w)
		}
	}
}

func calleeName(a *CallArgument) string {
	if a.Fun.GetKind() == KindSelector {
		return a.Fun.Sel.GetName()
	}
	return a.Fun.GetName()
}
