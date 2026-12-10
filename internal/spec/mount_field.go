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
	"strconv"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// fieldScope is the part of a producer's subtree a field mount owns (issue
// #631). A helper mounting `rs.Public` links the caller's argument, and that
// argument's producer registers on every field of the value it builds:
//
//	func Build() *Routers {
//		rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
//		rs.Public.Get("/pub", h)
//		rs.Admin.Get("/adm", h)
//		return rs
//	}
//
// Walking that whole subtree under `/public` documented `/public/adm`, a route
// nothing serves. A registration belongs to the mount only when its router,
// followed back to the producer's frame, IS the selected field of the value the
// producer returns: `rs.Public`, or `r.ChiRouter` inside a method called on
// `rs`. Anything that cannot be followed that far is not linked, which leaves
// its prefix off rather than guessing one (golden rule 7).
type fieldScope struct {
	// frame is the base ID of the producer function the subtree's statements
	// are written in.
	frame string
	// root is the local the producer returns, and path the field chain the
	// mount selects from it (the returned expression's own fields first).
	root string
	path []string
	// caller is the frame the linked argument is written in and holder the
	// variable it names there, "" when the argument is no plain variable. The
	// value has that second name, so a registration the caller makes on it
	// (`d, _ := Direct(); d.Get(...)`) is as much the mount's as one the
	// producer makes on its returned local.
	caller, holder string
	// retPath is the field chain the producer's return selects from root;
	// the holder names the value below it.
	retPath []string
	// bySlot marks the scope of a result slot that names no local (see
	// resultScope): in the producer's frame only the call the slot returns
	// belongs, the one at slotCall when hasSlotCall, and nothing otherwise.
	bySlot, hasSlotCall bool
	slotCall            int
	// recvNames memoizes the receiver name of each method the walk enters.
	recvNames map[string]string
	// key tells this scope's visits apart from another field's over the same
	// subtree (see traverseForRoutesWithVisited); built once per scope.
	key string
}

// fieldClass is what the walk does with a node inside a field scope.
type fieldClass int

const (
	// fieldOpen: the node says nothing about the field (a plain function
	// call, a handler's body); its children are classified in turn.
	fieldOpen fieldClass = iota
	// fieldOn: the call is made on the field; its whole subtree belongs.
	fieldOn
	// fieldOff: the call is made on something else, or is a registration
	// that cannot be narrowed to the field; it is not walked.
	fieldOff
)

// producerFieldScope builds the scope of a field mount over the linked
// argument subtree target, or nil when the field cannot be narrowed: the
// statements below target come from more than one function, or the producer
// returns no single local (`return &Routers{Public: pub}` names no variable the
// registrations could be matched against). nil links nothing.
func (e *Extractor) producerFieldScope(target TrackerNodeInterface, field []string) *fieldScope {
	slot, _ := argReturnSlot(target)
	return e.producerFieldScopeAt(target, field, slot)
}

// producerFieldScopeAt is producerFieldScope for the value target's producer
// returns in result slot.
func (e *Extractor) producerFieldScopeAt(target TrackerNodeInterface, field []string, slot int) *fieldScope {
	producer := producerFrame(target)
	if producer == nil {
		return nil
	}
	root, path := e.returnedValue(producer, slot)
	if root == "" {
		return nil
	}
	full := append(slices.Clip(path), field...)
	s := &fieldScope{
		frame:   producer.BaseID(),
		root:    root,
		path:    full,
		retPath: path,
		key:     "|field:" + root + "." + strings.Join(full, "."),
	}
	s.holdBy(e, target)
	return s
}

// localFieldLink links a mount of a field of the mounting function's own local
// to the call that produced the local (issue #716):
//
//	ml := MainLocal()
//	r.Mount("/mainloc", ml.ChiRouter)
//
// The routes MainLocal registers on its returned value's ChiRouter hang below
// the MainLocal() call node, a sibling of the Mount, so the prefix never
// reached them by containment. A bare local (`r.Mount("/x", lm)`) needs no
// link: its argument node expands into the producer's subtree, with the
// caller's own calls on lm claimed below it. A field of one has neither, and
// giving every selector argument an expansion would materialise a producer
// subtree under each `x.Field` passed anywhere.
//
// The link is the producer call of THIS invocation of the mount's frame, so
// two locals from one constructor (`ta, tb := Build(), Build()`) never share
// routes. The calls the frame itself makes on the local — `ta.Public.Get(...)`
// on it, `RegisterOn(ta.Public)` with it — are the mount's too, and are not
// below the producer, since their receiver is a field rather than the local;
// they are walked with it. All of it is narrowed to the mounted field as for a
// parameter's field (see fieldScope). The local is read through plain copies;
// one assigned more than once, or from anything but a call, has no single
// producer and links nothing (golden rule 7); neither does one whose mounted
// field the frame replaces (holderFieldWritten).
//
// It returns the producer call node, the nodes to walk as the mounted router's
// statements and the scope to walk them with; a nil scope links nothing.
func (e *Extractor) localFieldLink(routerArg *metadata.CallArgument, node TrackerNodeInterface) (TrackerNodeInterface, []TrackerNodeInterface, *fieldScope) {
	root, field := selectorPath(routerArg)
	if root == nil || len(field) == 0 {
		return nil, nil, nil
	}
	lt, ok := e.tree.(*LazyTree)
	impl, isImpl := e.contextProvider.(*ContextProviderImpl)
	edge := node.GetEdge()
	if !ok || !isImpl || edge == nil {
		return nil, nil, nil
	}
	frame := edge.Caller.BaseID()
	name := impl.fieldAlias(edge, root.GetName())
	prod, slot, alias, local := lt.localProducer(name, &edge.Caller)
	if !local || prod == nil || alias != "" || holderFieldWritten(impl, edge, name, field) {
		return nil, nil, nil
	}
	var target TrackerNodeInterface
	var own []TrackerNodeInterface
	holds := func(arg *metadata.CallArgument, at *metadata.CallGraphEdge) bool {
		r, _ := selectorPath(arg)
		return r != nil && impl.fieldAlias(at, r.GetName()) == name
	}
	frameCalls(node, frame, func(n TrackerNodeInterface, ce *metadata.CallGraphEdge) bool {
		switch {
		case ce == prod:
			target = n
		case n == node:
			// The mount itself names the local as its argument.
		case holds(receiverExpr(ce), ce) || slices.ContainsFunc(ce.Args, func(a *metadata.CallArgument) bool { return holds(a, ce) }):
			own = append(own, n)
		default:
			return true
		}
		return false
	})
	if target == nil {
		return nil, nil, nil
	}
	scope := e.producerFieldScopeAt(target, field, slot)
	if scope == nil {
		return nil, nil, nil
	}
	scope.caller, scope.holder = frame, name
	return target, append(slices.Clip(target.GetChildren()), own...), scope
}

// holderFieldWritten reports whether edge's frame writes the field chain field
// of holder, or a field above it that holds it, directly or through a copy of
// holder. `x := Build(); x.Public = NewR()` mounts the replacement router, not
// the one Build registered on, so linking Build would document Build's routes
// at a prefix nothing serves them under. Where the write sits relative to the
// mount is not weighed: a field the frame replaces anywhere has no single
// producer, and the mount links nothing (golden rule 7).
func holderFieldWritten(impl *ContextProviderImpl, edge *metadata.CallGraphEdge, holder string, field []string) bool {
	am := callerAssignmentMap(impl, edge, holder)
	if am == nil {
		am = edge.AssignmentMap
	}
	for _, assigns := range am {
		for i := range assigns {
			a := &assigns[i]
			if a.Lhs.GetKind() != metadata.KindSelector {
				continue
			}
			root, path := selectorPath(&a.Lhs)
			if root == nil || len(path) == 0 || !hasPathPrefix(field, path) {
				continue
			}
			if r := root.GetName(); r == holder || impl.identAlias(edge, r) == holder {
				return true
			}
		}
	}
	return false
}

// frameCalls visits the calls made in frame, in the invocation of frame that
// node sits in: it climbs to the node that entered the frame (a root for an
// entry function) and walks the frame's own calls below it, descending into a
// call only when visit returns true.
func frameCalls(node TrackerNodeInterface, frame string, visit func(TrackerNodeInterface, *metadata.CallGraphEdge) bool) {
	enc := node
	for steps := 0; ; steps++ {
		p := enc.GetParent()
		if p == nil {
			break
		}
		if steps >= enclosingFrameLimit {
			return
		}
		enc = p
		if pe := p.GetEdge(); pe == nil || pe.Callee.BaseID() == frame {
			break
		}
	}
	queue := enc.GetChildren()
	for i := 0; i < len(queue); i++ {
		n := queue[i]
		ce := n.GetEdge()
		if n.GetArgument() != nil || ce == nil || ce.Caller.BaseID() != frame {
			continue
		}
		if visit(n, ce) {
			queue = append(queue, n.GetChildren()...)
		}
	}
}

// holdBy records the variable the caller holds the linked value in, when
// target's argument is a plain variable.
func (s *fieldScope) holdBy(e *Extractor, target TrackerNodeInterface) {
	if te, arg := target.GetEdge(), target.GetArgument(); te != nil && arg != nil && arg.GetKind() == metadata.KindIdent {
		impl, _ := e.contextProvider.(*ContextProviderImpl)
		s.caller, s.holder = te.Caller.BaseID(), impl.fieldAlias(te, arg.GetName())
	}
}

// resultScope is the scope of a whole-value link to a call returning several
// values. `ta, tb := Two()` links both names to the one Two() call, whose
// subtree registers on both routers, so mounting ta walked tb's routes under
// ta's prefix too (issue #717). Only what the producer returns in ta's slot
// belongs, exactly as only the selected field does for a field mount: the
// local returned there, or else the call returned there (`return buildA(),
// buildB()`), whose whole subtree is that result's.
//
// A slot that names neither (a naked return, returns that disagree) leaves
// the producer's routes unlinked, and only the registrations the caller makes
// on the variable belong: a route left at the root is missing its prefix, one
// walked under the sibling's is documented at a path nothing serves (golden
// rule 7).
//
// A producer that leaves no single frame of statements below the argument
// (`return s.Router, nil` makes no call; or they come from several frames)
// gets the same caller-only scope: its frame matches no node, so nothing of
// the producer's is linked, while the caller's registrations on the variable
// still are.
//
// It returns (nil, true) for a link to a single-result call, which owns the
// whole subtree, and (nil, false) when nothing can be linked at all.
func (e *Extractor) resultScope(target TrackerNodeInterface) (*fieldScope, bool) {
	slot, tuple := argReturnSlot(target)
	if !tuple {
		return nil, true
	}
	producer := producerFrame(target)
	if producer == nil {
		s := &fieldScope{bySlot: true}
		if s.holdBy(e, target); s.holder == "" {
			return nil, false
		}
		s.key = "|caller:" + s.holder
		return s, true
	}
	if s := e.producerFieldScope(target, nil); s != nil {
		return s, true
	}
	s := &fieldScope{frame: producer.BaseID(), bySlot: true}
	s.slotCall, s.hasSlotCall = e.returnedCall(producer, slot)
	s.key = "|slot:" + strconv.Itoa(slot)
	s.holdBy(e, target)
	return s, true
}

// producerFrame returns the function whose statements the linked argument
// subtree target carries, or nil when they come from more than one.
func producerFrame(target TrackerNodeInterface) *metadata.Call {
	// The argument node's own call, and the argument nodes of it, are written
	// in the CALLER's frame; the producer's statements are the rest.
	outer := ""
	if te := target.GetEdge(); te != nil {
		outer = te.Caller.BaseID()
	}
	var producer *metadata.Call
	for _, child := range target.GetChildren() {
		ce := child.GetEdge()
		if ce == nil || ce.Caller.BaseID() == outer {
			continue
		}
		if producer == nil {
			producer = &ce.Caller
		} else if producer.BaseID() != ce.Caller.BaseID() {
			return nil
		}
	}
	return producer
}

// argReturnSlot is the result of its producing call an argument node's value
// takes, and whether that call yields several (see LazyNode.argReturnSlot);
// (0, false) for any other node.
func argReturnSlot(target TrackerNodeInterface) (int, bool) {
	if n, ok := target.(*LazyNode); ok {
		return n.argReturnSlot()
	}
	return 0, false
}

// returnsOf returns the return statements recorded for fn.
func (e *Extractor) returnsOf(fn *metadata.Call) [][]metadata.CallArgument {
	meta := e.tree.GetMetadata()
	if meta == nil || meta.StringPool == nil {
		return nil
	}
	name := meta.StringPool.GetString(fn.Name)
	pkg := meta.StringPool.GetString(fn.Pkg)
	if recv := meta.StringPool.GetString(fn.RecvType); recv != "" {
		if m := findMethodByName(meta, pkg, recv, name); m != nil {
			return m.Returns
		}
	} else if f := findFunctionByName(meta, pkg, name); f != nil {
		return f.Returns
	}
	return nil
}

// returnedCall returns the position of the one call every return statement
// of fn returns in result slot, and false when a return holds anything else
// there or two returns hold different calls. A bare `nil` is skipped as in
// returnedValue. The position is the call's own, so it matches the edge the
// call made in fn.
func (e *Extractor) returnedCall(fn *metadata.Call, slot int) (int, bool) {
	pos, found := 0, false
	for _, ret := range e.returnsOf(fn) {
		if len(ret) == 0 {
			continue
		}
		if slot >= len(ret) {
			return 0, false
		}
		v := &ret[slot]
		switch {
		case v.GetKind() == metadata.KindIdent && v.GetName() == "nil":
			continue
		case v.GetKind() != metadata.KindCall, found && v.Position != pos:
			return 0, false
		}
		pos, found = v.Position, true
	}
	return pos, found
}

// returnedValue returns the local every return statement of fn returns in
// result slot, with the field chain the return selects from it, or "" when
// the returns disagree or one returns anything but a variable. A bare `nil`
// return (an error path) returns no router and is skipped. The slot is the
// caller's: `_, late := BuildLate()` owns BuildLate's second result, and
// reading the first scoped it against the routers of another value.
func (e *Extractor) returnedValue(fn *metadata.Call, slot int) (string, []string) {
	root, path := "", []string(nil)
	for _, ret := range e.returnsOf(fn) {
		if len(ret) == 0 {
			continue
		}
		if slot >= len(ret) {
			return "", nil
		}
		r, p := selectorPath(&ret[slot])
		if r == nil {
			return "", nil
		}
		if len(p) == 0 && r.GetName() == "nil" {
			continue
		}
		if root == "" {
			root, path = r.GetName(), p
		} else if r.GetName() != root || !slices.Equal(p, path) {
			return "", nil
		}
	}
	return root, path
}

// classify places node relative to the scope's field.
//
// A call whose receiver follows back to the produced value is on the field
// when it selects the field (or a part of it), and off when it selects
// another one. A call on the WHOLE value (`m.Get(...)` on a project router
// whose method registers on `m.ChiRouter`) is open, so the walk reaches the
// registration inside it — unless it is itself a registration or mount, which
// the walk does not look inside: that one is on when the method's own body
// registers on the field of its receiver, among whatever else it registers on. A registration or mount whose
// router cannot be followed back at all is off.
func (s *fieldScope) classify(e *Extractor, node TrackerNodeInterface) fieldClass {
	edge := node.GetEdge()
	if edge == nil {
		return fieldOpen
	}
	if s.bySlot && edge.Caller.BaseID() == s.frame {
		if s.hasSlotCall && edge.Position == s.slotCall {
			return fieldOn
		}
		return fieldOff
	}
	path, rel := s.relate(e, node, edge)
	switch rel {
	case relField:
		return fieldOn
	case relOther:
		return fieldOff
	}
	if !e.isRouterCall(node) {
		return fieldOpen
	}
	if rel == relWhole && s.bodyRegistersOn(e, edge, s.path[len(path):]) {
		return fieldOn
	}
	return fieldOff
}

// fieldScopedChildren drops the children a field scope does not walk, so
// router-scope middleware registered on another field is not gathered for
// this one's routes. Without a scope it returns children unchanged.
func (e *Extractor) fieldScopedChildren(children []TrackerNodeInterface) []TrackerNodeInterface {
	s := e.fieldScope
	if s == nil {
		return children
	}
	out := make([]TrackerNodeInterface, 0, len(children))
	for _, child := range children {
		if s.classify(e, child) != fieldOff {
			out = append(out, child)
		}
	}
	return out
}

// isRouterCall reports whether node is a route registration or a mount.
func (e *Extractor) isRouterCall(node TrackerNodeInterface) bool {
	if len(e.routeMatchersFor(node)) > 0 {
		return true
	}
	for _, m := range e.mountMatchers {
		if m.MatchNode(node) {
			return true
		}
	}
	return false
}

// fieldRelation is how a call's receiver relates to the scope's field.
type fieldRelation int

const (
	// relUnknown: the receiver is not followed back to the producer.
	relUnknown fieldRelation = iota
	// relField: the receiver is the field or a part of it.
	relField
	// relWhole: the receiver is the produced value, or a part of it that
	// contains the field.
	relWhole
	// relOther: the receiver is another part of the value, or another
	// variable of the producer.
	relOther
)

// relate follows the receiver of edge — written in the frame of edge's caller
// — back through the parameter and receiver bindings of the calls that
// entered each frame, until it is an expression of the producer's own frame.
// It returns the field chain reached below the produced value with the
// relation that chain has to the scope's.
func (s *fieldScope) relate(e *Extractor, node TrackerNodeInterface, edge *metadata.CallGraphEdge) ([]string, fieldRelation) {
	root, path := selectorPath(receiverExpr(edge))
	if root == nil {
		return nil, relUnknown
	}
	// A plain copy of a variable (`x := rs; x.Admin.Get(...)`) is followed to
	// the variable in each frame, or the copy binds to nothing (issue #718).
	impl, _ := e.contextProvider.(*ContextProviderImpl)
	name := impl.fieldAlias(edge, root.GetName())
	frame, at, in := edge.Caller.BaseID(), node, edge
	for hops := 0; frame != s.frame; hops++ {
		if hops >= paramHopLimit {
			return nil, relUnknown
		}
		if s.holder != "" && frame == s.caller {
			if name != s.holder {
				return path, relOther
			}
			return s.compare(append(slices.Clip(s.retPath), path...))
		}
		enc := enclosingFrame(at, frame, false)
		if enc == nil {
			return nil, relUnknown
		}
		into := enc.GetEdge()
		var bound *metadata.CallArgument
		if a, ok := into.ParamArgMap[name]; ok {
			bound = &a
		} else if name == s.recvName(e, into) {
			bound = receiverExpr(into)
		}
		outerRoot, outerPath := selectorPath(bound)
		if outerRoot == nil {
			return nil, relUnknown
		}
		name, path = impl.fieldAlias(into, outerRoot.GetName()), append(slices.Clip(outerPath), path...)
		frame, at, in = into.Caller.BaseID(), enc, into
	}
	// The returned local takes the same alias rule at the call reached in the
	// producer's frame, so `out := rs; rs.Admin.Get(...); return out` and
	// `out := rs; out.Admin.Get(...); return out` both name rs on each side.
	// A copy written below that call is not followed there, which leaves the
	// registration off the field rather than guessed onto it.
	if name != impl.fieldAlias(in, s.root) {
		return path, relOther
	}
	return s.compare(path)
}

// compare relates a field chain below the produced value to the scope's.
func (s *fieldScope) compare(path []string) ([]string, fieldRelation) {
	switch {
	case hasPathPrefix(path, s.path):
		return path, relField
	case hasPathPrefix(s.path, path):
		return path, relWhole
	}
	return path, relOther
}

// bodyRegistersOn reports whether the method edge enters registers on the
// field chain rest of its own receiver — read off the method's call-graph
// edges, since a registration matched at its call site is not walked into.
// `func (r *Router) Get(p string, h http.HandlerFunc) { r.ChiRouter.Get(p, h) }`
// registers on `ChiRouter`. A method that also registers on a sibling field
// (`rs.Public.Get(p, h); rs.Admin.Get(p, h)`) serves the route on both, so it
// is on for each field's mount; only one that never touches the field is off.
func (s *fieldScope) bodyRegistersOn(e *Extractor, edge *metadata.CallGraphEdge, rest []string) bool {
	recv := s.recvName(e, edge)
	meta := e.tree.GetMetadata()
	if recv == "" || meta == nil {
		return false
	}
	for _, inner := range meta.Callers[edge.Callee.BaseID()] {
		root, path := selectorPath(receiverExpr(inner))
		if root != nil && root.GetName() == recv && hasPathPrefix(path, rest) && e.isRouterCall(newEdgeNode(inner)) {
			return true
		}
	}
	return false
}

// recvName returns the receiver name of the method edge calls, "" for a
// function or an unnamed receiver.
func (s *fieldScope) recvName(e *Extractor, edge *metadata.CallGraphEdge) string {
	meta := e.tree.GetMetadata()
	if meta == nil || meta.StringPool == nil {
		return ""
	}
	recvType := meta.StringPool.GetString(edge.Callee.RecvType)
	if recvType == "" {
		return ""
	}
	id := edge.Callee.BaseID()
	if name, ok := s.recvNames[id]; ok {
		return name
	}
	name := ""
	if m := findMethodByName(meta, meta.StringPool.GetString(edge.Callee.Pkg), recvType, meta.StringPool.GetString(edge.Callee.Name)); m != nil {
		name = m.RecvName
	}
	if s.recvNames == nil {
		s.recvNames = map[string]string{}
	}
	s.recvNames[id] = name
	return name
}

// receiverExpr returns the expression a method call is made on; for a chained
// call (`rs.Public.With(mw).Get(...)`), the one the chain starts from. nil for
// a function call, or a chain that starts from one.
func receiverExpr(edge *metadata.CallGraphEdge) *metadata.CallArgument {
	for hops := 0; edge != nil && hops < maxChainHops; edge, hops = edge.ChainParent, hops+1 {
		if edge.Receiver != nil {
			return edge.Receiver
		}
	}
	return nil
}

// selectorPath splits an expression that is part of a variable into that
// variable's identifier and the field chain selected from it, outermost
// first: `&rs.Inner.Public` is (rs, [Inner Public]). A nil root means the
// expression computes a new value, as for valueRoot.
func selectorPath(arg *metadata.CallArgument) (*metadata.CallArgument, []string) {
	var rev []string
	for depth := 0; arg != nil && depth < wrapperExprDepth; depth++ {
		switch arg.GetKind() {
		case metadata.KindIdent:
			slices.Reverse(rev)
			return arg, rev
		case metadata.KindSelector:
			if arg.Sel == nil {
				return nil, nil
			}
			rev = append(rev, arg.Sel.GetName())
			arg = arg.X
		case metadata.KindUnary, metadata.KindStar, metadata.KindParen:
			arg = arg.X
		default:
			return nil, nil
		}
	}
	return nil, nil
}

// hasPathPrefix reports whether path starts with prefix.
func hasPathPrefix(path, prefix []string) bool {
	return len(path) >= len(prefix) && slices.Equal(path[:len(prefix)], prefix)
}
