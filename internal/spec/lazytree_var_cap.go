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

	"github.com/ehabterra/apispec/internal/metadata"
)

// Calls that reach a node through a function variable have a child limit of
// their own, as their nodes have their own instance count (see
// instanceCountVar). `hf := m.HandleFunc; hf(…)` is such a call, and
// `f := regA; f(m)` also puts what regA registers among the calls on m.
// Counted with the others, they took the places of a router's own routes under
// MaxChildrenPerNode, or were left without one.

// movedCall is a call listed beneath a node that is not its function's.
type movedCall struct {
	node int32
	edge *metadata.CallGraphEdge
}

// noteVarMoved marks the calls that only a variable call moves beneath a node.
// One that an ordinary call moves there too is counted as before; a call for
// another copy of the producer (`a, b := mk(), mk()`) moves it elsewhere. The
// node is the producer's, or the frame of the argument (see bindingFrame).
func (t *LazyTree) noteVarMoved(claims []paramClaim, places []returnPlace) {
	nodes := func(i int) []string {
		return []string{places[i].key, strings.TrimPrefix(claims[i].bind.arg.ID(), "*")}
	}
	for i, c := range claims {
		if c.forward != nil || !c.bind.edge.ThroughVariable {
			continue
		}
		if t.varMoved == nil {
			t.varMoved = map[movedCall]bool{}
		}
		for _, key := range nodes(i) {
			for _, e := range c.edges {
				t.varMoved[movedCall{t.internKey(key), e}] = true
			}
		}
	}
	if t.varMoved == nil {
		return
	}
	copies := map[*metadata.CallGraphEdge][]returnPlace{} // that variable calls move an edge to
	for i, c := range claims {
		if c.forward != nil || !c.bind.edge.ThroughVariable {
			continue
		}
		for _, e := range c.edges {
			copies[e] = append(copies[e], places[i])
		}
	}
	for i, c := range claims {
		if c.forward != nil || c.bind.edge.ThroughVariable {
			continue
		}
		for _, key := range nodes(i) {
			if node, ok := t.keyIDs[key]; ok {
				for _, e := range c.edges {
					if elsewhere(copies[e], places[i]) {
						continue
					}
					delete(t.varMoved, movedCall{node, e})
				}
			}
		}
	}
}

// elsewhere reports whether place is another copy of every producer in copies
// that shares its key.
func elsewhere(copies []returnPlace, place returnPlace) bool {
	return slices.ContainsFunc(copies, func(c returnPlace) bool { return c.key == place.key }) &&
		!slices.ContainsFunc(copies, func(c returnPlace) bool { return samePlace(c, place) })
}

// countsAsVariable reports whether the call spec lists beneath n is counted
// against the limit of the calls that came through a variable.
func (n *LazyNode) countsAsVariable(spec childSpec) bool {
	return spec.edge != nil && (spec.edge.ThroughVariable || n.tree.varMoved[movedCall{n.key, spec.edge}])
}
