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

// Every field pair is its own type with its own field names: writes to a field
// are found by name, so one shape's aliasing write would otherwise decide
// another's.
const fieldRecvSrc = `package main

type R interface {
	Use(m func())
	Get(p string)
	Mount(p string, sub R)
}

type mux struct{}

func (*mux) Use(m func())          {}
func (*mux) Get(p string)          {}
func (*mux) Mount(p string, sub R) {}

func New() R    { return &mux{} }
func Shared() R { return shared }
func mw()       {}

var shared R = &mux{}

type P struct{ Public, Admin R }

func fields(admin R) {
	p := &P{Public: New(), Admin: New()}
	p.Admin.Use(mw)
	p.Public.Get("/pub")
	p.Admin.Get("/adm")
	p.Public.Mount("/sub", p.Admin)
	admin.Get("/var")
}

func copied() {
	p := &P{Public: New(), Admin: New()}
	x := p
	x.Admin.Use(mw)
	p.Public.Get("/pub")
}

type S struct{ A, B R }

func sharedLit(r R) {
	s := &S{A: r, B: r}
	s.B.Use(mw)
	s.A.Get("/a")
}

type T struct{ C, D R }

func link(t *T) { t.C = t.D }

func written() {
	t := &T{C: New(), D: New()}
	t.D.Use(mw)
	t.C.Get("/c")
}

type G struct{ E, F R }

func global() {
	g := &G{E: Shared(), F: Shared()}
	g.F.Use(mw)
	g.E.Get("/e")
}

type H struct{ I, J R }

type U struct{ K, L R }

type V struct{ U }

func embedded() {
	v := &V{U: U{K: New(), L: New()}}
	v.L.Use(mw)
	v.K.Get("/k")
}

func param(h *H) {
	h.J.Use(mw)
	h.I.Get("/i")
}
`

// fieldRecvEdge returns the call graph edge of the first call to callee made
// inside caller on the field of a variable, or on the variable named by recv.
func fieldRecvEdge(t *testing.T, md *metadata.Metadata, caller, callee, recv string) *metadata.CallGraphEdge {
	t.Helper()
	for i := range md.CallGraph {
		e := &md.CallGraph[i]
		if md.StringPool.GetString(e.Caller.Name) != caller || md.StringPool.GetString(e.Callee.Name) != callee {
			continue
		}
		if e.CalleeVarName == recv {
			return e
		}
		if root, path := selectorPath(e.Receiver); root != nil && len(path) == 1 && root.GetName()+"."+path[0] == recv {
			return e
		}
	}
	t.Fatalf("no %s.%s call on %s", caller, callee, recv)
	return nil
}

// TestRouterSecurityForTellsFieldsApart covers issue #740: a Use on one field
// of a value leaves the routes of a sibling field alone, but only where nothing
// can put one router in both fields. Every undecided shape keeps the caller's
// middleware, as before.
func TestRouterSecurityForTellsFieldsApart(t *testing.T) {
	md := typedMeta(t, fieldRecvSrc)
	cfg := &APISpecConfig{Framework: FrameworkConfig{
		RoutePatterns: []RoutePattern{{CallRegex: `^Get$`, PathFromArg: true, PathArgIndex: 0}},
		MountPatterns: []MountPattern{{CallRegex: `^Mount$`, PathFromArg: true, PathArgIndex: 0, RouterArgIndex: 1, IsMount: true}},
		SecurityPatterns: []SecurityPattern{
			{CallRegex: `^Use$`, Scope: SecurityScopeRouter, MiddlewareArgIndex: 0, MiddlewareVariadic: true},
		},
	}}
	e := NewExtractor(NewMockTrackerTree(md, metadata.TrackerLimits{}), cfg)

	reached := func(caller string, calls ...[2]string) []bool {
		nodes := make([]TrackerNodeInterface, len(calls))
		for i, c := range calls {
			nodes[i] = newEdgeNode(fieldRecvEdge(t, md, caller, c[0], c[1]))
		}
		byCaller := e.collectRouterSecurityByCaller(nodes)
		got := make([]bool, len(nodes))
		for i, n := range nodes {
			got[i] = len(e.routerSecurityFor(byCaller, n)) > 0
		}
		return got
	}

	t.Run("receiver names the variable and the field", func(t *testing.T) {
		got := e.receiverOf(newEdgeNode(fieldRecvEdge(t, md, "copied", "Use", "x.Admin")))
		if want := (routerRecv{name: "p", field: "Admin"}); got != want {
			t.Errorf("receiverOf(x.Admin) = %+v, want %+v", got, want)
		}
	})

	// Each negative is undecided for its own reason: the field writes, read
	// program-wide by name, or (for the parameter) the missing producer.
	t.Run("field writes", func(t *testing.T) {
		for field, want := range map[string]bool{"Public": true, "Admin": true, "A": false, "C": false, "E": false, "I": true, "K": true, "L": true} {
			if got := e.fieldWritesFresh(field); got != want {
				t.Errorf("fieldWritesFresh(%s) = %v, want %v", field, got, want)
			}
		}
	})

	cases := []struct {
		name, caller string
		calls        [][2]string
		want         []bool
	}{
		{
			// The sibling field's route is left out; the Use's own field, a
			// mount handed it, and a variable (which may hold either field's
			// router) keep it.
			name:   "two fields made apart",
			caller: "fields",
			calls:  [][2]string{{"Use", "p.Admin"}, {"Get", "p.Public"}, {"Get", "p.Admin"}, {"Mount", "p.Public"}, {"Get", "admin"}},
			want:   []bool{true, false, true, true, true},
		},
		{
			name:   "a copy of the holder",
			caller: "copied",
			calls:  [][2]string{{"Use", "x.Admin"}, {"Get", "p.Public"}},
			want:   []bool{true, false},
		},
		// Negatives: one router may sit in both fields.
		{
			name:   "both fields set from one variable",
			caller: "sharedLit",
			calls:  [][2]string{{"Use", "s.B"}, {"Get", "s.A"}},
			want:   []bool{true, true},
		},
		{
			name:   "one field set to the other elsewhere",
			caller: "written",
			calls:  [][2]string{{"Use", "t.D"}, {"Get", "t.C"}},
			want:   []bool{true, true},
		},
		{
			name:   "fields set by a function returning a package-level router",
			caller: "global",
			calls:  [][2]string{{"Use", "g.F"}, {"Get", "g.E"}},
			want:   []bool{true, true},
		},
		{
			// Every write is fresh, but K and L are promoted from the
			// embedded U: the literal keys U, so the fields are not read
			// off it, and what an embedded value holds is not followed.
			name:   "fields promoted from an embedded struct",
			caller: "embedded",
			calls:  [][2]string{{"Use", "v.L"}, {"Get", "v.K"}},
			want:   []bool{true, true},
		},
		{
			// Nothing binds the parameter to the value that made it.
			name:   "a holder from an unbound parameter",
			caller: "param",
			calls:  [][2]string{{"Use", "h.J"}, {"Get", "h.I"}},
			want:   []bool{true, true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reached(tc.caller, tc.calls...); !slices.Equal(got, tc.want) {
				t.Errorf("reached %v, want %v", got, tc.want)
			}
		})
	}
}
