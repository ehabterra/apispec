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
	if producer == nil {
		return nil
	}
	root, path := e.returnedValue(producer)
	if root == "" {
		return nil
	}
	full := append(slices.Clip(path), field...)
	return &fieldScope{
		frame: producer.BaseID(),
		root:  root,
		path:  full,
		key:   "|field:" + root + "." + strings.Join(full, "."),
	}
}

// returnedValue returns the local every return statement of fn returns as its
// first value, with the field chain the return selects from it, or "" when the
// returns disagree or one returns anything but a variable. A bare `nil` return
// (an error path) returns no router and is skipped.
func (e *Extractor) returnedValue(fn *metadata.Call) (string, []string) {
	meta := e.tree.GetMetadata()
	if meta == nil || meta.StringPool == nil {
		return "", nil
	}
	name := meta.StringPool.GetString(fn.Name)
	pkg := meta.StringPool.GetString(fn.Pkg)
	var returns [][]metadata.CallArgument
	if recv := meta.StringPool.GetString(fn.RecvType); recv != "" {
		if m := findMethodByName(meta, pkg, recv, name); m != nil {
			returns = m.Returns
		}
	} else if f := findFunctionByName(meta, pkg, name); f != nil {
		returns = f.Returns
	}
	root, path := "", []string(nil)
	for _, ret := range returns {
		if len(ret) == 0 {
			continue
		}
		r, p := selectorPath(&ret[0])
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
	name := impl.identAlias(edge, root.GetName())
	frame, at, in := edge.Caller.BaseID(), node, edge
	for hops := 0; frame != s.frame; hops++ {
		if hops >= paramHopLimit {
			return nil, relUnknown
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
		name, path = impl.identAlias(into, outerRoot.GetName()), append(slices.Clip(outerPath), path...)
		frame, at, in = into.Caller.BaseID(), enc, into
	}
	// The returned local takes the same alias rule at the call reached in the
	// producer's frame, so `out := rs; rs.Admin.Get(...); return out` and
	// `out := rs; out.Admin.Get(...); return out` both name rs on each side.
	// A copy written below that call is not followed there, which leaves the
	// registration off the field rather than guessed onto it.
	switch {
	case name != impl.identAlias(in, s.root):
		return path, relOther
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
