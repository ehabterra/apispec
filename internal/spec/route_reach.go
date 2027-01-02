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

	"github.com/ehabterra/apispec/internal/metadata"
)

// routeReachSet returns the function base keys from which a route registration
// is transitively reachable — the set the tree uses to decide which subtree to
// spend its budget on first (issue #264).
//
// It is a backward walk from every registration site rather than the extractor's
// bottom-up pass over the SCC condensation, for one reason: it must follow
// FUNC LITERALS, and the call graph does not.
//
// A closure passed as an argument — `r.Route("/api", func(api chi.Router){ … })`,
// which is how most real projects group routes — is not a callee of the function
// that writes it, so no call edge leads there. Reachability that only follows
// call edges therefore reports that the enclosing function reaches no route,
// which is false for exactly the code that matters most. That blind spot is why
// an earlier attempt to PRUNE by pattern reachability deleted 124 of 312
// operations: `chi.Group` matches no route pattern and reaches none, yet every
// route lives inside its closure.
//
// So two relations propagate "leads to a registration" backwards:
//
//   - callee -> caller, the ordinary one;
//   - closure -> the function that lexically defines it, so a group closure's
//     routes count for the function that writes the group.
//
// The result is a HINT, never a gate. Ordering by it defers work; it never drops
// any, so a function this set misses is expanded late rather than not at all.
// The one decision made by it, whether a forwarded call is framed per
// invocation (framesInvocation), has the same property: a miss keeps the
// call's shared placement.
func routeReachSet(meta *metadata.Metadata, match func(*metadata.CallGraphEdge) bool) map[string]bool {
	return routeReachSetForCalls(meta, match, true)
}

func routeReachSetForCalls(meta *metadata.Metadata, match func(*metadata.CallGraphEdge) bool, includeUnresolved bool) map[string]bool {
	if meta == nil || match == nil {
		return nil
	}

	// Predecessors: for a key, the functions whose own expansion leads to it.
	preds := make(map[string][]string, len(meta.CallGraph))
	addPred := func(of, pred string) {
		if of == "" || pred == "" || of == pred {
			return
		}
		preds[of] = append(preds[of], pred)
	}

	reaches := make(map[string]bool)
	var queue []string
	mark := func(key string) {
		if key == "" || reaches[key] {
			return
		}
		reaches[key] = true
		queue = append(queue, key)
	}

	for i := range meta.CallGraph {
		meta.Guard().Check()
		edge := &meta.CallGraph[i]
		caller := edge.Caller.BaseID()
		if edge.ParentFunction != nil {
			// The closure's body is written inside its parent, so reaching a
			// registration from the closure means the parent's subtree leads to
			// one — even though nothing CALLS the closure.
			addPred(caller, edge.ParentFunction.BaseID())
		}
		if includeUnresolved || !edge.CalleeVariable {
			addPred(edge.Callee.BaseID(), caller)
			if match(edge) {
				mark(caller)
			}
		}
	}

	for len(queue) > 0 {
		meta.Guard().Check()
		key := queue[0]
		queue = queue[1:]
		for _, pred := range preds[key] {
			mark(pred)
		}
	}
	return reaches
}

// droppedCallSearchSet identifies bodies that might need the bounded walk.
// Follow the same Callers index as the walk, stopping at function-value calls
// and at calls the walk can recognize as registering without resolving a value.
func (t *LazyTree) droppedCallSearchSet() map[string]bool {
	preds := make(map[string][]string)
	search := make(map[string]bool)
	var queue []string
	mark := func(key string) {
		if !search[key] {
			search[key] = true
			queue = append(queue, key)
		}
	}
	for caller, calls := range t.meta.Callers {
		if t.childLimitRouteReach[caller] {
			mark(caller)
			continue
		}
		for _, call := range calls {
			callee := call.Callee.BaseID()
			if call.CalleeVariable || t.childLimitRouteReach[callee] || t.routeMatch(call) {
				mark(caller)
				break
			}
			if callee != "" && callee != caller {
				preds[callee] = append(preds[callee], caller)
			}
		}
	}
	for len(queue) > 0 {
		t.meta.Guard().Check()
		key := queue[0]
		queue = queue[1:]
		for _, caller := range preds[key] {
			mark(caller)
		}
	}
	return search
}

type droppedCallResult struct {
	parent    *LazyNode
	registers bool
}

// The same call edge can appear on several paths. Its arguments and local
// writes are fixed, but parameter lookup can use any enclosing invocation.
func sameDroppedCallFrames(a, b *LazyNode) bool {
	for a != b {
		if a == nil || b == nil || a.argOwnerEdge() != b.argOwnerEdge() {
			return false
		}
		a, b = a.parent, b.parent
	}
	return true
}

// registersDroppedCall follows the bindings of this call site when deciding
// whether a child cut loses a registration. Ordering uses routeReachSet as before.
func (n *LazyNode) registersDroppedCall(edge *metadata.CallGraphEdge) bool {
	t := n.tree
	if edge == nil || t.routeMatch == nil {
		return false
	}
	if !edge.CalleeVariable && t.routeMatch(edge) {
		return true
	}
	if t.childLimitRouteReach == nil {
		t.childLimitRouteReach = routeReachSetForCalls(t.meta, t.routeMatch, false)
	}
	key := edge.Callee.BaseID()
	if !edge.CalleeVariable && t.childLimitRouteReach[key] {
		return true
	}
	if t.childLimitSearch == nil {
		t.childLimitSearch = t.droppedCallSearchSet()
	}
	if !edge.CalleeVariable && !t.childLimitSearch[key] {
		return false
	}
	if result, ok := t.droppedCallResults[edge]; ok && sameDroppedCallFrames(n, result.parent) {
		return result.registers
	}
	registers := n.walkDroppedCall(edge)
	if t.droppedCallResults == nil {
		t.droppedCallResults = make(map[*metadata.CallGraphEdge]droppedCallResult)
	}
	t.droppedCallResults[edge] = droppedCallResult{parent: n, registers: registers}
	return registers
}

func (n *LazyNode) walkDroppedCall(edge *metadata.CallGraphEdge) bool {
	t := n.tree
	onPath := make(map[*metadata.CallGraphEdge]bool)
	// Bound candidate body visits and the total number of edges examined.
	remaining := 1024
	scanRemaining := 8192
	var reaches func(*metadata.CallGraphEdge, *LazyNode, int) bool
	reaches = func(call *metadata.CallGraphEdge, parent *LazyNode, depth int) bool {
		if depth == 0 || remaining == 0 || scanRemaining == 0 {
			return false
		}
		scanRemaining--
		if onPath[call] {
			return false
		}
		key := call.Callee.BaseID()
		if call.CalleeVariable {
			key = t.droppedFunctionName(call, parent, getString(t.meta, call.Callee.Name), callPoint(call), true, enclosingFrameLimit)
		} else if t.routeMatch(call) {
			return true
		}
		if key == "" {
			return false
		}
		if t.childLimitRouteReach[key] {
			return true
		}
		if !t.childLimitSearch[key] {
			return false
		}
		remaining--
		// Only a resolved call records bindings under the declaration's
		// parameter names. A function value's signature can name them differently.
		var frame *LazyNode
		if !call.CalleeVariable {
			frame = &LazyNode{edge: call, parent: parent}
		}
		onPath[call] = true
		defer delete(onPath, call)
		for _, inner := range t.meta.Callers[key] {
			if remaining == 0 || scanRemaining == 0 || depth == 1 {
				break
			}
			if reaches(inner, frame, depth-1) {
				return true
			}
		}
		return false
	}
	return reaches(edge, n, enclosingFrameLimit)
}

// droppedFunctionName resolves a local at its read point, or follows a
// parameter back to the invocation that bound it.
func (t *LazyTree) droppedFunctionName(call *metadata.CallGraphEdge, parent *LazyNode, name string, at readPoint, param bool, depth int) string {
	if depth == 0 {
		return ""
	}
	body := t.bodyOf(&call.Caller)
	if slices.Contains(body.addressed, name) {
		return ""
	}
	if value, where := localAt(t.contextProvider(), call, name, at); value != nil {
		return t.droppedFunctionValue(call, parent, value, where, depth-1)
	}
	// An unresolved write may be a reassignment or a shadowing declaration.
	if !param || len(body.assigns[name]) > 0 || len(body.varDecls[name]) > 0 || slices.Contains(body.shadowed, name) {
		return ""
	}
	for steps := 0; parent != nil && steps < enclosingFrameLimit; parent, steps = parent.parent, steps+1 {
		inv := parent.argOwnerEdge()
		if inv == nil || inv.Callee.BaseID() != call.Caller.BaseID() {
			continue
		}
		if bound, ok := inv.ParamArgMap[name]; ok && !inv.CalleeVariable {
			return t.droppedFunctionValue(inv, parent.parent, &bound, callPoint(inv), depth-1)
		}
		break
	}
	return ""
}

func (t *LazyTree) droppedFunctionValue(call *metadata.CallGraphEdge, parent *LazyNode, value *metadata.CallArgument, at readPoint, depth int) string {
	if namesVariable(value) {
		return t.droppedFunctionName(call, parent, value.GetName(), at, value.Param, depth)
	}
	switch value.GetKind() {
	case metadata.KindIdent, metadata.KindFuncLit:
		return metadata.StripToBase(value.ID())
	case metadata.KindSelector:
		if value.ReceiverType != nil {
			// Use the declaring receiver. An interface method has no body at
			// this key, and dispatch through it needs a separate binding.
			if pkg, recv, name := selectedMethod(value); name != "" {
				return pkg + "." + metadata.DeclaredReceiver(recv) + "." + name
			}
		}
		if value.X != nil && value.X.GetType() == "" {
			return metadata.StripToBase(value.ID())
		}
	case metadata.KindTypeConversion:
		if operand, ok := conversionOperand(value); ok && depth > 0 {
			return t.droppedFunctionValue(call, parent, operand, at, depth-1)
		}
	}
	return ""
}
