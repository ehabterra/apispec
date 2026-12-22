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

// Handlers handed down through several calls.
//
//	func (a *Router) Post(p string, h http.HandlerFunc) { a.handle("POST", p, h) }
//	func (a *Router) handle(m, p string, h http.HandlerFunc) {
//		a.r.Method(m, p, h)
//		a.r.Method("OPTIONS", p, cors)
//	}
//
// At the registration `h` is handle's parameter, and what handle was called
// with is Post's. One binding therefore names another parameter, which has no
// body either, and the route documented nothing (issue #850). handedSpec goes on
// through the enclosing invocations, one at a time as resolveArgThroughParams
// does, until a binding names a function.
//
// Only for an argument of the registration that opens a route. That is the one
// place the walk cannot do without: the handler is never called anywhere, only
// passed, so nothing else pulls it under the route. Below a route every
// callback a project passes through two helpers (`db.WithTx(ctx, func…)`) would
// follow the same rule, and on gitea expanding those raised the copies the
// instance cap drops from 1.5M to 2.5M, and cost 45 statuses and 113 parameters
// their copy.

// paramKey names a parameter: the function's base ID and the parameter's name.
type paramKey struct {
	fn   string
	name string
}

// routeArg reports whether arg is an argument of a call that registers a route,
// nested in one (`Method(m, p, log(h))`), or a value handed down to one. It is
// a fact about the argument, not the path: the prune's index lists what a
// marked argument can be substituted by, and the expansion substitutes nothing
// else.
func (t *LazyTree) routeArg(arg *metadata.CallArgument) bool {
	if t.routeArgs == nil {
		t.routeArgs = map[*metadata.CallArgument]bool{}
		if t.terminalRouteMatch != nil {
			for i := range t.meta.CallGraph {
				if e := &t.meta.CallGraph[i]; t.terminalRouteMatch(e) {
					for _, arg := range e.Args {
						t.markRouteArg(arg)
					}
				}
			}
		}
	}
	return t.routeArgs[arg]
}

// markRouteArg marks arg and the values nested in it as routeArg's. A nested
// call is walked by its edge's arguments, which need not be the expression's
// own pointers; a parenthesised argument — `(wrap(h))` — is the value inside
// the parentheses, whose call edge carries the handler.
//
// A value handed down is marked while the prune's index is built, and is always
// marked before its own arguments are listed. Beneath a registration it is the
// child internBoundArg made, an identity nothing but the enumeration that marks
// it lists (boundSpecVariants, handedSpreadVariants). The same expression met
// earlier, as an argument of the forwarding call, is another identity, and the
// variants of what is nested in it are listed for each of the two.
func (t *LazyTree) markRouteArg(arg *metadata.CallArgument) {
	if arg == nil || t.routeArgs[arg] {
		return
	}
	t.routeArgs[arg] = true
	if arg.GetKind() == metadata.KindParen {
		t.markRouteArg(arg.X)
	}
	for _, nested := range arg.Args {
		t.markRouteArg(nested)
	}
	if arg.GetKind() == metadata.KindCall && arg.Edge != nil {
		for _, nested := range arg.Edge.Args {
			t.markRouteArg(nested)
		}
	}
}

// handsToRoute reports whether spec is an argument of the registration that
// opens a route on this path: n is that registration, or a value nested in its
// arguments. A registration reached inside another route opens none, and what
// it is handed the outer one already lists.
func (n *LazyNode) handsToRoute(spec childSpec) bool {
	if n.routeScope != 0 && !n.isArgument {
		return false
	}
	at := n
	for at.isArgument && at.parent != nil {
		at = at.parent
	}
	return at.routeScope == 0 && n.tree.routeArg(spec.arg) && n.tree.terminalRouteMatch(at.edge)
}

// passedName returns the identifier arg passes: arg itself, or the one a
// conversion in it converts (`http.HandlerFunc(h)`), through any parentheses
// around either (`(h)`, `(http.HandlerFunc((h)))`), or nil when it passes
// something else. A registration's argument is bound by either form: the
// conversion names a type, so left alone it expanded the key of the name `h`,
// and a middleware wrapped around it fell to whatever type implements its
// interface parameter.
func passedName(arg *metadata.CallArgument) *metadata.CallArgument {
	for i := 0; i < maxHandlerUnwraps && arg != nil; i++ {
		arg = metadata.UnwrapParens(arg)
		if arg == nil || arg.GetKind() != metadata.KindTypeConversion {
			break
		}
		arg = convertedHandler(arg)
	}
	if arg == nil || arg.GetKind() != metadata.KindIdent {
		return nil
	}
	return arg
}

// handedSpec is boundSpec for an argument of the registration that opens a
// route: param, the name it passes, is read in the invocation it is a parameter
// of, wherever on the path that is, and followed through every call that
// forwarded it. A local is bound by no invocation, whatever parameter shares
// its name, unless it was made from that parameter (namesParam).
//
// Nor is a chain spread from one of the function's parameters, which gets here
// only when no element of it is known to expand (spreadSpecs): its binding is the
// first handler passed for it, at this hop or one further out, and the route is
// not documented with that one either (spreadHandlerArg).
func (n *LazyNode) handedSpec(spec childSpec, param *metadata.CallArgument) childSpec {
	param, own := n.tree.passedInFront(spec, param)
	if own != nil {
		sub, _ := n.tree.substituteWith(spec, own)
		return sub
	}
	if !namesParam(param, spec.argEdge.Caller) {
		return spec
	}
	frame := n.invocationOf(spec.argEdge.Caller.BaseID())
	if frame == nil || spec.arg == spreadArgOf(spec.argEdge) {
		return spec
	}
	value := frame.handedValue(n.tree.internBoundArg(frame.edge, param.GetName()))
	sub, ok := n.tree.substituteWith(spec, value)
	if !ok || n.tree.closureBound(spec.argEdge, param) {
		return spec
	}
	return sub
}

// passedInFront is handedInFront for param, the name spec passes to a
// registration. A handler the function put in it itself is returned as own, else
// the parameter whose value is passed, which is nil when it is not known.
func (t *LazyTree) passedInFront(spec childSpec, param *metadata.CallArgument) (passed, own *metadata.CallArgument) {
	held := handedInFront(t.contextProvider(), spec.argEdge, param)
	if held == nil || held == param || held.Param {
		return held, nil
	}
	return nil, handlerArgValue(held)
}

// invocationOf returns the nearest node above n that invokes fn, the function
// an argument of n is written in, or nil when the path does not show it.
//
// The parent usually is that node. Two things can sit in between. One is a call
// fn makes itself: the call an argument is nested in (`Method(m, p, log(h))`),
// or the producer of the value the call is made on (`g := e.Group(""); g.GET(p,
// h)`). The other is the invocations a value was handed down through, when n is
// that value: `a.handle(m, p, log(h))` puts `log(h)` under the registration in
// handle, and its `h` is a parameter of handle's caller. Anything else is a
// call reached some other way, above which an invocation of fn is another one,
// whose bindings are not this path's.
func (n *LazyNode) invocationOf(fn string) *LazyNode {
	if n.edge == nil {
		return nil
	}
	in := n.edge.Caller.BaseID()
	for at, steps := n.parent, 0; at != nil && at.edge != nil && steps < enclosingFrameLimit; at, steps = at.parent, steps+1 {
		switch {
		case at.edge.Callee.BaseID() == in:
			if in == fn {
				return at
			}
			in = at.edge.Caller.BaseID()
		case at.edge.Caller.BaseID() != in:
			return nil
		}
	}
	return nil
}

// handedValue follows value, an argument of the call n was reached by, to what
// this path's callers handed down: value itself when it is no parameter, else
// the function an invocation further out bound to it, else nil. A parameter is
// never read as a function that merely shares its name (`func (a *Router)
// Post(p string, create http.HandlerFunc)` beside a handler called create).
func (n *LazyNode) handedValue(value *metadata.CallArgument) *metadata.CallArgument {
	t, at := n.tree, n
	for hops := 0; hops < paramHopLimit; hops++ {
		frame := at.binderOf(value)
		if frame == nil {
			if hops > 0 && !t.expandable(value) {
				return nil
			}
			return value
		}
		if hops == 0 && len(t.handedTo(at.edge, value)) == 0 {
			return nil
		}
		value, at = t.internBoundArg(frame.edge, value.GetName()), frame
	}
	return nil
}

// binderOf returns the invocation that binds value, an argument of n's call,
// when value is a parameter of the function that call is written in, and nil
// when it is anything else or the path does not show that invocation.
func (n *LazyNode) binderOf(value *metadata.CallArgument) *LazyNode {
	if !namesParam(value, n.edge.Caller) {
		return nil
	}
	frame := n.invocationOf(n.edge.Caller.BaseID())
	if frame == nil {
		return nil
	}
	if _, ok := frame.edge.ParamArgMap[value.GetName()]; !ok {
		return nil
	}
	return frame
}

// expandable reports whether value is a function with a body, or a call that
// returns one: what substituting it for a registration's argument is for
// (substituteWith).
func (t *LazyTree) expandable(value *metadata.CallArgument) bool {
	if value == nil {
		return false
	}
	factory := t.returnsClosure(value)
	return (factory || t.funcValued(value)) && t.hasBody(strings.TrimPrefix(value.ID(), "*"), factory)
}

// hasBody reports whether the walk finds calls beneath the value key names: its
// own, or, for a factory that makes none, those of the closure it returns
// (buildPlan's expandBound). An argument's key carries a position suffix, and
// both maps are keyed by the position-stripped form.
func (t *LazyTree) hasBody(key string, factory bool) bool {
	base := metadata.StripToBase(key)
	return len(t.edgesFor(base)) > 0 || (factory && len(t.meta.ParentFunctions[base]) > 0)
}

// returnsClosure reports whether value is a call to a handler factory: a
// function that returns a literal it writes (`func (s *srv) list()
// http.HandlerFunc { return func(…){…} }`). The call's own type cannot say so,
// since http.HandlerFunc is declared outside the analyzed set.
func (t *LazyTree) returnsClosure(value *metadata.CallArgument) bool {
	if value == nil || value.Edge == nil || value.GetKind() != metadata.KindCall {
		return false
	}
	fn := value.Edge.Callee.BaseID()
	if v, ok := t.closureFactories[fn]; ok {
		return v
	}
	v := slices.ContainsFunc(t.calleeBody(value.Edge).returns, func(ret []metadata.CallArgument) bool {
		return len(ret) > 0 && handlerArgValue(&ret[0]).GetKind() == metadata.KindFuncLit
	})
	if t.closureFactories == nil {
		t.closureFactories = map[string]bool{}
	}
	t.closureFactories[fn] = v
	return v
}

// handedTo is handedValues for value, an argument of the call inv, read as a
// parameter of the function inv is written in.
func (t *LazyTree) handedTo(inv *metadata.CallGraphEdge, value *metadata.CallArgument) []*metadata.CallArgument {
	if !namesParam(value, inv.Caller) {
		return nil
	}
	return t.handedValues(paramKey{fn: inv.Caller.BaseID(), name: value.GetName()})
}

// handedValues lists every expandable function p can hold, over all call sites
// and any number of forwarding calls between them and p's function. It is the
// enumeration of handedValue's walk: wider, since it follows call sites no
// single path passes through, and never narrower, since a value missing here is
// one the prune drops (see boundSpecVariants).
//
// Memoized, and a parameter that can hold none answers for every parameter the
// search passed through, so the contexts and writers that make up most of the
// graph are each searched once.
func (t *LazyTree) handedValues(p paramKey) []*metadata.CallArgument {
	if values, ok := t.handed[p]; ok {
		return values
	}
	var values []*metadata.CallArgument
	added := map[*metadata.CallArgument]bool{}
	add := func(value *metadata.CallArgument) {
		if !added[value] {
			added[value] = true
			values = append(values, value)
		}
	}
	seen := map[paramKey]bool{p: true}
	queue := []paramKey{p}
	for i := 0; i < len(queue); i++ {
		at := queue[i]
		if known, ok := t.handed[at]; ok {
			for _, value := range known {
				add(value)
			}
			continue
		}
		for _, inv := range t.meta.Callees[at.fn] {
			value := t.internBoundArg(inv, at.name)
			if value == nil {
				continue
			}
			if t.expandable(value) {
				add(value)
			}
			if !namesParam(value, inv.Caller) {
				continue
			}
			if next := (paramKey{fn: inv.Caller.BaseID(), name: value.GetName()}); !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	if t.handed == nil {
		t.handed = map[paramKey][]*metadata.CallArgument{}
	}
	if len(values) == 0 {
		for _, at := range queue {
			t.handed[at] = nil
		}
	}
	t.handed[p] = values
	return values
}
