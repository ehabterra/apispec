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

// statusFromReceiverField resolves `w.WriteHeader(b.status)` in a method of b:
// the value the chain of calls that led here left in the field (issue #1297).
// The facts are per call (metadata.FieldFlow), so this climbs from the write to
// the first call that says what the field holds, through the methods that only
// pass their own receiver on. A stand-in, to be deleted with
// internal/metadata/receiver_status.go.
func (r *ResponsePatternMatcherImpl) statusFromReceiverField(node TrackerNodeInterface) (int, bool) {
	edge := node.GetEdge()
	if edge == nil || edge.Fields == nil || edge.Fields.Reads == "" {
		return 0, false
	}
	field, inside := edge.Fields.Reads, edge.Caller.BaseID()
	for n := node.GetParent(); n != nil; n = n.GetParent() {
		call := n.GetEdge()
		if call == nil || call.Callee.BaseID() != inside {
			continue
		}
		var flow metadata.FieldFlow
		if call.Fields != nil {
			flow = *call.Fields
		}
		if value := flow.Values[field]; value != nil {
			if value.GetKind() != metadata.KindLiteral {
				value, _ = resolveArgThroughParams(value, n)
			}
			return r.schemaMapper.MapStatusCode(r.contextProvider.GetArgumentInfo(value))
		}
		if !slices.Contains(flow.Inherits, field) {
			return 0, false
		}
		inside = call.Caller.BaseID()
	}
	return 0, false
}
