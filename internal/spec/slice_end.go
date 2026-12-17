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
// Either the elements are written there, or they are those of the function's
// own variadic parameter, and the caller has them. No element and no parameter
// is a slice known to be empty; a nil sliceEnd is one the code does not show:
// a field, a map entry, the result of a call, a variable whose last write
// depends on the path taken (golden rule #7).
type sliceEnd struct {
	// elems are the trailing elements, in order, when param is empty.
	elems []*metadata.CallArgument
	// param names the variadic parameter whose elements the slice ends with,
	// but for the first skip of them.
	param string
	skip  int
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

// sliceEndAt returns what the slice that call spreads ends with, nil when call
// spreads none or the code does not say.
func sliceEndAt(cp ContextProvider, call *metadata.CallGraphEdge) *sliceEnd {
	impl, ok := cp.(*ContextProviderImpl)
	slice := spreadArgOf(call)
	if !ok || slice == nil {
		return nil
	}
	if end, ok := impl.sliceEnds[call]; ok {
		return end
	}
	r := newSliceReader(impl, call)
	r.whole = true
	end := r.end(slice, callPoint(call), 0)
	if impl.sliceEnds == nil {
		impl.sliceEnds = map[*metadata.CallGraphEdge]*sliceEnd{}
	}
	impl.sliceEnds[call] = end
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
	// jumps reports a `goto`, after which source order no longer says which
	// write ran last, or at all.
	jumps bool
	// shadowed and addressed name the parameters whose writes do not tell what
	// they hold: another declaration shares the name, or the address is taken.
	shadowed, addressed []string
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
	switch {
	case fn != nil:
		sig, r.assigns, r.decls, r.stored = &fn.Signature, fn.AssignmentMap, fn.ShadowDecls, fn.SliceStores
		r.jumps = fn.InterfaceVars != nil && fn.InterfaceVars.Jumps
		r.shadowed, r.addressed = fn.ShadowedParams, fn.AddressedParams
	case m != nil:
		sig, r.assigns, r.decls, r.stored = &m.Signature, m.AssignmentMap, m.ShadowDecls, m.SliceStores
		r.jumps = m.InterfaceVars != nil && m.InterfaceVars.Jumps
		r.literals = m.LiteralVars
		r.shadowed, r.addressed = m.ShadowedParams, m.AddressedParams
	default:
		return r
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
// when the writes leave more than one value, when the address of a parameter is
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
	if isParam && slices.Contains(r.addressed, name) {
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

// heldBy is held for one write to the variable elem names.
func (r sliceReader) heldBy(elem *metadata.CallArgument, w sliceWrite, isParam bool, depth int) *metadata.CallArgument {
	before := readPoint{pos: w.pos, strict: true}
	for _, ident := range namedIn(&w.Value, wrapperExprDepth) {
		if ident.GetKind() == metadata.KindIdent && ident.GetName() == elem.GetName() && ident.Param == elem.Param && ident.Local == elem.Local {
			if v := r.held(ident, before, depth+1); v != ident {
				return v
			}
			return elem
		}
	}
	if isParam && w.Value.GetKind() == metadata.KindFuncLit {
		// `next := h; h = func(c *gin.Context) { next(c) }` is an adapter too.
		used := r.literals[w.Value.GetPosition()]
		for i := range used {
			if v := r.held(&used[i], before, depth+1); v != nil && v.Param && v.GetName() == elem.GetName() {
				return elem
			}
		}
	}
	if w.Range || w.Tuple || w.Value.GetKind() == "" {
		// One of several values, which a local's name is left to stand for.
		if isParam {
			return nil
		}
		return elem
	}
	return r.held(&w.Value, before, depth+1)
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
		return &sliceEnd{param: e.param, skip: e.skip, before: e.before.onto(base)}
	case len(e.elems) == 0:
		return base()
	}
	return e
}

// resliced reads `hs[n:]`, which ends where hs does as long as it holds more
// than n elements. An array's slice ends with its last slot, and what that holds
// is not followed.
func (r sliceReader) resliced(slice *metadata.CallArgument, at readPoint, depth int) *sliceEnd {
	if slice.Capped || slice.OfArray {
		return nil
	}
	r.whole = false
	end := r.end(slice.X, at, depth+1)
	if end == nil || len(slice.Args) == 0 {
		return end
	}
	low := slice.Args[0]
	if low.GetKind() != metadata.KindLiteral {
		return nil
	}
	n, err := strconv.ParseInt(strings.TrimSpace(low.GetValue()), 0, 32)
	switch {
	case err != nil || n < 0:
		return nil
	case end.param != "":
		out := &sliceEnd{param: end.param, skip: end.skip + int(n)}
		if end.before.empty() {
			out.before = end.before // nothing but the parameter's: `ms[1:]` can be empty too
		}
		return out
	case int(n) < len(end.elems):
		return &sliceEnd{elems: end.elems[n:]}
	}
	return nil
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
	// one (`ms[len(ms)-1] = own`), and nothing here tells the two apart.
	if !isParam && len(r.stored[name]) > 0 {
		return nil
	}
	writes, ok := r.writesReaching(name, isParam, at)
	if !ok {
		return nil
	}

	flow, first := r.cp.controlFlow(), r.lastCertain(writes, at)
	var ends []*sliceEnd
	switch {
	case first >= 0:
		ends = append(ends, r.written(writes[first], depth))
	case isParam && name == r.variadic:
		ends = append(ends, &sliceEnd{param: name, before: &sliceEnd{}})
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

// common returns what two slices both end with, nil when their last elements
// differ or either is unknown.
func (r sliceReader) common(a, b *sliceEnd) *sliceEnd {
	switch {
	case a == nil || b == nil || a.param != b.param || a.skip != b.skip:
		return nil
	case a.param != "":
		return &sliceEnd{param: a.param, skip: a.skip, before: r.common(a.before, b.before)}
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
