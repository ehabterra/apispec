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

package metadata

import (
	"go/ast"
	"go/types"
	"testing"
)

// A parenthesised receiver that is a type conversion — `(Router(r)).GET(…)` —
// is a CallExpr in the AST, but a conversion records no call-graph edge. The
// chained-call branch took whichever edge happened to be last in CallGraph as
// the parent, which panicked on an empty graph and linked an unrelated earlier
// call otherwise (issue #884).
func TestParenthesisedConversionReceiverHasNoChainParent(t *testing.T) {
	meta := convertReceiverMeta(t, `package p

type Router struct{}

func (r Router) GET(p string, h func()) {}
func h() {}

func main() {
	var r Router
	(Router(r)).GET("/x", h)
}
`)
	if get := edgeByCallee(t, meta, "GET"); get.ChainParent != nil {
		t.Errorf("(Router(r)).GET linked ChainParent to %s, want nil",
			meta.StringPool.GetString(get.ChainParent.Callee.Name))
	}
}

// With an earlier edge already in the graph, the same receiver must not link
// the conversion to it.
func TestParenthesisedConversionReceiverDoesNotLinkEarlierEdge(t *testing.T) {
	meta := convertReceiverMeta(t, `package p

type Router struct{}

func (r Router) GET(p string, h func()) {}
func h() {}
func prior() {}

func main() {
	var r Router
	prior()
	(Router(r)).GET("/x", h)
}
`)
	if get := edgeByCallee(t, meta, "GET"); get.ChainParent != nil {
		t.Errorf("(Router(r)).GET linked ChainParent to %s, want nil",
			meta.StringPool.GetString(get.ChainParent.Callee.Name))
	}
}

// convertReceiverMeta runs metadata generation and turns a panic into a test
// failure, so the empty-graph case reports the crash rather than aborting the
// test binary.
func convertReceiverMeta(t *testing.T, src string) *Metadata {
	t.Helper()
	var meta *Metadata
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("metadata generation panicked: %v", r)
			}
		}()
		meta = metadataFor(t, src)
	}()
	return meta
}

// A parenthesised receiver that IS a call keeps the link: the group call is
// the chained call's parent.
func TestParenthesisedReceiverLinksChainParent(t *testing.T) {
	meta := metadataFor(t, `package p

type Router struct{}

func (r *Router) Group(p string) *Router { return r }
func (r *Router) GET(p string, h func()) {}
func h() {}

func main() {
	r := &Router{}
	(r.Group("/v1")).GET("/a", h)
}
`)
	get := edgeByCallee(t, meta, "GET")
	group := edgeByCallee(t, meta, "Group")
	if get.ChainParent == nil {
		t.Fatal("(r.Group(\"/v1\")).GET has no ChainParent")
	}
	if got := meta.StringPool.GetString(get.ChainParent.Callee.Name); got != "Group" ||
		get.ChainParent.Position != group.Position {
		t.Errorf("ChainParent = %s@%d, want Group@%d", got, get.ChainParent.Position, group.Position)
	}
	if get.ChainRoot != "r" || get.ChainDepth != 1 {
		t.Errorf("ChainRoot = %q, ChainDepth = %d, want r and 1", get.ChainRoot, get.ChainDepth)
	}
}

// Every link of a chain but the last is met twice, so the receiver's edge can
// already be in calleeMap when the chained call is built. The early return must
// hand back that existing edge, not whichever edge was appended last.
func TestParenthesisedReceiverLinksPreExistingEdge(t *testing.T) {
	file, info, fset := sweepTypeCheck(t, `package p

type Router struct{}

func (r *Router) Group(p string) *Router { return r }
func (r *Router) GET(p string, h func()) {}
func h() {}
func other() {}

func main() {
	r := &Router{}
	(r.Group("/v1")).GET("/a", h)
	other()
}
`)
	meta := sweepMeta()
	fileToInfo := map[*ast.File]*types.Info{file: info}

	var groupCall, getCall, otherCall *ast.CallExpr
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			if fun.Name == "other" {
				otherCall = call
			}
		case *ast.SelectorExpr:
			switch fun.Sel.Name {
			case "Group":
				groupCall = call
			case "GET":
				getCall = call
			}
		}
		return true
	})
	if groupCall == nil || getCall == nil || otherCall == nil {
		t.Fatal("calls not found")
	}

	calleeMap := map[string]*CallGraphEdge{}
	argMap := map[string]*CallArgument{}
	process := func(call *ast.CallExpr) {
		processCallExpression(call, file, nil, "p", nil, fileToInfo, nil, fset, meta, info, calleeMap, argMap)
	}
	process(groupCall)
	process(otherCall)
	process(getCall)

	get := edgeByCallee(t, meta, "GET")
	if get.ChainParent == nil {
		t.Fatal("GET has no ChainParent; want the pre-existing Group edge")
	}
	if got := meta.StringPool.GetString(get.ChainParent.Callee.Name); got != "Group" {
		t.Errorf("ChainParent = %s, want the pre-existing Group edge", got)
	}
	if get.ChainRoot != "r" || get.ChainDepth != 1 {
		t.Errorf("ChainRoot = %q, ChainDepth = %d, want r and 1", get.ChainRoot, get.ChainDepth)
	}
}

func edgeByCallee(t *testing.T, meta *Metadata, name string) *CallGraphEdge {
	t.Helper()
	for i := range meta.CallGraph {
		if e := &meta.CallGraph[i]; meta.StringPool.GetString(e.Callee.Name) == name {
			return e
		}
	}
	t.Fatalf("no %s edge in the call graph", name)
	return nil
}
