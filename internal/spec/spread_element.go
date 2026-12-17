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

// lastSpreadElement returns the value a slice ends with, when the code that
// builds it says so — the element a variadic registrar's endpoint handler is.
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
// slice is written in the function inv invoked; inv may be nil when no frame is
// known. outer reports where the element is written: in inv's caller (an
// argument of inv itself) or in the function the slice is written in. A
// variadic parameter appended WITHOUT a spread (`append(c.h, h)`) is the slice
// h as one element, which no handler is, so it is nil too.
func lastSpreadElement(slice *metadata.CallArgument, inv *metadata.CallGraphEdge) (elem *metadata.CallArgument, outer bool) {
	elems, outer, _ := spreadTail(slice, inv, 0)
	if len(elems) == 0 {
		return nil, false
	}
	last := elems[len(elems)-1]
	if !outer && isVariadicParam(last, inv) {
		return nil, false
	}
	return last, outer
}

// spreadTail returns the elements a slice is known to END with, in order, and
// where they are written (see lastSpreadElement for outer). Two shapes are
// read, and only from facts:
//
//   - the builtin append: `append(base, xs...)` ends with xs's elements, or
//     base's when xs is provably empty; `append(base, a, b)` ends with a, b;
//   - the function's own variadic parameter: its elements are inv's variadic
//     arguments, unless inv spreads a slice of its own, which is one more frame
//     (forwardedChain).
//
// Everything else — a field, a local slice — is unknown and nil: which value
// sits at the end is not something the code shows, and the parameter's
// recorded binding is only its FIRST element (golden rule #7). empty reports
// that the slice provably has no elements, which is what lets
// `append(base, xs...)` fall back to base.
func spreadTail(slice *metadata.CallArgument, inv *metadata.CallGraphEdge, depth int) (elems []*metadata.CallArgument, outer, empty bool) {
	if slice == nil || depth >= maxHandlerUnwraps {
		return nil, false, false
	}
	if isBuiltinAppend(slice) {
		args := slice.Args
		switch {
		case slice.Spread && len(args) == 2:
			if elems, outer, empty := spreadTail(args[1], inv, depth+1); !empty {
				return elems, outer, false
			}
			return spreadTail(args[0], inv, depth+1)
		case slice.Spread:
			return nil, false, false
		case len(args) >= 2:
			return args[1:], false, false
		case len(args) == 1:
			return spreadTail(args[0], inv, depth+1)
		}
		return nil, false, false
	}
	if !isVariadicParam(slice, inv) || inv.Spread {
		return nil, false, false
	}
	_, from, _ := variadicParamOf(inv)
	if len(inv.Args) <= from {
		return nil, false, true
	}
	return inv.Args[from:], true, false
}

// forwardedChain returns the slice inv spreads, when slice — written in the
// function inv invokes — ends with that function's variadic parameter: what
// inv passes on is then one more frame's chain, written in inv's caller, and
// ends as slice does.
//
//	func (a *Router) POST(p string, hs ...gin.HandlerFunc) { a.handle("POST", p, hs...) }
//
// Nil when slice ends with anything else (spreadTail reads it) or inv lists its
// arguments.
func forwardedChain(slice *metadata.CallArgument, inv *metadata.CallGraphEdge) *metadata.CallArgument {
	slice = appendedSlice(slice)
	if inv == nil || !isVariadicParam(slice, inv) {
		return nil
	}
	return spreadArgOf(inv)
}

// isVariadicParam reports whether an argument is the bare name of the variadic
// parameter of the function inv invokes. A local slice can share that name, and
// the arguments of inv are its elements only when it was made from the
// parameter (namesParam): `hs := append([]gin.HandlerFunc{auth}, hs...)`, not
// `hs := chains[key]`.
func isVariadicParam(arg *metadata.CallArgument, inv *metadata.CallGraphEdge) bool {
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
func isBuiltinAppend(call *metadata.CallArgument) bool {
	if call == nil || call.GetKind() != metadata.KindCall {
		return false
	}
	fun := call.Fun
	return fun != nil && fun.GetKind() == metadata.KindIdent && fun.GetName() == "append" && fun.GetPkg() == ""
}

// variadicParamOf returns the name of the variadic parameter of the function an
// edge invokes and the argument position it starts at, from the declaration's
// recorded signature: a `...T` parameter keeps KindEllipsis there (see
// paramIndex.isVariadic). False for a callee with no in-module declaration —
// a closure, a dependency's function — or one that is not variadic.
func variadicParamOf(inv *metadata.CallGraphEdge) (string, int, bool) {
	if inv == nil || inv.Callee.Meta == nil {
		return "", 0, false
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
