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
	"github.com/ehabterra/apispec/internal/typemodel"
)

// handlerIndexOf returns the parameter position a registration's handler comes
// from, and whether the handler is the last argument from there on (RoutePattern
// HandlerArgFromEnd).
//
// Where the registrar takes a chain and is handed a slice (`POST(p, hs...)`),
// the handler is what the slice ENDS with (sliceEnd). indexOf answers with the
// first parameter the expression mentions, which for `append(ms, h)` is the
// middleware: the caller's last argument was then documented as the handler,
// and a caller passing none had no argument there and lost its route (issue
// #868). Everywhere else the argument is the handler, and indexOf reads it.
//
// `append([]H{h}, ms...)` ends with the caller's last middleware, or with h
// when there is none. That is the last argument counted from h on, as long as h
// is the parameter in front of ms. Otherwise no pattern can say it, nor when
// the method supplies h itself or leaves some of ms out (`ms[1:]`): the method
// is then left to be walked, which keeps the route of a caller that passes no
// ms.
func (p *paramIndex) handlerIndexOf(cp ContextProvider, w *wrapperMethod, part routePart) (idx int, fromEnd, ok bool) {
	i, ok := part.matcher.handlerArgIndex(part.edge)
	if !ok {
		return 0, false, false
	}
	arg := part.edge.Args[i]
	named := func(arg *metadata.CallArgument) (int, bool, bool) {
		j, ok := p.indexOf(w, arg)
		// When the wrapper forwards a VARIADIC chain, the derived pattern has to
		// say so too. The inner call is written once, `r.engine.GET(path,
		// handlers...)`, so it has two arguments whatever the caller passes —
		// which fixes the handler at index 1, and a later `r.Get("/users", auth,
		// endpoint)` then reads the middleware (issue #416).
		return j, ok && p.isVariadic(w, j), ok
	}
	if !part.matcher.pattern.HandlerArgFromEnd || spreadArgOf(part.edge) != arg {
		return named(arg)
	}
	end := sliceEndAt(cp, part.edge)
	switch {
	case end == nil && arg.GetKind() == metadata.KindCall && !isBuiltinAppend(arg):
		// A helper's result, written in the registration (`POST(p,
		// r.wrapped(h)...)`), is read as any handler a call returns is.
		return named(arg)
	case end == nil:
		j, ok := p.convertedChain(cp, w, arg)
		return j, ok, ok
	case end.skip > 0:
		return 0, false, false
	case end.param != "":
		j := slices.Index(p.paramsOf(w), end.param)
		if first := end.before.last(); first != nil {
			k, ok := p.indexOf(w, first)
			return k, true, ok && k == j-1
		}
		return j, true, j >= 0
	}
	last := end.last()
	if last == nil || (last.GetKind() == metadata.KindIdent && last.Param && p.isVariadic(w, slices.Index(p.paramsOf(w), last.GetName()))) {
		return 0, false, false // empty, or a whole chain as one element
	}
	return named(last)
}

// convertedChain returns the position of the wrapper's variadic parameter when
// slice is built from that parameter's elements and nothing else that could be
// a handler:
//
//	gs := make([]gin.HandlerFunc, 0, len(hs))
//	for _, h := range hs {
//		gs = append(gs, adapt(h))
//	}
//	r.e.GET(p, gs...)
//
// How many elements such a slice has is the caller's doing, so there is no one
// element it ends with (sliceEnd), but each is the caller's, converted, as
// `GET(p, adapt(h))` is. Another parameter, or a function the method names
// itself, could be the one it ends with, and then nothing is claimed (golden
// rule #7).
func (p *paramIndex) convertedChain(cp ContextProvider, w *wrapperMethod, slice *metadata.CallArgument) (int, bool) {
	chain := len(p.paramsOf(w)) - 1
	if !p.isVariadic(w, chain) {
		return 0, false
	}
	c := chainWalk{p: p, w: w, chain: p.paramsOf(w)[chain], seen: map[string]chainPart{}}
	if impl, ok := cp.(*ContextProviderImpl); ok {
		c.flow = impl.controlFlow()
	}
	part := c.read(slice, codePos{})
	return chain, part.ok && part.chain
}

// chainPart is what convertedChain finds one value to be made of.
type chainPart struct {
	// ok: nothing but elements of the chain, values made from them, and what
	// is no handler at all (a length, an empty slice).
	ok bool
	// chain: some of it is the chain's.
	chain bool
	// own: it holds a handler the caller did not pass in the chain, or a slice
	// with anything else in it.
	own bool
	// plain: it is text or a number, which says nothing of a handler made from
	// it: a slice as long as the chain need not hold any of the chain's.
	plain bool
}

// and is the part two values make up together.
func (p chainPart) and(q chainPart) chainPart {
	return chainPart{ok: p.ok && q.ok, chain: p.chain || q.chain, own: p.own || q.own}
}

// listed is p as the elements of a slice: whatever else is in it is one too.
func (p chainPart) listed() chainPart {
	p.own = p.own || !p.ok
	return p
}

// chainWalk is convertedChain's walk over everything written to the slice.
type chainWalk struct {
	p     *paramIndex
	w     *wrapperMethod
	chain string
	flow  *blockIndex
	// seen holds the locals read so far.
	seen map[string]chainPart
}

// read returns what arg, part of a value written at pos, is made of.
func (c *chainWalk) read(arg *metadata.CallArgument, pos codePos) chainPart {
	if arg == nil {
		return chainPart{ok: true}
	}
	switch arg.GetKind() {
	case "":
		return chainPart{ok: true} // `var gs []H`
	case metadata.KindLiteral:
		return chainPart{ok: true, plain: true}
	case metadata.KindFuncLit:
		return c.literal(arg, pos)
	case metadata.KindIdent:
		return c.variable(arg)
	case metadata.KindSlice:
		if arg.Capped || arg.OfArray {
			// Not the end of what it is cut from, unless nothing is left of it:
			// `gs := ms[:0]`.
			empty := !arg.OfArray && len(arg.Args) == 1 && arg.Args[0].GetValue() == "0"
			return chainPart{ok: empty, own: !empty}
		}
		return c.read(arg.X, pos)
	case metadata.KindParen, metadata.KindIndex, metadata.KindTypeAssert:
		return c.read(arg.X, pos)
	case metadata.KindCompositeLit:
		return c.each(arg.Args, pos).listed()
	case metadata.KindTypeConversion:
		return c.each(arg.Args, pos)
	case metadata.KindCall:
		return c.call(arg, pos)
	}
	return chainPart{}
}

func (c *chainWalk) each(args []*metadata.CallArgument, pos codePos) chainPart {
	all := chainPart{ok: true}
	for _, arg := range args {
		all = all.and(c.read(arg, pos))
	}
	return all
}

// literal reads a function literal: an adapter written out, one per turn of a
// loop and around a handler of the chain. One written once, or around nothing of
// the chain's, is a handler of the method's own.
func (c *chainWalk) literal(lit *metadata.CallArgument, pos codePos) chainPart {
	if m := c.p.methodOf(c.w); m != nil && c.flow.loops(pos, codePos{}) {
		used := m.LiteralVars[lit.GetPosition()]
		for i := range used {
			if part := c.variable(&used[i]); part.ok && part.chain {
				return part
			}
		}
	}
	return chainPart{own: true}
}

// call reads a call: an append for all it joins, make for its length, and any
// other as a conversion of the one thing from the chain it is given. What else
// it takes (`adapt(r.log, h)`) is its own business, unless that could be what
// the result ends with (rival).
func (c *chainWalk) call(call *metadata.CallArgument, pos codePos) chainPart {
	if fun := call.Fun; fun != nil && fun.GetKind() == metadata.KindIdent && fun.GetPkg() == "" {
		switch fun.GetName() {
		case "append":
			return c.each(call.Args, pos).listed()
		case "make":
			if len(call.Args) < 2 {
				return chainPart{}
			}
			return chainPart{ok: c.read(call.Args[1], pos).ok}
		case "len", "cap":
			return chainPart{ok: true, plain: true}
		}
	}
	var out chainPart
	for _, a := range call.Args {
		part := c.read(a, pos)
		switch {
		case part.plain:
		case part.ok:
			out.ok, out.chain = true, out.chain || part.chain
		case a.GetKind() == metadata.KindCompositeLit, declaredFunc(a) != nil, slices.ContainsFunc(namedIn(a, wrapperExprDepth), c.rival):
			return chainPart{own: true}
		}
	}
	return out
}

// rival reports whether an identifier could hold a handler that is not the
// chain's: a parameter other than the chain, unless it is text or a number, or
// a local that holds one or is a slice of who knows what.
func (c *chainWalk) rival(ident *metadata.CallArgument) bool {
	if ident.Local {
		part, ref := c.variable(ident), ident.TypeRef()
		return !part.ok && (part.own || (ref != nil && ref.Kind == typemodel.KindSlice))
	}
	return ident.Param && ident.GetName() != c.chain && !metadata.IsPrimitiveType(ident.GetType()) &&
		slices.Contains(c.p.paramsOf(c.w), ident.GetName())
}

// variable reads an identifier. Text and numbers are read for whether they are
// known, as the length of a slice.
func (c *chainWalk) variable(ident *metadata.CallArgument) chainPart {
	part := c.written(ident)
	if metadata.IsPrimitiveType(ident.GetType()) {
		return chainPart{ok: part.ok, plain: true}
	}
	return part
}

// written reads the chain itself, or a local, for everything the method writes
// to it, its elements included.
func (c *chainWalk) written(ident *metadata.CallArgument) chainPart {
	name, isChain := ident.GetName(), ident.Param && ident.GetName() == c.chain
	if !ident.Local && !isChain {
		return chainPart{own: declaredFunc(ident) != nil || c.rival(ident)}
	}
	key := name
	if isChain {
		key = "param " + name // a local can share its name
	}
	if part, ok := c.seen[key]; ok {
		return part
	}
	c.seen[key] = chainPart{ok: true} // while it is being read: `gs = append(gs, h)`

	part, written := chainPart{ok: true, chain: isChain}, isChain
	for _, w := range c.p.writesOf(c.w, name) {
		if name != c.chain || w.Shadow != isChain {
			written = true
			part = part.and(c.read(&w.Value, assignmentPos(c.p.meta, &w)))
		}
	}
	if m := c.p.methodOf(c.w); m != nil {
		for _, w := range m.SliceStores[name] {
			switch {
			case name == c.chain && w.Shadow == isChain:
			case w.Value.GetKind() == "":
				part = part.and(chainPart{own: true}) // written through its address
			default:
				part = part.and(c.read(&w.Value, assignmentPos(c.p.meta, &w)).listed())
			}
		}
	}
	part.ok = part.ok && written
	c.seen[key] = part
	return part
}
