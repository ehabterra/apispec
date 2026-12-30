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

package spec

import (
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// TestIssue882FieldHeldSpreadTail pins the spread tail for issue #882: a struct
// field prepended before the caller's variadic chain leaves no endpoint when
// the caller passes no handlers, and create when it does.
func TestIssue882FieldHeldSpreadTail(t *testing.T) {
	const src = `package main

type H func()

type router struct {
	ms []H
}

func (r *router) fieldHeld(p string, ms ...H) {
	hs := append(r.ms, ms...)
	regPOST(p, hs...)
}

func regPOST(p string, hs ...H) {}

func create() {}
func auth() H { return nil }

func main() {
	r := &router{ms: []H{auth()}}
	r.fieldHeld("/held/alone")
	r.fieldHeld("/held/create", create)
}
`
	meta := typedMeta(t, src)
	cp := NewContextProvider(meta)
	pool := meta.StringPool

	var invs []*metadata.CallGraphEdge
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if pool.GetString(e.Caller.Name) == "main" && pool.GetString(e.Callee.Name) == "fieldHeld" {
			invs = append(invs, e)
		}
	}
	if len(invs) != 2 {
		t.Fatalf("found %d fieldHeld invocations, want 2", len(invs))
	}

	var post *metadata.CallGraphEdge
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if pool.GetString(e.Caller.Name) == "fieldHeld" && pool.GetString(e.Callee.Name) == "regPOST" {
			post = e
		}
	}
	if post == nil {
		t.Fatal("no regPOST in fieldHeld")
	}

	for i, inv := range invs {
		elem, outer := lastSpreadElement(cp, post, inv, chainView{})
		got := ""
		if elem != nil {
			got = elem.GetName()
		}
		switch i {
		case 0:
			if got != "" || outer {
				t.Errorf("alone: last=%q outer=%v, want none", got, outer)
			}
		case 1:
			if got != "create" || !outer {
				t.Errorf("with create: last=%q outer=%v, want create outer=true", got, outer)
			}
		}
	}
}
