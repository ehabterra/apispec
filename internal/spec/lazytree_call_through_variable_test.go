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

// A function called through a variable that is not pinned to it (its address is
// taken here) is followed below a route only, when the
// tree knows which calls register one. A tree that is only drawn does not, and
// shows the whole graph.
func TestCallThroughVariableFollowedBelowRoute(t *testing.T) {
	meta := typedMeta(t, `package main

func handle(f func()) {}
func leaf()           {}
func target()         { leaf() }
func handler()        { f := target; keep(&f); f() }
func keep(f *func())  {}

func main() {
	handle(handler)
	f := target
	keep(&f)
	f()
}
`)
	leaves := func(opts ...LazyTreeOption) int {
		count := 0
		var walk func(nodes []TrackerNodeInterface)
		walk = func(nodes []TrackerNodeInterface) {
			for _, n := range nodes {
				if e := n.GetEdge(); n.GetArgument() == nil && e != nil && getString(meta, e.Callee.Name) == "leaf" {
					count++
				}
				walk(n.GetChildren())
			}
		}
		walk(NewLazyTree(meta, metadata.TrackerLimits{
			MaxNodesPerTree: 1000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100, MaxNestedArgsDepth: 100, MaxRecursionDepth: 100,
		}, opts...).GetRoots())
		return count
	}
	if got := leaves(); got != 2 {
		t.Errorf("without a route matcher leaf is reached %d times, want 2", got)
	}
	registers := WithTerminalRouteMatcher(func(e *metadata.CallGraphEdge) bool { return getString(meta, e.Callee.Name) == "handle" })
	if got := leaves(registers); got != 1 {
		t.Errorf("with a route matcher leaf is reached %d times, want 1 (in the handler)", got)
	}
}
