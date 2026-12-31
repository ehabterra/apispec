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
	"strings"
	"testing"
	"time"

	"github.com/ehabterra/apispec/internal/metadata"
)

// forwardedInvocations builds the tree of issue #675 —
//
//	func PartInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
//	func PartFwd(g *gin.RouterGroup, p string)   { PartInner(g, p) }
//	PartFwd(pa, "/p1"); PartFwd(pa, "/p2")
//
// — and returns its root, the two PartFwd call nodes and the g.GET node
// beneath each. The PartInner and GET edges are shared, as the call graph
// shares them: only the PartFwd call sites differ.
func forwardedInvocations(meta *metadata.Metadata) (root *TrackerNode, fwds, gets [2]*TrackerNode) {
	innerEdge := sweepEdge(meta, "PartFwd", "app", "PartInner", "app", "", "fwd.go:2:45",
		sweepIdent(meta, "g"), sweepIdent(meta, "p"))
	innerEdge.ParamArgMap = map[string]metadata.CallArgument{
		"g": *sweepIdent(meta, "g"),
		"p": *sweepIdent(meta, "p"),
	}
	getEdge := sweepEdge(meta, "PartInner", "app", "GET", "gin", "RouterGroup", "fwd.go:1:45",
		sweepIdent(meta, "p"), sweepIdent(meta, "h"))

	root = &TrackerNode{key: "main"}
	for i, path := range []string{`"/p1"`, `"/p2"`} {
		pos := []string{"main.go:10:2", "main.go:11:2"}[i]
		fwdEdge := sweepEdge(meta, "main", "app", "PartFwd", "app", "", pos,
			sweepIdent(meta, "pa"), sweepLit(meta, path))
		fwdEdge.ParamArgMap = map[string]metadata.CallArgument{
			"g": *sweepIdent(meta, "pa"),
			"p": *sweepLit(meta, path),
		}
		fwd := &TrackerNode{CallGraphEdge: fwdEdge, Parent: root}
		inner := &TrackerNode{CallGraphEdge: innerEdge, Parent: fwd}
		get := &TrackerNode{CallGraphEdge: getEdge, Parent: inner}
		inner.Children = []*TrackerNode{get}
		fwd.Children = []*TrackerNode{inner}
		root.Children = append(root.Children, fwd)
		fwds[i], gets[i] = fwd, get
	}
	return root, fwds, gets
}

// TestForwardingFrameTellsInvocationsApart pins the visit identity of issue
// #675: two invocations of one forwarding helper reach the same inner call
// site and the same registration beneath it, under the same mount, and differ
// only in the call that supplied the forwarded arguments.
func TestForwardingFrameTellsInvocationsApart(t *testing.T) {
	meta := exSweepMeta()
	root, fwds, gets := forwardedInvocations(meta)

	ext := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), &APISpecConfig{})

	t.Run("the frame is the call that bound the forwarded arguments", func(t *testing.T) {
		for i, get := range gets {
			_, rootFrame := ext.forwardingFrames(root, fwdFrame{})
			_, fwd := ext.forwardingFrames(fwds[i], rootFrame)
			_, inner := ext.forwardingFrames(get.Parent, fwd)
			if got, _ := ext.forwardingFrames(get, inner); got.at != TrackerNodeInterface(fwds[i]) || got.id != 0 {
				t.Errorf("invocation %d: GET reads from %+v, want the PartFwd call %q alone", i, got, fwds[i].GetKey())
			}
		}
	})

	t.Run("the two registrations key apart, and only through the frame", func(t *testing.T) {
		if visitKey(gets[0], fwdFrame{}, "") != visitKey(gets[1], fwdFrame{}, "") {
			t.Fatal("fixture: the registrations already differ without a frame")
		}
		if visitKey(gets[0], fwdFrame{at: fwds[0]}, "") == visitKey(gets[1], fwdFrame{at: fwds[1]}, "") {
			t.Error("two invocations of PartFwd share one visit key for g.GET")
		}
	})

	t.Run("the walk visits both registrations", func(t *testing.T) {
		var routes []*RouteInfo
		visited := map[string]bool{}
		ext.traverseForRoutesWithVisited(root, fwdFrame{}, "", nil, nil, nil, &routes, visited)
		n := 0
		for key := range visited {
			if strings.HasPrefix(key, gets[0].GetKey()+"@") {
				n++
			}
		}
		if n != 2 {
			t.Errorf("g.GET visited %d times, want once per invocation; visited = %v", n, visited)
		}
	})
}

// TestForwardingFrameLeavesOrdinaryCallsAlone: a call that forwards nothing is
// its own frame, so its visit key is exactly what it was before frames
// existed, and a parent that merely shares a parameter's NAME is no binding.
func TestForwardingFrameLeavesOrdinaryCallsAlone(t *testing.T) {
	meta := exSweepMeta()
	_, fwds, gets := forwardedInvocations(meta)
	inner := gets[0].Parent

	lit := &TrackerNode{
		CallGraphEdge: sweepEdge(meta, "PartInner", "app", "GET", "gin", "RouterGroup", "fwd.go:1:60",
			sweepLit(meta, `"/lit"`), sweepIdent(meta, "h")),
		Parent: inner,
	}
	ext := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), &APISpecConfig{})
	read, own := ext.forwardingFrames(lit, fwdFrame{at: fwds[0]})
	if read.at != nil || own.at != TrackerNodeInterface(lit) || own.id != 0 {
		t.Errorf("a call passing only its own values read %+v and opened %+v", read, own)
	}
	if visitKey(lit, read, "") != visitKey(lit, fwdFrame{}, "") {
		t.Error("a call that forwards nothing changed its visit key")
	}

	// The parent call was made FROM PartInner, the function the node is
	// written in, so it cannot be the call that entered it: its `p` is a
	// different variable with the same name.
	sibling := sweepEdge(meta, "PartInner", "app", "Other", "app", "", "fwd.go:1:10", sweepLit(meta, `"x"`))
	sibling.ParamArgMap = map[string]metadata.CallArgument{"p": *sweepLit(meta, `"x"`)}
	under := &TrackerNode{CallGraphEdge: sibling, Parent: inner}
	named := &TrackerNode{CallGraphEdge: gets[0].CallGraphEdge, Parent: under}
	// What binds it is the PartInner call above (#1247).
	if _, bound := forwardingBinding(named); bound == nil {
		t.Error("the call that entered the node's function was not read as binding its parameter")
	} else if p := bound["p"]; p.GetKind() != metadata.KindIdent {
		t.Errorf("a parent made from the node's own function was read as binding its parameter: %q", p.GetValue())
	}
	under.Parent = &TrackerNode{key: "main"} // with no such call above, nothing binds it
	if forwards, _ := forwardsParam(named); forwards {
		t.Error("a parameter was read as bound with no call entering the function")
	}

	// The root has no parent to bind anything, and a walk root has no frame.
	if read, own := ext.forwardingFrames(fwds[0], fwdFrame{}); read.at != nil || own.at != TrackerNodeInterface(fwds[0]) {
		t.Errorf("a node walked without a parent frame read %+v and opened %+v", read, own)
	}
}

// TestForwardingFrameCycleTerminates: a function that forwards its parameters
// to itself still short-circuits. The frame stops moving once the recursion
// reaches the call that bound the arguments, so a revisit keys as the first
// visit did.
func TestForwardingFrameCycleTerminates(t *testing.T) {
	meta := exSweepMeta()
	entry := sweepEdge(meta, "main", "app", "R", "app", "", "main.go:5:2", sweepIdent(meta, "pa"), sweepLit(meta, `"/r"`))
	entry.ParamArgMap = map[string]metadata.CallArgument{"g": *sweepIdent(meta, "pa"), "p": *sweepLit(meta, `"/r"`)}
	self := sweepEdge(meta, "R", "app", "R", "app", "", "r.go:1:30", sweepIdent(meta, "g"), sweepIdent(meta, "p"))
	self.ParamArgMap = map[string]metadata.CallArgument{"g": *sweepIdent(meta, "g"), "p": *sweepIdent(meta, "p")}

	root := &TrackerNode{key: "main"}
	n1 := &TrackerNode{CallGraphEdge: entry, Parent: root}
	n2 := &TrackerNode{CallGraphEdge: self, Parent: n1}
	n3 := &TrackerNode{CallGraphEdge: self, Parent: n2}
	root.Children = []*TrackerNode{n1}
	n1.Children = []*TrackerNode{n2}
	n2.Children = []*TrackerNode{n3}
	n3.Children = []*TrackerNode{n2} // back to an ancestor

	ext := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), &APISpecConfig{})
	var routes []*RouteInfo
	visited := map[string]bool{}
	done := make(chan struct{})
	go func() {
		ext.traverseForRoutesWithVisited(root, fwdFrame{}, "", nil, nil, nil, &routes, visited)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the walk did not terminate over a forwarding cycle")
	}
	if len(visited) != 4 {
		t.Errorf("visited %d keys over a 4-node cycle, want 4: %v", len(visited), visited)
	}
}

// mixedInvocations builds the tree of a forwarding call that also passes a
// value of its own —
//
//	func UInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
//	func UFwd(g *gin.RouterGroup, p string)   { UInner(g, p) }
//	func Top(g *gin.RouterGroup)              { UFwd(g, "/a"); UFwd(g, "/b") }
//	Top(ga); Top(gb)
//
// — and returns its root and the four g.GET nodes, indexed [Top][UFwd]. Only
// the Top and UFwd call sites differ; every edge below them is shared.
func mixedInvocations(meta *metadata.Metadata) (root *TrackerNode, gets [2][2]*TrackerNode) {
	innerEdge := sweepEdge(meta, "UFwd", "app", "UInner", "app", "", "fwd.go:2:45",
		sweepIdent(meta, "g"), sweepIdent(meta, "p"))
	innerEdge.ParamArgMap = map[string]metadata.CallArgument{
		"g": *sweepIdent(meta, "g"),
		"p": *sweepIdent(meta, "p"),
	}
	getEdge := sweepEdge(meta, "UInner", "app", "GET", "gin", "RouterGroup", "fwd.go:1:45",
		sweepIdent(meta, "p"), sweepIdent(meta, "h"))
	var fwdEdges [2]*metadata.CallGraphEdge
	for j, path := range []string{`"/a"`, `"/b"`} {
		pos := []string{"top.go:1:40", "top.go:1:56"}[j]
		fwdEdges[j] = sweepEdge(meta, "Top", "app", "UFwd", "app", "", pos,
			sweepIdent(meta, "g"), sweepLit(meta, path))
		fwdEdges[j].ParamArgMap = map[string]metadata.CallArgument{
			"g": *sweepIdent(meta, "g"),
			"p": *sweepLit(meta, path),
		}
	}

	root = &TrackerNode{key: "main"}
	for i, group := range []string{"ga", "gb"} {
		pos := []string{"main.go:10:2", "main.go:11:2"}[i]
		topEdge := sweepEdge(meta, "main", "app", "Top", "app", "", pos, sweepIdent(meta, group))
		topEdge.ParamArgMap = map[string]metadata.CallArgument{"g": *sweepIdent(meta, group)}
		top := &TrackerNode{CallGraphEdge: topEdge, Parent: root}
		root.Children = append(root.Children, top)
		for j := range fwdEdges {
			fwd := &TrackerNode{CallGraphEdge: fwdEdges[j], Parent: top}
			inner := &TrackerNode{CallGraphEdge: innerEdge, Parent: fwd}
			get := &TrackerNode{CallGraphEdge: getEdge, Parent: inner}
			inner.Children = []*TrackerNode{get}
			fwd.Children = []*TrackerNode{inner}
			top.Children = append(top.Children, fwd)
			gets[i][j] = get
		}
	}
	return root, gets
}

// TestForwardingFrameChainsMixedCalls: a call that forwards one argument and
// passes another of its own belongs to two frames, and the registration below
// it is a different route for every combination of the two. Keyed by the frame
// above alone, UFwd(g, "/b") was the same visit as UFwd(g, "/a") and /b was
// never walked; keyed by the UFwd call alone, Top(gb) would be Top(ga).
func TestForwardingFrameChainsMixedCalls(t *testing.T) {
	meta := exSweepMeta()
	root, gets := mixedInvocations(meta)
	ext := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), &APISpecConfig{})

	var routes []*RouteInfo
	visited := map[string]bool{}
	ext.traverseForRoutesWithVisited(root, fwdFrame{}, "", nil, nil, nil, &routes, visited)
	n := 0
	for key := range visited {
		if strings.HasPrefix(key, gets[0][0].GetKey()+"@") {
			n++
		}
	}
	if n != 4 {
		t.Errorf("g.GET visited %d times, want once per Top and UFwd call; visited = %v", n, visited)
	}

	// The same chain composed twice is one frame, so a copy of a subtree the
	// walk already finished is still deduplicated.
	top := gets[0][0].Parent.Parent.Parent
	_, topFrame := ext.forwardingFrames(top, fwdFrame{at: root})
	_, a1 := ext.forwardingFrames(gets[0][0].Parent.Parent, topFrame)
	_, a2 := ext.forwardingFrames(gets[0][0].Parent.Parent, topFrame)
	if a1 != a2 || a1.id == 0 {
		t.Errorf("one chain composed twice gave %+v and %+v, want the same interned frame", a1, a2)
	}
}

// TestForwardingFrameMixedCycleTerminates: a function that forwards one
// argument to itself and adds another extends its frame on every lap, so the
// chain is capped or a walk over the cycle never repeats a key.
func TestForwardingFrameMixedCycleTerminates(t *testing.T) {
	meta := exSweepMeta()
	entry := sweepEdge(meta, "main", "app", "R", "app", "", "main.go:5:2", sweepIdent(meta, "pa"), sweepLit(meta, `"/r"`))
	entry.ParamArgMap = map[string]metadata.CallArgument{"g": *sweepIdent(meta, "pa"), "p": *sweepLit(meta, `"/r"`)}
	self := sweepEdge(meta, "R", "app", "R", "app", "", "r.go:1:30", sweepIdent(meta, "g"), sweepLit(meta, `"/x"`))
	self.ParamArgMap = map[string]metadata.CallArgument{"g": *sweepIdent(meta, "g"), "p": *sweepLit(meta, `"/x"`)}

	root := &TrackerNode{key: "main"}
	n1 := &TrackerNode{CallGraphEdge: entry, Parent: root}
	n2 := &TrackerNode{CallGraphEdge: self, Parent: n1}
	n3 := &TrackerNode{CallGraphEdge: self, Parent: n2}
	root.Children = []*TrackerNode{n1}
	n1.Children = []*TrackerNode{n2}
	n2.Children = []*TrackerNode{n3}
	n3.Children = []*TrackerNode{n2} // back to an ancestor

	ext := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), &APISpecConfig{})
	var routes []*RouteInfo
	visited := map[string]bool{}
	done := make(chan struct{})
	go func() {
		ext.traverseForRoutesWithVisited(root, fwdFrame{}, "", nil, nil, nil, &routes, visited)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the walk did not terminate over a cycle that forwards and adds")
	}
	if len(visited) > 2*maxFrameLinks+4 {
		t.Errorf("visited %d keys over a 4-node cycle, want the chain capped: %v", len(visited), visited)
	}
}

// TestForwardsParamReadsExpressions: a parameter read inside an argument
// expression is forwarded too, and the expression is the call's own addition.
// A selector's field name is not a read, so `x.p` forwards only when x does.
func TestForwardsParamReadsExpressions(t *testing.T) {
	meta := exSweepMeta()
	_, _, gets := forwardedInvocations(meta)
	inner := gets[0].Parent // bound by PartFwd: g, p

	expr := func(kind string, x, y *metadata.CallArgument) *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(kind)
		a.X, a.Fun = x, y
		return a
	}
	sel := func(x *metadata.CallArgument, field string) *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(metadata.KindSelector)
		a.X, a.Sel = x, sweepIdent(meta, field)
		return a
	}
	for _, tc := range []struct {
		name          string
		arg           *metadata.CallArgument
		forwards, own bool
	}{
		{"concatenated parameters", expr(metadata.KindBinary, sweepIdent(meta, "p"), sweepLit(meta, `"/x"`)), true, true},
		{"field of a parameter", sel(sweepIdent(meta, "g"), "prefix"), true, true},
		{"parameter-named field of a local", sel(sweepIdent(meta, "local"), "p"), false, true},
		{"expression over locals", expr(metadata.KindBinary, sweepIdent(meta, "a"), sweepIdent(meta, "b")), false, true},
	} {
		node := &TrackerNode{
			CallGraphEdge: sweepEdge(meta, "PartInner", "app", "GET", "gin", "RouterGroup", "fwd.go:1:70", tc.arg),
			Parent:        inner,
		}
		if forwards, own := forwardsParam(node); forwards != tc.forwards || own != tc.own {
			t.Errorf("%s: forwards=%v adds=%v, want %v %v", tc.name, forwards, own, tc.forwards, tc.own)
		}
	}
}

// pickedInvocations builds the tree of forward-only calls that pass on
// different parameters of one frame —
//
//	func BInner(g *gin.RouterGroup, p string)  { g.GET(p, h) }
//	func BFwd(g *gin.RouterGroup, p string)    { BInner(g, p) }
//	func BTop(g *gin.RouterGroup, a, b string) { BFwd(g, picks[0]); BFwd(g, picks[1]) }
//	BTop(pa, "/a", "/b")
//
// — and returns its root and the g.GET node beneath each BFwd call.
func pickedInvocations(meta *metadata.Metadata, picks [2]string) (root *TrackerNode, gets [2]*TrackerNode) {
	innerEdge := sweepEdge(meta, "BFwd", "app", "BInner", "app", "", "fwd.go:2:45",
		sweepIdent(meta, "g"), sweepIdent(meta, "p"))
	innerEdge.ParamArgMap = map[string]metadata.CallArgument{
		"g": *sweepIdent(meta, "g"),
		"p": *sweepIdent(meta, "p"),
	}
	getEdge := sweepEdge(meta, "BInner", "app", "GET", "gin", "RouterGroup", "fwd.go:1:45",
		sweepIdent(meta, "p"), sweepIdent(meta, "h"))
	topEdge := sweepEdge(meta, "main", "app", "BTop", "app", "", "main.go:10:2",
		sweepIdent(meta, "pa"), sweepLit(meta, `"/a"`), sweepLit(meta, `"/b"`))
	topEdge.ParamArgMap = map[string]metadata.CallArgument{
		"g": *sweepIdent(meta, "pa"),
		"a": *sweepLit(meta, `"/a"`),
		"b": *sweepLit(meta, `"/b"`),
	}

	root = &TrackerNode{key: "main"}
	top := &TrackerNode{CallGraphEdge: topEdge, Parent: root}
	root.Children = []*TrackerNode{top}
	for i, pick := range picks {
		pos := []string{"top.go:1:50", "top.go:1:66"}[i]
		fwdEdge := sweepEdge(meta, "BTop", "app", "BFwd", "app", "", pos,
			sweepIdent(meta, "g"), sweepIdent(meta, pick))
		fwdEdge.ParamArgMap = map[string]metadata.CallArgument{
			"g": *sweepIdent(meta, "g"),
			"p": *sweepIdent(meta, pick),
		}
		fwd := &TrackerNode{CallGraphEdge: fwdEdge, Parent: top}
		inner := &TrackerNode{CallGraphEdge: innerEdge, Parent: fwd}
		get := &TrackerNode{CallGraphEdge: getEdge, Parent: inner}
		inner.Children = []*TrackerNode{get}
		fwd.Children = []*TrackerNode{inner}
		top.Children = append(top.Children, fwd)
		gets[i] = get
	}
	return root, gets
}

// TestForwardingFrameBindsForwardOnlyCalls: forward-only calls share their
// parent's frame, so the parameters they pass on are part of the identity.
// BFwd(g, a) and BFwd(g, b) are two routes below one BTop frame; keyed by the
// frame alone the second was never walked. BFwd(g, a) twice is one route and
// stays one visit.
func TestForwardingFrameBindsForwardOnlyCalls(t *testing.T) {
	for _, tc := range []struct {
		picks [2]string
		want  int
	}{
		{[2]string{"a", "b"}, 2},
		{[2]string{"a", "a"}, 1},
	} {
		meta := exSweepMeta()
		root, gets := pickedInvocations(meta, tc.picks)
		ext := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), &APISpecConfig{})

		var routes []*RouteInfo
		visited := map[string]bool{}
		ext.traverseForRoutesWithVisited(root, fwdFrame{}, "", nil, nil, nil, &routes, visited)
		n := 0
		for key := range visited {
			if strings.HasPrefix(key, gets[0].GetKey()+"@") {
				n++
			}
		}
		if n != tc.want {
			t.Errorf("picks %v: g.GET visited %d times, want %d; visited = %v", tc.picks, n, tc.want, visited)
		}
	}
}

// TestForwardingFrameSwapCycleTerminates: a function that forwards its
// parameters to itself in swapped order rebinds on every lap, and the walk
// still stops because the bindings repeat.
func TestForwardingFrameSwapCycleTerminates(t *testing.T) {
	meta := exSweepMeta()
	entry := sweepEdge(meta, "main", "app", "R", "app", "", "main.go:5:2",
		sweepIdent(meta, "pa"), sweepLit(meta, `"/r"`), sweepLit(meta, `"/s"`))
	entry.ParamArgMap = map[string]metadata.CallArgument{
		"g": *sweepIdent(meta, "pa"),
		"p": *sweepLit(meta, `"/r"`),
		"q": *sweepLit(meta, `"/s"`),
	}
	self := sweepEdge(meta, "R", "app", "R", "app", "", "r.go:1:30",
		sweepIdent(meta, "g"), sweepIdent(meta, "q"), sweepIdent(meta, "p"))
	self.ParamArgMap = map[string]metadata.CallArgument{
		"g": *sweepIdent(meta, "g"),
		"p": *sweepIdent(meta, "q"),
		"q": *sweepIdent(meta, "p"),
	}

	root := &TrackerNode{key: "main"}
	n1 := &TrackerNode{CallGraphEdge: entry, Parent: root}
	n2 := &TrackerNode{CallGraphEdge: self, Parent: n1}
	n3 := &TrackerNode{CallGraphEdge: self, Parent: n2}
	root.Children = []*TrackerNode{n1}
	n1.Children = []*TrackerNode{n2}
	n2.Children = []*TrackerNode{n3}
	n3.Children = []*TrackerNode{n2} // back to an ancestor

	ext := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), &APISpecConfig{})
	var routes []*RouteInfo
	visited := map[string]bool{}
	done := make(chan struct{})
	go func() {
		ext.traverseForRoutesWithVisited(root, fwdFrame{}, "", nil, nil, nil, &routes, visited)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the walk did not terminate over a cycle that swaps its parameters")
	}
	if len(ext.fwdBindings) > 2 {
		t.Errorf("%d bindings interned over a swap cycle, want 2: %v", len(ext.fwdBindings), ext.fwdBindings)
	}
}

// TestForwardingFrameCapKeepsNewestCalls: a chain at maxFrameLinks makes room
// by dropping its oldest call, never the one being added. The newest call is
// the one nearest the registration, and two invocations nine forward-and-add
// calls deep that differ only there — Fwd(g, "/a") and Fwd(g, "/b") — kept one
// identity while the cap discarded it.
func TestForwardingFrameCapKeepsNewestCalls(t *testing.T) {
	ext := NewExtractor(NewMockTrackerTree(exSweepMeta(), metadata.TrackerLimits{}), &APISpecConfig{})
	node := func(k string) *TrackerNode { return &TrackerNode{key: k} }
	chain := func(keys ...string) fwdFrame {
		f := fwdFrame{at: node(keys[0])}
		for _, k := range keys[1:] {
			f = ext.composeFrame(f, node(k))
		}
		return f
	}
	deep := []string{"main", "D2", "D3", "D4", "D5", "D6", "D7", "D8", "D9"}
	full := chain(deep...)
	if full.links != maxFrameLinks {
		t.Fatalf("chain of %d calls has %d links, want it at the cap %d", len(deep), full.links, maxFrameLinks)
	}

	a := ext.composeFrame(full, node("Fwd@a"))
	b := ext.composeFrame(full, node("Fwd@b"))
	if a.identity() == b.identity() {
		t.Errorf("two calls past the cap share identity %q: the newest call was dropped", a.identity())
	}
	if a.links != maxFrameLinks {
		t.Errorf("a chain past the cap has %d links, want %d", a.links, maxFrameLinks)
	}
	if again := ext.composeFrame(full, node("Fwd@a")); again.identity() != a.identity() {
		t.Errorf("one call composed twice past the cap gave %q and %q, want one frame", a.identity(), again.identity())
	}

	// The trimmed chain is the one the newest calls alone would have built,
	// so two chains that differ only in a call beyond the cap name one frame.
	alt := chain(append([]string{"other"}, deep[1:]...)...)
	if got := ext.composeFrame(alt, node("Fwd@a")); got.identity() != a.identity() {
		t.Errorf("chains differing only past the cap gave %q and %q, want one frame", got.identity(), a.identity())
	}
}

// TestVisitKeyNamesTheInvocationOfAHeldValue pins the visit identity of issue
// #1247: `q := r.With(mw); q.Get(p, h)` in a helper hangs the Get under the
// helper's one With call, so what tells two calls of the helper apart sits
// above the Get's parent.
func TestVisitKeyNamesTheInvocationOfAHeldValue(t *testing.T) {
	meta := exSweepMeta()
	with := sweepEdge(meta, "reg", "app", "With", "chi", "Router", "reg.go:2:7", sweepIdent(meta, "mw"))
	get := sweepEdge(meta, "reg", "app", "Get", "chi", "Router", "reg.go:3:2", sweepIdent(meta, "p"), sweepIdent(meta, "h"))

	root := &TrackerNode{key: "main"}
	var regs, gets [2]*TrackerNode
	for i, path := range []string{`"/a"`, `"/b"`} {
		call := sweepEdge(meta, "main", "app", "reg", "app", "", []string{"main.go:10:2", "main.go:11:2"}[i], sweepLit(meta, path))
		call.ParamArgMap = map[string]metadata.CallArgument{"p": *sweepLit(meta, path)}
		regs[i] = &TrackerNode{CallGraphEdge: call, Parent: root}
		gets[i] = &TrackerNode{CallGraphEdge: get, Parent: &TrackerNode{CallGraphEdge: with, Parent: regs[i]}}
	}

	for i := range gets {
		if got := frameEntry(gets[i]); got != TrackerNodeInterface(regs[i]) {
			t.Errorf("call %d: the Get's function was entered through %v, want the reg call", i, got)
		}
		if forwards, _ := forwardsParam(gets[i]); !forwards {
			t.Errorf("call %d: the Get's p is not read as reg's parameter", i)
		}
	}
	if visitKey(gets[0], fwdFrame{}, "") == visitKey(gets[1], fwdFrame{}, "") {
		t.Error("two calls of the helper share one visit key for its Get")
	}
}
