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

	t.Run("the frame is the call that bound the forwarded arguments", func(t *testing.T) {
		for i, get := range gets {
			rootFrame := forwardingFrame(root, nil)
			fwdFrame := forwardingFrame(fwds[i], rootFrame)
			innerFrame := forwardingFrame(get.Parent, fwdFrame)
			if got := forwardingFrame(get, innerFrame); got != TrackerNodeInterface(fwds[i]) {
				t.Errorf("invocation %d: GET's frame is %q, want the PartFwd call %q", i, got.GetKey(), fwds[i].GetKey())
			}
		}
	})

	t.Run("the two registrations key apart, and only through the frame", func(t *testing.T) {
		if visitKey(gets[0], nil, "") != visitKey(gets[1], nil, "") {
			t.Fatal("fixture: the registrations already differ without a frame")
		}
		if visitKey(gets[0], fwds[0], "") == visitKey(gets[1], fwds[1], "") {
			t.Error("two invocations of PartFwd share one visit key for g.GET")
		}
	})

	t.Run("the walk visits both registrations", func(t *testing.T) {
		ext := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), &APISpecConfig{})
		var routes []*RouteInfo
		visited := map[string]bool{}
		ext.traverseForRoutesWithVisited(root, nil, "", nil, nil, nil, &routes, visited)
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
	if got := forwardingFrame(lit, fwds[0]); got != TrackerNodeInterface(lit) {
		t.Errorf("a call passing only its own values took frame %q", got.GetKey())
	}
	if visitKey(lit, forwardingFrame(lit, fwds[0]), "") != visitKey(lit, nil, "") {
		t.Error("a call that forwards nothing changed its visit key")
	}

	// The parent call was made FROM PartInner, the function the node is
	// written in, so it cannot be the call that entered it: its `p` is a
	// different variable with the same name.
	sibling := sweepEdge(meta, "PartInner", "app", "Other", "app", "", "fwd.go:1:10", sweepLit(meta, `"x"`))
	sibling.ParamArgMap = map[string]metadata.CallArgument{"p": *sweepLit(meta, `"x"`)}
	under := &TrackerNode{CallGraphEdge: sibling, Parent: inner}
	named := &TrackerNode{CallGraphEdge: gets[0].CallGraphEdge, Parent: under}
	if forwardsParam(named) {
		t.Error("a parent made from the node's own function was read as binding its parameter")
	}

	// The root has no parent to bind anything, and a walk root has no frame.
	if got := forwardingFrame(fwds[0], nil); got != TrackerNodeInterface(fwds[0]) {
		t.Errorf("a node walked without a parent frame took frame %q", got.GetKey())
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
		ext.traverseForRoutesWithVisited(root, nil, "", nil, nil, nil, &routes, visited)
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
