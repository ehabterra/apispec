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
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// TestReturnedValueSelectsTheSlot pins the caller's slot in the producer's
// returns (issue #717): `v1, v2 := Build()` scopes v2's mount to the local
// Build returns second, and reading the first scoped it against v1's routers.
// A slot holding a call is owned by that one call; a slot holding neither
// (a naked return, calls that differ per return) names nothing.
func TestReturnedValueSelectsTheSlot(t *testing.T) {
	meta := typedMeta(t, `package main

type Rs struct{ Public, Admin any }

func Build() (*Rs, *Rs) {
	v1 := &Rs{}
	v2 := &Rs{}
	return v1, v2
}

func Late(fail bool) (error, *Rs) {
	rs := &Rs{}
	if fail {
		return nil, nil
	}
	return nil, rs
}

func Field() (*Rs, any) {
	rs := &Rs{}
	return rs, rs.Public
}

func Single() *Rs { return &Rs{} }

func mk() *Rs { return &Rs{} }

func Calls() (*Rs, *Rs) { return mk(), mk() }

func Guarded(fail bool) (*Rs, error) {
	if fail {
		return nil, nil
	}
	return mk(), nil
}

func Differ(a bool) (*Rs, error) {
	if a {
		return mk(), nil
	}
	return mk(), nil
}

func Naked() (a, b *Rs) {
	a, b = mk(), mk()
	return
}
`)
	e := &Extractor{tree: NewLazyTree(meta, metadata.TrackerLimits{
		MaxNodesPerTree: 1000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	})}
	call := func(name string) *metadata.Call {
		return &metadata.Call{Meta: meta, Name: meta.StringPool.Get(name), Pkg: meta.StringPool.Get("main"), RecvType: -1}
	}

	for _, c := range []struct {
		fn     string
		slot   int
		root   string
		path   []string
		isCall bool
	}{
		{"Build", 0, "v1", nil, false},
		{"Build", 1, "v2", nil, false},
		{"Late", 1, "rs", nil, false}, // the nil return is an error path, skipped
		{"Late", 0, "", nil, false},   // only nil in that slot: no router
		{"Field", 1, "rs", []string{"Public"}, false},
		{"Single", 0, "", nil, false}, // a composite literal names no local
		{"Build", 2, "", nil, false},  // past the results: nothing
		{"Calls", 0, "", nil, true},
		{"Calls", 1, "", nil, true},
		{"Guarded", 0, "", nil, true}, // the nil return is skipped
		{"Differ", 0, "", nil, false}, // two calls: neither owns the slot
		{"Naked", 0, "", nil, false},  // no return names the slot
	} {
		root, path := e.returnedValue(call(c.fn), c.slot)
		if root != c.root || !slices.Equal(path, c.path) {
			t.Errorf("%s slot %d: got (%q, %v), want (%q, %v)", c.fn, c.slot, root, path, c.root, c.path)
		}
		if _, ok := e.returnedCall(call(c.fn), c.slot); ok != c.isCall {
			t.Errorf("%s slot %d: returnedCall ok = %v, want %v", c.fn, c.slot, ok, c.isCall)
		}
	}
	// Each slot of `return mk(), mk()` is its own call.
	p0, _ := e.returnedCall(call("Calls"), 0)
	p1, _ := e.returnedCall(call("Calls"), 1)
	if p0 == p1 {
		t.Errorf("Calls: both slots resolve to the call at %d", p0)
	}
}
