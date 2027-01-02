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

// spreadKey identifies one spread chain in one frame: the call that spreads it,
// the invocation of the function that call is written in and how the chain is
// read there.
type spreadKey struct {
	inv  *metadata.CallGraphEdge
	call *metadata.CallGraphEdge
	view chainView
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
//
// Also nil inside a route for elements the caller passed (outer): those are
// the arguments of the call this node's parent stands for, which that node
// already lists as its own argument children — and inside a route, the
// registration is this node's parent or above it, so the route's subtree holds
// every one of them. Replacing the spread there only walked each body again in the
// same route: gitea's `Router.Post` forwards its chain as `r.Methods("POST",
// pattern, h...)`, and the copy below Methods was 346K nodes, 12% of the tree,
// with nothing in it the route did not already have (issue #722). Above every
// route the registration can be this very call (`c.r.Get(c.pattern,
// append(c.h, h...)...)`), whose subtree holds the handler only through the
// elements — the case they exist for. An element the function writes itself
// (`append(h, extra)`) is no argument of the parent and is always kept. The
// slice then stays as written and boundSpec binds it as any other parameter.
func (n *LazyNode) spreadSpecs() []childSpec {
	if n.isArgument || n.parent == nil || spreadArgOf(n.edge) == nil {
		return nil
	}
	if chain := (childSpec{arg: spreadArgOf(n.edge), argEdge: n.edge}); n.handsToRoute(chain) {
		return n.handedSpreadSpecs(chain)
	}
	inv := n.parent.edge
	if inv == nil || inv.Callee.BaseID() != n.edge.Caller.BaseID() {
		return nil
	}
	elems := n.tree.spreadElementsFor(inv, n.edge, chainView{})
	if elems.outer && n.routeScope != 0 {
		return nil
	}
	return elems.specs
}

// handedSpreadSpecs is spreadSpecs for the registration that opens a route: a
// chain its function was passed as a slice (`a.handle(m, p, hs...)`) is read
// where a call lists its elements, and an element that is a parameter there is
// followed to the function handed down for it, as handedSpec does.
func (n *LazyNode) handedSpreadSpecs(chain childSpec) []childSpec {
	cp, frameOf := n.tree.contextProvider(), func(node TrackerNodeInterface) TrackerNodeInterface {
		site := node.(*LazyNode)
		if frame := site.invocationOf(site.edge.Caller.BaseID()); frame != nil {
			return frame
		}
		return nil // the registration main makes itself
	}
	at, _ := chainSiteOf(cp, n, frameOf, chainView{}, 0)
	frame, _ := at.frame.(*LazyNode)
	var out []childSpec
	for _, elem := range n.tree.spreadElementsFor(at.inv, at.node.GetEdge(), at.view).values {
		value := elem.value
		if elem.inCaller {
			passed, from := handedElement(cp, value, frame, frameOf)
			if passed == nil {
				continue
			}
			value = from.(*LazyNode).handedValue(passed)
		}
		if sub, ok := n.tree.substituteWith(chain, value); ok {
			out = append(out, sub)
		}
	}
	return out
}

// spreadElements is one spread chain's elements in one frame.
type spreadElements struct {
	// specs are the element children, each element read in this frame alone.
	specs []childSpec
	// values are the elements themselves, for a chain read from further in.
	values []spreadElement
	// outer reports that they are written in the frame's caller (spreadTail).
	outer bool
}

// spreadElement is one element's value. inCaller reports that it is written in
// the frame's caller, where a parameter it names is bound by the invocation
// before (handedValue).
type spreadElement struct {
	value    *metadata.CallArgument
	inCaller bool
}

// spreadElementsFor resolves, once per (invocation, call), the elements of
// call's spread argument. Memoized so the expansion and the prune's index
// (spreadSpecVariants) hold the same pointers, and with them the same
// identities — the agreement internBoundArg exists for. inv is nil when the
// path shows no invocation: the elements the function writes itself are then
// all there is to know.
func (t *LazyTree) spreadElementsFor(inv, call *metadata.CallGraphEdge, view chainView) spreadElements {
	key := spreadKey{inv: inv, call: call, view: view}
	if elems, ok := t.spreadElems[key]; ok {
		return elems
	}
	values, outer, _ := spreadTail(t.contextProvider(), call, inv, view)
	base := childSpec{arg: spreadArgOf(call), argEdge: call}
	elems := spreadElements{outer: outer}
	for _, elem := range values {
		value, inCaller := t.spreadElementValue(inv, call, elem, outer)
		if value == nil {
			continue
		}
		elems.values = append(elems.values, spreadElement{value: value, inCaller: inCaller})
		if view.slice != nil {
			continue // another argument's elements: none stands for call's spread
		}
		if sub, ok := t.substituteWith(base, value); ok {
			elems.specs = append(elems.specs, sub)
		}
	}
	if t.spreadElems == nil {
		t.spreadElems = map[spreadKey]spreadElements{}
	}
	t.spreadElems[key] = elems
	return elems
}

// spreadElementValue resolves one element of a spread chain to the value whose
// body it runs, in the scope it is written in: an argument of inv is in inv's
// caller (outer), an element `append` lists is in the function call is made
// from, where a parameter is bound by inv and a local closure by its
// assignment — boundSpec's two rules, in its order.
//
// A variadic parameter appended without a spread is the slice as one element,
// and resolves to nothing: its recorded binding is only its first element.
//
// inCaller reports that the value is written in inv's caller.
func (t *LazyTree) spreadElementValue(inv, call *metadata.CallGraphEdge, elem *metadata.CallArgument, outer bool) (value *metadata.CallArgument, inCaller bool) {
	cp := t.contextProvider()
	if outer {
		value := handlerArgValue(elem)
		if lit := closureAssignedTo(cp, inv, value); lit != nil {
			return lit, false
		}
		return value, true
	}
	if elem.GetKind() != metadata.KindIdent {
		return handlerArgValue(elem), false
	}
	if isVariadicParam(elem, inv) {
		return nil, false
	}
	if lit := closureAssignedTo(cp, call, elem); lit != nil {
		return lit, false
	}
	if inv == nil {
		if elem.Param {
			return nil, false // what it holds is the caller's to say
		}
		return elem, false
	}
	if _, ok := inv.ParamArgMap[elem.GetName()]; ok && namesParam(elem, call.Caller) {
		// What the caller passes need not be what its own caller did
		// (handedElement).
		passed := t.internBoundArg(inv, elem.GetName())
		return heldAt(cp, inv, passed), true
	}
	return elem, false
}

// spreadSpecVariants lists the element children a spread chain can take across
// every invocation of the function it is written in, for the prune's reach
// index — boundSpecVariants' enumeration, for the spread form. Listed whether
// or not a given path takes them (spreadSpecs declines outer elements inside a
// route): an identity the expansion never asks about costs the index nothing,
// while a missing one is what drops a child.
func (t *LazyTree) spreadSpecVariants(spec childSpec) []childSpec {
	enclosing := spec.argEdge.Caller.BaseID()
	if enclosing == "" {
		return nil
	}
	var out []childSpec
	for _, in := range t.meta.Callees[enclosing] {
		out = append(out, t.spreadElementsFor(in, spec.argEdge, chainView{}).specs...)
	}
	if t.routeArg(spec.arg) {
		out = append(out, t.handedSpreadVariants(spec)...)
	}
	return out
}

// handedSpreadVariants enumerates handedSpreadSpecs: every element of every
// chain passed on to the one spec's registration spreads, what is in front of
// each should it be empty, and every function handed down for one. What a chain
// read as a part ends with is in this too: it is the same or not known.
func (t *LazyTree) handedSpreadVariants(spec childSpec) []childSpec {
	var out []childSpec
	add := func(value *metadata.CallArgument) {
		t.markRouteArg(value)
		if sub, ok := t.substituteWith(spec, value); ok {
			out = append(out, sub)
		}
	}
	// A chain is read at a call, as the slice it spreads or the one it passes
	// on for a parameter (chainView.slice).
	type chainAt struct {
		site  *metadata.CallGraphEdge
		slice *metadata.CallArgument
	}
	seen := map[chainAt]bool{{site: spec.argEdge}: true}
	queue := []chainAt{{site: spec.argEdge}}
	for i := 0; i < len(queue); i++ {
		t.meta.Guard().Check()
		site, slice := queue[i].site, queue[i].slice
		for _, view := range []chainView{{slice: slice}, {none: true, slice: slice}} {
			for _, elem := range t.spreadElementsFor(nil, site, view).values {
				add(elem.value)
			}
		}
		for _, inv := range t.meta.Callees[site.Caller.BaseID()] {
			next, forwards := forwardedChain(t.contextProvider(), site, inv, chainView{slice: slice})
			views := []chainView{{slice: slice}}
			if inv.Spread || forwards {
				views = append(views, chainView{none: true, slice: slice})
			}
			for _, view := range views {
				for _, elem := range t.spreadElementsFor(inv, site, view).values {
					add(elem.value)
					if elem.inCaller {
						for _, value := range t.handedTo(inv, elem.value) {
							add(value)
						}
					}
				}
			}
			if at := (chainAt{site: inv, slice: next}); forwards && !seen[at] {
				seen[at] = true
				queue = append(queue, at)
			}
		}
	}
	return out
}
