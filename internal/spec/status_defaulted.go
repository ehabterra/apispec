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
}

// paramStatuses follows a status parameter to what its callers passed, then
// applies each function's writes in order. A write behind a condition the value
// is known to fail is left out, one behind a condition it is known to meet
// replaces it, and any other may or may not run. branched says whether such a
// write was met on the way; the values mean nothing without one.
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

	for _, w := range writes {
		branched = true
		if w.ends {
			continue
		}
		next := map[int]bool{}
		for v := range values {
			runs, may := w.happens(name, v)
			if may {
				next[w.value] = true
			}
			if !runs {
				next[v] = true
			}
		}
		values = next
	}
	return values, branched
}

// branchWrites lists the writes to a parameter that can be behind its value at
// the call, in source order. replaced says one of them always runs.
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
		for _, b := range blocks {
			if b.Kind == metadata.BlockScope || !blockContains(b, w.at) || blockContains(b, use) {
				continue
			}
			w.around = append(w.around, b)
			w.ends = w.ends || b.Terminates
		}
		if len(w.around) == 0 {
			return nil, true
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
