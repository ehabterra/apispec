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

// The router type is an interface so its methods have no bodies, as an
// external framework's have none to the analysis.
const localFieldSrc = `package main

type R interface {
	Get(p string, h func())
	Mount(p string, sub R)
}

func NewR() R { return nil }

type Rs struct{ Public, Admin R }

func h() {}

func Build() *Rs {
	rs := &Rs{Public: NewR(), Admin: NewR()}
	rs.Public.Get("/pub", h)
	return rs
}

func Two() (*Rs, *Rs) {
	a := &Rs{Public: NewR()}
	b := &Rs{Public: NewR()}
	return a, b
}

func Other() *Rs { return Build() }

func Register(r R) { r.Get("/reg", h) }

func mountParam(r R, p *Rs) { r.Mount("/param", p.Public) }

func main() {
	r := NewR()
	ta, tb := Build(), Build()
	ta.Public.Get("/own", h)
	Register(ta.Public)
	tb.Admin.Get("/tb", h)
	r.Mount("/ta", ta.Public)
	r.Mount("/tb", tb.Public)

	same := ta
	r.Mount("/same", same.Public)

	_, second := Two()
	r.Mount("/second", second.Public)

	re := Build()
	re = Other()
	r.Mount("/re", re.Public)

	bare := NewR()
	r.Mount("/bare", bare)

	rf := Build()
	rf.Public = NewR()
	r.Mount("/replaced", rf.Public)

	rc := Build()
	rcopy := rc
	rcopy.Public = NewR()
	r.Mount("/replacedcopy", rc.Public)

	ra := Build()
	ra.Admin = NewR()
	r.Mount("/sibling", ra.Public)

	mountParam(r, Build())
}
`

// TestLocalFieldLink covers issue #716 at the layer that resolves it: a mount
// of a field of the mounting function's own local links the call that produced
// the local in that frame, together with the frame's own calls on the local,
// narrowed to the field. A local with no single producer, a parameter (linked
// through the caller's argument instead) and a bare local (expanded by its
// argument node) link nothing here, and neither does a local whose mounted
// field the frame replaces, directly or through a copy: the mount takes the
// replacement, not the router the producer registered on.
func TestLocalFieldLink(t *testing.T) {
	meta := typedMeta(t, localFieldSrc)
	e := &Extractor{
		tree: NewLazyTree(meta, metadata.TrackerLimits{
			MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
			MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
		}),
		contextProvider: NewContextProvider(meta),
	}

	// Every Mount node, by its path literal; the first copy of each is enough.
	mounts := map[string]TrackerNodeInterface{}
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if depth > 12 {
			return
		}
		if ed := n.GetEdge(); ed != nil && n.GetArgument() == nil &&
			getString(meta, ed.Callee.Name) == "Mount" && len(ed.Args) == 2 {
			if p := ed.Args[0].GetValue(); mounts[p] == nil {
				mounts[p] = n
			}
		}
		for _, c := range n.GetChildren() {
			walk(c, depth+1)
		}
	}
	for _, root := range e.tree.GetRoots() {
		walk(root, 0)
	}

	type want struct {
		linked bool
		holder string   // the local the caller holds the value in
		path   []string // the scope's field chain below the returned local
		root   string   // the local the producer returns
		// own lists the callee names of the frame's own calls handed to the
		// walk with the producer's: every call on or with the local. The
		// scope then decides each (the other mount of ta, made on r, and
		// tb.Admin.Get are off the field), so this is the candidate set.
		own []string
	}
	cases := map[string]want{
		`"/ta"`:     {linked: true, holder: "ta", root: "rs", path: []string{"Public"}, own: []string{"Get", "Mount", "Register"}},
		`"/tb"`:     {linked: true, holder: "tb", root: "rs", path: []string{"Public"}, own: []string{"Get"}},
		`"/same"`:   {linked: true, holder: "ta", root: "rs", path: []string{"Public"}, own: []string{"Get", "Mount", "Register"}},
		`"/second"`: {linked: true, holder: "second", root: "b", path: []string{"Public"}},
		`"/re"`:     {},
		`"/bare"`:   {},
		`"/param"`:  {},
		// The field written: the producer's router is no longer the one
		// mounted. A write to another field leaves the link alone.
		`"/replaced"`:     {},
		`"/replacedcopy"`: {},
		`"/sibling"`:      {linked: true, holder: "ra", root: "rs", path: []string{"Public"}},
	}
	producers := map[string]string{}
	for p, w := range cases {
		n := mounts[p]
		if n == nil {
			t.Fatalf("no Mount node for %s", p)
		}
		producer, nodes, scope := e.localFieldLink(n.GetEdge().Args[1], n)
		if (scope != nil) != w.linked {
			t.Errorf("%s: linked = %v, want %v", p, scope != nil, w.linked)
			continue
		}
		if scope == nil {
			continue
		}
		if scope.holder != w.holder || scope.root != w.root || !slices.Equal(scope.path, w.path) {
			t.Errorf("%s: scope (holder %q, root %q, path %v), want (%q, %q, %v)",
				p, scope.holder, scope.root, scope.path, w.holder, w.root, w.path)
		}
		var own []string
		for _, c := range nodes {
			ed := c.GetEdge()
			if ed == nil {
				continue
			}
			if getString(meta, ed.Caller.Name) == "main" {
				own = append(own, getString(meta, ed.Callee.Name))
			}
		}
		if got := scopeProducer(t, nodes, meta); got != producer.GetEdge() {
			t.Errorf("%s: the walk's producer frame %v is not the call the nodes hang below", p, producer.GetEdge())
		}
		producers[p] = producer.GetEdge().Callee.ID()
		slices.Sort(own)
		if !slices.Equal(own, w.own) {
			t.Errorf("%s: the frame's own calls walked = %v, want %v", p, own, w.own)
		}
	}
	// One constructor called twice: each local links its own call, never the
	// other's.
	if producers[`"/ta"`] == "" || producers[`"/ta"`] == producers[`"/tb"`] {
		t.Errorf("ta and tb must link their own Build() calls: %q vs %q", producers[`"/ta"`], producers[`"/tb"`])
	}
	if producers[`"/ta"`] != producers[`"/same"`] {
		t.Errorf("a copy links the local it copies: %q vs %q", producers[`"/same"`], producers[`"/ta"`])
	}
}

// scopeProducer returns the edge whose children nodes are: the call into the
// producer, read off the first child made inside it.
func scopeProducer(t *testing.T, nodes []TrackerNodeInterface, meta *metadata.Metadata) *metadata.CallGraphEdge {
	t.Helper()
	for _, n := range nodes {
		if ed := n.GetEdge(); ed != nil && getString(meta, ed.Caller.Name) != "main" {
			return n.GetParent().GetEdge()
		}
	}
	t.Fatal("no producer statement among the linked nodes")
	return nil
}
