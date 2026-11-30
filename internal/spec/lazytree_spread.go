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

import "github.com/ehabterra/apispec/internal/metadata"

// spreadKey identifies one spread chain in one frame: the call that spreads it
// and the invocation of the function that call is written in.
type spreadKey struct {
	inv  *metadata.CallGraphEdge
	call *metadata.CallGraphEdge
}

// spreadSpecs returns the children a chain spread into this node's call stands
// for: its known elements (spreadTail), each bound in the frame this path
// entered (issue #612).
//
//	func (c *Combo) Get(h ...any) *Combo {
//		c.r.Get(c.pattern, append(c.h, h...)...)
//	}
//
// The registration's argument is one slice, and neither form of it expands: the
// append call has no body, and the parameter `h` binds only to the FIRST
// variadic argument, so `Get(mw, list)` walked the middleware and never the
// handler. Written out, `c.r.Get(c.pattern, mw, list)` lists both as argument
// children — which is what the spread is replaced by here, so the route's
// subtree holds the body that resolveHandlerArg names through
// lastSpreadElement.
//
// Per path, like boundSpec, because the binding lives on the parent frame; nil
// for anything but a call node whose parent is that frame.
func (n *LazyNode) spreadSpecs() []childSpec {
	if n.isArgument || n.parent == nil || spreadArgOf(n.edge) == nil {
		return nil
	}
	inv := n.parent.edge
	if inv == nil || inv.Callee.BaseID() != n.edge.Caller.BaseID() {
		return nil
	}
	return n.tree.spreadSpecsFor(inv, n.edge)
}

// spreadSpecsFor builds, once per (invocation, call), the element children of
// call's spread argument. Memoized so the expansion and the prune's index
// (spreadSpecVariants) hold the same pointers, and with them the same
// identities — the agreement internBoundArg exists for.
func (t *LazyTree) spreadSpecsFor(inv, call *metadata.CallGraphEdge) []childSpec {
	key := spreadKey{inv: inv, call: call}
	if specs, ok := t.spreadElems[key]; ok {
		return specs
	}
	slice := spreadArgOf(call)
	elems, outer, _ := spreadTail(slice, inv, 0)
	base := childSpec{arg: slice, argEdge: call}
	var specs []childSpec
	for _, elem := range elems {
		if sub, ok := t.substituteWith(base, t.spreadElementValue(inv, call, elem, outer)); ok {
			specs = append(specs, sub)
		}
	}
	if t.spreadElems == nil {
		t.spreadElems = map[spreadKey][]childSpec{}
	}
	t.spreadElems[key] = specs
	return specs
}

// spreadElementValue resolves one element of a spread chain to the value whose
// body it runs, in the scope it is written in: an argument of inv is in inv's
// caller (outer), an element `append` lists is in the function call is made
// from, where a parameter is bound by inv and a local closure by its
// assignment — boundSpec's two rules, in its order.
//
// A variadic parameter appended without a spread is the slice as one element,
// and resolves to nothing: its recorded binding is only its first element.
func (t *LazyTree) spreadElementValue(inv, call *metadata.CallGraphEdge, elem *metadata.CallArgument, outer bool) *metadata.CallArgument {
	cp := t.contextProvider()
	if outer {
		value := handlerArgValue(elem)
		if lit := closureAssignedTo(cp, inv, value); lit != nil {
			return lit
		}
		return value
	}
	if elem.GetKind() != metadata.KindIdent {
		return handlerArgValue(elem)
	}
	if isVariadicParam(elem, inv) {
		return nil
	}
	if lit := closureAssignedTo(cp, call, elem); lit != nil {
		return lit
	}
	if _, ok := inv.ParamArgMap[elem.GetName()]; ok {
		return t.internBoundArg(inv, elem.GetName())
	}
	return elem
}

// spreadSpecVariants lists the element children a spread chain can take across
// every invocation of the function it is written in, for the prune's reach
// index — boundSpecVariants' enumeration, for the spread form.
func (t *LazyTree) spreadSpecVariants(spec childSpec) []childSpec {
	enclosing := spec.argEdge.Caller.BaseID()
	if enclosing == "" {
		return nil
	}
	var out []childSpec
	for _, in := range t.meta.Callees[enclosing] {
		out = append(out, t.spreadSpecsFor(in, spec.argEdge)...)
	}
	return out
}
