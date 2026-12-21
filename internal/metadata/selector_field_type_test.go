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

// A field selector's type is go/types' type of the selector expression,
// package-qualified and instantiated — not the field's type with its own
// package trimmed. A bare `Article` keyed a second component next to the one a
// composite literal names `p.Article` (issue #906); `T` hid a generic field's
// type argument.
func TestSelectorFieldTypeIsQualified(t *testing.T) {
	meta := metadataFor(t, `package p

import (
	"encoding/json"
	"time"
)

type Article struct{ ID int }
type inner struct{ Body Article }
type wrap[T any] struct{ Val T }

type cached struct {
	Body  Article
	Ptr   *Article
	List  []Article
	Inner inner
	Stamp time.Time
	Names []string
	Bag   map[string]any
	Raw   json.RawMessage
}

type svc struct{}

func (svc) Serve() {}

func use(v ...any) {}

// A field read inside a generic function has no type argument to take: it
// stays the type parameter.
func generic[T any](x wrap[T]) { use(x.Val) }

func main() {
	var c cached
	var w wrap[Article]
	var s svc
	use(c.Body, c.Ptr, c.List, c.Inner, c.Stamp, c.Names, c.Bag, c.Raw, w.Val, s.Serve)
}
`)
	want := map[string]string{
		"Body":  "p.Article",
		"Ptr":   "*p.Article",
		"List":  "[]p.Article",
		"Inner": "p.inner",
		"Stamp": "time.Time",
		"Names": "[]string",
		"Bag":   "map[string]any",
		"Raw":   "encoding/json.RawMessage",
		"Val":   "p.Article",
	}
	got := map[string]string{}
	var genericVal string
	var serve *CallArgument
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if meta.StringPool.GetString(e.Callee.Name) != "use" {
			continue
		}
		if meta.StringPool.GetString(e.Caller.Name) == "generic" {
			for _, a := range e.Args {
				if a.GetKind() == KindSelector {
					genericVal = a.GetType()
				}
			}
			continue
		}
		for _, a := range e.Args {
			if a.GetKind() != KindSelector {
				continue
			}
			name := a.Sel.GetName()
			got[name] = a.GetType()
			if name == "Serve" {
				serve = a
			}
		}
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("c.%s: type %q, want %q", name, got[name], w)
		}
	}
	if genericVal != "T" {
		t.Errorf("x.Val in a generic function: type %q, want T", genericVal)
	}
	// A method value keeps its receiver, named as before.
	if serve == nil || serve.ReceiverType == nil || serve.ReceiverType.GetName() != "svc" {
		t.Errorf("s.Serve: receiver not recorded as svc: %+v", serve)
	}
}
