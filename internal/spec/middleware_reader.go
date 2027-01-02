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
)

// maxMiddlewareReads bounds one resolution by the variables and lists it reads
// in total, like maxHandlerValueSteps: a chain of copies is short on any real
// service, and a long or cyclic one must end rather than cost the whole walk.
const maxMiddlewareReads = maxHandlerValueSteps

// readKey is a variable read at a point; reading it again while it is open is
// a cycle (`a = b; b = a` in a loop).
type readKey struct {
	name string
	pos  codePos
}

// middlewareReader reads what a middleware variable holds where a call uses it.
//
// A variable written from another (`mw := src`) holds what the source held where
// the copy was made, which is read by the same rules as the use is, at the
// copy's own point: a later write to the source, or to the copy, is not part of
// it. Which write reaches a point is handlerValueSet's answer; nothing here
// decides that.
type middlewareReader struct {
	edge *metadata.CallGraphEdge
	meta *metadata.Metadata
	flow *blockIndex
	body calleeBody
	// applyAll is set when the call applies every middleware it is given.
	applyAll bool
	steps    int
	open     map[readKey]bool
	sr       *sliceReader
}

// unreadable is the variable's ref for a value that cannot be followed: no
// candidate, undecided, and marked so the report says it could not be read.
func (r *middlewareReader) unreadable(arg *metadata.CallArgument, top bool) MiddlewareRef {
	return MiddlewareRef{
		FunctionName: arg.GetName(),
		Pkg:          arg.GetPkg(),
		Position:     arg.GetPosition(),
		Alts:         &MiddlewareAlternatives{Undecided: true, Unreadable: true, Copy: !top},
	}
}

// writesOf returns the writes recorded for a variable name in the function the
// call is made in.
func (r *middlewareReader) writesOf(name string) []metadata.Assignment {
	writes := lookupAssignments(r.edge, name, r.meta)
	if len(writes) == 0 {
		writes = r.body.assigns[name]
	}
	return withMethodDecls(writes, r.body, name, r.meta)
}

// chooseWrites returns the writes of the variable that may be its value at a
// point, and whether they are all of it. none is true when nothing writes the
// variable there. placed is false when the facts cannot place a write or the
// read, so the writes are every one there is (see writesAt).
func (r *middlewareReader) chooseWrites(arg *metadata.CallArgument, writes []metadata.Assignment, at readPoint) (chosen []*metadata.Assignment, decided, none, placed bool) {
	meta, flow := r.meta, r.flow
	if at.pos.valid() {
		if at.strict {
			// `m := m` reads the outer variable: the one it declares is another.
			writes = slices.DeleteFunc(slices.Clone(writes), func(w metadata.Assignment) bool {
				return w.Decl && !w.Range && assignmentPos(meta, &w) == at.pos
			})
		}
		writes = writesOfVariableAt(writes, at, flow, meta)
		// `var mw T` gives no value: it only said whose the other writes are. One
		// that follows a write of the name declares another variable, nil where
		// it is read, and stays a write so the outer value does not reach the
		// read; it cannot be read, so the variable is undecided. With nothing
		// above it, the variable starts nil as any local does.
		valueless := func(w metadata.Assignment) bool {
			return w.Decl && !w.Range && w.Value.GetKind() == ""
		}
		all := slices.Clone(writes)
		writes = slices.DeleteFunc(writes, func(w metadata.Assignment) bool {
			if !valueless(w) {
				return false
			}
			pos := assignmentPos(meta, &w)
			return !slices.ContainsFunc(all, func(o metadata.Assignment) bool {
				op := assignmentPos(meta, &o)
				return !valueless(o) && op.valid() && pos.valid() && op != pos && op.beforeOrAt(pos)
			})
		})
		if len(writes) == 0 {
			return nil, false, true, false
		}
	}
	set := &handlerValueSet{meta: meta, flow: flow}
	chosen, decided, placed = set.writesAt(writes, at, arg, r.body)
	if !placed && len(writes) == 1 {
		chosen, decided = []*metadata.Assignment{&writes[0]}, true
	}
	return chosen, decided, false, placed
}

// addWrite adds what one write (not a range clause's) gives the variable. only
// is set when that write is all the variable can hold.
func (r *middlewareReader) addWrite(alts *MiddlewareAlternatives, w *metadata.Assignment, arg *metadata.CallArgument, only bool) {
	if ref, ok := middlewareWriteRef(w, arg); ok {
		alts.Refs = append(alts.Refs, ref)
		return
	}
	if src := copiedVariable(&w.Value); src != nil {
		// Read where the copy is made, and not past it: the statement's own
		// writes are not there yet (`a, b = b, a`).
		alts.Copy = true
		inner, _ := r.read(src, readPoint{pos: assignmentPos(r.meta, w), strict: true}, false)
		alts.absorb(inner)
		if only && inner.Alts != nil {
			alts.through = inner.Alts.through.then(inner)
		}
		return
	}
	alts.Undecided = true
	alts.Unreadable = alts.Unreadable || !r.fromOutside(&w.Value, readPoint{pos: assignmentPos(r.meta, w), strict: true})
}

// absorb takes in what a variable that was copied held.
func (a *MiddlewareAlternatives) absorb(inner MiddlewareRef) {
	if inner.Alts == nil {
		a.Refs = append(a.Refs, inner)
		return
	}
	a.Refs = append(a.Refs, inner.copied()...)
	a.Undecided = a.Undecided || inner.Alts.Undecided
	a.Unreadable = a.Unreadable || inner.Alts.Unreadable
}

// copied is what a variable that is not one identity gives whatever copies it:
// its candidates, each remembering that it came through this variable.
func (r MiddlewareRef) copied() []MiddlewareRef {
	refs := slices.Clone(r.Alts.Refs)
	for i := range refs {
		refs[i].through = refs[i].through.then(r)
	}
	return refs
}

// addRange adds what a range clause gives the variable: every element of the
// list is a value it can hold. The list is read where the clause is. It
// reports whether the call applies every element, which it does when it is a
// `Use` in the loop's own body that runs for each of them, and every element
// could be read.
func (r *middlewareReader) addRange(alts *MiddlewareAlternatives, w *metadata.Assignment, arg *metadata.CallArgument, at readPoint, single bool) bool {
	from := assignmentPos(r.meta, w)
	list := r.listRefs(&w.Value, arg, readPoint{pos: from, strict: true})
	alts.Refs = append(alts.Refs, list.refs...)
	alts.Undecided = true
	if !list.readable {
		alts.Unreadable = alts.Unreadable || list.inside
		return false
	}
	return single && !list.maybe && r.applyAll && len(list.refs) > 0 && at.pos.valid() &&
		r.flow.everyTurn(at.pos, from) && !r.flow.stopsEarly(at.pos)
}

// listed is what a range clause's list can hold.
type listed struct {
	refs []MiddlewareRef
	// readable: every element could be read, so refs is all of them.
	readable bool
	// inside: an element that could not be read is one this function put there,
	// so its own code hides it. One that comes from outside (a parameter, a
	// field, a package variable, a call's result) was never read (#1044).
	inside bool
	// maybe: some of refs are there on one path only.
	maybe bool
}

// and joins what two parts of one list hold.
func (l listed) and(m listed) listed {
	return listed{refs: append(l.refs, m.refs...), readable: l.readable && m.readable, inside: l.inside || m.inside, maybe: l.maybe || m.maybe}
}

// fromOutside reports whether a value is taken from something the function did
// not make: a parameter, a field, a package variable or a call's result, or a
// part of one.
func (r *middlewareReader) fromOutside(v *metadata.CallArgument, at readPoint) bool {
	if r.steps++; r.steps > maxMiddlewareReads {
		return false
	}
	v = peelValue(v)
	switch v.GetKind() {
	case metadata.KindIndex, metadata.KindSlice, metadata.KindTypeAssert, metadata.KindStar, metadata.KindUnary:
		return v.X != nil && r.fromOutside(v.X, at)
	case metadata.KindSelector:
		return true
	case metadata.KindCall:
		return !isBuiltinAppend(v) && !isBuiltinCall(v, "make")
	case metadata.KindIdent:
		if !v.Local && !v.Param {
			return true
		}
		if !at.pos.valid() || at.pos.file == "" {
			file, line, col := parsePosition(v.GetPosition())
			at = readPoint{pos: codePos{file: file, line: line, col: col}}
		}
		all := r.writesOf(v.GetName())
		if len(all) == 0 {
			// Nothing the function wrote: bound by a range over a slice of a
			// parameter, a type switch or a channel, which was never read. An array
			// is declared without a write too, and filled in place.
			return !r.elementStored(v.GetName())
		}
		chosen, _, _, _ := r.chooseWrites(v, all, at)
		if len(chosen) == 0 {
			// Where the block facts cannot tell which write the position sees (a
			// loop variable two loops of one function declare), the nearest write
			// above it is the one, and every write when none is above.
			var nearest *metadata.Assignment
			var nearestPos codePos
			for i := range all {
				pos := assignmentPos(r.meta, &all[i])
				if pos.valid() && at.pos.valid() && pos.file == at.pos.file && pos.beforeOrAt(at.pos) && (nearest == nil || nearestPos.beforeOrAt(pos)) {
					nearest, nearestPos = &all[i], pos
				}
			}
			if nearest != nil {
				chosen = append(chosen, nearest)
			} else {
				for i := range all {
					chosen = append(chosen, &all[i])
				}
			}
		}
		for _, w := range chosen {
			if !r.fromOutside(&w.Value, readPoint{pos: assignmentPos(r.meta, w), strict: true}) {
				return false
			}
		}
		return len(chosen) > 0
	}
	return false
}

// listRefs reads the middleware a range clause's list holds: one written out in
// the clause, or in a variable that only that one write gives where the loop
// starts. A list a call returns, a parameter, a list that changes before the
// loop, or a channel says nothing, and is not readable.
func (r *middlewareReader) listRefs(list *metadata.CallArgument, arg *metadata.CallArgument, at readPoint) listed {
	list = peelValue(list)
	if r.steps++; r.steps > maxMiddlewareReads {
		return listed{inside: true}
	}
	switch list.GetKind() {
	case metadata.KindCompositeLit:
		out := listed{readable: true}
		for _, el := range list.Args {
			out = out.and(r.element(el, arg, at))
		}
		return out
	case metadata.KindIdent:
		if list.GetName() == "nil" && !list.Local && !list.Param {
			return listed{readable: true}
		}
		if !list.Local && !list.Param {
			return listed{} // a package variable
		}
		key := readKey{name: list.GetName(), pos: at.pos}
		if r.open[key] {
			// `l = append(l, x)` in a loop: what it holds is being collected.
			return listed{readable: true, maybe: true}
		}
		r.open[key] = true
		defer delete(r.open, key)
		writes := r.writesOf(list.GetName())
		if len(writes) == 0 {
			// A parameter, or bound by a type switch or a channel; or an array
			// filled in place.
			return listed{inside: r.elementStored(list.GetName())}
		}
		chosen, decided, none, _ := r.chooseWrites(list, writes, at)
		sr := r.sliceStores()
		if list.Param && (none || len(chosen) == 0) {
			return listed{} // the caller's
		}
		if none || len(chosen) == 0 {
			// `var l []T` with nothing appended yet: an empty list, unless
			// something stored into it since.
			stored := sr.storedBetween(list.GetName(), codePos{}, at.pos, sr.stores)
			return listed{readable: !stored, inside: stored}
		}
		if !decided && !list.Param {
			return listed{inside: true}
		}
		// Where no write certainly ran, the list may still be the empty one it
		// was declared as.
		maybe := len(chosen) > 1
		if !maybe {
			maybe = (&handlerValueSet{meta: r.meta, flow: r.flow}).pinned([]metadata.Assignment{*chosen[0]}, at) == nil
		}
		// A parameter no write certainly replaced may still hold the caller's.
		out := listed{readable: decided, maybe: maybe}
		for _, w := range chosen {
			from := assignmentPos(r.meta, w)
			// A list stored into after it was written is not what it was written with.
			if sr.storedBetween(list.GetName(), from, at.pos, sr.stores) {
				return listed{inside: true}
			}
			if w.Range {
				return listed{inside: !r.fromOutside(&w.Value, readPoint{pos: from, strict: true})}
			}
			part := r.listRefs(&w.Value, arg, readPoint{pos: from, strict: true})
			if _, keyed := r.body.shared[list.GetName()]; keyed {
				// What is stored in or deleted from a map or an array is known for
				// slices only (SliceStores), so its elements are candidates.
				part.readable, part.inside = false, part.inside || r.elementStored(list.GetName())
			}
			out = out.and(part)
		}
		return out
	case metadata.KindCall:
		if isBuiltinCall(list, "make") && len(list.Args) > 1 && list.Args[1].GetValue() == "0" {
			return listed{readable: true}
		}
		if !isBuiltinAppend(list) || len(list.Args) == 0 {
			return listed{inside: isBuiltinCall(list, "make")}
		}
		out := r.listRefs(list.Args[0], arg, at)
		if list.Spread {
			if len(list.Args) != 2 {
				return listed{inside: true}
			}
			return out.and(r.listRefs(list.Args[1], arg, at))
		}
		for _, el := range list.Args[1:] {
			out = out.and(r.element(el, arg, at))
		}
		return out
	}
	return listed{inside: !r.fromOutside(list, at)}
}

// elementStored reports whether the function changes an element of the variable
// where it can be seen to (`l["a"] = mw`), or uses it in a way that may (handed
// to a call, aliased, copied into: Function.SharedElements).
func (r *middlewareReader) elementStored(name string) bool {
	if r.body.shared[name] {
		return true
	}
	for _, writes := range r.body.assigns {
		for i := range writes {
			if lhs := &writes[i].Lhs; lhs.GetKind() == metadata.KindIndex && lhs.X != nil && lhs.X.GetKind() == metadata.KindIdent && lhs.X.GetName() == name {
				return true
			}
		}
	}
	return false
}

// sliceStores is the reader's view of the function's slice stores, built once per
// resolution on the block index the reader already holds.
func (r *middlewareReader) sliceStores() sliceReader {
	if r.sr == nil {
		sr := newSliceReader(&ContextProviderImpl{meta: r.meta, blocks: r.flow}, r.edge)
		r.sr = &sr
	}
	return *r.sr
}

// element reads one element of a list written out, at the point the statement
// that writes the list reads its values: `list, mw := []T{mw}, other` puts the mw
// from before the statement in the list. The element's own position is past the
// start of that statement, where other already looks written.
func (r *middlewareReader) element(el, arg *metadata.CallArgument, at readPoint) listed {
	// A keyed element (`{0: jwtAuth}`, or a map's value) holds its value in Fun.
	if el != nil && el.GetKind() == metadata.KindKeyValue && el.Fun != nil {
		el = el.Fun
	}
	if el == nil {
		return listed{inside: true}
	}
	el = peelValue(el)
	if !at.pos.valid() || at.pos.file == "" {
		file, line, col := parsePosition(el.GetPosition())
		at = readPoint{pos: codePos{file: file, line: line, col: col}}
	}
	switch {
	case el.GetKind() == metadata.KindIdent && (el.Local || el.Param):
		inner, _ := r.read(el, at, false)
		if inner.Alts == nil {
			return listed{refs: []MiddlewareRef{inner}, readable: true}
		}
		return listed{refs: inner.copied(), readable: !inner.Alts.Undecided && !inner.Alts.Unreadable, inside: inner.Alts.Unreadable}
	case el.GetKind() == metadata.KindFuncLit:
		return listed{refs: []MiddlewareRef{{FunctionName: arg.GetName(), Pkg: arg.GetPkg(), Position: el.GetPosition(), Opaque: true, literal: el.GetPosition()}}, readable: true}
	}
	if ref, ok := middlewareRefFromArg(el); ok {
		return listed{refs: []MiddlewareRef{ref}, readable: true}
	}
	return listed{inside: !r.fromOutside(el, at)}
}

// peelValue returns the value a conversion or parentheses carry: `T(v)` and
// `(v)` hold v.
func peelValue(v *metadata.CallArgument) *metadata.CallArgument {
	for v != nil {
		switch {
		case v.GetKind() == metadata.KindParen && v.X != nil:
			v = v.X
		case v.GetKind() == metadata.KindTypeConversion && len(v.Args) == 1 && v.Args[0] != nil && v.Conversion != metadata.ConversionCodePoint:
			v = v.Args[0]
		default:
			return v
		}
	}
	return v
}

// copiedVariable returns the local or parameter a write copies, or nil.
func copiedVariable(v *metadata.CallArgument) *metadata.CallArgument {
	v = peelValue(v)
	if v.GetKind() == metadata.KindIdent && (v.Local || v.Param) {
		return v
	}
	return nil
}
