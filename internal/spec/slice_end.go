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
	"sort"
	"strconv"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// sliceEnd is what a slice is known to end with, in terms of the function that
// builds it. A variadic registrar's endpoint handler is the last element of the
// chain it is handed, so this one reading answers both who asks for it: which
// of a wrapper's parameters is the handler (paramIndex.handlerIndexOf), and
// which value one invocation registers (spreadTail).
//
// Either the elements are written there, or they are those of one of the
// function's parameters, and the caller has them. No element and no parameter
// is a slice known to be empty; a nil sliceEnd is one the code does not show:
// a field, a map entry, the result of a call, a variable whose last write
// depends on the path taken (golden rule #7).
type sliceEnd struct {
	// elems are the trailing elements, in order, when param is empty.
	elems []*metadata.CallArgument
	// param names the parameter whose elements the slice ends with, but for
	// the first skip of them: the caller's variadic arguments, or the slice it
	// passes for one that is not variadic (forwardedChain).
	param string
	skip  int
	// cleared: whatever the caller passes for param, its elements are no longer
	// in it (`clear(ms)`). What is in front of them still is.
	cleared bool
	// before is what the slice ends with when the caller passes none of those:
	// `append([]H{h}, ms...)` then ends with h. Nil when that is not known.
	before *sliceEnd
}

// last returns the final element the function writes itself, nil for none.
func (e *sliceEnd) last() *metadata.CallArgument {
	if e == nil || len(e.elems) == 0 {
		return nil
	}
	return e.elems[len(e.elems)-1]
}

// empty reports whether the slice is known to hold nothing.
func (e *sliceEnd) empty() bool { return e != nil && e.param == "" && len(e.elems) == 0 }

// sliceEndKey identifies one reading of a call's chain (sliceEndAt).
type sliceEndKey struct {
	call  *metadata.CallGraphEdge
	slice *metadata.CallArgument
	part  bool
}

// sliceEndAt returns what the chain view reads at call ends with, the slice call
// spreads unless view names another (chainView.slice), nil when there is none or
// the code does not say. view.part reports that the slice is only the end of a
// longer chain.
func sliceEndAt(cp ContextProvider, call *metadata.CallGraphEdge, view chainView) *sliceEnd {
	impl, ok := cp.(*ContextProviderImpl)
	slice := view.slice
	if slice == nil {
		slice = spreadArgOf(call)
	}
	if !ok || slice == nil {
		return nil
	}
	part := view.part
	key := sliceEndKey{call: call, slice: slice, part: part}
	if end, ok := impl.sliceEnds[key]; ok {
		return end
	}
	r := newSliceReader(impl, call)
	r.whole = !part
	end := r.end(slice, callPoint(call), 0)
	if impl.sliceEnds == nil {
		impl.sliceEnds = map[sliceEndKey]*sliceEnd{}
	}
	impl.sliceEnds[key] = end
	return end
}

// sliceReader reads the slices of one function: its parameters and everything
// its body writes to a variable.
type sliceReader struct {
	cp       *ContextProviderImpl
	params   []string
	variadic string
	assigns  map[string][]metadata.Assignment
	decls    map[string][]metadata.Assignment
	// stored holds what is put in a slice's elements in place (SliceStores).
	stored map[string][]metadata.Assignment
	// literals holds what a method's function literals read (LiteralVars).
	literals map[string][]metadata.CallArgument
	// indirect names the interface-typed variables something other than a
	// recorded assignment can write (InterfaceVar.Indirect).
	indirect []string
	// jumps reports a `goto`, after which source order no longer says which
	// write ran last, or at all.
	jumps bool
	// shadowed and addressed name the parameters whose writes do not tell what
	// they hold: another declaration shares the name, or the address is taken.
	// pointed is addressed for the locals.
	shadowed, addressed, pointed []string
	// whole is set while the slice read is all the call is handed, not a part
	// of a longer one. Empty, it registers nothing (variable).
	whole bool
}

// newSliceReader reads the declaration call is written in. A function literal
// has no record of its own and writes to the variables of the one around it.
func newSliceReader(cp *ContextProviderImpl, call *metadata.CallGraphEdge) sliceReader {
	r := sliceReader{cp: cp}
	fn, m := frameDecl(call.Caller)
	if fn == nil && m == nil && call.ParentFunction != nil {
		fn, m = frameDecl(*call.ParentFunction)
	}
	var sig *metadata.CallArgument
	var vars *metadata.InterfaceVars
	switch {
	case fn != nil:
		sig, r.assigns, r.decls, r.stored = &fn.Signature, fn.AssignmentMap, fn.ShadowDecls, fn.SliceStores
		vars = fn.InterfaceVars
		r.shadowed, r.addressed, r.pointed = fn.ShadowedParams, fn.AddressedParams, fn.AddressedLocals
	case m != nil:
		sig, r.assigns, r.decls, r.stored = &m.Signature, m.AssignmentMap, m.ShadowDecls, m.SliceStores
		vars = m.InterfaceVars
		r.literals = m.LiteralVars
		r.shadowed, r.addressed, r.pointed = m.ShadowedParams, m.AddressedParams, m.AddressedLocals
	default:
		return r
	}
	if vars != nil {
		r.jumps = vars.Jumps
		for _, v := range vars.Vars {
			if v.Indirect {
				r.indirect = append(r.indirect, v.Name)
			}
		}
	}
	for _, param := range sig.Args {
		r.params = append(r.params, param.GetName())
		if param.GetKind() == metadata.KindEllipsis {
			r.variadic = param.GetName()
		}
	}
	return r
}

// end reads one slice expression at the point it is written. An append ends
// with what it adds, and with its base only when that is nothing.
func (r sliceReader) end(slice *metadata.CallArgument, at readPoint, depth int) *sliceEnd {
	if slice == nil || depth >= maxHandlerUnwraps {
		return nil
	}
	switch slice.GetKind() {
	case metadata.KindParen:
		return r.end(slice.X, at, depth+1)
	case metadata.KindTypeConversion:
		inner, ok := conversionOperand(slice)
		if !ok {
			return nil
		}
		return r.end(inner, at, depth+1)
	case metadata.KindCompositeLit:
		elems, ok := orderedElements(slice.Args)
		if !ok {
			return nil
		}
		return r.listed(elems, at)
	case metadata.KindSlice:
		return r.resliced(slice, at, depth)
	case metadata.KindIdent:
		return r.variable(slice, at, depth)
	case metadata.KindCall:
		args := slice.Args
		switch {
		case !isBuiltinAppend(slice) || len(args) == 0:
			return nil
		case len(args) == 1:
			return r.end(args[0], at, depth+1)
		case !slice.Spread:
			return r.listed(args[1:], at)
		}
		r.whole = false
		base := func() *sliceEnd { return r.end(args[0], at, depth+1) }
		return r.end(args[1], at, depth+1).onto(base)
	}
	return nil
}

// listed returns the end made of elements written out at a point. An element is
// read there, so one whose value is not known (held) leaves those after it, and
// nothing when it is the last.
func (r sliceReader) listed(elems []*metadata.CallArgument, at readPoint) *sliceEnd {
	held := make([]*metadata.CallArgument, len(elems))
	for i := len(elems) - 1; i >= 0; i-- {
		if held[i] = r.held(elems[i], at, 0); held[i] == nil {
			if held = held[i+1:]; len(held) == 0 {
				return nil
			}
			break
		}
	}
	return &sliceEnd{elems: held}
}

// held returns the expression that tells what an element holds at a point. That
// is the element itself, unless it names a variable the function writes first:
//
//	h = own
//	hs := append(ms, h)   // ends with own, and not with what the caller passed
//
// A variable made from what it held (`h = wrap(h)`) still stands for that, as it
// does where the registration takes the handler itself (paramViaParent). Nil
// when the writes leave more than one value, when the variable's address is
// taken, and for an expression over a parameter that no longer holds the
// caller's.
func (r sliceReader) held(elem *metadata.CallArgument, at readPoint, depth int) *metadata.CallArgument {
	if depth >= maxHandlerUnwraps {
		return nil
	}
	if elem.GetKind() != metadata.KindIdent {
		for _, ident := range namedIn(elem, wrapperExprDepth) {
			if ident.GetKind() == metadata.KindIdent && ident.Param && slices.Contains(r.params, ident.GetName()) &&
				!metadata.IsPrimitiveType(ident.GetType()) && r.held(ident, at, depth+1) != ident {
				return nil
			}
		}
		return elem
	}
	name := elem.GetName()
	isParam := slices.Contains(r.params, name) && !elem.Local
	if !isParam && !elem.Local {
		return elem
	}
	if (isParam && slices.Contains(r.addressed, name)) || (!isParam && slices.Contains(r.pointed, name)) {
		return nil
	}
	writes, ok := r.writesReaching(name, isParam, at)
	if !ok {
		return nil
	}
	first := r.lastCertain(writes, at)
	if first >= 0 {
		writes = writes[first:]
	}
	if len(writes) == 0 {
		return elem
	}
	if slices.Contains(r.indirect, name) {
		return nil
	}
	var value *metadata.CallArgument
	if first < 0 {
		value = elem // the caller's, on the path that writes nothing
	}
	for _, w := range writes {
		v := r.heldBy(elem, w, isParam, depth)
		if v == nil || (value != nil && v != value) {
			return nil
		}
		value = v
	}
	return value
}

// heldAt is held for an argument of a call, where the call is made.
func heldAt(cp ContextProvider, call *metadata.CallGraphEdge, arg *metadata.CallArgument) *metadata.CallArgument {
	impl, ok := cp.(*ContextProviderImpl)
	if !ok || call == nil || arg == nil {
		return arg
	}
	return newSliceReader(impl, call).held(arg, callPoint(call), 0)
}

// heldBy is held for one write to the variable elem names.
func (r sliceReader) heldBy(elem *metadata.CallArgument, w sliceWrite, isParam bool, depth int) *metadata.CallArgument {
	before := readPoint{pos: w.pos, strict: true}
	var self, named *metadata.CallArgument
	for _, ident := range namedIn(&w.Value, wrapperExprDepth) {
		if ident.GetKind() != metadata.KindIdent || ident.GetName() != elem.GetName() {
			continue
		}
		named = ident
		if self == nil && sameVariable(ident, elem) {
			self = ident
		}
	}
	switch {
	case w.Range || w.Tuple || w.Value.GetKind() == "":
		// One of several values, which a local's name is left to stand for. Not
		// where it is made from the name: `h, err = replace(h)` need not hand h
		// back, and the name alone would be taken for the caller's. Nor where a
		// range clause assigns it, which its other writes do not show.
		if isParam || named != nil || (w.Range && !w.Decl) {
			return nil
		}
		return elem
	case self != nil:
		if v := r.held(self, before, depth+1); v != self {
			return v
		}
		return elem
	case isParam && w.Value.GetKind() == metadata.KindFuncLit:
		// `next := h; h = func(c *gin.Context) { next(c) }` is an adapter too.
		// Reading h itself there, the literal would find the literal.
		used := r.literals[w.Value.GetPosition()]
		for i := range used {
			if u := &used[i]; u.GetKind() == metadata.KindIdent && !sameVariable(u, elem) && r.settled(u, before) {
				if v := r.held(u, before, depth+1); v != nil && sameVariable(v, elem) {
					return elem
				}
			}
		}
	}
	return r.held(&w.Value, before, depth+1)
}

// sameVariable reports whether two identifiers of one function name the same
// variable, as far as its record tells them apart.
func sameVariable(a, b *metadata.CallArgument) bool {
	return a.GetName() == b.GetName() && a.Param == b.Param && a.Local == b.Local
}

// settled reports whether nothing writes a variable after a point. A function
// literal reads what the variable holds when it runs, not what it held where
// the literal is written.
func (r sliceReader) settled(ident *metadata.CallArgument, at readPoint) bool {
	for _, writes := range [][]metadata.Assignment{r.assigns[ident.GetName()], r.decls[ident.GetName()]} {
		for i := range writes {
			if w := assignmentPos(r.cp.meta, &writes[i]); !w.valid() || w.file != at.pos.file || !at.above(w) {
				return false
			}
		}
	}
	return true
}

// lastCertain returns the index of the last write that always runs before a
// point, -1 when there is none.
func (r sliceReader) lastCertain(writes []sliceWrite, at readPoint) int {
	flow, last := r.cp.controlFlow(), -1
	for i, w := range writes {
		if flow.dominates(w.pos, at.pos) && flow.inScope(w.pos, at.pos) {
			last = i
		}
	}
	return last
}

// onto returns what base ends with once e is appended to it.
func (e *sliceEnd) onto(base func() *sliceEnd) *sliceEnd {
	switch {
	case e == nil:
		return nil
	case e.param != "":
		return &sliceEnd{param: e.param, skip: e.skip, cleared: e.cleared, before: e.before.onto(base)}
	case len(e.elems) == 0:
		return base()
	}
	return e
}

// resliced reads `hs[n:]`, which ends where hs does as long as it holds more
// than n elements. An array's slice ends with its last slot, and what that holds
// is not followed.
//
// The n are taken from what is in front of the caller's elements before any of
// those. How many that is need not be known: the caller's elements from the nth
// on are then still in the slice, and nothing is said of a caller passing fewer.
func (r sliceReader) resliced(slice *metadata.CallArgument, at readPoint, depth int) *sliceEnd {
	n, ok := lowerBound(slice)
	if !ok {
		return nil
	}
	r.whole = false
	end := r.end(slice.X, at, depth+1)
	if n == 0 {
		return end
	}
	front, known := r.fixed(slice.X, at, depth+1)
	switch {
	case known && !front.open && n == front.n:
		return &sliceEnd{} // all there is, whatever it holds
	case end == nil:
		return nil
	case end.param == "":
		return end.keeping(max(front.n, len(end.elems)) - n)
	case !known && !end.before.empty():
		return &sliceEnd{param: end.param, skip: end.skip + n, cleared: end.cleared}
	case n < front.n:
		return &sliceEnd{param: end.param, skip: end.skip, cleared: end.cleared, before: end.before.keeping(front.n - n)}
	}
	return &sliceEnd{param: end.param, skip: end.skip + n - front.n, cleared: end.cleared, before: &sliceEnd{}}
}

// lowerBound returns the n of `hs[n:]`, 0 for `hs[:]`. False for a slice with an
// upper bound, one of an array, and a bound that is no literal.
func lowerBound(slice *metadata.CallArgument) (int, bool) {
	switch {
	case slice.Capped || slice.OfArray:
		return 0, false
	case len(slice.Args) == 0:
		return 0, true
	case slice.Args[0].GetKind() != metadata.KindLiteral:
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(slice.Args[0].GetValue()), 0, 32)
	return int(n), err == nil && n >= 0
}

// keeping returns what a slice ends with when only its last n elements are
// left, nil when none is, or when those are not the function's own.
func (e *sliceEnd) keeping(n int) *sliceEnd {
	if e == nil || e.param != "" || n <= 0 {
		return nil
	}
	return &sliceEnd{elems: e.elems[max(0, len(e.elems)-n):]}
}

// fixedLen is the number of elements in a slice that are there whatever the
// caller passes. open reports that the caller's come on top of them.
type fixedLen struct {
	n    int
	open bool
}

// fixed counts the elements of a slice, false when the code does not say how
// many there are. The count is then 0, which is the least there can be.
func (r sliceReader) fixed(slice *metadata.CallArgument, at readPoint, depth int) (fixedLen, bool) {
	if slice == nil || depth >= maxHandlerUnwraps {
		return fixedLen{}, false
	}
	switch slice.GetKind() {
	case metadata.KindParen:
		return r.fixed(slice.X, at, depth+1)
	case metadata.KindTypeConversion:
		if inner, ok := conversionOperand(slice); ok {
			return r.fixed(inner, at, depth+1)
		}
	case metadata.KindCompositeLit:
		// Elements written with their index can leave gaps.
		if slices.ContainsFunc(slice.Args, func(e *metadata.CallArgument) bool { return e.GetKind() == metadata.KindKeyValue }) {
			return fixedLen{}, false
		}
		return fixedLen{n: len(slice.Args)}, true
	case metadata.KindSlice:
		n, ok := lowerBound(slice)
		if !ok {
			return fixedLen{}, false
		}
		f, ok := r.fixed(slice.X, at, depth+1)
		return fixedLen{n: max(0, f.n-n), open: f.open}, ok
	case metadata.KindIdent:
		return r.fixedVar(slice, at, depth)
	case metadata.KindCall:
		if !isBuiltinAppend(slice) || len(slice.Args) == 0 {
			return fixedLen{}, false
		}
		f, ok := r.fixed(slice.Args[0], at, depth+1)
		switch {
		case !ok || len(slice.Args) == 1:
			return f, ok
		case !slice.Spread:
			return fixedLen{n: f.n + len(slice.Args) - 1, open: f.open}, true
		}
		added, ok := r.fixed(slice.Args[1], at, depth+1)
		if !ok || (f.open && added.open) {
			return fixedLen{}, false
		}
		return fixedLen{n: f.n + added.n, open: f.open || added.open}, true
	}
	return fixedLen{}, false
}

// fixedVar is fixed for a variable: the one write that gives it its length, or
// none, for the caller's chain. A write made from what the variable held is
// counted once, so it must not run again before the variable is made anew. One
// whose address is taken can be given another length through that.
func (r sliceReader) fixedVar(ident *metadata.CallArgument, at readPoint, depth int) (fixedLen, bool) {
	name := ident.GetName()
	isParam := slices.Contains(r.params, name) && !ident.Local
	writes, ok := r.writesReaching(name, isParam, at)
	if !ok || slices.ContainsFunc(r.stored[name], func(a metadata.Assignment) bool { return throughAddress(&a) && a.Index == nil }) {
		return fixedLen{}, false
	}
	flow := r.cp.controlFlow()
	if len(writes) == 0 {
		return fixedLen{open: true}, isParam && name == r.variadic && !r.writtenAt(name, at)
	}
	last := writes[len(writes)-1]
	if r.lastCertain(writes, at) != len(writes)-1 || last.Range || last.Tuple || (r.writtenAt(name, at) && flow.loops(at.pos, last.pos)) {
		return fixedLen{}, false
	}
	if last.Decl && last.Value.GetKind() == "" {
		return fixedLen{}, true // `var hs []H`
	}
	return r.fixed(&last.Value, readPoint{pos: last.pos, strict: true}, depth+1)
}

// writtenAt reports whether the statement a value is read for, at a point, is a
// write to the named variable.
func (r sliceReader) writtenAt(name string, at readPoint) bool {
	return at.strict && slices.ContainsFunc(r.assigns[name], func(a metadata.Assignment) bool {
		return assignmentPos(r.cp.meta, &a) == at.pos
	})
}

// variable reads what a variable holds at a point from every write that can be
// the last one before it: the one that always runs (or, for a parameter, the
// caller's argument), and those after it that may. They have to agree.
//
//	hs := append(ms, h)
//	if debug {
//		hs = append([]H{log}, hs...)   // ends with h as well
//	}
//
// Where the variable is the whole chain, a path that leaves it empty registers
// no handler and has no say: `var hs []H` before an if and else that each fill
// it. Joined to a longer slice, it does have one, and so it does where a loop
// fills the variable: what that ends with is one turn's element.
//
// A write the positions or the block facts cannot place leaves it unread.
func (r sliceReader) variable(ident *metadata.CallArgument, at readPoint, depth int) *sliceEnd {
	name := ident.GetName()
	isParam := slices.Contains(r.params, name) && !ident.Local
	// A local's elements are the function's own, and what it stores in one is
	// not followed. A parameter's are the caller's, and are read as such even
	// when they are patched: wrapping each in place is as common as replacing
	// one (`ms[len(ms)-1] = own`), and nothing here tells the two apart. Only
	// clearing them all leaves none of the caller's.
	writes, ok := r.writesReaching(name, isParam, at)
	if !ok {
		return nil
	}

	flow, first := r.cp.controlFlow(), r.lastCertain(writes, at)
	var given codePos // the caller's, for a parameter
	if first >= 0 {
		given = writes[first].pos
	}
	var changed bool
	if isParam {
		changed = r.storedBetween(name, given, at.pos, func(a *metadata.Assignment) bool { return !a.Shadow && clears(a) })
		// That reading is for the variadic parameter, which the caller lists
		// its chain in. A plain slice is followed only where nothing is stored
		// in it: a helper that takes one is not known to wrap anything.
		if name != r.variadic && r.storedBetween(name, given, at.pos, func(a *metadata.Assignment) bool { return !a.Shadow && r.stores(a) }) {
			return nil
		}
	} else {
		changed = first >= 0 && r.storedBetween(name, given, at.pos, func(a *metadata.Assignment) bool { return r.stores(a) })
	}
	var ends []*sliceEnd
	switch {
	case first >= 0 && changed:
		return nil
	case first >= 0:
		ends = append(ends, r.written(writes[first], depth))
	case isParam && name == r.variadic && r.headerSet(name):
		return nil // `replace(&ms)`: any length, from anywhere
	case isParam && (name == r.variadic || r.passedAsIs(name)):
		ends = append(ends, &sliceEnd{param: name, cleared: changed, before: &sliceEnd{}})
	default:
		return nil
	}
	grown := false
	for _, w := range writes[first+1:] {
		ends = append(ends, r.written(w, depth))
		grown = grown || flow.loops(w.pos, at.pos)
	}
	if r.whole && !grown {
		if ends = slices.DeleteFunc(ends, (*sliceEnd).empty); len(ends) == 0 {
			return &sliceEnd{}
		}
	}
	end := ends[0]
	for _, other := range ends[1:] {
		end = r.common(end, other)
	}
	return end
}

// passedAsIs reports whether a parameter that is not variadic holds what the
// caller passes for it wherever it is not written: its address is not taken,
// and no other declaration shares its name. Such a slice is the caller's
// argument, which gin's own `handle(httpMethod, relativePath string, handlers
// HandlersChain)` takes a chain as.
func (r sliceReader) passedAsIs(name string) bool {
	return !slices.Contains(r.shadowed, name) && !slices.Contains(r.addressed, name)
}

// headerSet reports whether a parameter can be given another slice through its
// address (`&ms`, or a pointer method). One taken of an element (`&ms[0]`)
// changes only what is in it.
func (r sliceReader) headerSet(name string) bool {
	return slices.ContainsFunc(r.stored[name], func(a metadata.Assignment) bool {
		return !a.Shadow && throughAddress(&a) && a.Index == nil
	})
}

// storedBetween reports whether one of the stores in a variable's elements that
// counts can run after a write that gives the variable all of them, the zero
// position for what the caller passes, and before a read. One stored ahead of
// the write is in what that took them from, if anywhere, and is found reading
// that. One stored on a path that never gets to the read is in nothing the read
// sees.
func (r sliceReader) storedBetween(name string, write, read codePos, counts func(*metadata.Assignment) bool) bool {
	flow := r.cp.controlFlow()
	// ordered: the first runs ahead of the second, and not after it as well.
	ordered := func(a, b codePos) bool {
		return a.beforeOrAt(b) && flow.sameLiteral(a, b) && !flow.runsAgain(a, b)
	}
	apart := func(a, b codePos) bool {
		return flow.exclusive(a, b) && flow.sameLiteral(a, b) && !flow.runsAgain(a, b)
	}
	return slices.ContainsFunc(r.stored[name], func(a metadata.Assignment) bool {
		s := assignmentPos(r.cp.meta, &a)
		switch {
		case throughAddress(&a): // which outlives the write
		case !s.valid() || s.file != read.file:
		case write.valid() && ordered(s, write), ordered(read, s), apart(s, read):
			return false
		}
		return counts(&a)
	})
}

// throughAddress reports whether a slice store is one that can be made through
// the address of the variable, or of an element (`&hs`, `&hs[0]`): at any time
// from then on, and of anything.
func throughAddress(store *metadata.Assignment) bool {
	return store.Value.GetKind() == "" && store.Handed == nil
}

// clears reports whether a slice store leaves nothing in the slice's elements.
func clears(store *metadata.Assignment) bool {
	v := &store.Value
	return store.Index == nil && v.GetKind() == metadata.KindIdent && v.GetName() == "nil" && !v.Local && !v.Param
}

// stores reports whether a slice store is one: the slice may only be passed to
// a function (Assignment.Handed), which then has to store in it.
func (r sliceReader) stores(store *metadata.Assignment) bool {
	if store.Handed == nil {
		return true
	}
	found, ok := r.cp.storesIn[*store.Handed]
	if !ok {
		found = r.storesIn(*store.Handed, map[metadata.HandedSlice]bool{})
		if r.cp.storesIn == nil {
			r.cp.storesIn = map[metadata.HandedSlice]bool{}
		}
		r.cp.storesIn[*store.Handed] = found
	}
	return found
}

// storesIn reports whether the function a slice is passed to stores in its
// elements, itself or by passing it on. One without a declaration here may,
// except in a slice spread into it: that is how a registrar of a dependency
// takes its chain, and a helper registers one chain with two of them. asked
// holds the functions this answer has been through: each is read once, and one
// that stores ends the search.
func (r sliceReader) storesIn(to metadata.HandedSlice, asked map[metadata.HandedSlice]bool) bool {
	if asked[to] {
		return false
	}
	asked[to] = true
	var params []*metadata.CallArgument
	var stored map[string][]metadata.Assignment
	fn, m := frameDecl(metadata.Call{Meta: r.cp.meta, Name: to.Name, Pkg: to.Pkg, RecvType: to.RecvType})
	switch {
	case fn != nil:
		params, stored = fn.Signature.Args, fn.SliceStores
	case m != nil:
		params, stored = m.Signature.Args, m.SliceStores
	}
	found, name := !to.Spread, ""
	switch {
	case m != nil && to.Arg == metadata.ReceiverArg:
		name, found = m.RecvName, false
	case to.Arg >= 0 && to.Arg < len(params):
		name, found = params[to.Arg].GetName(), false
	}
	if name == "" {
		return found
	}
	return slices.ContainsFunc(stored[name], func(a metadata.Assignment) bool {
		return !a.Shadow && (a.Handed == nil || r.storesIn(*a.Handed, asked))
	})
}

// common returns what two slices both end with, nil when their last elements
// differ or either is unknown.
func (r sliceReader) common(a, b *sliceEnd) *sliceEnd {
	switch {
	case a == nil || b == nil || a.param != b.param || a.skip != b.skip || a.cleared != b.cleared:
		return nil
	case a.param != "":
		return &sliceEnd{param: a.param, skip: a.skip, cleared: a.cleared, before: r.common(a.before, b.before)}
	case a.empty() && b.empty():
		return a
	}
	n := 0
	for n < len(a.elems) && n < len(b.elems) && r.same(a.elems[len(a.elems)-1-n], b.elems[len(b.elems)-1-n]) {
		n++
	}
	if n == 0 {
		return nil
	}
	return &sliceEnd{elems: a.elems[len(a.elems)-n:]}
}

// same reports whether two elements the function writes are one value: the same
// expression, the same declared function, or the same parameter holding at both
// what it does at the other.
//
//	hs := []H{h}
//	if guarded {
//		hs = []H{auth, h}
//	}
func (r sliceReader) same(a, b *metadata.CallArgument) bool {
	if a == b {
		return true
	}
	if fn := declaredFunc(a); fn != nil {
		return fn == declaredFunc(b)
	}
	name := a.GetName()
	return a.GetKind() == metadata.KindIdent && b.GetKind() == metadata.KindIdent && a.Param && b.Param && name == b.GetName() &&
		slices.Contains(r.params, name) && !slices.Contains(r.shadowed, name) && !slices.Contains(r.addressed, name) && r.unwrittenBetween(name, a, b)
}

// declaredFunc returns the package-level function an argument names, from its
// own package or another, nil for anything else.
func declaredFunc(arg *metadata.CallArgument) *metadata.Function {
	if arg.GetKind() == metadata.KindSelector {
		// A package qualifier has no type; a variable whose field is named like
		// a function does.
		if x := arg.X; x == nil || arg.Sel == nil || x.GetKind() != metadata.KindIdent || x.Local || x.Param || x.GetType() != "" {
			return nil
		}
		arg = arg.Sel
	}
	if arg.GetKind() != metadata.KindIdent || arg.Local || arg.Param || arg.Meta == nil {
		return nil
	}
	return arg.Meta.FunctionInPackage(arg.GetPkg(), arg.GetName())
}

// unwrittenBetween reports whether no write to a parameter can run between two
// reads of it. Source order answers that for writes that run once, in the
// function the reads are in; any other counts as one that can.
func (r sliceReader) unwrittenBetween(param string, a, b *metadata.CallArgument) bool {
	from, to := argumentPos(a), argumentPos(b)
	if !from.valid() || !to.valid() || from.file != to.file {
		return false
	}
	if to.beforeOrAt(from) {
		a, from, to = b, to, from
	}
	flow := r.cp.controlFlow()
	for _, writes := range [][]metadata.Assignment{r.assigns[param], r.decls[param]} {
		for i := range writes {
			w := assignmentPos(r.cp.meta, &writes[i])
			if r.jumps || !w.valid() || w.file != from.file {
				return false
			}
			for _, read := range []codePos{from, to} {
				if _, again := flow.repeatedRegion(w, read); again || !flow.sameLiteral(w, read) {
					return false
				}
			}
			// `hs, h = []H{h}, f` reads h first and is recorded where it starts.
			before := w.beforeOrAt(from) && !r.readAt(writes[i].Position, a)
			if !before && !to.beforeOrAt(w) {
				return false
			}
		}
	}
	return true
}

// readAt reports whether the assignment statement at a position has arg in a
// value it assigns.
func (r sliceReader) readAt(position int, arg *metadata.CallArgument) bool {
	for _, writes := range r.assigns { // any one will do, in any order
		for i := range writes {
			if writes[i].Position == position && slices.Contains(namedIn(&writes[i].Value, wrapperExprDepth), arg) {
				return true
			}
		}
	}
	return false
}

// madeAsLong reports whether the slice a local names is, at a point, the one
// `make` gave the length of src (`hs := make([]H, len(ms))`), so that copying src
// to it copies all of src and leaves nothing behind it. src is a variable, all of
// it, that nothing writes in between.
func (r sliceReader) madeAsLong(name string, src *metadata.CallArgument, at readPoint) bool {
	for depth := 0; depth < maxHandlerUnwraps && src != nil && src.GetKind() != metadata.KindIdent; depth++ {
		switch src.GetKind() {
		case metadata.KindParen:
			src = src.X
		case metadata.KindSlice:
			if n, ok := lowerBound(src); !ok || n != 0 {
				return false
			}
			src = src.X
		case metadata.KindTypeConversion:
			src, _ = conversionOperand(src)
		default:
			return false
		}
	}
	made, from := r.lastGiven(name, at)
	if src == nil || !isBuiltinCall(made, "make") || len(made.Args) < 2 {
		return false
	}
	length := made.Args[1]
	if length.GetKind() == metadata.KindIdent && length.Local && !slices.Contains(r.pointed, length.GetName()) {
		length, _ = r.lastGiven(length.GetName(), from) // n := len(ms)
	}
	return isBuiltinCall(length, "len") && len(length.Args) == 1 && length.Args[0].GetKind() == metadata.KindIdent &&
		sameVariable(length.Args[0], src) && r.unwrittenBetween(src.GetName(), length.Args[0], src)
}

// lastGiven returns the value a local was last given before a point, whatever
// path led there, with the point it was given at. Nil when that is not known.
func (r sliceReader) lastGiven(name string, at readPoint) (*metadata.CallArgument, readPoint) {
	writes, ok := r.writesReaching(name, false, at)
	if !ok || len(writes) == 0 || r.lastCertain(writes, at) != len(writes)-1 {
		return nil, at
	}
	last := writes[len(writes)-1]
	if last.Range || last.Tuple {
		return nil, at
	}
	return &last.Value, readPoint{pos: last.pos, strict: true}
}

// argumentPos is where an argument is written.
func argumentPos(arg *metadata.CallArgument) codePos {
	file, line, col := parsePosition(arg.GetPosition())
	return codePos{file: file, line: line, col: col}
}

// sliceWrite is one write to a variable and where it is written.
type sliceWrite struct {
	*metadata.Assignment
	pos codePos
}

// written reads the value a write gives its variable. The variables in it hold
// what they did just before.
func (r sliceReader) written(w sliceWrite, depth int) *sliceEnd {
	switch {
	case w.Range || w.Tuple:
		return nil
	case w.Decl && w.Value.GetKind() == "":
		return &sliceEnd{} // `var hs []H`
	}
	return r.end(&w.Value, readPoint{pos: w.pos, strict: true}, depth+1)
}

// writesReaching lists the writes to a variable that may run before a point, in
// source order. Writes are recorded by name: those to a local that shares a
// parameter's name are told from the parameter's by Shadow, and a declaration
// in a block that does not hold the point is another variable's. ok is false
// when one cannot be placed.
func (r sliceReader) writesReaching(name string, isParam bool, at readPoint) (out []sliceWrite, ok bool) {
	if !at.pos.valid() {
		return nil, false
	}
	flow := r.cp.controlFlow()
	shared := slices.Contains(r.params, name)
	for _, writes := range [][]metadata.Assignment{r.assigns[name], r.decls[name]} {
		for i := range writes {
			w := sliceWrite{Assignment: &writes[i], pos: assignmentPos(r.cp.meta, &writes[i])}
			if shared && w.Shadow == isParam {
				continue
			}
			if r.jumps || !w.pos.valid() || w.pos.file != at.pos.file {
				return nil, false
			}
			if w.Decl && flow.declaredAway(w.pos, at.pos) {
				continue
			}
			// A function literal runs when it is called, which its place in
			// the source does not say: only a write above one it is read in is
			// known to have run.
			above := at.above(w.pos)
			if !flow.sameLiteral(w.pos, at.pos) && (!above || !flow.dominates(w.pos, at.pos)) {
				return nil, false
			}
			again := flow.runsAgain(w.pos, at.pos)
			switch {
			case w.pos == at.pos && at.strict:
				// The write being read. Run again, it ends as it did before.
			case !above && again:
				return nil, false
			case !above, !again && flow.exclusive(w.pos, at.pos):
			default:
				out = append(out, w)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].pos.beforeOrAt(out[j].pos) && out[i].pos != out[j].pos })
	return out, true
}
