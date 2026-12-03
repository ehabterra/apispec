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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// The router is an interface so its methods have no bodies, as for an
// external framework's router.
const localAliasSrc = `package main

type R interface {
	Use(m func())
	Get(p string)
	Mount(p string, sub R)
}

func New() R { return nil }
func mw()    {}

type S struct{}

func (s S) register(r R) {}

func copied(pub, admin R) {
	local := admin
	local.Use(mw)
	pub.Get("/pub")
	admin.Get("/adm")
	local.Get("/loc")
	pub.Mount("/sub", admin)
	S{}.register(pub)
}

func chained(admin R) {
	a := admin
	b := a
	b.Use(mw)
}

func twice(pub, admin R, flip bool) {
	local := admin
	if flip {
		local = pub
	}
	local.Use(mw)
	pub.Get("/pub")
}

func branch(admin R, flip bool) {
	var local R
	if flip {
		local = admin
	}
	local.Use(mw)
}

func targetTwice() {
	x := New()
	x = New()
	local := x
	local.Use(mw)
}

func writtenAfterCopy(admin R) {
	local := admin
	admin = New()
	local.Use(mw)
}

func copiedAfterWrite() {
	m := &M{}
	local := m
	local.Use(mw)
}

func produced() {
	r := New()
	r.Use(mw)
}

type App struct{ Router R }

func (a *App) fieldRead(pub R) {
	r := a.Router
	r.Use(mw)
	api := a.Router
	api.Get("/s")
	pub.Get("/pub")
}

func (a *App) copyOfRead() {
	x := a.Router
	y := x
	y.Use(mw)
}

type M struct{}

func (M) Use(m func()) {}

func composite() {
	m := &M{}
	m.Use(mw)
}

func closure(admin R) {
	local := admin
	func() {
		local.Use(mw)
	}()
}
`

// aliasEdge returns the call graph edge of the first call to callee made on
// recv inside caller (metadata.FuncLitPrefix names any closure).
func aliasEdge(t *testing.T, md *metadata.Metadata, caller, callee, recv string) *metadata.CallGraphEdge {
	t.Helper()
	for i := range md.CallGraph {
		e := &md.CallGraph[i]
		name := md.StringPool.GetString(e.Caller.Name)
		if strings.HasPrefix(name, metadata.FuncLitPrefix) {
			name = metadata.FuncLitPrefix
		}
		if name == caller && md.StringPool.GetString(e.Callee.Name) == callee && e.CalleeVarName == recv {
			return e
		}
	}
	t.Fatalf("no %s.%s call on %s", caller, callee, recv)
	return nil
}

// TestIdentAliasFollowsOnlyAProvenCopy covers the alias half of issue #718: a
// call on `local := admin` is a call on admin, and only where nothing else can
// reach the call through local.
func TestIdentAliasFollowsOnlyAProvenCopy(t *testing.T) {
	md := typedMeta(t, localAliasSrc)
	cp := NewContextProvider(md)

	cases := []struct {
		name, caller, recv string
		// alias is what identAlias answers (the tracker's grouping key);
		// ident is receiverIdent ("" = cannot be pinned to one variable).
		alias, ident string
	}{
		{"a copy of a parameter", "copied", "local", "admin", "admin"},
		{"a copy of a copy", "chained", "b", "admin", "admin"},
		{"a parameter is itself", "copied", "pub", "pub", "pub"},
		{"a constructed local is itself", "composite", "m", "m", "m"},
		// One write from a call: the callee may return a router the frame
		// already holds (`api := withCORS(r)`), so it is not pinned either.
		{"a call-produced local", "produced", "r", "r", ""},
		// One write that reads a field: another local can read the same
		// router, so the variable is known but not pinned as a router.
		{"a field read", "fieldRead", "r", "r", ""},
		{"a copy of a field read", "copyOfRead", "y", "x", ""},
		// Written twice: not followed (issues #677, #736), and not pinned —
		// either router can reach the Use.
		{"a local written twice", "twice", "local", "local", ""},
		// One write, in a branch the call is not inside: not proven.
		{"a copy in a branch", "branch", "local", "local", ""},
		// The copied variable was written twice: the copy may hold either.
		{"a copy of a variable written twice", "targetTwice", "local", "local", ""},
		// The copied variable's one write comes after the copy, so the copy
		// holds what the variable held before it (`local := g; g =
		// g.Group(...)`): not followed.
		{"a copy of a variable written after it", "writtenAfterCopy", "local", "local", ""},
		// The copied variable's one write comes before the copy: followed.
		{"a copy of a variable written before it", "copiedAfterWrite", "local", "m", "m"},
		// A closure's copy is not followed: a closure parameter can share the
		// name with the enclosing function's copy.
		{"a copy read in a closure", metadata.FuncLitPrefix, "local", "local", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			callee := "Use"
			if tc.recv == "pub" {
				callee = "Get"
			}
			e := aliasEdge(t, md, tc.caller, callee, tc.recv)
			if got := cp.identAlias(e, tc.recv); got != tc.alias {
				t.Errorf("identAlias(%s) = %q, want %q", tc.recv, got, tc.alias)
			}
			if got := cp.receiverIdent(e, tc.recv); got != tc.ident {
				t.Errorf("receiverIdent(%s) = %q, want %q", tc.recv, got, tc.ident)
			}
		})
	}
}

const fieldAliasSrc = `package main

type R interface{ Get(p string) }

func New() R { return nil }

type Rs struct{ Admin, Public R }

func shared() Rs {
	rs := Rs{Admin: New()}
	rs.Public = New()
	out := rs
	out.Admin.Get("/a")
	return out
}

func sourceWritten() Rs {
	rs := Rs{Admin: New()}
	out := rs
	rs.Admin = New()
	out.Admin.Get("/b")
	return out
}

func copyWritten() Rs {
	rs := Rs{Admin: New()}
	out := rs
	out.Admin.Get("/c")
	out.Admin = New()
	return out
}

func chainWritten() Rs {
	rs := Rs{Admin: New()}
	mid := rs
	out := mid
	mid.Public = New()
	out.Admin.Get("/d")
	return out
}
`

// TestFieldAliasStopsAtAFieldWrite covers the field half of issue #718: a copy
// of a struct value shares its fields only until a field of either side is
// written, so the copy is followed for a field mount only when no field of a
// variable on the chain is written after the earliest copy.
func TestFieldAliasStopsAtAFieldWrite(t *testing.T) {
	md := typedMeta(t, fieldAliasSrc)
	cp := NewContextProvider(md)

	cases := []struct {
		name, caller, want string
	}{
		// Field writes above the copy (a literal's keys, `rs.Public = ...`)
		// are copied with it.
		{"fields written before the copy", "shared", "rs"},
		{"the source's field written after the copy", "sourceWritten", "out"},
		// Below the call too: the returned copy's field is not the one the
		// call registered on.
		{"the copy's field written after the call", "copyWritten", "out"},
		{"a middle copy's field written", "chainWritten", "out"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := aliasEdge(t, md, tc.caller, "Get", "")
			if got := cp.identAlias(e, "out"); got != "rs" {
				t.Fatalf("identAlias(out) = %q, want rs", got)
			}
			if got := cp.fieldAlias(e, "out"); got != tc.want {
				t.Errorf("fieldAlias(out) = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestRouterSecurityForKeysOnTheUseReceiver covers the keying half of issue
// #718: a router-scope Use reaches the same-caller siblings made on its own
// router — or on a copy of it, or handed it — and no route of another router.
// What the receiver cannot decide keeps the caller's middleware, as before.
func TestRouterSecurityForKeysOnTheUseReceiver(t *testing.T) {
	md := typedMeta(t, localAliasSrc)
	cfg := &APISpecConfig{Framework: FrameworkConfig{
		RoutePatterns: []RoutePattern{{CallRegex: `^Get$`, PathFromArg: true, PathArgIndex: 0}},
		MountPatterns: []MountPattern{{CallRegex: `^Mount$`, PathFromArg: true, PathArgIndex: 0, RouterArgIndex: 1, IsMount: true}},
		SecurityPatterns: []SecurityPattern{
			{CallRegex: `^Use$`, Scope: SecurityScopeRouter, MiddlewareArgIndex: 0, MiddlewareVariadic: true},
		},
	}}
	e := NewExtractor(NewMockTrackerTree(md, metadata.TrackerLimits{}), cfg)

	reached := func(caller string, children []*metadata.CallGraphEdge) []bool {
		nodes := make([]TrackerNodeInterface, len(children))
		for i, c := range children {
			nodes[i] = newEdgeNode(c)
		}
		byCaller := e.collectRouterSecurityByCaller(nodes)
		got := make([]bool, len(nodes))
		for i, n := range nodes {
			got[i] = len(e.routerSecurityFor(byCaller, n)) > 0
		}
		return got
	}

	copied := []*metadata.CallGraphEdge{
		aliasEdge(t, md, "copied", "Use", "local"),
		aliasEdge(t, md, "copied", "Get", "pub"),
		aliasEdge(t, md, "copied", "Get", "admin"),
		aliasEdge(t, md, "copied", "Get", "local"),
		aliasEdge(t, md, "copied", "Mount", "pub"),
	}
	// Not a router call: `S{}.register(pub)` registers on whatever it reaches.
	for i := range md.CallGraph {
		c := &md.CallGraph[i]
		if md.StringPool.GetString(c.Caller.Name) == "copied" && md.StringPool.GetString(c.Callee.Name) == "register" {
			copied = append(copied, c)
		}
	}
	if len(copied) != 6 {
		t.Fatalf("expected the register call in copied, have %d edges", len(copied))
	}
	// Use, pub.Get (another router), admin.Get, local.Get (a copy of admin),
	// pub.Mount handed admin, a non-router call.
	if got, want := reached("copied", copied), []bool{true, false, true, true, true, true}; !slices.Equal(got, want) {
		t.Errorf("copied: reached %v, want %v", got, want)
	}

	// A Use on a local written twice decides nothing: pub.Get keeps it.
	twice := []*metadata.CallGraphEdge{
		aliasEdge(t, md, "twice", "Use", "local"),
		aliasEdge(t, md, "twice", "Get", "pub"),
	}
	if got, want := reached("twice", twice), []bool{true, true}; !slices.Equal(got, want) {
		t.Errorf("twice: reached %v, want %v", got, want)
	}

	// A Use on a local read from a field decides nothing: `api := a.Router`
	// may be the same router, and so may the parameter.
	fieldRead := []*metadata.CallGraphEdge{
		aliasEdge(t, md, "fieldRead", "Use", "r"),
		aliasEdge(t, md, "fieldRead", "Get", "api"),
		aliasEdge(t, md, "fieldRead", "Get", "pub"),
	}
	if got, want := reached("fieldRead", fieldRead), []bool{true, true, true}; !slices.Equal(got, want) {
		t.Errorf("fieldRead: reached %v, want %v", got, want)
	}
}
