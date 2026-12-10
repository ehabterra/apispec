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
)

// paramMountSrc mounts a factory's router at a helper's prefix parameter: one
// helper from two call sites on one router, and two helpers that share the
// parameter name on another (issue #697).
const paramMountSrc = `package main

type Mux struct{}

func (m *Mux) Mount(p string, sub *Mux)
func (m *Mux) Get(p string)

func NewRouter() *Mux

func base() *Mux { b := NewRouter(); b.Get("/own"); return b }

func MountAt(parent *Mux, at string) *Mux { s := base(); parent.Mount(at, s); return s }

func SubAt(parent *Mux, prefix string) *Mux     { s := base(); parent.Mount(prefix, s); return s }
func SubBaseAt(parent *Mux, prefix string) *Mux { s := base(); parent.Mount(prefix, s); return s }

func main() {
	r := NewRouter()
	MountAt(r, "/a")
	MountAt(r, "/b")
	v := NewRouter()
	SubAt(v, "/sa")
	SubBaseAt(v, "/sb")
}
`

// paramMountPrefixes lists, per function a Mount is written in, the prefix
// every copy of that Mount reads through argViaParent — "" for a copy no
// invocation binds. Sorted.
func paramMountPrefixes(t *testing.T) map[string][]string {
	t.Helper()
	tree, meta := buildModuleTree(t, paramMountSrc)
	got := map[string][]string{}
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if depth > 20 {
			return
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil && getString(meta, e.Callee.Name) == "Mount" && len(e.Args) > 0 {
			value := ""
			if arg, _ := argViaParent(e.Args[0], n); arg != nil {
				value = arg.GetValue()
			}
			fn := getString(meta, e.Caller.Name)
			got[fn] = append(got[fn], value)
		}
		for _, c := range n.GetChildren() {
			walk(c, depth+1)
		}
	}
	for _, root := range tree.GetRoots() {
		walk(root, 0)
	}
	for fn := range got {
		slices.Sort(got[fn])
		got[fn] = slices.Compact(got[fn])
	}
	return got
}

// TestLazyTreeParamMountPerSite checks that every copy of MountAt's Mount
// binds its prefix: one per call site, beneath that site's frame. The copy the
// two bindings moved under r ran in neither invocation and bound nothing, so
// it documented the mounted router's routes again under /{at}.
func TestLazyTreeParamMountPerSite(t *testing.T) {
	got := paramMountPrefixes(t)["MountAt"]
	if want := []string{`"/a"`, `"/b"`}; !slices.Equal(got, want) {
		t.Errorf("MountAt's Mount reads %v, want %v (\"\" is a copy no invocation binds)", got, want)
	}
}

// TestLazyTreeParamMountOwnFrame checks that a Mount listed beneath another
// helper's argument does not read that helper's parameter of the same name.
// The argument v of SubAt's call lists SubBaseAt's Mount too, since both moved
// under v; read through SubAt's call, it bound `prefix` to "/sa".
func TestLazyTreeParamMountOwnFrame(t *testing.T) {
	got := paramMountPrefixes(t)
	for fn, foreign := range map[string]string{"SubAt": `"/sb"`, "SubBaseAt": `"/sa"`} {
		if slices.Contains(got[fn], foreign) {
			t.Errorf("%s's Mount reads %s, the other helper's prefix (all: %v)", fn, foreign, got[fn])
		}
	}
	if !slices.Contains(got["SubAt"], `"/sa"`) || !slices.Contains(got["SubBaseAt"], `"/sb"`) {
		t.Errorf("a helper's Mount lost its own prefix: %v", got)
	}
}
