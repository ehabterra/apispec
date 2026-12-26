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

// reusedGroups is the variables of a tree that hold more than one group in turn
// and that routes hang on, by recvEdgeKey, each with the links of its writes.
type reusedGroups map[string][]*metadata.AssignmentLink

// reusedRouteVars returns the variables written by more than one call that
// routing code uses: a call that registers, mounts or leads to either is made on
// them, or is handed them. Any other (`q = q.Where(…)` in a handler) is left as
// it was: nothing documented depends on which write it holds, and hanging each
// of a query's calls under the one before it would only deepen the tree.
func (t *LazyTree) reusedRouteVars(writes map[string][]*metadata.AssignmentLink, recvEdgeKey func(string, *metadata.Call) string) reusedGroups {
	names := map[string]bool{}
	for local, rels := range writes {
		if len(rels) < 2 || !slices.ContainsFunc(rels[1:], func(rel *metadata.AssignmentLink) bool { return rel != rels[0] }) {
			delete(writes, local)
			continue
		}
		name := getString(t.meta, rels[0].Assignment.VariableName)
		// `g = wrap(g, "/a")` hands the variable to a helper that builds the next
		// group from it: the prefix reaches the routes through the helper's own
		// parameter binding, which reading a write here cannot follow, so the
		// variable keeps the whole-variable reading it had.
		if slices.ContainsFunc(rels, func(rel *metadata.AssignmentLink) bool { return metadata.PassesItself(&rel.Assignment.Value, name) }) {
			delete(writes, local)
			continue
		}
		names[name] = true
	}
	reused := reusedGroups{}
	if len(writes) == 0 {
		return reused
	}
	cp := t.contextProvider()
	for i := range t.meta.CallGraph {
		edge := &t.meta.CallGraph[i]
		var used []string
		add := func(name string) {
			if !names[name] {
				return
			}
			if local := recvEdgeKey(name, &edge.Caller); writes[local] != nil && reused[local] == nil {
				used = append(used, local)
			}
		}
		if edge.CalleeVarName != "" {
			add(cp.identAlias(edge, edge.CalleeVarName))
		}
		for _, arg := range edge.Args {
			if arg != nil && arg.GetKind() == metadata.KindIdent {
				add(arg.GetName())
			}
		}
		if len(used) == 0 || (t.routeMatch != nil && !t.routeMatch(edge) && !t.leadsToRoute(edge.Callee.BaseID())) {
			continue
		}
		for _, local := range used {
			reused[local] = writes[local]
		}
	}
	return reused
}

// narrowReusedGroups gives each call made on a variable that holds more than
// one group to the group it holds where the call is written (#1053).
//
// A variable written with several groups — `g := e.Group("/v1"); …; g =
// e.Group("/v2")` — had every one of its calls claimed by every one of those
// writes, and the one that won the claim was not the write that reaches the
// call: `g.GET("/x")` above the reassignment was documented under /v2. Which
// write reaches a call is the question the middleware reader already answers
// (middlewareReader.chooseWrites), and it is asked here the same way, so a
// branch, a loop and a := that shadows the name are read exactly as they are for
// a middleware variable.
//
// One write that certainly reaches the call is its group. Where several may (an
// `if` that picks a prefix, a loop that writes the variable), the call hangs
// under each of them: every one is what some run registers, and it is what
// `if x { v1.GET(p, h) } else { v2.GET(p, h) }` documents too. Where the facts
// cannot place a write or the call, the claims stay as they were.
func (t *LazyTree) narrowReusedGroups(res *returnResolver, claims []receiverClaim, reused reusedGroups, recvEdgeKey func(string, *metadata.Call) string) []receiverClaim {
	if len(reused) == 0 {
		return claims
	}
	flow := t.contextProvider().controlFlow()
	meta := t.meta
	inside := make(map[string]map[string]*metadata.AssignmentLink, len(reused))
	for local, rels := range reused {
		inside[local] = callsInWrites(rels)
	}

	// choice[local][edge] is the links of the writes the call belongs to. A call
	// with no entry is left as it was. madeFrom[local][w] is the links w itself is
	// made from (`g = g.Group("/admin")`).
	madeFrom := map[string]groupOrigins{}
	choice := map[string]map[*metadata.CallGraphEdge][]*metadata.AssignmentLink{}
	for _, c := range claims {
		rels := reused[c.local]
		if rels == nil || choice[c.local] != nil {
			continue
		}
		name := getString(meta, rels[0].Assignment.VariableName)
		picks := map[*metadata.CallGraphEdge][]*metadata.AssignmentLink{}
		from := groupOrigins{}
		for _, edge := range c.edges {
			reach := reachingLinks(meta, flow, edge, name, rels, inside[c.local])
			if len(reach) == 0 {
				continue
			}
			picks[edge] = reach
			if own := inside[c.local][getString(meta, edge.Position)]; own != nil {
				from[own] = append(from[own], reach...)
			}
		}
		madeFrom[c.local] = from
		for edge, reach := range picks {
			reach = outermost(reach, from, t.addsPrefix)
			picks[edge] = reach
			t.noteAlternatives(c.local, reach, from)
			res.claimedBy[edge] = nil // several: no single parent
			if len(reach) == 1 {
				res.claimedBy[edge] = reach[0]
			}
		}
		choice[c.local] = picks
	}

	// A reused variable handed to a call — mounted, or passed to a helper —
	// stands for the value that reaches that call, not for its last write.
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		for _, arg := range edge.Args {
			if arg == nil || arg.GetKind() != metadata.KindIdent {
				continue
			}
			name := arg.GetName()
			local := recvEdgeKey(name, &edge.Caller)
			rels := reused[local]
			if rels == nil {
				continue
			}
			reach := reachingLinks(meta, flow, edge, name, rels, inside[local])
			reach = outermost(reach, madeFrom[local], t.addsPrefix)
			site := argSite{edge, name}
			switch len(reach) {
			case 0:
			case 1:
				if t.argWrite == nil {
					t.argWrite = map[argSite]*metadata.AssignmentLink{}
				}
				t.argWrite[site] = reach[0]
			default:
				// Undecided is left to the readers that keep alternatives (a
				// handler value held in a variable, #977), except for a helper's
				// parameter, which is bound to each of them (#1071).
				if t.argWrites == nil {
					t.argWrites = map[argSite][]*metadata.AssignmentLink{}
				}
				t.argWrites[site] = reach
				t.noteAlternatives(local, reach, madeFrom[local])
			}
		}
	}

	out := claims[:0:0]
	for _, c := range claims {
		picks, narrowed := choice[c.local]
		if !narrowed {
			out = append(out, c)
			continue
		}
		var kept []*metadata.CallGraphEdge
		for _, edge := range c.edges {
			if reach, placed := picks[edge]; !placed || slices.Contains(reach, c.rel) {
				kept = append(kept, edge)
			}
		}
		if len(kept) > 0 {
			c.edges = kept
			out = append(out, c)
		}
	}
	return out
}

// groupOrigins is, for each write of one variable, the writes of it that may be
// the value its own group is made from.
type groupOrigins map[*metadata.AssignmentLink][]*metadata.AssignmentLink

// outermost drops, of the groups a call may belong to, the ones another of them
// is made from without a prefix of its own. In `if auth { g = g.Group("", jwt) }`
// the call below hangs under the new group, whose own place under the old one
// gives it the whole prefix; a copy under the old group alone documents the same
// path, and with one more `if` after another it would double the routes' subtree
// each time. A new group that adds a prefix is another path, so both stay: `if
// admin { g = g.Group("/admin") }` serves the call below at either (#1071).
func outermost(reach []*metadata.AssignmentLink, madeFrom groupOrigins, addsPrefix func(*metadata.AssignmentLink) bool) []*metadata.AssignmentLink {
	if len(reach) < 2 {
		return reach
	}
	kept := slices.Clone(reach)
	for _, rel := range reach {
		if len(kept) == 1 {
			break
		}
		if slices.ContainsFunc(kept, func(other *metadata.AssignmentLink) bool {
			return other != rel && slices.Contains(madeFrom[other], rel) && !addsPrefix(other)
		}) {
			kept = slices.DeleteFunc(kept, func(k *metadata.AssignmentLink) bool { return k == rel })
		}
	}
	return kept
}

// addsPrefix reports whether the calls that make a write's group, the last one
// and those it is chained on, put a prefix in front of its routes.
func (t *LazyTree) addsPrefix(rel *metadata.AssignmentLink) bool {
	if t.mountPrefix == nil {
		return false
	}
	for edge := rel.Edge; edge != nil; edge = edge.ChainParent {
		if t.mountPrefix(edge) {
			return true
		}
	}
	return false
}

// groupWrite is a write of a variable that holds one of several groups: the
// variable, by recvEdgeKey, and the calls whose groups this one is made from.
type groupWrite struct {
	local string
	from  []*metadata.CallGraphEdge
}

// noteAlternatives records the writes a call may belong to when there are
// several, with what they are made from, for groupLineage to read.
func (t *LazyTree) noteAlternatives(local string, reach []*metadata.AssignmentLink, madeFrom groupOrigins) {
	if len(reach) < 2 {
		return
	}
	var note func(rel *metadata.AssignmentLink)
	note = func(rel *metadata.AssignmentLink) {
		if _, seen := t.groupWrites[rel.Edge]; seen {
			return
		}
		if t.groupWrites == nil {
			t.groupWrites = map[*metadata.CallGraphEdge]groupWrite{}
		}
		w := groupWrite{local: local}
		for _, from := range madeFrom[rel] {
			w.from = append(w.from, from.Edge)
		}
		t.groupWrites[rel.Edge] = w
		for _, from := range madeFrom[rel] {
			note(from)
		}
	}
	for _, rel := range reach {
		note(rel)
	}
}

// groupLineage returns the alternative groups n hangs under, innermost first:
// which of the groups a variable may hold this copy of the call belongs to. ok
// is false when n hangs under none, or under one that is made from another the
// ancestry does not show — an incomplete copy, not an alternative.
func (n *LazyNode) groupLineage() (lineage []*metadata.CallGraphEdge, ok bool) {
	writes := n.tree.groupWrites
	if len(writes) == 0 {
		return nil, false
	}
	open := map[string]groupWrite{} // the innermost write of each variable still to be placed
	for cur := n; cur != nil; cur = cur.parent {
		w, isWrite := writes[cur.edge]
		if !isWrite || cur.isArgument {
			continue
		}
		if inner, seen := open[w.local]; seen && len(inner.from) > 0 && !slices.Contains(inner.from, cur.edge) {
			return nil, false
		}
		open[w.local] = w
		lineage = append(lineage, cur.edge)
	}
	for _, w := range open {
		if len(w.from) > 0 {
			return nil, false
		}
	}
	return lineage, len(lineage) > 0
}

// argSite is a variable named as an argument of one call.
type argSite struct {
	edge *metadata.CallGraphEdge
	name string
}

// argWritesOf returns the writes that may be the value of arg at edge when
// there are several, else a single nil: the argument is read as it is.
func (t *LazyTree) argWritesOf(arg metadata.CallArgument, edge *metadata.CallGraphEdge) []*metadata.AssignmentLink {
	if arg.GetKind() == metadata.KindIdent {
		if rels := t.argWrites[argSite{edge, arg.GetName()}]; len(rels) > 0 {
			return rels
		}
	}
	return []*metadata.AssignmentLink{nil}
}

// callsInWrites maps the position of each call written inside a write of the
// variable to that write: the call that makes the value, the ones it is chained
// on and the ones in its arguments.
func callsInWrites(rels []*metadata.AssignmentLink) map[string]*metadata.AssignmentLink {
	inside := map[string]*metadata.AssignmentLink{}
	for _, rel := range rels {
		var visit func(v *metadata.CallArgument)
		visit = func(v *metadata.CallArgument) {
			if v == nil || v.GetKind() == metadata.KindFuncLit {
				return // a literal's body runs when it is called
			}
			if v.GetKind() == metadata.KindCall {
				inside[v.GetPosition()] = rel
			}
			visit(v.X)
			visit(v.Fun)
			for _, a := range v.Args {
				visit(a)
			}
		}
		visit(&rel.Assignment.Value)
	}
	return inside
}

// reachingLinks returns the writes of a variable that may be its value at the
// call edge: one when it certainly is, none where the facts cannot place a write
// or the call, or where a value that is no link of rels may reach it (a copy of
// another variable, a parameter), and the caller leaves things as they were.
func reachingLinks(meta *metadata.Metadata, flow *blockIndex, edge *metadata.CallGraphEdge, name string, rels []*metadata.AssignmentLink, inside map[string]*metadata.AssignmentLink) []*metadata.AssignmentLink {
	body := enclosingBody(meta, edge)
	ident := metadata.NewCallArgument(meta)
	ident.SetKind(metadata.KindIdent)
	ident.SetName(name)
	ident.Local = true
	for _, p := range body.params {
		if p != nil && p.GetName() == name {
			ident.Local = false
		}
	}
	at := callPoint(edge)
	if own := inside[getString(meta, edge.Position)]; own != nil {
		// `g = g.Group("/admin")` reads g before it writes it.
		at = readPoint{pos: assignmentPos(meta, own.Assignment), strict: true}
	}
	r := &middlewareReader{edge: edge, meta: meta, flow: flow, body: body, open: map[readKey]bool{}}
	chosen, _, none, placed := r.chooseWrites(ident, r.writesOf(name), at)
	if none || !placed {
		return nil
	}
	writes := make([]codePos, len(chosen))
	for i, w := range chosen {
		writes[i] = assignmentPos(meta, w)
	}
	reach := make([]*metadata.AssignmentLink, 0, len(chosen))
	for _, pos := range writes {
		// An `if` with an `else` that moves the group in both arms leaves no run
		// where the call is made on the one before it.
		if len(writes) > 1 && flow.rewrittenBefore(pos, writes, at.pos) {
			continue
		}
		i := slices.IndexFunc(rels, func(rel *metadata.AssignmentLink) bool {
			return assignmentPos(meta, rel.Assignment) == pos
		})
		if i < 0 {
			return nil
		}
		// In a loop a write may reach the call that makes its own value; nothing
		// can hang under itself.
		if rels[i].Edge != edge && !slices.Contains(reach, rels[i]) {
			reach = append(reach, rels[i])
		}
	}
	return reach
}
