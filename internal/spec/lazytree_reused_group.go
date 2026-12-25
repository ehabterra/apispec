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
	// with no entry is left as it was.
	choice := map[string]map[*metadata.CallGraphEdge][]*metadata.AssignmentLink{}
	for _, c := range claims {
		rels := reused[c.local]
		if rels == nil || choice[c.local] != nil {
			continue
		}
		name := getString(meta, rels[0].Assignment.VariableName)
		picks := map[*metadata.CallGraphEdge][]*metadata.AssignmentLink{}
		madeFrom := map[*metadata.AssignmentLink][]*metadata.AssignmentLink{}
		for _, edge := range c.edges {
			reach := reachingLinks(meta, flow, edge, name, rels, inside[c.local])
			if len(reach) == 0 {
				continue
			}
			picks[edge] = reach
			if own := inside[c.local][getString(meta, edge.Position)]; own != nil {
				madeFrom[own] = append(madeFrom[own], reach...)
			}
		}
		for edge, reach := range picks {
			reach = outermost(reach, madeFrom)
			picks[edge] = reach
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
			// Undecided is left to the readers that keep alternatives (a handler
			// value held in a variable, #977); only a write that certainly
			// reaches the call names its producer.
			reach := reachingLinks(meta, flow, edge, name, rels, inside[local])
			if len(reach) != 1 {
				continue
			}
			if t.argWrite == nil {
				t.argWrite = map[argSite]*metadata.AssignmentLink{}
			}
			t.argWrite[argSite{edge, name}] = reach[0]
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

// outermost drops, of the groups a call may belong to, the ones another of them
// is made from. In `if auth { g = g.Group("", jwt) }` the call below hangs under
// the new group, whose own place under the old one gives it the whole prefix; a
// copy under the old group alone is what dropSubsumedMountPrefixes would drop
// again, and with one more `if` after another it would double the routes' subtree
// each time.
func outermost(reach []*metadata.AssignmentLink, madeFrom map[*metadata.AssignmentLink][]*metadata.AssignmentLink) []*metadata.AssignmentLink {
	if len(reach) < 2 {
		return reach
	}
	kept := slices.Clone(reach)
	for _, rel := range reach {
		if len(kept) == 1 {
			break
		}
		if slices.ContainsFunc(kept, func(other *metadata.AssignmentLink) bool {
			return other != rel && slices.Contains(madeFrom[other], rel)
		}) {
			kept = slices.DeleteFunc(kept, func(k *metadata.AssignmentLink) bool { return k == rel })
		}
	}
	return kept
}

// argSite is a variable named as an argument of one call.
type argSite struct {
	edge *metadata.CallGraphEdge
	name string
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

// writesInBody is every write of the variable in the function the call is made
// in. An edge's own AssignmentMap is not that: for a call in main or init, which
// nothing calls, the metadata files the call's own write there (#580), so
// `g = g.Group("/v2")` read back one write, itself, and a variable written in
// two arms of an `if` could place none of them (#1116). The function's map holds
// them all; writesOf stays the answer where it has none.
func writesInBody(r *middlewareReader, name string) []metadata.Assignment {
	if writes := r.body.assigns[name]; len(writes) > 0 {
		return withMethodDecls(writes, r.body, name, r.meta)
	}
	return r.writesOf(name)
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
	chosen, _, none, placed := r.chooseWrites(ident, writesInBody(r, name), at)
	if none || !placed {
		return nil
	}
	reach := make([]*metadata.AssignmentLink, 0, len(chosen))
	for _, w := range chosen {
		pos := assignmentPos(meta, w)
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
