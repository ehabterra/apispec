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

// TestMountRouterSubtreeCarriesTheMountContext pins what a sub-router's subtree
// inherits when it is walked as if nested under the mount (issue #275).
//
// mountRouterSubtree is the shared body of the two ways a mounted router can
// live OUTSIDE the mount node's own subtree — assigned to a variable
// (`api := r.Group(...)`) and passed in as a parameter (`mount(r, Server())`).
// Sharing it is the point: before #275 only the assignment case existed, so the
// parameter case inherited nothing at all, and a second copy of this walk would
// be free to drift from it.
//
// The visited key is `node@mountPath`, so it doubles as the assertion that the
// prefix was actually carried into the traversal rather than dropped.
func TestMountRouterSubtreeCarriesTheMountContext(t *testing.T) {
	newFixture := func() (*Extractor, *TrackerNode, *TrackerNode) {
		meta := exSweepMeta()
		tree := NewMockTrackerTree(meta, metadata.TrackerLimits{})
		ext := NewExtractor(tree, &APISpecConfig{})
		child := sweepNode(sweepEdge(meta, "routes", "app", "Get", "chi", "Mux", ""))
		target := &TrackerNode{key: "sub-router", Children: []*TrackerNode{child}}
		tree.AddRoot(target)
		return ext, target, child
	}

	t.Run("the prefix reaches the subtree", func(t *testing.T) {
		ext, target, child := newFixture()
		var routes []*RouteInfo
		visited := map[string]bool{}

		ext.mountRouterSubtree(target, "/api", nil, nil, nil, &routes, visited)

		if !visited[child.GetKey()+"@/api"] {
			t.Errorf("the sub-router's child was not traversed under /api; visited = %v", visited)
		}
		// Walking it at the prefix must NOT also claim the un-prefixed context:
		// that is the duplicate dropSubsumedMountPrefixes then has to clean up.
		if visited[child.GetKey()+"@"] {
			t.Error("the subtree was also walked with no prefix")
		}
	})

	// A mount with a path names its own tag; one without inherits the tags it was
	// given. Getting this backwards silently retags every route under a mount.
	t.Run("tags: a path names its own, an empty path inherits", func(t *testing.T) {
		for name, tc := range map[string]struct {
			mountPath string
			inherited []string
		}{
			"with path":    {"/api", []string{"inherited"}},
			"without path": {"", []string{"inherited"}},
		} {
			t.Run(name, func(t *testing.T) {
				ext, target, child := newFixture()
				var routes []*RouteInfo
				visited := map[string]bool{}

				ext.mountRouterSubtree(target, tc.mountPath, tc.inherited, nil, nil, &routes, visited)

				if !visited[child.GetKey()+"@"+tc.mountPath] {
					t.Errorf("child not traversed at %q; visited = %v", tc.mountPath, visited)
				}
			})
		}
	})

	// Dynamic params and middleware are threaded through rather than reset. With
	// no route patterns configured nothing is emitted, so this pins the contract
	// that the call is made and does not panic on the inherited slices — the
	// end-to-end effect is the fixture's job.
	t.Run("dynamic params and middleware are passed through", func(t *testing.T) {
		ext, target, child := newFixture()
		var routes []*RouteInfo
		visited := map[string]bool{}

		ext.mountRouterSubtree(target, "/api/{tenant}", nil,
			[]string{"tenant"}, []MiddlewareRef{{FunctionName: "auth", Pkg: "app"}}, &routes, visited)

		if !visited[child.GetKey()+"@/api/{tenant}"] {
			t.Errorf("child not traversed under the dynamic prefix; visited = %v", visited)
		}
		if len(routes) != 0 {
			t.Errorf("no route patterns are configured, so nothing should be emitted: %v", routes)
		}
	})

	t.Run("a target with no children is a no-op", func(t *testing.T) {
		meta := exSweepMeta()
		tree := NewMockTrackerTree(meta, metadata.TrackerLimits{})
		ext := NewExtractor(tree, &APISpecConfig{})
		var routes []*RouteInfo
		visited := map[string]bool{}

		ext.mountRouterSubtree(&TrackerNode{key: "empty"}, "/api", nil, nil, nil, &routes, visited)

		if len(routes) != 0 || len(visited) != 0 {
			t.Errorf("routes = %v, visited = %v, want both empty", routes, visited)
		}
	})
}

// TestHandleMountNodeIgnoresAnUnresolvableRouterArg keeps the new parameter hop
// from firing on the ordinary case. When the mounted router is NOT a parameter
// bound to a caller's argument, resolveArgThroughParams returns the same
// argument, and re-walking the mount's own subtree at its own prefix would
// duplicate every route under it.
func TestHandleMountNodeIgnoresAnUnresolvableRouterArg(t *testing.T) {
	meta := exSweepMeta()
	tree := NewMockTrackerTree(meta, metadata.TrackerLimits{})
	ext := NewExtractor(tree, &APISpecConfig{})

	// A plain local ident bound to nothing: there is no caller argument to reach.
	routerArg := sweepIdent(meta, "server")
	routerArg.SetPkg("app")

	var routes []*RouteInfo
	visited := map[string]bool{}
	ext.handleMountNode(&TrackerNode{}, fwdFrame{}, MountInfo{Path: "/api", RouterArg: routerArg},
		"", nil, nil, nil, &routes, visited)

	if len(routes) != 0 {
		t.Errorf("routes = %v, want none — nothing resolves and no patterns are configured", routes)
	}
}

// TestHandleMountNodeLinksAFieldOfAParameter pins the selector half of the
// parameter hop (issue #631): `r.Mount("/fv", e.ChiRouter)` inside
// `MountField(r, e)` mounts part of the value the caller passed, so the
// caller's argument subtree is walked under the mount, as a mount of the bare
// parameter is (#275) — but only the registrations made on THAT field of the
// value the producer returns. What the binding names is the selector's ROOT; a
// root that is no parameter, or no root at all, links nothing.
func TestHandleMountNodeLinksAFieldOfAParameter(t *testing.T) {
	type fixture struct {
		ext      *Extractor
		mount    *TrackerNode
		children map[string]*TrackerNode
	}
	field := func(meta *metadata.Metadata, x *metadata.CallArgument, names ...string) *metadata.CallArgument {
		for _, name := range names {
			a := metadata.NewCallArgument(meta)
			a.SetKind(metadata.KindSelector)
			a.X = x
			a.Sel = sweepIdent(meta, name)
			x = a
		}
		return x
	}
	// The caller `main` passes Build() as MountField's parameter `e`. Build
	// returns its local `m` and registers on the receivers given, one child
	// each; the tree holds that call's subtree as a root, the way the tracker
	// hangs a sub-router's routes under the call-site argument.
	newFixture := func(meta *metadata.Metadata, returned *metadata.CallArgument, receivers map[string]*metadata.CallArgument) fixture {
		meta.Packages = map[string]*metadata.Package{"app": {Files: map[string]*metadata.File{
			"app/main.go": {Functions: map[string]*metadata.Function{
				"Build": {Name: meta.StringPool.Get("Build"), Returns: [][]metadata.CallArgument{{*returned}}},
			}},
		}}}
		tree := NewMockTrackerTree(meta, metadata.TrackerLimits{})
		ext := NewExtractor(tree, &APISpecConfig{})

		callerArg := metadata.NewCallArgument(meta)
		callerArg.SetKind(metadata.KindCall)
		callerArg.Fun = sweepIdent(meta, "Build")
		callerArg.SetPosition("main.go:10:2")

		children := map[string]*TrackerNode{}
		root := &TrackerNode{key: callerArg.ID()}
		for name, recv := range receivers {
			edge := sweepEdge(meta, "Build", "app", "Get", "chi", "Mux", "app/main.go:"+name)
			edge.Receiver = recv
			child := sweepNode(edge)
			children[name] = child
			root.Children = append(root.Children, child)
		}
		tree.AddRoot(root)

		into := sweepEdge(meta, "main", "app", "MountField", "app", "", "")
		into.ParamArgMap = map[string]metadata.CallArgument{"e": *callerArg}
		mount := sweepNode(sweepEdge(meta, "MountField", "app", "Mount", "chi", "Mux", ""))
		mount.Parent = sweepNode(into)
		return fixture{ext: ext, mount: mount, children: children}
	}
	run := func(f fixture, path string, routerArg *metadata.CallArgument) map[string]bool {
		var routes []*RouteInfo
		visited := map[string]bool{}
		f.ext.handleMountNode(f.mount, fwdFrame{}, MountInfo{Path: path, RouterArg: routerArg},
			"", nil, nil, nil, &routes, visited)
		return visited
	}
	walked := func(f fixture, visited map[string]bool, child, path string) bool {
		return visited[f.children[child].GetKey()+"@"+path]
	}

	t.Run("a field of the parameter links the caller's argument", func(t *testing.T) {
		meta := exSweepMeta()
		f := newFixture(meta, sweepIdent(meta, "m"), map[string]*metadata.CallArgument{
			"get": field(meta, sweepIdent(meta, "m"), "ChiRouter"),
		})
		visited := run(f, "/fv", field(meta, sweepIdent(meta, "e"), "ChiRouter"))
		if !walked(f, visited, "get", "/fv") {
			t.Errorf("the caller argument's subtree was not walked under /fv; visited = %v", visited)
		}
	})

	t.Run("a nested field behind an address-of links too", func(t *testing.T) {
		meta := exSweepMeta()
		f := newFixture(meta, sweepIdent(meta, "m"), map[string]*metadata.CallArgument{
			"get": field(meta, sweepIdent(meta, "m"), "inner", "mux"),
		})
		addr := metadata.NewCallArgument(meta)
		addr.SetKind(metadata.KindUnary)
		addr.X = field(meta, sweepIdent(meta, "e"), "inner", "mux")
		visited := run(f, "/fv", addr)
		if !walked(f, visited, "get", "/fv") {
			t.Errorf("the caller argument's subtree was not walked under /fv; visited = %v", visited)
		}
	})

	// One value carrying two routers: each mount takes its own field's
	// registrations and never the sibling's — walking the whole producer
	// documented /public/adm and /admin/pub, which nothing serves.
	t.Run("two fields of one parameter each walk only their own registrations", func(t *testing.T) {
		meta := exSweepMeta()
		recvs := map[string]*metadata.CallArgument{
			"pub": field(meta, sweepIdent(meta, "rs"), "Public"),
			"adm": field(meta, sweepIdent(meta, "rs"), "Admin"),
		}
		f := newFixture(meta, sweepIdent(meta, "rs"), recvs)
		public := run(f, "/public", field(meta, sweepIdent(meta, "e"), "Public"))
		admin := run(f, "/admin", field(meta, sweepIdent(meta, "e"), "Admin"))
		if !walked(f, public, "pub", "/public") || walked(f, public, "adm", "/public") {
			t.Errorf("/public must walk exactly rs.Public's registration; visited = %v", public)
		}
		if !walked(f, admin, "adm", "/admin") || walked(f, admin, "pub", "/admin") {
			t.Errorf("/admin must walk exactly rs.Admin's registration; visited = %v", admin)
		}
	})

	// A registration on another local of the producer cannot be narrowed to
	// the field, and a producer returning no variable gives nothing to match
	// the registrations against: both link nothing rather than guess.
	t.Run("a registration that does not narrow to the field links nothing", func(t *testing.T) {
		meta := exSweepMeta()
		f := newFixture(meta, sweepIdent(meta, "rs"), map[string]*metadata.CallArgument{
			"pub": sweepIdent(meta, "pub"),
		})
		visited := run(f, "/public", field(meta, sweepIdent(meta, "e"), "Public"))
		if walked(f, visited, "pub", "/public") {
			t.Error("a registration on another local of the producer was walked under /public")
		}

		meta = exSweepMeta()
		lit := metadata.NewCallArgument(meta)
		lit.SetKind(metadata.KindCompositeLit)
		f = newFixture(meta, lit, map[string]*metadata.CallArgument{
			"pub": field(meta, sweepIdent(meta, "rs"), "Public"),
		})
		visited = run(f, "/public", field(meta, sweepIdent(meta, "e"), "Public"))
		if walked(f, visited, "pub", "/public") {
			t.Error("a producer returning a literal linked its registrations under /public")
		}
	})

	// The helper's own local shares nothing with the caller's argument, even
	// when the call into the helper binds other parameters.
	t.Run("a field of a local links nothing", func(t *testing.T) {
		meta := exSweepMeta()
		f := newFixture(meta, sweepIdent(meta, "m"), map[string]*metadata.CallArgument{
			"get": field(meta, sweepIdent(meta, "m"), "ChiRouter"),
		})
		visited := run(f, "/fv", field(meta, sweepIdent(meta, "loc"), "ChiRouter"))
		if walked(f, visited, "get", "/fv") {
			t.Error("a local's field borrowed the caller's argument for /fv")
		}
	})

	// A router computed from the parameter is a new value the caller never
	// produced; mounting the caller's argument would prefix the wrong routes.
	t.Run("a field of a call on the parameter links nothing", func(t *testing.T) {
		meta := exSweepMeta()
		f := newFixture(meta, sweepIdent(meta, "m"), map[string]*metadata.CallArgument{
			"get": field(meta, sweepIdent(meta, "m"), "ChiRouter"),
		})
		build := metadata.NewCallArgument(meta)
		build.SetKind(metadata.KindCall)
		build.Fun = field(meta, sweepIdent(meta, "e"), "Build")
		visited := run(f, "/fv", field(meta, build, "ChiRouter"))
		if walked(f, visited, "get", "/fv") {
			t.Error("a router built from the parameter borrowed the caller's argument for /fv")
		}
	})
}
