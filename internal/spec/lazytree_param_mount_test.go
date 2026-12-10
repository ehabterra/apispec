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
	"sort"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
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
	return mountPrefixesOf(t, paramMountSrc)
}

// mountPrefixesOf is paramMountPrefixes over src, following a prefix through
// every forwarding function's parameter up to the value an invocation passed:
// a literal, a call ("call"), or "" for a parameter no frame above binds.
func mountPrefixesOf(t *testing.T, src string, opts ...LazyTreeOption) map[string][]string {
	t.Helper()
	tree, meta := buildModuleTree(t, src, opts...)
	got := map[string][]string{}
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if depth > 20 {
			return
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil && getString(meta, e.Callee.Name) == "Mount" && len(e.Args) > 0 {
			value := ""
			arg, at := e.Args[0], TrackerNodeInterface(n)
			for hop := 0; hop < 5 && arg.GetKind() == metadata.KindIdent; hop++ {
				next, scope := argViaParent(arg, at)
				if next == nil {
					break
				}
				arg, at = next, scope
			}
			switch arg.GetKind() {
			case metadata.KindIdent:
			case metadata.KindCall:
				value = "call"
			default:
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

// forwardedParamMountSrc reaches a helper mounting at its prefix parameter
// through forwarding functions that main invokes more than once (issue #753).
const forwardedParamMountSrc = `package main

type Mux struct{}

func (m *Mux) Mount(p string, sub *Mux)
func (m *Mux) Get(p string)

func NewRouter() *Mux
func env() string

func base() *Mux { b := NewRouter(); b.Get("/own"); return b }

func MountPre(parent *Mux, pre string) *Mux { s := base(); parent.Mount(pre, s); return s }

func viaPre(p *Mux, x string) { MountPre(p, x) }

func MountKeep(parent *Mux, kp string) *Mux { s := base(); parent.Mount(kp, s); return s }

func viaKeep(p *Mux, v string) { MountKeep(p, v) }

func MountTwo(parent *Mux, at string) *Mux { s := base(); parent.Mount(at, s); return s }

func viaInner(q *Mux, in string)   { MountTwo(q, in) }
func viaOuter(p *Mux, out string) { viaInner(p, out) }

func main() {
	g := NewRouter()
	viaPre(g, "/ga")
	viaPre(g, "/gb")
	k := NewRouter()
	viaKeep(k, "/ka")
	viaKeep(k, env())
	w := NewRouter()
	viaOuter(w, "/ha")
	viaOuter(w, "/hb")
}
`

// TestLazyTreeForwardedParamMountPerInvocation checks that every copy of a
// Mount reached through a forwarding function reads the prefix one
// invocation passed. The binding moved the Mount under the caller's router
// with no frame of the forwarding function's invocation above it, so the copy
// read `pre` from none ("") however many invocations there were. A value read
// at runtime ("call") is still one invocation's prefix, beside the literal.
func TestLazyTreeForwardedParamMountPerInvocation(t *testing.T) {
	got := mountPrefixesOf(t, forwardedParamMountSrc)
	for fn, want := range map[string][]string{
		"MountPre":  {`"/ga"`, `"/gb"`},
		"MountKeep": {`"/ka"`, "call"},
		"MountTwo":  {`"/ha"`, `"/hb"`},
	} {
		if !slices.Equal(got[fn], want) {
			t.Errorf("%s's Mount reads %q, want %q (\"\" is a copy no invocation binds)", fn, got[fn], want)
		}
	}
}

// forwardedDescribeSrc is forwardedParamMountSrc's first helper with a call on
// its router that reads the prefix too but registers nothing.
const forwardedDescribeSrc = `package main

type Mux struct{}

func (m *Mux) Mount(p string, sub *Mux)
func (m *Mux) Get(p string)
func (m *Mux) Describe(p string) string

func NewRouter() *Mux

func base() *Mux { b := NewRouter(); b.Get("/own"); return b }

func MountPre(parent *Mux, pre string) *Mux {
	s := base()
	parent.Describe(pre)
	parent.Mount(pre, s)
	return s
}

func viaPre(p *Mux, x string) { MountPre(p, x) }

func main() {
	g := NewRouter()
	viaPre(g, "/ga")
	viaPre(g, "/gb")
}
`

// TestLazyTreeForwardedNonRoutingCallShared checks that only a call that can
// document a route is framed per invocation. Describe reads the prefix as
// Mount does but registers nothing, so it keeps the shared placement beneath
// the router's producer (issue #633): framing such calls on a large service
// reshaped handler subtrees and pushed a request-header read past the instance
// cap, with no routing fact gained (issue #753). Without a route matcher
// nothing tells the two apart, and both are framed.
func TestLazyTreeForwardedNonRoutingCallShared(t *testing.T) {
	// placements counts Describe's copies beneath a frame of viaPre's
	// invocation (its argument p) and elsewhere.
	placements := func(opts ...LazyTreeOption) (framed, shared int) {
		t.Helper()
		tree, meta := buildModuleTree(t, forwardedDescribeSrc, opts...)
		var walk func(n, parent TrackerNodeInterface, depth int)
		walk = func(n, parent TrackerNodeInterface, depth int) {
			if n == nil || depth > 40 {
				return
			}
			if e := n.GetEdge(); e != nil && n.GetArgument() == nil && getString(meta, e.Callee.Name) == "Describe" {
				if parent != nil && parent.GetArgument() != nil && parent.GetArgument().GetName() == "p" {
					framed++
				} else {
					shared++
				}
			}
			for _, c := range n.GetChildren() {
				walk(c, n, depth+1)
			}
		}
		for _, root := range tree.GetRoots() {
			walk(root, nil, 0)
		}
		return framed, shared
	}

	// The matcher reads pooled callee names, so it is built over the same
	// source's metadata, which every build of it interns alike.
	_, meta := buildModuleTree(t, forwardedDescribeSrc)
	withMatcher := WithEntrypoints(nil, func(e *metadata.CallGraphEdge) bool {
		name := getString(meta, e.Callee.Name)
		return name == "Mount" || name == "Get"
	}, nil)

	if got, want := mountPrefixesOf(t, forwardedDescribeSrc, withMatcher)["MountPre"], []string{`"/ga"`, `"/gb"`}; !slices.Equal(got, want) {
		t.Errorf("MountPre's Mount reads %q, want %q", got, want)
	}
	if framed, shared := placements(withMatcher); framed != 0 || shared == 0 {
		t.Errorf("Describe: %d framed, %d shared copies; want none framed: it registers nothing", framed, shared)
	}
	if framed, shared := placements(); framed != 2 || shared != 0 {
		t.Errorf("without a route matcher Describe: %d framed, %d shared copies; want 2 framed, one per invocation", framed, shared)
	}
}

// TestLazyTreeForwardedSharedCallReadsItsInvocation checks what the shared
// placement still binds now that routing calls are framed per invocation
// (issue #753). Describe registers nothing, so it keeps its copy beneath the
// argument node standing for the router's producer in each of viaPre's
// invocations (issue #633). Its `pre` is the helper's parameter, read through
// the one call viaPre makes to the helper, so each copy reads the prefix its
// own invocation passed: viaPre's `pre` is only a name shared with the
// helper's, and binding by it would have read the argument's call directly.
func TestLazyTreeForwardedSharedCallReadsItsInvocation(t *testing.T) {
	src := strings.Replace(forwardedDescribeSrc,
		"func viaPre(p *Mux, x string) { MountPre(p, x) }",
		"func viaPre(p *Mux, pre string) { MountPre(p, pre) }", 1)
	_, meta := buildModuleTree(t, src)
	withMatcher := WithEntrypoints(nil, func(e *metadata.CallGraphEdge) bool {
		name := getString(meta, e.Callee.Name)
		return name == "Mount" || name == "Get"
	}, nil)
	tree, meta := buildModuleTree(t, src, withMatcher)

	var got []string
	var walk func(n TrackerNodeInterface, depth int)
	walk = func(n TrackerNodeInterface, depth int) {
		if n == nil || depth > 40 {
			return
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil && getString(meta, e.Callee.Name) == "Describe" {
			if p := n.GetParent(); p != nil && p.GetArgument() != nil && p.GetArgument().GetName() == "g" {
				value := ""
				if arg, _ := argViaParent(e.Args[0], n); arg != nil {
					value = arg.GetValue()
				}
				got = append(got, value)
			}
		}
		for _, c := range n.GetChildren() {
			walk(c, depth+1)
		}
	}
	for _, root := range tree.GetRoots() {
		walk(root, 0)
	}
	slices.Sort(got)
	got = slices.Compact(got)
	if want := []string{`"/ga"`, `"/gb"`}; !slices.Equal(got, want) {
		t.Errorf("Describe beneath g reads %q, want %q (\"\" is a copy that read no invocation)", got, want)
	}
}

// framedGiveUpSrc has the invocations framedPath cannot name one copy for.
const framedGiveUpSrc = `package main

type Mux struct{}

func (m *Mux) Group(p string) *Mux
func (m *Mux) GET(p string)

func New() *Mux

func At(parent *Mux, at string) *Mux { g := parent.Group(at); g.GET("/own"); return g }

func viaFwd(p *Mux, x string) { g := At(p, x); g.GET("/more") }

func viaRe(p *Mux, x string) { p = New(); g := At(p, x); g.GET("/more") }

func pair(a, b *Mux, x string) { g := At(a, x); g.GET("/more") }

func main() {
	r := New()
	viaFwd(r.Group("/t"), "/c")
	m := map[int]*Mux{}
	viaFwd(m[0], "/m")
	viaRe(r, "/re")
	pair(r, r, "/pr")
}
`

// TestReturnResolverFramedPathGivesUp covers the invocations framedPath names
// no copy for, so the returned value keeps no place rather than one another
// invocation's arguments bind: no invocation at all, a chain past
// maxReturnHops, a frame argument the invocation does not bind (not its
// parameter, or one its function reassigns), and a router the invocation
// passes that has no place.
func TestReturnResolverFramedPathGivesUp(t *testing.T) {
	tree, meta := buildModuleTree(t, framedGiveUpSrc)
	res := &returnResolver{
		t:        tree,
		boundTo:  map[string]map[*metadata.CallGraphEdge]paramBind{},
		moves:    map[*metadata.CallGraphEdge]int{},
		params:   map[string]paramMemo{},
		memo:     map[returnMemoKey]returnMemo{},
		visiting: map[returnMemoKey]bool{},
	}
	edges := func(caller, callee string) []*metadata.CallGraphEdge {
		t.Helper()
		var found []*metadata.CallGraphEdge
		for i := range meta.CallGraph {
			e := &meta.CallGraph[i]
			if getString(meta, e.Caller.Name) == caller && getString(meta, e.Callee.Name) == callee {
				found = append(found, e)
			}
		}
		if len(found) == 0 {
			t.Fatalf("no %s -> %s edge", caller, callee)
		}
		return found
	}
	// arg is the parameter of the function the invocation enters, as the
	// helper's call inside it passes it on.
	param := func(e *metadata.CallGraphEdge, name string) metadata.CallArgument {
		t.Helper()
		a, ok := e.ParamArgMap[name]
		if !ok {
			t.Fatalf("%s has no parameter %s", getString(meta, e.Callee.Name), name)
		}
		return a
	}
	frame := childSpec{key: "frame"}
	fwd := edges("main", "viaFwd")
	sort.Slice(fwd, func(i, j int) bool { return fwd[i].Position < fwd[j].Position })
	inT, inM := res.enter(fwd[0], "t", noInvocation), res.enter(fwd[1], "m", noInvocation)
	p := param(edges("viaFwd", "At")[0], "parent")

	if got, ok := res.framedPath(frame, p, inT, 0); !ok || len(got) < 2 || got[0] != "frame" {
		t.Fatalf("framedPath through viaFwd(r.Group(\"/t\")) = %v, %v; want the frame above the group", got, ok)
	}
	if _, ok := res.framedPath(frame, p, noInvocation, 0); ok {
		t.Error("framedPath outside any invocation: want none, every invocation has a copy of its own")
	}
	capped := res.capped
	if _, ok := res.framedPath(frame, p, inT, maxReturnHops+1); ok || res.capped != capped+1 {
		t.Errorf("framedPath past maxReturnHops: ok=%v, capped %d -> %d; want none, counted", ok, capped, res.capped)
	}
	// pair's `a` is none of viaFwd's parameters.
	if _, ok := res.framedPath(frame, param(edges("pair", "At")[0], "parent"), inT, 0); ok {
		t.Error("framedPath for an argument the invocation does not bind: want none")
	}
	if _, ok := res.framedPath(frame, p, inM, 0); ok {
		t.Error("framedPath for a router passed as m[0], which has no place: want none")
	}
	inRe := res.enter(edges("main", "viaRe")[0], "re", noInvocation)
	if _, ok := res.framedPath(frame, param(edges("viaRe", "At")[0], "parent"), inRe, 0); ok {
		t.Error("framedPath through viaRe, which reassigns p: want none")
	}
}
