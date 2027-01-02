// Copyright 2027 Ehab Terra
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

	"github.com/ehabterra/apispec/internal/metadata"
)

// wiresNothing reports whether the function that makes this call sets up no
// route, no mount and no middleware, itself or through what it calls. All three
// come from the framework's patterns. A chain in such a
// function (`NewBuilder(w, r).WithStatus(401).Write()`) is then read once from
// the function, and not again below each of its links (issue #1297). Where
// routes are set up, the links carry what is chained onto a registration, and
// every listing stays.
func (e *Extractor) wiresNothing(meta *metadata.Metadata) func(*metadata.CallGraphEdge) bool {
	var wires map[string]bool
	return func(edge *metadata.CallGraphEdge) bool {
		if wires == nil {
			wires = e.reachSet(meta, "wiring", func(c *metadata.CallGraphEdge) bool {
				node := edgeOnlyNode{edge: c}
				if e.executeRoutePattern(node, &RouteInfo{Metadata: meta}) {
					return true
				}
				if _, mounts := e.executeMountPattern(node); mounts {
					return true
				}
				return slices.ContainsFunc(e.securityMatchers, func(m SecurityPatternMatcher) bool { return m.MatchEdge(c) })
			})
		}
		return !wires[edge.Caller.BaseID()]
	}
}
