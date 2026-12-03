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

// aliasHopLimit bounds how many `b := a` copies are followed from one local.
const aliasHopLimit = 4

// aliasFrameKey is one variable name in one declared function or method.
type aliasFrameKey struct {
	frame string // the caller's BaseID
	name  string
}

// aliasWrite is the single recorded write to a name in a frame, or none.
type aliasWrite struct {
	assign *metadata.Assignment
	writes int
}

// identAlias returns the variable a local copy stands for at edge's call:
// `local := admin` makes `local.Use(auth)` a call on admin, and every fact
// keyed by the receiver's name has to see admin there, or the Use belongs to
// no router at all (issue #718). Anything it cannot prove returns name
// unchanged — the old answer, never a guess. See followCopies.
func (c *ContextProviderImpl) identAlias(edge *metadata.CallGraphEdge, name string) string {
	if c == nil || edge == nil || name == "" || !c.aliasNames()[name] {
		return name
	}
	if v, end := c.followCopies(edge, name); end != copyUnproven {
		return v
	}
	return name
}

// fieldAlias is identAlias for a name whose fields are read through the
// answer, as a field mount reads `out.Admin` (issue #718). A copy of a struct
// value shares each field only until one side's field is written:
// after `out := rs; rs.Admin = chi.NewRouter()` the two Admin fields hold
// different routers, and the route registered on either one belongs to that
// one only. So the copy is followed only while no variable on the chain has a
// field written at or below the earliest copy in it. A pointer copy would still
// share the field, but it is not followed then either — that is the old
// answer, the name itself, never a guess.
func (c *ContextProviderImpl) fieldAlias(edge *metadata.CallGraphEdge, name string) string {
	v := c.identAlias(edge, name)
	if v == name {
		return name
	}
	frame := edge.Caller.BaseID()
	chain := []string{name}
	var first codePos
	for cur, hop := name, 0; cur != v; hop++ {
		w := c.aliasWriteOf(edge, frame, cur)
		if w.assign == nil || hop >= aliasHopLimit {
			return name
		}
		first, cur = assignmentPos(c.meta, w.assign), w.assign.Value.GetName()
		chain = append(chain, cur)
	}
	// A field write is recorded under the field's name, not its holder's, so
	// every write in the frame is read for a holder on the chain.
	am := callerAssignmentMap(c, edge, name)
	if am == nil {
		am = edge.AssignmentMap
	}
	for _, assigns := range am {
		for i := range assigns {
			a := &assigns[i]
			if a.Lhs.GetKind() != metadata.KindSelector {
				continue
			}
			if root, path := selectorPath(&a.Lhs); root == nil || len(path) == 0 || !slices.Contains(chain, root.GetName()) {
				continue
			}
			if p := assignmentPos(c.meta, a); !p.valid() || !p.beforeOrAt(first) || p == first {
				return name
			}
		}
	}
	return v
}

// receiverIdent names the variable that edge's call reads `name` as, with a
// copy followed to the variable it copies — or "" when the name cannot be
// pinned to one variable's value: written more than once, a copy the rules
// below do not follow, or a value read from elsewhere (copyRead). Two
// receivers with different answers here are two routers; "" decides nothing.
func (c *ContextProviderImpl) receiverIdent(edge *metadata.CallGraphEdge, name string) string {
	if c == nil || edge == nil || name == "" {
		return ""
	}
	if v, end := c.followCopies(edge, name); end == copyVariable || end == copyProduced {
		return v
	}
	return ""
}

// copyEnd is what followCopies found at the end of a copy chain.
type copyEnd uint8

const (
	// copyUnproven: some step could not be proven; the name stands for itself.
	copyUnproven copyEnd = iota
	// copyVariable: a parameter, or a variable the frame never writes.
	copyVariable
	// copyProduced: a local whose one write is a composite literal (`T{}`,
	// `&T{}`), a value that exists nowhere else, so no other local can hold it
	// unless copied from it.
	copyProduced
	// copyRead: a local whose one write takes a value that may exist
	// elsewhere — a field, an index, a type assertion, a dereference, or a
	// call's result. Another local can hold the same value
	// (`r := a.Router; api := a.Router`, or `api := same(admin)` for a helper
	// that returns its argument), so the variable is known but its identity
	// as a router is not.
	copyRead
)

// producesValue reports whether an assignment's value is made by the write
// itself, rather than taken from somewhere another local could take it too.
// A call is not: nothing here knows what its callee returns, and a helper that
// configures and returns the router it was given (`api := withCORS(r)`) hands
// back a router the frame already holds.
func producesValue(v *metadata.CallArgument) bool {
	switch v.GetKind() {
	case metadata.KindCompositeLit:
		return true
	case metadata.KindUnary:
		return v.X != nil && v.X.GetKind() == metadata.KindCompositeLit
	}
	return false
}

// followCopies follows name through plain copies in edge's frame and reports
// the variable reached, and what holds it there (copyEnd).
//
// Only a copy that cannot be anything else is followed:
//   - the local has exactly ONE recorded write, a plain identifier, written
//     above the call in a region the call is inside (localAt's test), so no
//     branch, loop or shadowing block can put another value there;
//   - the variable copied has at most one write of its own, and that write
//     passes the same test against the COPY: `local := g; g = g.Group("/v")`
//     leaves local holding the g passed in, not the group g holds at the call;
//   - the call is written in a declared function or method. A closure's calls
//     are not pinned at all: its own parameter can share a name with a copy in
//     the function around it, the name-keyed scope cannot tell the two apart,
//     and a closure reached without an enclosing function records no scope to
//     count its writes in.
//
// A local written more than once is not pinned, even where every write copies
// the same router: which write reaches a call is positional, and the
// name-keyed relations built on this answer are not (issues #677, #736).
func (c *ContextProviderImpl) followCopies(edge *metadata.CallGraphEdge, name string) (string, copyEnd) {
	frame := edge.Caller.BaseID()
	if strings.HasPrefix(c.GetString(edge.Caller.Name), metadata.FuncLitPrefix) {
		return name, copyUnproven
	}
	// at is where cur is read: the call for the local itself, then each copy
	// for the variable it copies.
	at := callPoint(edge)
	cur := name
	for hop := range aliasHopLimit {
		w := c.aliasWriteOf(edge, frame, cur)
		switch {
		case w.writes == 0:
			// A parameter, or a variable this scope never writes: cur is the
			// variable itself.
			return cur, copyVariable
		case w.writes > 1:
			return name, copyUnproven
		}
		// The local's own write is tested only when it is a copy to follow;
		// any other ends the walk at name itself, which is the old answer.
		isCopy := w.assign.Value.GetKind() == metadata.KindIdent
		if hop > 0 || isCopy {
			pos, ok := c.writeReaches(w.assign, at)
			if !ok {
				return name, copyUnproven
			}
			at = readPoint{pos: pos, strict: true}
		}
		switch {
		case producesValue(&w.assign.Value):
			return cur, copyProduced
		case !isCopy:
			return cur, copyRead
		}
		next := w.assign.Value.GetName()
		if next == "" || next == cur || next == "nil" {
			return name, copyUnproven
		}
		cur = next
	}
	return name, copyUnproven
}

// writeReaches returns the position of a, when a is written above the read
// point at, dominates it and encloses it (localAt's test) — so a runs, and is
// the variable's value, whenever the read does.
func (c *ContextProviderImpl) writeReaches(a *metadata.Assignment, at readPoint) (codePos, bool) {
	if !at.pos.valid() {
		return codePos{}, false
	}
	flow := c.controlFlow()
	pos := assignmentPos(c.meta, a)
	if !pos.valid() || pos.file != at.pos.file || !at.above(pos) || !flow.dominates(pos, at.pos) || !flow.inScope(pos, at.pos) {
		return codePos{}, false
	}
	return pos, true
}

// aliasWriteOf returns the writes recorded to name in the frame, memoized: the
// tracker asks once per receiver call on a candidate name, and the scope
// lookup behind it scans a package's methods. The memo is keyed by frame, not
// edge, which holds only while pathVarAssignments and its edge.AssignmentMap
// fallback are both function-wide; a per-edge scope there must key this by
// edge too.
func (c *ContextProviderImpl) aliasWriteOf(edge *metadata.CallGraphEdge, frame, name string) aliasWrite {
	key := aliasFrameKey{frame: frame, name: name}
	if w, ok := c.aliasWrites[key]; ok {
		return w
	}
	assigns := pathVarAssignments(c, edge, name)
	w := aliasWrite{writes: len(assigns)}
	if len(assigns) == 1 {
		w.assign = &assigns[0]
	}
	if c.aliasWrites == nil {
		c.aliasWrites = map[aliasFrameKey]aliasWrite{}
	}
	c.aliasWrites[key] = w
	return w
}

// aliasNames is every name some function or method writes exactly once with a
// plain identifier — the only names identAlias can follow. Built once, so the
// common receiver (`r`, `w`, `ctx`) costs a set lookup rather than a scope
// lookup per call.
func (c *ContextProviderImpl) aliasNames() map[string]bool {
	if c.aliasNameSet != nil {
		return c.aliasNameSet
	}
	set := map[string]bool{}
	add := func(am map[string][]metadata.Assignment) {
		for name, assigns := range am {
			if len(assigns) == 1 && assigns[0].Value.GetKind() == metadata.KindIdent {
				set[name] = true
			}
		}
	}
	if c.meta != nil {
		for _, pkg := range c.meta.Packages {
			if pkg == nil {
				continue
			}
			for _, file := range pkg.Files {
				if file == nil {
					continue
				}
				for _, fn := range file.Functions {
					if fn != nil {
						add(fn.AssignmentMap)
					}
				}
				for _, typ := range file.Types {
					if typ == nil {
						continue
					}
					for i := range typ.Methods {
						add(typ.Methods[i].AssignmentMap)
					}
				}
			}
		}
	}
	c.aliasNameSet = set
	return set
}
