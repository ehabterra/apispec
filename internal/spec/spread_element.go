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
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// spreadArgOf returns the argument a call spreads with `...`, or nil when its
// final argument is an ordinary one.
func spreadArgOf(edge *metadata.CallGraphEdge) *metadata.CallArgument {
	if edge == nil || !edge.Spread || len(edge.Args) == 0 {
		return nil
	}
	return edge.Args[len(edge.Args)-1]
}

// lastSpreadElement returns the last value of the slice that call spreads, when
// the code that builds it says so — the element a variadic registrar's endpoint
// handler is.
//
// A wrapper that forwards its handler chain spreads a slice into the
// registrar, and the handler is that slice's LAST element, not the slice:
//
//	func (c *Combo) Get(h ...any) *Combo {
//		c.r.Get(c.pattern, append(c.h, h...)...)
//	}
//	r.Combo("/repos", reqToken()).Get(listRepos)
//
// Read as a value, `append(c.h, h...)` is a call with no handler-shaped
// argument and `h` binds to the FIRST variadic argument (ParamArgMap records
// one value per parameter), so the route was documented empty, and a
// `GetNoMW(mw, list)` documented the middleware (issue #612).
//
// inv is the invocation of the function call is written in; it may be nil when
// no frame is known. view is how the chain is read there (chainSiteOf). outer reports where the element is written: in inv's
// caller (an argument of inv itself) or in the function call is written in. A
// variadic parameter appended WITHOUT a spread (`append(c.h, h)`) is the slice
// h as one element, which no handler is, so it is nil too.
func lastSpreadElement(cp ContextProvider, call, inv *metadata.CallGraphEdge, view chainView) (elem *metadata.CallArgument, outer bool) {
	elems, outer, _ := spreadTail(cp, call, inv, view)
	if len(elems) == 0 {
		return nil, false
	}
	last := elems[len(elems)-1]
	if !outer && isVariadicParam(last, inv) {
		return nil, false
	}
	return last, outer
}

// chainView is how the chain one call spreads is read, given the calls it is
// passed on through.
type chainView struct {
	// part: something is registered in front of it, so that a path leaving it
	// empty has a say in what the chain ends with (sliceReader.variable).
	part bool
	// none: the slice the function was passed is known to be empty, as if its
	// caller listed no argument.
	none bool
	// slice is the chain read, when it is not the one the call spreads: what
	// the call passes on for a slice parameter that is not variadic
	// (forwardedChain).
	slice *metadata.CallArgument
}

// spreadTail returns the elements that the slice call spreads is known to END with
// (sliceEnd), in order, and where they are written (see lastSpreadElement for
// outer). The elements of the function's own variadic parameter are inv's
// variadic arguments, unless inv spreads a slice of its own, which is one more
// frame (forwardedChain). empty reports that the slice is known to hold nothing,
// where no elements are otherwise not known.
func spreadTail(cp ContextProvider, call, inv *metadata.CallGraphEdge, view chainView) (elems []*metadata.CallArgument, outer, empty bool) {
	end := sliceEndAt(cp, call, view)
	for ; end != nil && end.param != ""; end = end.before {
		if view.none {
			continue
		}
		name, from, ok := variadicParamOf(inv)
		if !ok || name != end.param || inv.Spread {
			return nil, false, false
		}
		if from += end.skip; from < len(inv.Args) {
			if end.cleared {
				return nil, false, false
			}
			return inv.Args[from:], true, false
		}
	}
	if end == nil {
		return nil, false, false
	}
	return end.elems, false, end.empty()
}

// forwardedChain returns the slice inv passes for the chain that call reads in
// view — call being written in the function inv invokes — when that chain ends
// with one of the function's parameters: what inv passes for it is then one more
// frame's chain, written in inv's caller, and ends as call's does.
//
//	func (a *Router) POST(p string, hs ...gin.HandlerFunc) { a.handle("POST", p, hs) }
//	func (a *Router) handle(m, p string, hs gin.HandlersChain) { a.e.Handle(m, p, hs...) }
//
// The slice is nil for a variadic parameter, whose chain inv spreads as its own
// (`a.relay(p, hs...)`). For one that is not variadic it is inv's argument (`hs`
// in POST): without the hop, the parameter's binding is the first handler that
// argument holds (ParamArgMap), a middleware as a rule.
//
// False when call's chain ends with anything else (spreadTail reads it), when it
// leaves some of the chain out (`hs[1:]...`), which may be all that is passed
// on, or has cleared it, or when inv lists a variadic parameter's arguments.
func forwardedChain(cp ContextProvider, call, inv *metadata.CallGraphEdge, view chainView) (*metadata.CallArgument, bool) {
	end := sliceEndAt(cp, call, view)
	if inv == nil || end == nil || end.param == "" || end.skip > 0 || end.cleared {
		return nil, false
	}
	if name, _, ok := variadicParamOf(inv); ok && name == end.param {
		return nil, spreadArgOf(inv) != nil
	}
	sig := calleeSignature(inv)
	if sig == nil {
		return nil, false
	}
	for i, param := range sig.Args {
		if param.GetName() == end.param && param.GetKind() != metadata.KindEllipsis && i < len(inv.Args) {
			return inv.Args[i], true
		}
	}
	return nil, false
}

// chainSite is the call whose spread slice ends a registration's chain on one
// path, and how it is read there.
type chainSite struct {
	// node makes the call, and frame invoked the function it is in, nil when
	// the path shows no invocation. inv is frame's.
	node, frame TrackerNodeInterface
	inv         *metadata.CallGraphEdge
	view        chainView
}

// chainSiteOf finds where the chain node's call spreads is written, following
// one that a function passes on as a slice (forwardedChain) to the frame
// frameOf says invoked it. empty reports that the chain holds nothing.
//
// A chain passed on can be empty, and what is registered then is what each
// function on the way put in front of it. So the last frame that has anything
// is the one to read:
//
//	func post(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
//		r.POST(p, append([]gin.HandlerFunc{h}, ms...)...)
//	}
//	post("/x", create, []gin.HandlerFunc{}...)   // create
func chainSiteOf(cp ContextProvider, node TrackerNodeInterface, frameOf func(TrackerNodeInterface) TrackerNodeInterface, view chainView, hops int) (at chainSite, empty bool) {
	at = chainSite{node: node, view: view}
	if at.frame = frameOf(node); at.frame != nil {
		at.inv = at.frame.GetEdge()
	}
	call := node.GetEdge()
	if slice, ok := forwardedChain(cp, call, at.inv, view); ok && hops < paramHopLimit {
		end := sliceEndAt(cp, call, view)
		passed, none := chainSiteOf(cp, at.frame, frameOf, chainView{part: view.part || !end.before.empty(), slice: slice}, hops+1)
		if !none {
			return passed, false
		}
		at.view.none = true
	}
	_, _, empty = spreadTail(cp, call, at.inv, at.view)
	return at, empty
}

// handedInFront returns what a call hands a function of the module for arg, the
// handler in front of the chain it spreads (`r.post(p, h, ms...)`): arg itself,
// unless the code ahead of the call put another value in it (sliceReader.held),
// nil when that is not known. For any other call it is arg.
func handedInFront(cp ContextProvider, call *metadata.CallGraphEdge, arg *metadata.CallArgument) *metadata.CallArgument {
	if chain := spreadArgOf(call); chain == nil || chain == arg {
		return arg
	}
	if _, _, ok := variadicParamOf(call); !ok {
		return arg
	}
	return heldAt(cp, call, arg)
}

// handedElement follows elem, an element the function node's call is in writes
// itself, to the argument it was handed for it, as far as a function on the way
// put another value in its parameter first:
//
//	func (r *R) own(p string, h gin.HandlerFunc, ms ...gin.HandlerFunc) {
//		h = fixed
//		r.post(p, h, ms...)   // post's h is fixed, and not what own was passed
//	}
//
// The value is then returned with the node it is read at, and elem and node as
// they are when nothing does, which leaves the hops to the caller. Nil when what
// was handed on is not known (sliceReader.held).
func handedElement(cp ContextProvider, elem *metadata.CallArgument, node TrackerNodeInterface, frameOf func(TrackerNodeInterface) TrackerNodeInterface) (*metadata.CallArgument, TrackerNodeInterface) {
	cur, at := elem, node
	for hops := 0; hops < paramHopLimit && namesParam(cur, at.GetEdge().Caller); hops++ {
		frame := frameOf(at)
		if frame == nil {
			break
		}
		passed, ok := frame.GetEdge().ParamArgMap[cur.GetName()]
		if !ok {
			break
		}
		cur, at = heldAt(cp, frame.GetEdge(), &passed), frame
		if cur == nil {
			return nil, nil
		}
		if cur != &passed {
			elem, node = cur, at
		}
	}
	return elem, node
}

// isVariadicParam reports whether an argument is the bare name of the variadic
// parameter of the function inv invokes. A local slice can share that name, and
// the arguments of inv are its elements only when it was made from the
// parameter (namesParam): `hs := append([]gin.HandlerFunc{auth}, hs...)`, not
// `hs := chains[key]`.
func isVariadicParam(arg *metadata.CallArgument, inv *metadata.CallGraphEdge) bool {
	arg = metadata.UnwrapParens(arg)
	if arg == nil || arg.GetKind() != metadata.KindIdent {
		return false
	}
	name, _, ok := variadicParamOf(inv)
	return ok && arg.GetName() == name && namesParam(arg, inv.Callee)
}

// appendedSlice returns the slice an expression ends with: the last one spread
// into an append, at any depth, or the expression itself.
func appendedSlice(slice *metadata.CallArgument) *metadata.CallArgument {
	for depth := 0; depth < maxHandlerUnwraps && isBuiltinAppend(slice) && slice.Spread && len(slice.Args) == 2; depth++ {
		slice = slice.Args[1]
	}
	return slice
}

// isBuiltinAppend reports whether a call is the predeclared append. The callee
// ident carries no package exactly when it resolves to the universe scope
// (metadata's handleIdent), so a local or package-level function that shadows
// the name is not mistaken for it.
func isBuiltinAppend(call *metadata.CallArgument) bool { return isBuiltinCall(call, "append") }

// isBuiltinCall is isBuiltinAppend for any predeclared function.
func isBuiltinCall(call *metadata.CallArgument, name string) bool {
	if call == nil || call.GetKind() != metadata.KindCall {
		return false
	}
	fun := call.Fun
	return fun != nil && fun.GetKind() == metadata.KindIdent && fun.GetName() == name && fun.GetPkg() == ""
}

// variadicParamOf returns the name of the variadic parameter of the function an
// edge invokes and the argument position it starts at, from the declaration's
// recorded signature: a `...T` parameter keeps KindEllipsis there (see
// paramIndex.isVariadic). False for a callee with no in-module declaration —
// a closure, a dependency's function — or one that is not variadic.
func variadicParamOf(inv *metadata.CallGraphEdge) (string, int, bool) {
	sig := calleeSignature(inv)
	if sig == nil || len(sig.Args) == 0 {
		return "", 0, false
	}
	last := len(sig.Args) - 1
	param := sig.Args[last]
	if param.GetKind() != metadata.KindEllipsis || param.GetName() == "" {
		return "", 0, false
	}
	return param.GetName(), last, true
}

// calleeSignature returns the recorded signature of the function an edge
// invokes, nil for a callee with no in-module declaration.
func calleeSignature(inv *metadata.CallGraphEdge) *metadata.CallArgument {
	if inv == nil || inv.Callee.Meta == nil {
		return nil
	}
	meta := inv.Callee.Meta
	pkg := getString(meta, inv.Callee.Pkg)
	name := getString(meta, inv.Callee.Name)
	recv := strings.TrimPrefix(getString(meta, inv.Callee.RecvType), "*")
	recv = strings.TrimPrefix(strings.TrimPrefix(recv, pkg+"."), "*")

	var sig *metadata.CallArgument
	if recv == "" {
		if fn := meta.FunctionInPackage(pkg, name); fn != nil {
			sig = &fn.Signature
		}
	} else if typ := meta.TypeInPackage(pkg, recv); typ != nil {
		for i := range typ.Methods {
			if getString(meta, typ.Methods[i].Name) == name {
				sig = &typ.Methods[i].Signature
				break
			}
		}
	}
	return sig
}
