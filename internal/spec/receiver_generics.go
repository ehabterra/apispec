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

func receiverInstance(arg *metadata.CallArgument, node TrackerNodeInterface, route *RouteInfo) (string, bool) {
	if arg == nil || arg.ReceiverGeneric == nil || arg.ReceiverGeneric.Template == "" || route == nil || route.Node == nil {
		return "", false
	}
	var body []*metadata.CallGraphEdge
	for cur := node; cur != nil; cur = cur.GetParent() {
		parent := cur.GetParent()
		if parent != route.Node {
			if edge := cur.GetEdge(); edge != nil {
				body = append(body, edge)
			}
			continue
		}
		handler := cur.GetArgument()
		if handler == nil || handler.ReceiverGeneric == nil || handler.Sel == nil || parent.GetEdge() == nil ||
			!slices.Contains(parent.GetEdge().Args, handler) || !staysInHandler(handler, body) {
			return "", false
		}
		return arg.ReceiverGeneric.Instantiate(handler.ReceiverGeneric.TypeArgs)
	}
	return "", false
}

func staysInHandler(handler *metadata.CallArgument, body []*metadata.CallGraphEdge) bool {
	if len(body) == 0 {
		return false
	}
	entry := bodyOwner(body[len(body)-1])
	meta := handler.Meta
	if getString(meta, entry.Name) != handler.Sel.GetName() || getString(meta, entry.Pkg) != handler.Sel.GetPkg() {
		return false
	}
	for i := len(body) - 1; i > 0; i-- {
		outer, inner := body[i], body[i-1]
		if inner == outer {
			continue
		}
		owner := bodyOwner(inner)
		if sameFunction(meta, owner, &outer.Callee) {
			if !outer.OwnReceiverCall {
				return false
			}
		} else if !sameFunction(meta, owner, bodyOwner(outer)) {
			return false
		}
	}
	return true
}

func bodyOwner(edge *metadata.CallGraphEdge) *metadata.Call {
	if edge.ParentFunction != nil {
		return edge.ParentFunction
	}
	return &edge.Caller
}

func sameFunction(meta *metadata.Metadata, a, b *metadata.Call) bool {
	return a.Name == b.Name && a.Pkg == b.Pkg && receiverBase(getString(meta, a.RecvType)) == receiverBase(getString(meta, b.RecvType))
}

func receiverBase(recv string) string {
	recv, _, _ = strings.Cut(strings.TrimPrefix(recv, "*"), "[")
	return recv[strings.LastIndex(recv, ".")+1:]
}
