// Copyright 2027 Ehab Terra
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
	"cmp"
	"go/token"
	"slices"

	"github.com/ehabterra/apispec/internal/metadata"
)

// unknownStatus stands for a value that could not be read, among statuses.
const unknownStatus = -1

// defaultedStatuses lists what a status parameter can hold when a function on
// the way writes it only in branches the call does not sit in, so that what its
// caller passed can still arrive: `if code == 0 { code = 200 }` (issue #1294).
// residue says one of the values could not be read. ok is false for every other
// status argument, which is read as before.
func (r *ResponsePatternMatcherImpl) defaultedStatuses(arg *metadata.CallArgument, node TrackerNodeInterface) (codes []int, residue, ok bool) {
	impl, isImpl := r.contextProvider.(*ContextProviderImpl)
	if !isImpl || impl.meta == nil {
		return nil, false, false
	}
	values, branched := r.paramStatuses(arg, node, impl, 0)
	if !branched {
		return nil, false, false
	}
	for v := range values {
		switch {
		case v == unknownStatus:
			residue = true
		case isHTTPStatus(v): // nothing sends any other value
			codes = append(codes, v)
		}
	}
	slices.Sort(codes)
	return codes, residue, true
}

// branchWrite is a write to a parameter that does not always run.
type branchWrite struct {
	at     codePos
	value  int
	around []metadata.Block // the branches that hold the write and not the call
	ends   bool             // one of them returns, so the call never sees it
	// For a write directly in an arm: how many arms its conditional has, and
	// whether one of them is a `default`.
	arms       int
	hasDefault bool
}

// paramStatuses follows a status parameter to what its callers passed, then
// applies each function's writes in order. A write behind a condition the value
// is known to fail is left out, one behind a condition it is known to meet
// replaces it, and any other may or may not run. Where the writes cannot be
// followed in order (a loop, `code++`, `&code`), the passed value is taken as
// unknown and every value written as possible. branched says whether a write in
// a branch was met on the way; the values mean nothing without one.
func (r *ResponsePatternMatcherImpl) paramStatuses(arg *metadata.CallArgument, node TrackerNodeInterface, impl *ContextProviderImpl, depth int) (map[int]bool, bool) {
	if depth >= paramHopLimit || arg == nil || node == nil || arg.GetKind() != metadata.KindIdent || !arg.Param || node.GetEdge() == nil {
		return nil, false
	}
	name := arg.GetName()
	writes, replaced := r.branchWrites(node.GetEdge(), name, impl)
	if replaced {
		return nil, false // what the caller passed is gone
	}

	values, branched := map[int]bool{unknownStatus: true}, false
	if passed, at := paramViaParent(arg, node, false); passed != nil {
		passed = keptInteger(passed)
		if up, above := r.paramStatuses(passed, at, impl, depth+1); up != nil {
			values, branched = up, above
		} else if !isVariable(passed) {
			if s, ok := r.schemaMapper.MapStatusCode(impl.GetArgumentInfo(passed)); ok {
				values = map[int]bool{s: true}
			}
		} else if s, ok := r.statusFromLocalVar(passed, at); ok {
			values = map[int]bool{s: true}
		}
	}
	if unordered(node.GetEdge().Caller, name, writes) {
		values = map[int]bool{unknownStatus: true}
		for _, w := range writes {
			values[w.value] = true
		}
		return values, branched || len(writes) > 0
	}
	if len(writes) == 0 {
		return values, branched
	}

	for i := 0; i < len(writes); {
		if arms := exhaustive(writes[i:]); arms > 0 {
			values = oneArm(writes[i:i+arms], name, values)
			i += arms
			continue
		}
		w := &writes[i]
		i++
		next := map[int]bool{}
		for v := range values {
			runs, may := w.happens(name, v)
			if may && !w.ends {
				next[w.value] = true
			}
			if !runs {
				next[v] = true
			}
		}
		values = next
	}
	return values, true
}

// unordered reports whether a function changes a parameter in a way that one
// pass over its writes does not follow.
func unordered(frame metadata.Call, name string, writes []branchWrite) bool {
	if fn, m := frameDecl(frame); fn != nil {
		if slices.Contains(fn.SteppedParams, name) || slices.Contains(fn.AddressedParams, name) {
			return true
		}
	} else if m != nil && (slices.Contains(m.SteppedParams, name) || slices.Contains(m.AddressedParams, name)) {
		return true
	}
	return slices.ContainsFunc(writes, func(w branchWrite) bool {
		return slices.ContainsFunc(w.around, func(b metadata.Block) bool { return b.Kind == metadata.BlockLoop })
	})
}

// exhaustive counts the leading writes that are the arms of one conditional
// with an `else` or a `default`, each arm writing once: one of them runs.
func exhaustive(writes []branchWrite) int {
	first := writes[0]
	if len(first.around) != 1 || first.around[0].Group == 0 {
		return 0
	}
	n := 0
	for _, w := range writes {
		if len(w.around) != 1 || w.around[0].Group != first.around[0].Group || w.ends {
			break
		}
		n++
	}
	if n == 0 {
		return 0
	}
	last := writes[n-1].around[0]
	if n != first.arms || (last.Kind != metadata.BlockElse && last.Kind != metadata.BlockDefault && !first.hasDefault) {
		return 0
	}
	return n
}

// oneArm is the values after a conditional of which one arm runs: what the arms
// write, less those no value can enter.
func oneArm(writes []branchWrite, name string, values map[int]bool) map[int]bool {
	next := map[int]bool{}
	for i := range writes {
		for v := range values {
			if _, may := writes[i].happens(name, v); may {
				next[writes[i].value] = true
			}
		}
	}
	return next
}

// branchWrites lists the writes to a parameter that can be behind its value at
// the call, in source order, the last one only of those in one block. replaced
// says one of them always runs.
func (r *ResponsePatternMatcherImpl) branchWrites(edge *metadata.CallGraphEdge, name string, impl *ContextProviderImpl) (writes []branchWrite, replaced bool) {
	am, blocks := frameAssignments(edge.Caller)
	use := callPoint(edge).pos
	for i := range am[name] {
		a := &am[name][i]
		if a.Shadow || !writeReachesUse(impl.meta, a, []codePos{use}, blocks) {
			continue
		}
		w := branchWrite{at: assignmentPos(impl.meta, a), value: unknownStatus}
		if !w.at.valid() || !use.valid() {
			return nil, true
		}
		literal := false
		for _, b := range blocks {
			if b.Kind == metadata.BlockScope || !blockContains(b, w.at) || blockContains(b, use) {
				continue
			}
			w.around = append(w.around, b)
			w.ends = w.ends || b.Terminates
			literal = literal || b.Kind == metadata.BlockFuncLit
		}
		if len(w.around) == 0 {
			return nil, true
		}
		// A return in a function literal does not end the function.
		w.ends = w.ends && !literal
		if len(w.around) == 1 && w.around[0].Group != 0 {
			for _, b := range blocks {
				if b.Group == w.around[0].Group {
					w.arms++
					w.hasDefault = w.hasDefault || b.Kind == metadata.BlockDefault
				}
			}
		}
		// A call is not read: what it returns is not what it is given.
		if a.Value.GetKind() != metadata.KindCall {
			if s, ok := r.statusCodeOfValue(&a.Value, impl); ok {
				w.value = s
			}
		}
		writes = append(writes, w)
	}
	slices.SortFunc(writes, func(a, b branchWrite) int {
		return cmp.Or(cmp.Compare(a.at.line, b.at.line), cmp.Compare(a.at.col, b.at.col))
	})
	// A block is entered once: of `code = 200; code = 201` the second counts.
	for i := len(writes) - 2; i >= 0; i-- {
		if slices.Equal(writes[i].around, writes[i+1].around) {
			writes = slices.Delete(writes, i, i+1)
		}
	}
	return writes, false
}

// happens says whether a write surely runs, and whether it can, when the
// variable holds v.
func (w *branchWrite) happens(name string, v int) (surely, can bool) {
	surely = len(w.around) == 1
	for _, b := range w.around {
		if b.Guard == nil || b.Guard.Var != name || v == unknownStatus {
			surely = false
			continue
		}
		if !guardHolds(b.Guard, v) {
			return false, false
		}
		surely = surely && !b.Guard.Later
	}
	return surely, true
}

// guardHolds reports whether a value meets the condition of a branch.
func guardHolds(g *metadata.IntGuard, v int) bool {
	switch g.Op {
	case token.EQL:
		return v == g.Value
	case token.LSS:
		return v < g.Value
	case token.LEQ:
		return v <= g.Value
	case token.GTR:
		return v > g.Value
	case token.GEQ:
		return v >= g.Value
	}
	return true
}
