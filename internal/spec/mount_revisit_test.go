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

// TestHandleMountNodeRevisitIsTheMountCall pins the re-visit decision of issue
// #690. The tracker reaches a mount again through the argument nodes of its own
// call, with its prefix already applied, and that visit must not join twice. A
// nested mount whose prefix renders the same text is a different call and must
// join. The decision used to compare the path text, which cannot tell the two
// apart: `/v1` under `/v1`, or two unresolved `{path}` prefixes, collapsed.
func TestHandleMountNodeRevisitIsTheMountCall(t *testing.T) {
	newExtractor := func() (*Extractor, *metadata.Metadata) {
		meta := exSweepMeta()
		tree := NewMockTrackerTree(meta, metadata.TrackerLimits{})
		ext := NewExtractor(tree, &APISpecConfig{Framework: FrameworkConfig{
			MountPatterns: []MountPattern{{
				CallRegex:      "^Group$",
				IsMount:        true,
				PathFromArg:    true,
				RouterArgIndex: -1,
			}},
		}})
		return ext, meta
	}
	group := func(meta *metadata.Metadata, path string) *metadata.CallGraphEdge {
		return sweepEdge(meta, "main", "app", "Group", "gin", "RouterGroup", "", sweepLit(meta, `"`+path+`"`))
	}
	leaf := func(meta *metadata.Metadata) *TrackerNode {
		return sweepNode(sweepEdge(meta, "main", "app", "Use", "gin", "RouterGroup", ""))
	}
	walk := func(ext *Extractor, root *TrackerNode) map[string]bool {
		var routes []*RouteInfo
		visited := map[string]bool{}
		ext.traverseForRoutesWithVisited(root, fwdFrame{}, "", nil, nil, nil, &routes, visited)
		return visited
	}
	link := func(parent *TrackerNode, children ...*TrackerNode) *TrackerNode {
		for _, c := range children {
			c.Parent = parent
		}
		parent.Children = append(parent.Children, children...)
		return parent
	}

	t.Run("a nested mount with the same prefix joins", func(t *testing.T) {
		ext, meta := newExtractor()
		l := leaf(meta)
		root := link(sweepNode(group(meta, "/v1")), link(sweepNode(group(meta, "/v1")), l))

		visited := walk(ext, root)

		if !visited[visitKey(l, fwdFrame{}, "/v1/v1")] {
			t.Errorf("the leaf was not reached under /v1/v1; visited = %v", visited)
		}
		if visited[visitKey(l, fwdFrame{}, "/v1")] {
			t.Error("the nested /v1 was taken for a re-visit of its parent")
		}
	})

	t.Run("the mount's own argument node is a re-visit", func(t *testing.T) {
		ext, meta := newExtractor()
		l := leaf(meta)
		outer := group(meta, "/v1")
		// The argument node carries the mount's own call edge: the tracker hangs
		// a mount's arguments (chi Route's FuncLit, a Mount's sub-router) under it.
		arg := &TrackerNode{key: "arg", CallGraphEdge: outer, CallArgument: outer.Args[0]}
		root := link(sweepNode(outer), link(arg, l))

		visited := walk(ext, root)

		if !visited[visitKey(l, fwdFrame{}, "/v1")] {
			t.Errorf("the leaf was not reached under /v1; visited = %v", visited)
		}
		if visited[visitKey(l, fwdFrame{}, "/v1/v1")] {
			t.Error("the re-visit applied the mount's prefix a second time")
		}
	})

	t.Run("a sibling mount after a nested one is decided afresh", func(t *testing.T) {
		ext, meta := newExtractor()
		l := leaf(meta)
		l.key = "leaf2"
		first := link(sweepNode(group(meta, "/v1")), link(sweepNode(group(meta, "/v1")), leaf(meta)))
		second := sweepNode(group(meta, "/v1"))
		second.key = "second" // distinct from first, which the mock keys by callee
		link(second, l)
		root := link(&TrackerNode{key: "main"}, first, second)

		visited := walk(ext, root)

		if ext.mountEdge != nil {
			t.Error("the walk left a mount edge behind")
		}
		if !visited[visitKey(l, fwdFrame{}, "/v1")] {
			t.Errorf("the sibling's leaf was not reached under /v1; visited = %v", visited)
		}
	})
}

// keyNode is a fakeNode with a key and, for an argument node, an argument:
// all visitKey reads.
type keyNode struct {
	fakeNode
	key string
	arg *metadata.CallArgument
}

func (k *keyNode) GetKey() string                      { return k.key }
func (k *keyNode) GetArgument() *metadata.CallArgument { return k.arg }

// TestVisitKeyCarriesTheInvocationOfAnArgument pins issue #639's part of the
// walk's visit identity. One Mount call is reached beneath several helper
// invocations, and what hangs from its router argument depends on which: the
// copy of the argument, and of anything beneath it, is told apart by the
// call's own parent. A call beneath a call keeps the key it had.
func TestVisitKeyCarriesTheInvocationOfAnArgument(t *testing.T) {
	arg := &metadata.CallArgument{}
	mountedUnder := func(invocation string) (mountArg, producer, call *keyNode) {
		inv := &keyNode{key: invocation}
		mount := &keyNode{key: "Mount@sub.go:3", fakeNode: fakeNode{parent: inv}}
		mountArg = &keyNode{key: "s@sub.go:3", arg: arg, fakeNode: fakeNode{parent: mount}}
		producer = &keyNode{key: "NewRouter@sub.go:2", fakeNode: fakeNode{parent: mountArg}}
		call = &keyNode{key: "Get@sub.go:4", fakeNode: fakeNode{parent: mount}}
		return mountArg, producer, call
	}
	argA, prodA, callA := mountedUnder("Sub@main.go:10")
	argB, prodB, callB := mountedUnder("Sub@main.go:12")

	if visitKey(argA, fwdFrame{}, "/sub") == visitKey(argB, fwdFrame{}, "/sub") {
		t.Error("a Mount's argument beneath two invocations shares one visit key")
	}
	if visitKey(prodA, fwdFrame{}, "/sub") == visitKey(prodB, fwdFrame{}, "/sub") {
		t.Error("a node beneath a Mount's argument shares one visit key across two invocations")
	}
	if got, want := visitKey(callA, fwdFrame{}, "/sub"), "Get@sub.go:4@/sub|Mount@sub.go:3"; got != want {
		t.Errorf("a call beneath a call: visit key %q, want %q", got, want)
	}
	if visitKey(callA, fwdFrame{}, "/sub") != visitKey(callB, fwdFrame{}, "/sub") {
		t.Error("a call beneath a call changed its key with the invocation above")
	}
}
