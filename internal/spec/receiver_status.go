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

// statusFromReceiverField resolves `w.WriteHeader(b.status)`, or the status
// argument of a framework's call, in a method of b:
// the value the chain of calls that led here left in the field (issue #1297).
// The facts are per call (metadata.FieldFlow), so this climbs from the write to
// the first call that says what the field holds, through the methods that only
// pass their own receiver on. A stand-in, deleted together with
// internal/metadata/receiver_status.go.
//
// replaced says that the program changes the field after building the value, so
// what a constructor stored in it must not be taken for what is sent.
func (r *ResponsePatternMatcherImpl) statusFromReceiverField(node TrackerNodeInterface) (status int, ok, replaced bool) {
	edge := node.GetEdge()
	if edge == nil || edge.Fields == nil {
		return 0, false, false
	}
	status, ok = r.trackedStatus(node, edge)
	return status, ok, edge.Fields.Replaced[r.pattern.StatusArgIndex]
}

func (r *ResponsePatternMatcherImpl) trackedStatus(node TrackerNodeInterface, edge *metadata.CallGraphEdge) (int, bool) {
	field := edge.Fields.Reads[r.pattern.StatusArgIndex]
	if field == "" {
		return 0, false
	}
	inside := edge.Caller.BaseID()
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
