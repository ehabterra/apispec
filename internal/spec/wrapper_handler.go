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
		return named(handedInFront(cp, part.edge, arg))
	}
	// The registrar can be a wrapper that takes a handler in front of the chain,
	// and registers that one when the chain is empty (chainSiteOf). head is what
	// it is handed for it, nil when that is not known.
	var head *metadata.CallArgument
	headed := i > part.matcher.pattern.HandlerArgIndex
	if headed {
		head = handedInFront(cp, part.edge, part.edge.Args[i-1])
	}
	// chained is the caller's last argument from the wrapper's parameter j on, or,
	// when something is in front of it, from first, which then has to be the
	// parameter before and is what a caller passing none ends with.
	chained := func(j int, led bool, first *metadata.CallArgument) (int, bool, bool) {
		if !led {
			return j, true, j >= 0
		}
		k, ok := p.indexOf(w, first)
		return k, true, ok && k == j-1
	}
	end := sliceEndAt(cp, part.edge, chainView{part: headed})
	switch {
	case end == nil && arg.GetKind() == metadata.KindCall && !isBuiltinAppend(arg):
		// A helper's result, written in the registration (`POST(p,
		// r.wrapped(h)...)`), is read as any handler a call returns is.
		return named(arg)
	case end == nil:
		if j, ok := p.convertedChain(cp, w, part.edge); ok {
			return chained(j, headed, head)
		}
		return 0, false, false
	case end.skip > 0 || end.cleared:
		return 0, false, false
	case end.empty() && headed:
		return named(head)
	case end.param != "":
		j := slices.Index(p.paramsOf(w), end.param)
		if !p.isVariadic(w, j) {
			// A slice the caller passes whole: its last argument is that
			// slice, not the handler that ends it.
			return 0, false, false
		}
		if end.before.empty() {
			return chained(j, headed, head)
		}
		first := end.before.last()
		return chained(j, first != nil, first)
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
// rule #7). Nor is it when they need not be in the caller's order (chainElem),
// or go up to the caller's last where they are registered (a loop that can stop
// early, or leave an element out, or has the registration in it, a copy to a
// slice that may be shorter): that is then not the slice's.
func (p *paramIndex) convertedChain(cp ContextProvider, w *wrapperMethod, call *metadata.CallGraphEdge) (int, bool) {
	chain := len(p.paramsOf(w)) - 1
	if !p.isVariadic(w, chain) {
		return 0, false
	}
	c := chainWalk{p: p, w: w, chain: p.paramsOf(w)[chain], at: callPoint(call).pos, seen: map[string]chainPart{}}
	if impl, ok := cp.(*ContextProviderImpl); ok {
		c.flow, c.r = impl.controlFlow(), newSliceReader(impl, call)
	}
	part := c.read(spreadArgOf(call), codePos{})
	return chain, part.ok && part.chain && part.inOrder()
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
	// elem is the element of the chain it is made from, nil for all of it.
	elem *chainElem
}

// chainElem tells which element of the chain a value is made from.
type chainElem struct {
	// index is the variable, or the number, it is read at: i for `ms[i]` and
	// for m in `for i, m := range ms`. Empty when that is neither.
	index string
	// rising: from one turn of a loop to the next, it is a later element.
	rising bool
	// from is where index is first given a value, or the variable a range
	// clause puts the element in: ahead of the body of the loop that goes
	// through the chain, in any other around it.
	from codePos
}

// is reports whether both name the same element.
func (e *chainElem) is(o *chainElem) bool { return e.index == o.index && e.rising == o.rising }

// and is the part two values make up together.
func (p chainPart) and(q chainPart) chainPart {
	out := chainPart{ok: p.ok && q.ok, chain: p.chain || q.chain, own: p.own || q.own, elem: p.elem}
	switch {
	case p.elem == nil:
		out.elem = q.elem
	case q.elem != nil && !p.elem.is(q.elem):
		out.elem = &chainElem{}
	}
	return out
}

// inOrder reports whether one value after the other, as the turns of a loop
// make them, has the elements in the caller's order.
func (p chainPart) inOrder() bool { return p.elem == nil || p.elem.rising }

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
	// at is the registration the slice is read for.
	at   codePos
	flow *blockIndex
	r    sliceReader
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
	case metadata.KindParen, metadata.KindTypeAssert:
		return c.read(arg.X, pos)
	case metadata.KindIndex:
		part := c.read(arg.X, pos)
		if part.chain && part.elem == nil {
			part.elem = c.element(arg.Fun)
		}
		return part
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

// element returns the element of the chain an index names.
func (c *chainWalk) element(index *metadata.CallArgument) *chainElem {
	elem := &chainElem{index: indexName(index)}
	if elem.index == "" || index.GetKind() != metadata.KindIdent {
		return elem
	}
	// The key of a range clause rises, and so does a counter that starts at 0.
	writes := c.p.writesOf(c.w, elem.index)
	if len(writes) > 0 {
		elem.from = assignmentPos(c.p.meta, &writes[0])
	}
	elem.rising = len(writes) > 0 && !slices.ContainsFunc(writes, func(w metadata.Assignment) bool {
		return !w.Range && (w.Value.GetKind() != metadata.KindLiteral || w.Value.GetValue() != "0")
	})
	return elem
}

// indexName returns the variable or the number an index is, "" for anything
// else, which two places can write alike and not mean the same.
func indexName(index *metadata.CallArgument) string {
	if index != nil {
		switch index.GetKind() {
		case metadata.KindIdent:
			return index.GetName()
		case metadata.KindLiteral:
			return index.GetValue()
		}
	}
	return ""
}

// literal reads a function literal: an adapter written out, one per turn of a
// loop and around a handler of the chain. One written once, or around nothing of
// the chain's, is a handler of the method's own.
func (c *chainWalk) literal(lit *metadata.CallArgument, pos codePos) chainPart {
	if m := c.p.methodOf(c.w); m != nil && c.flow.loops(pos, codePos{}) {
		used := m.LiteralVars[lit.GetPosition()]
		all := chainPart{ok: true}
		for i := range used {
			if part := c.read(&used[i], pos); part.ok && part.chain {
				all = all.and(part)
			}
		}
		if all.chain {
			return all
		}
	}
	return chainPart{own: true}
}

// joined reads an append, which keeps the order of the chain as long as what one
// turn of a loop adds goes last, and the turns take the elements in order, each
// of them (entered).
func (c *chainWalk) joined(call *metadata.CallArgument, pos codePos) chainPart {
	all := chainPart{ok: true}
	for i, arg := range call.Args {
		part := c.read(arg, pos)
		if (i > 0 && !part.inOrder()) || (i == 0 && call.Spread && part.elem != nil) {
			return chainPart{own: true}
		}
		if i > 0 && part.chain && (!c.entered(part.elem, pos) || c.carried(arg, pos)) {
			return chainPart{own: true}
		}
		all = all.and(part)
	}
	return all.listed()
}

// entered reports whether a statement at pos, which puts an element of the chain
// in a slice, has done so for every element when the slice is registered: one
// turn of the loop after the other, none left out, and all of them done. True
// for all of the chain at once (a nil elem).
func (c *chainWalk) entered(elem *chainElem, pos codePos) bool {
	return elem == nil || (c.flow.everyTurn(pos, elem.from) && !c.flow.loopHolds(pos, c.at, elem.from))
}

// carried reports whether a local that an appended value is made of is written
// further down a loop that holds the append: what it adds in one turn was then
// set in the one before (`hs = append(hs, prev); prev = m`), and the first turn
// adds what the local held ahead of the loop. written reads every write of a
// local alike, wherever it is used.
func (c *chainWalk) carried(arg *metadata.CallArgument, pos codePos) bool {
	return slices.ContainsFunc(namedIn(arg, wrapperExprDepth), func(ident *metadata.CallArgument) bool {
		return ident.GetKind() == metadata.KindIdent && ident.Local &&
			slices.ContainsFunc(c.p.writesOf(c.w, ident.GetName()), func(w metadata.Assignment) bool {
				at := assignmentPos(c.p.meta, &w)
				return at.valid() && at.file == pos.file && !at.beforeOrAt(pos) && c.flow.loopHolds(pos, at, codePos{})
			})
	})
}

// call reads a call: an append for all it joins, make for its length, and any
// other as a conversion of the one thing from the chain it is given. What else
// it takes (`adapt(r.log, h)`) is its own business, unless that could be what
// the result ends with (rival).
func (c *chainWalk) call(call *metadata.CallArgument, pos codePos) chainPart {
	if fun := call.Fun; fun != nil && fun.GetKind() == metadata.KindIdent && fun.GetPkg() == "" {
		switch fun.GetName() {
		case "append":
			return c.joined(call, pos)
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
			out = out.and(part)
			out.ok = true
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
			pos := assignmentPos(c.p.meta, &w)
			if c.late(pos) {
				continue
			}
			value := c.read(&w.Value, pos)
			if value.chain && c.flow.stopsEarly(pos) {
				value = chainPart{own: true} // some of the chain's, up to who knows which
			}
			if w.Range && value.chain {
				if value.elem == nil {
					// A call says nothing of the order it yields them in.
					value.elem = &chainElem{index: indexName(w.Index), rising: w.Value.GetKind() != metadata.KindCall}
				}
				value.elem = &chainElem{index: value.elem.index, rising: value.elem.rising, from: pos}
			}
			part = part.and(value)
		}
	}
	if m := c.p.methodOf(c.w); m != nil {
		for _, w := range m.SliceStores[name] {
			switch {
			case name == c.chain && w.Shadow == isChain:
			case throughAddress(&w):
				part = part.and(chainPart{own: true})
			case c.late(assignmentPos(c.p.meta, &w)) || !c.r.stores(&w):
			case w.Handed != nil:
				part = part.and(chainPart{own: true}) // what the function stores is not read
			default:
				part = part.and(c.stored(name, &w))
			}
		}
	}
	part.ok = part.ok && written
	c.seen[key] = part
	return part
}

// late reports whether a write can only run once the chain is registered.
func (c *chainWalk) late(pos codePos) bool {
	return c.at.valid() && pos.valid() && pos.file == c.at.file && c.at.beforeOrAt(pos) &&
		c.flow.sameLiteral(c.at, pos) && !c.flow.runsAgain(c.at, pos)
}

// stored reads what a store puts in the slice a local names. Only an element that
// goes where the chain has it (`hs[i] = adapt(ms[i])`), or all of them copied from
// the first on, to a slice as long, are known to keep the order and the last.
func (c *chainWalk) stored(name string, w *metadata.Assignment) chainPart {
	pos := assignmentPos(c.p.meta, w)
	part := c.read(&w.Value, pos).listed()
	if !part.chain {
		return part
	}
	if c.flow.stopsEarly(pos) || !c.entered(part.elem, pos) {
		return chainPart{own: true}
	}
	to := indexName(w.Index)
	switch {
	case to == "":
	case w.Range:
		if to == "0" && part.elem == nil && c.r.madeAsLong(name, &w.Value, readPoint{pos: pos}) {
			return part
		}
	case part.elem != nil && part.elem.index == to:
		part.elem = nil // each in its place, it is the chain again
		return part
	}
	return chainPart{own: true}
}
