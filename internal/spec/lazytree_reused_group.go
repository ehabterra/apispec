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
	"maps"
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// addCopyWrites gives a variable that is also written with a plain copy of
// another router (`var g fiber.Router = app`, `g := pub`) a link for that write
// too. The write has no call of its own, so it had none, and a variable whose
// only linked write was the replacement read as written once: an `if` that
// replaces it left the replacement as the only group the routes below belong
// to, and the group they belong to when the `if` is not taken went undocumented
// (#1199).
//
// The link stands for what the copied variable holds: the call that made it,
// when that is the one write it has. A copy of a parameter, or of a variable
// written more than once, gets no link and is read as before.
func (t *LazyTree) addCopyWrites(writes map[string][]*metadata.AssignmentLink, recvEdgeKey func(string, *metadata.Call) string) {
	meta := t.meta
	// Only a variable whose one write, of any kind, is the call that made it
	// stands for that call: a later plain write, or a slot of a call's several
	// results, would make the copy hold something else.
	single := map[string]*metadata.AssignmentLink{}
	for local, rels := range writes {
		if len(rels) != 1 || rels[0].Assignment.Tuple || rels[0].Assignment.ReturnIndex != 0 {
			continue
		}
		name := getString(meta, rels[0].Assignment.VariableName)
		if body := enclosingBody(meta, rels[0].Edge); countWrites(body.assigns[name]) == 1 {
			single[local] = rels[0]
		}
	}
	for _, local := range slices.Sorted(maps.Keys(writes)) {
		rels := writes[local]
		first := rels[0]
		name := getString(meta, first.Assignment.VariableName)
		body := enclosingBody(meta, first.Edge)
		var copies []*metadata.AssignmentLink
		for j := range body.assigns[name] {
			a := &body.assigns[name][j]
			if a.Shadow || a.Value.GetKind() != metadata.KindIdent || a.Value.GetName() == name {
				continue
			}
			if slices.ContainsFunc(rels, func(rel *metadata.AssignmentLink) bool {
				return assignmentPos(meta, rel.Assignment) == assignmentPos(meta, a)
			}) {
				continue
			}
			from := single[recvEdgeKey(a.Value.GetName(), &first.Edge.Caller)]
			if from == nil {
				continue
			}
			link := &metadata.AssignmentLink{
				Assignment:    a,
				Edge:          from.Edge,
				AssignmentKey: first.AssignmentKey,
			}
			if t.copyWrites == nil {
				t.copyWrites = map[*metadata.AssignmentLink]bool{}
			}
			t.copyWrites[link] = true
			if t.copyEdges == nil {
				t.copyEdges = map[*metadata.CallGraphEdge]bool{}
			}
			t.copyEdges[from.Edge] = true
			copies = append(copies, link)
		}
		if len(copies) > 0 {
			writes[local] = append(slices.Clone(rels), copies...)
		}
	}
}

// countWrites is the number of writes to a variable in a body, shadows left out.
func countWrites(as []metadata.Assignment) int {
	n := 0
	for i := range as {
		if !as[i].Shadow {
			n++
		}
	}
	return n
}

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
		t.meta.Guard().Check()
		edge := &t.meta.CallGraph[i]
		var used []string
		add := func(name string) {
			if !names[name] {
				return
			}
			if local := recvEdgeKey(name, declaringFunc(edge, name)); writes[local] != nil && reused[local] == nil {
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
		meta.Guard().Check()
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
	return t.edgeAddsPrefix(rel.Edge)
}

// edgeAddsPrefix is addsPrefix for the call itself.
func (t *LazyTree) edgeAddsPrefix(call *metadata.CallGraphEdge) bool {
	if t.mountPrefix == nil {
		return false
	}
	for edge := call; edge != nil; edge = edge.ChainParent {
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
		if t.groupWriteAt == nil {
			t.groupWriteAt = map[string]*metadata.CallGraphEdge{}
		}
		t.groupWriteAt[producerKeyOf(rel)] = rel.Edge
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
	// The variables a helper was handed on the way up, with the writes each may
	// have held there.
	var handed [][]*metadata.AssignmentLink
	for cur := n; cur != nil; cur = cur.parent {
		if cur.isArgument && cur.arg != nil && cur.edge != nil {
			if rels := n.tree.argWrites[argSite{cur.edge, cur.arg.GetName()}]; len(rels) > 0 {
				handed = append(handed, rels)
			}
		}
		edge := cur.edge
		w, isWrite := writes[edge]
		if cur.isArgument {
			// A router handed to a helper is a frame for the node that made it,
			// and the helper's calls listed there are that node's own (#1199).
			isWrite = false
			if id := cur.copiedProducerID(); id != "" {
				if e := n.tree.groupWriteAt[id]; e != nil {
					edge, w, isWrite = e, writes[e], true
				}
			}
		}
		if !isWrite || slices.Contains(lineage, edge) {
			continue
		}
		if inner, seen := open[w.local]; seen && len(inner.from) > 0 && !slices.Contains(inner.from, edge) {
			return nil, false
		}
		// A call made for one variable can be the router another variable was
		// copied from, and is then recorded under the first only.
		for k, o := range open {
			if k != w.local && slices.Contains(o.from, edge) {
				open[k] = groupWrite{local: k}
			}
		}
		open[w.local] = w
		lineage = append(lineage, edge)
	}
	for _, w := range open {
		if len(w.from) > 0 {
			return nil, false
		}
	}
	// A copy under no group of the variable is the one where the variable holds
	// the router it was a copy of: its calls hang where the call is written, not
	// under that router's node, so the copy it stands for is named here (#1199).
	for _, rels := range handed {
		placed := slices.ContainsFunc(rels, func(rel *metadata.AssignmentLink) bool {
			return slices.Contains(lineage, rel.Edge)
		})
		if placed {
			continue
		}
		for _, rel := range rels {
			if n.tree.copyWrites[rel] && !n.tree.addsPrefix(rel) {
				lineage = append(lineage, rel.Edge)
			}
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
	if c := edge.Capture; c != nil && !c.Late && c.At != 0 {
		// A literal that runs where it is written reads the variable there: the
		// writes below it have not happened, and the write inside the literal's
		// own text is not the one that reaches it.
		file, line, col := parsePosition(getString(meta, c.At))
		at = readPoint{pos: codePos{file: file, line: line, col: col - 1}}
	}
	if own := inside[getString(meta, edge.Position)]; own != nil {
		// `g = g.Group("/admin")` reads g before it writes it.
		at = readPoint{pos: assignmentPos(meta, own.Assignment), strict: true}
	}
	r := &middlewareReader{edge: edge, meta: meta, flow: flow, body: body, open: map[readKey]bool{}}
	chosen, _, none, placed := r.chooseWrites(ident, writesInBody(r, name), at)
	if none || !placed {
		return nil
	}
	writes := make([]codePos, len(chosen))
	for i, w := range chosen {
		writes[i] = assignmentPos(meta, w)
	}
	reach := make([]*metadata.AssignmentLink, 0, len(chosen))
	ordered := body.vars == nil || !body.vars.Jumps // a goto may jump over both arms
	for _, pos := range writes {
		// An `if` with an `else` that moves the group in both arms leaves no run
		// where the call is made on the one before it.
		if ordered && len(writes) > 1 && flow.rewrittenBefore(pos, writes, at.pos) {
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

// declaringFunc is the function whose variable name is in a call of edge: the
// one that declares it, which for a variable a literal captures is not the
// literal the call is written in (issue #1061).
func declaringFunc(edge *metadata.CallGraphEdge, name string) *metadata.Call {
	if edge.Capture != nil && name == edge.CalleeVarName {
		return &edge.Capture.From
	}
	return &edge.Caller
}

// joinCaptured puts the registrations a function literal makes on a variable it
// takes from the function around it with that variable's own calls, so they
// belong to its group and carry its prefix. The write that matters is the one
// that reaches the literal's call, which is read where the literal is written:
// that is the same unless the literal is stored and run after the variable
// changed, and then no write can be named, so the registration is left out
// (and reported) rather than documented under the wrong group or none.
func (t *LazyTree) joinCaptured(captured []*metadata.CallGraphEdge, edgesByRecvVar map[string][]*metadata.CallGraphEdge, writes map[string][]*metadata.AssignmentLink, recvEdgeKey func(string, *metadata.Call) string) {
	if len(captured) == 0 {
		return
	}
	handing := t.handingCalls(captured)
	// A variable's calls are joined together once any of them registers: its
	// `Use` is what guards the routes, and left behind it would leave them open.
	// A call on a variable nothing registers on (`svc.Find(id)` in a handler
	// literal) stays where it is.
	byVar := map[string][]*metadata.CallGraphEdge{}
	registers := map[string]bool{}
	var keys []string
	helpers := t.newRouteHelpers(captured, func(edge *metadata.CallGraphEdge) string {
		return recvEdgeKey(t.capturedName(edge), &edge.Capture.From)
	}, func(call *metadata.CallGraphEdge) []*metadata.AssignmentLink {
		return writes[recvEdgeKey(t.contextProvider().identAlias(call, call.CalleeVarName), &call.Caller)]
	}, t.routersMade(writes, edgesByRecvVar))
	for _, edge := range captured {
		// A literal handed to a call that registers or leads to a registration
		// may be scoped by it: `m.Group("/p", func() { m.Get("/x", h) })` puts
		// `/p` on what the literal registers, wherever `m` is declared. That
		// scope is what the tree already gives the call there, and a second
		// placement under the variable's group would drop it (and double the
		// tree of a router that registers everything this way).
		//
		// The scope is the nesting only when the callback takes no router of
		// its own. chi's Route and Group hand the callback a router, and a
		// route the literal registers on a router from outside keeps that
		// router's prefix (issue #1124): joining it to the variable's own
		// calls is what gives it that prefix.
		if slices.ContainsFunc(edge.Capture.HandedTo, func(pos int) bool {
			return slices.ContainsFunc(handing[pos], func(h *metadata.CallGraphEdge) bool {
				return (t.routeMatch(h) || t.leadsToRoute(h.Callee.BaseID())) && !h.CallbackHasParams
			})
		}) {
			continue
		}
		local := recvEdgeKey(t.capturedName(edge), &edge.Capture.From)
		if byVar[local] == nil {
			keys = append(keys, local)
		}
		byVar[local] = append(byVar[local], edge)
		registers[local] = registers[local] || t.registersOrLeads(edge, 0) ||
			helpers.makes[edge.Callee.ID()] && helpers.callsFor(edge) != nil
	}
	for _, local := range keys {
		// The routes may all be outside the literal, which only makes the `Use`.
		if !registers[local] && !slices.ContainsFunc(edgesByRecvVar[local], func(edge *metadata.CallGraphEdge) bool { return t.registersOrLeads(edge, 0) }) {
			continue
		}
		for _, edge := range byVar[local] {
			if edge.Capture.Late && edge.Capture.Rewritten {
				t.markGroupUnknown(edge)
				continue
			}
			// A helper's route belongs to the group through each call of the
			// helper, which is where its path and handler are written.
			if calls := helpers.callsFor(edge); calls != nil {
				for _, call := range calls {
					if !slices.Contains(edgesByRecvVar[local], call) {
						edgesByRecvVar[local] = append(edgesByRecvVar[local], call)
					}
				}
				t.helperRoutes = append(t.helperRoutes, helperRoute{edge, calls})
				continue
			}
			edgesByRecvVar[local] = append(edgesByRecvVar[local], edge)
			t.capturedJoined = append(t.capturedJoined, edge)
		}
	}
}

// capturedName is the variable whose calls a captured registration joins. A
// plain copy made in the declaring function (`r1 := rt1`) is followed there, as
// identAlias follows one for the calls written beside it: the copy has no
// producer of its own, and joined to it the routes lost the group's prefix.
func (t *LazyTree) capturedName(edge *metadata.CallGraphEdge) string {
	if edge.Capture.Rewritten {
		return edge.CalleeVarName
	}
	outer := *edge
	outer.Caller = edge.Capture.From
	return t.contextProvider().identAlias(&outer, edge.CalleeVarName)
}

// placeCapturedParams puts a joined registration with the calls of the function
// that declares the variable when that variable is a parameter or a literal's
// own local, and no assignment or call site claimed the call. chi calls the
// Route callback itself, so the parameter is bound by no analysed call, and a
// registration left in the inner callback would keep that callback's prefix
// (issues #1124 and #1133). A parameter a call site does bind stays with that
// binding.
func (t *LazyTree) placeCapturedParams() {
	t.placeHelperRoutes()
	if len(t.capturedJoined) == 0 {
		return
	}
	bound := map[*metadata.CallGraphEdge]bool{}
	for _, at := range t.boundAt {
		for edge := range at {
			bound[edge] = true
		}
	}
	values := t.valueNames()
	t.capturedUnder = map[string][]*metadata.CallGraphEdge{}
	for _, edge := range t.capturedJoined {
		if edge.Capture == nil || t.claimed[edge] {
			continue
		}
		if bound[edge] {
			// Every call site moved it under the group it passes. The literal
			// itself can be reached too, through the variable holding it, and
			// there the registration would have neither prefix nor middleware.
			t.claimed[edge] = t.boundAtEverySite(edge, values)
			continue
		}
		// A literal's own locals are placed too: `q2 := q` in a Route callback.
		if !edge.Capture.Param && !strings.HasPrefix(getString(t.meta, edge.Capture.From.Name), metadata.FuncLitPrefix) {
			continue
		}
		// A declared function is placed only where every way it is reached is
		// known; otherwise the registration stays where v0.5.20 left it.
		if !strings.HasPrefix(getString(t.meta, edge.Capture.From.Name), metadata.FuncLitPrefix) && !t.reachKnown(edge) {
			// A stored literal (`reg := func() { g.GET("/x", h) }; reg()`) is
			// entered through its variable now (issue #999). With the router g
			// holds unknown, the route has no known prefix: it is left out and
			// reported, not documented at the root.
			if edge.Capture.Late {
				t.markGroupUnknown(edge)
			}
			continue
		}
		t.claimed[edge] = true
		key := edge.Capture.From.BaseID()
		t.capturedUnder[key] = append(t.capturedUnder[key], edge)
	}
	for key, edges := range t.capturedUnder {
		slices.SortFunc(edges, func(a, b *metadata.CallGraphEdge) int {
			return a.Position - b.Position
		})
		t.capturedUnder[key] = edges
	}
}

// boundAtEverySite reports whether every use of the function that declares the
// variable edge captures moved edge out to the argument it passes. A function
// that is also handed over as a value (`r.Route("/b", setup)`) has a use no
// call site binds; values are matched by name alone, which can only keep edge
// where it is.
func (t *LazyTree) boundAtEverySite(edge *metadata.CallGraphEdge, values map[int]bool) bool {
	from := &edge.Capture.From
	if values[from.Name] {
		return false
	}
	return !slices.ContainsFunc(t.meta.Callees[from.BaseID()], func(site *metadata.CallGraphEdge) bool {
		return !t.boundAt[strings.TrimPrefix(site.Callee.ID(), "*")][edge]
	})
}

// valueNames are the names of the variables, functions and methods the calls of
// the program pass as arguments, by their string pool index.
func (t *LazyTree) valueNames() map[int]bool {
	names := map[int]bool{}
	for i := range t.meta.CallGraph {
		t.meta.Guard().Check()
		for _, arg := range t.meta.CallGraph[i].Args {
			switch {
			case arg.GetKind() == metadata.KindIdent:
				names[arg.Name] = true
			case arg.GetKind() == metadata.KindSelector && arg.Sel != nil:
				names[arg.Sel.Name] = true
			}
		}
	}
	return names
}

// reachKnown reports whether every way the declared function a capture belongs
// to is reached is known: it is called, or it is the callback a Route, Group or
// Mount call runs on a router of its own, and so are the functions that hand it
// their own router. A function that is also used as a value anywhere else (an
// argument of an ordinary call, a field, a slice, a map, a variable, a return),
// called through an interface, or handed a router read from a field or an element
// may run on any router, and its parameter is not the one its own registrations
// are placed under (issue #1133).
func (t *LazyTree) reachKnown(edge *metadata.CallGraphEdge) bool {
	c := edge.Capture
	if c.FromFunc == "" || t.scopesCallback == nil {
		return false
	}
	param := metadata.FuncParamKey(c.FromFunc, edge.CalleeVarName)
	if known, asked := t.reachMemo[param]; asked {
		return known
	}
	known := t.reachFor([]string{c.FromFunc, param})
	if t.reachMemo == nil {
		t.reachMemo = map[string]bool{}
	}
	t.reachMemo[param] = known
	return known
}

// reachFor answers reachKnown for the function with these FuncValueUses keys.
func (t *LazyTree) reachFor(keys []string) bool {
	// The answer does not depend on the order the sets are read in.
	need := map[string]bool{}
	seen := map[string]bool{}
	for len(keys) > 0 {
		t.meta.Guard().Check()
		fn := keys[0]
		keys = keys[1:]
		if seen[fn] {
			continue
		}
		seen[fn] = true
		for at := range t.meta.FuncValueUses[fn] {
			if at == "" {
				return false
			}
			need[at] = true
		}
		for caller := range t.meta.FuncCallers[fn] {
			keys = append(keys, caller)
		}
	}
	if len(need) == 0 {
		return true
	}
	for i := range t.meta.CallGraph {
		t.meta.Guard().Check()
		edge := &t.meta.CallGraph[i]
		at := metadata.FuncUseSite(getString(t.meta, edge.Position), getString(t.meta, edge.Callee.Name))
		if need[at] && t.scopesCallback(edge) {
			delete(need, at)
		}
	}
	return len(need) == 0
}

// registersOrLeads reports whether a call is a registration, leads to one, or has
// a call chained on it that does (`g.Use(auth).GET("/x", h)`).
func (t *LazyTree) registersOrLeads(edge *metadata.CallGraphEdge, depth int) bool {
	if t.routeMatch == nil || t.routeMatch(edge) || t.leadsToRoute(edge.Callee.BaseID()) {
		return true
	}
	if depth > 8 {
		return false
	}
	return slices.ContainsFunc(t.chainChildren[strings.TrimPrefix(edge.Callee.ID(), "*")], func(c *metadata.CallGraphEdge) bool {
		return t.registersOrLeads(c, depth+1)
	})
}

// handingCalls are the call-graph edges at the positions the captured calls'
// literals are handed to, by position. None when nothing scopes a literal: the
// route matcher is what says a call may.
func (t *LazyTree) handingCalls(captured []*metadata.CallGraphEdge) map[int][]*metadata.CallGraphEdge {
	if t.routeMatch == nil {
		return nil
	}
	need := map[int]bool{}
	for _, edge := range captured {
		for _, pos := range edge.Capture.HandedTo {
			need[pos] = true
		}
	}
	if len(need) == 0 {
		return nil
	}
	handing := map[int][]*metadata.CallGraphEdge{}
	for i := range t.meta.CallGraph {
		t.meta.Guard().Check()
		if edge := &t.meta.CallGraph[i]; need[edge.Position] {
			handing[edge.Position] = append(handing[edge.Position], edge)
		}
	}
	return handing
}

// markGroupUnknown leaves the registration at edge out of the document.
func (t *LazyTree) markGroupUnknown(edge *metadata.CallGraphEdge) {
	if t.groupUnknown == nil {
		t.groupUnknown = map[string]bool{}
	}
	t.groupUnknown[edge.Callee.ID()] = true
}

// groupUnknownAt reports whether the registration at edge, or the call it is
// chained on, is one whose group is not known (see joinCaptured). The marks are
// by call site: a ChainParent points at the edge as it was before it was stored
// in the call graph. The extractor finds this method by its name.
func (t *LazyTree) groupUnknownAt(edge *metadata.CallGraphEdge) bool {
	if len(t.groupUnknown) == 0 {
		return false
	}
	for ; edge != nil; edge = edge.ChainParent {
		if t.groupUnknown[edge.Callee.ID()] {
			return true
		}
	}
	return false
}

// routerUnknown reports whether the registration at n was reached through a
// function variable (issue #999) and is made on a parameter, another local or a
// field whose router was not found: it is read from a field, or given through a
// function value or an interface. A registration whose router is known hangs
// beneath that router and not in the body of its function. Left in the body it
// has no known prefix, so its path is reported as perhaps incomplete.
//
// Where the router is a new one that a function makes and hands on, all the
// places it goes to are known, and they decide alone: see misplaced.
func (n *LazyNode) routerUnknown(applied *appliedMount) bool {
	if misplaced, known := n.misplaced(applied); known {
		return misplaced
	}
	reg := n
	for ; n != nil && n.viaVar; n = n.parent {
		if !n.isArgument && onLocal(n.edge) && n.inUnboundBody(n == reg) && !n.scopedByNesting() {
			return true
		}
	}
	return false
}

// misplaced reports whether the router of the registration at n is mounted under
// a prefix by a call that n is not listed beneath: `s := &S{r: m}` and then
// `o.Mount("/v", s.r)`. The path then lacks that prefix. A router that is mounted
// nowhere, or only by calls n is beneath, is where the document says. known is
// false when the router was not made by the program for this one variable, or
// not all the places it goes to are found (metadata.ValueUseAt).
func (n *LazyNode) misplaced(applied *appliedMount) (misplaced, known bool) {
	if n.tree.mountPrefix == nil {
		return false, false
	}
	arg, from := n.givenRouter()
	if arg == nil {
		return false, false
	}
	if arg.GetKind() == metadata.KindSelector {
		// Only the function it is read in is looked at, so nothing there says
		// that a field's router is mounted nowhere.
		mounts := n.tree.mountsOfField(arg, from)
		misplaced = len(mounts) > 0 && !n.beneath(mounts) && !applied.among(mounts, n.tree)
		return misplaced, misplaced
	}
	use, ok := n.tree.meta.ValueUseAt(arg.GetPosition())
	if !ok {
		return false, false
	}
	if use.Lost {
		return n.viaVar, n.viaVar
	}
	// A group the registration itself is chained on (`r.Group("/v1").GET(…)`)
	// has to be above it too.
	for on := n.edge.ChainParent; on != nil; on = on.ChainParent {
		if n.tree.mountPrefix(on) && !n.beneath(map[string]bool{n.tree.useSite(on): true}) {
			return false, false
		}
	}
	if mounts := n.tree.mountsAmong(use.Calls); len(mounts) > 0 {
		return !n.beneath(mounts) && !applied.among(mounts, n.tree), true
	}
	// The router another struct holds may be the one mounted there.
	mounts := n.tree.mountsAmong(use.Shared)
	return false, len(mounts) == 0 || n.beneath(mounts)
}

// appliedMount is a mount whose prefix the walk has added to the path, inside
// the one it was reached through. A mount can add its prefix to routes it does
// not hang above (MountInfo.RouterArg), which beneath cannot see.
type appliedMount struct {
	edge  *metadata.CallGraphEdge
	outer *appliedMount
}

// among reports whether one of the calls, named by useSite, was applied.
func (m *appliedMount) among(sites map[string]bool, t *LazyTree) bool {
	for ; m != nil; m = m.outer {
		if m.edge != nil && sites[t.useSite(m.edge)] {
			return true
		}
	}
	return false
}

// beneath reports whether n hangs under one of the calls, named by useSite.
func (n *LazyNode) beneath(sites map[string]bool) bool {
	for p := n.parent; p != nil; p = p.parent {
		if p.edge != nil && sites[n.tree.useSite(p.edge)] {
			return true
		}
	}
	return false
}

// givenRouter is the argument the router of the registration at n was handed on
// from, through the parameters of the functions called on the way, and the
// function that argument is written in: a variable, or the field of one. Nil
// when it is anything else.
func (n *LazyNode) givenRouter() (arg *metadata.CallArgument, from string) {
	made := n.edge
	for made != nil && made.ChainParent != nil && !made.OwnParamReceiver {
		made = made.ChainParent
	}
	if made == nil || made.Receiver == nil || !made.OwnParamReceiver {
		return nil, ""
	}
	in, param := made.Caller.BaseID(), made.Receiver.GetName()
	for p := n.parent; p != nil; p = p.parent {
		if p.isArgument || p.edge == nil || p.edge.Callee.BaseID() != in {
			continue
		}
		given, ok := p.edge.ParamArgMap[param]
		if !ok || given.GetKind() != metadata.KindIdent && !isFieldOfVar(&given) {
			return nil, ""
		}
		i := slices.IndexFunc(p.edge.Args, func(a *metadata.CallArgument) bool {
			return a != nil && a.GetKind() == given.GetKind() && a.GetPosition() == given.GetPosition()
		})
		if i < 0 {
			return nil, ""
		}
		if given.GetKind() != metadata.KindIdent || !p.edge.OwnParamArg(i) {
			return p.edge.Args[i], p.edge.Caller.BaseID()
		}
		in, param = p.edge.Caller.BaseID(), given.GetName()
	}
	return nil, ""
}

// isFieldOfVar reports whether arg is `v.f` for a plain name v.
func isFieldOfVar(arg *metadata.CallArgument) bool {
	return arg.GetKind() == metadata.KindSelector && arg.Sel != nil && arg.X != nil && arg.X.GetKind() == metadata.KindIdent
}

// mountsOfField returns the calls in function from, by useSite, that mount the
// router field names (`o.Mount("/v", s.r)`), whatever wraps it in the argument.
func (t *LazyTree) mountsOfField(field *metadata.CallArgument, from string) map[string]bool {
	if known, ok := t.fieldMounts[field]; ok {
		return known
	}
	mounts := map[string]bool{}
	calls := t.meta.Callers[from]
	if len(calls) > 0 {
		// Two values, or two variables of the name, may be two routers.
		if writes, _ := frameAssignments(calls[0].Caller); len(writes[field.X.GetName()]) > 1 {
			calls = nil
		}
	}
	for _, call := range calls {
		if t.mountPrefix(call) && slices.ContainsFunc(call.Args, func(a *metadata.CallArgument) bool { return holdsField(a, field, 0) }) {
			mounts[t.useSite(call)] = true
		}
	}
	if t.fieldMounts == nil {
		t.fieldMounts = map[*metadata.CallArgument]map[string]bool{}
	}
	t.fieldMounts[field] = mounts
	return mounts
}

// holdsField reports whether arg is field or a call given it.
func holdsField(arg, field *metadata.CallArgument, depth int) bool {
	if arg == nil || depth > maxHelperHops {
		return false
	}
	if isFieldOfVar(arg) {
		return arg.Sel.GetName() == field.Sel.GetName() && arg.X.GetName() == field.X.GetName()
	}
	return arg.GetKind() == metadata.KindCall && slices.ContainsFunc(arg.Args, func(a *metadata.CallArgument) bool { return holdsField(a, field, depth+1) })
}

// useSite is the name metadata.ValueUse gives the call.
func (t *LazyTree) useSite(edge *metadata.CallGraphEdge) string {
	return metadata.FuncUseSite(getString(t.meta, edge.Position), getString(t.meta, edge.Callee.Name))
}

// mountsAmong returns the calls that mount or group under a prefix.
func (t *LazyTree) mountsAmong(sites []string) map[string]bool {
	if len(sites) == 0 {
		return nil
	}
	if t.mountSites == nil {
		t.mountSites = map[string]bool{}
		for i := range t.meta.CallGraph {
			t.meta.Guard().Check()
			if edge := &t.meta.CallGraph[i]; t.mountPrefix(edge) {
				t.mountSites[t.useSite(edge)] = true
			}
		}
	}
	mounts := map[string]bool{}
	for _, site := range sites {
		if t.mountSites[site] {
			mounts[site] = true
		}
	}
	return mounts
}

// scopedByNesting reports whether the router the call at n is made on is a
// struct of the program itself, given in a way that adds no prefix. Such a
// router scopes by nesting (`m.Group("/x", func() { … })` on the same m), and
// the prefix is that of the callbacks around the call, which the tree has. Read
// from a field, a router may be any other one: that is only known when its
// holder is built where the method is called, `m.Combo("/x").Get(h)`.
func (n *LazyNode) scopedByNesting() bool {
	edge := n.edge
	for edge.ChainParent != nil && !edge.OnLocal {
		edge = edge.ChainParent
	}
	if !n.tree.declaresStruct(edge.Callee) {
		return false
	}
	call := n.callOf(edge.Caller.BaseID())
	if edge.Receiver == nil || edge.Receiver.GetKind() != metadata.KindIdent {
		return call != nil && call.ChainParent != nil
	}
	if call == nil {
		return true
	}
	arg, ok := call.ParamArgMap[edge.Receiver.GetName()]
	return !ok || arg.GetKind() == metadata.KindIdent
}

// callOf is the nearest call above n of the function fn.
func (n *LazyNode) callOf(fn string) *metadata.CallGraphEdge {
	for p := n.parent; p != nil && p.viaVar; p = p.parent {
		if !p.isArgument && p.edge != nil && p.edge.Callee.BaseID() == fn {
			return p.edge
		}
	}
	return nil
}

// declaresStruct reports whether the method c belongs to a struct declared in
// the analysed packages.
func (t *LazyTree) declaresStruct(c metadata.Call) bool {
	pkg := t.meta.Packages[getString(t.meta, c.Pkg)]
	if pkg == nil {
		return false
	}
	name := strings.TrimPrefix(getString(t.meta, c.RecvType), "*")
	for _, file := range pkg.Files {
		if typ := file.Types[name]; typ != nil {
			return getString(t.meta, typ.Kind) == "struct"
		}
	}
	return false
}

// onLocal reports whether the call, or the one its chain starts with, is made on
// a local variable that is not a captured one (metadata.CallGraphEdge.OnLocal).
func onLocal(edge *metadata.CallGraphEdge) bool {
	for ; edge != nil; edge = edge.ChainParent {
		if edge.OnLocal {
			return edge.Capture == nil
		}
	}
	return false
}

// inUnboundBody reports whether n is listed among the calls of its function's
// body, and the function is not a callback that a Route or Group call hands a
// router of its own (`r.Route("/x", func(q chi.Router) { q.Get(…) })`).
func (n *LazyNode) inUnboundBody(first bool) bool {
	p := n.parent
	if p == nil {
		return true
	}
	if p.isArgument && p.edge != nil && n.tree.scopesCallback != nil && n.tree.scopesCallback(p.edge) {
		return false
	}
	if n.handedByCallback() {
		return false
	}
	// The registration's own frame of a router argument that stays under the call
	// it is handed to found no producer for it: it is replaced, copied from another router or read
	// from somewhere, and which router it is cannot be said.
	if p.isArgument && p.arg != nil && p.arg.GetKind() == metadata.KindIdent && p.parent != nil && p.parent.edge == p.edge && first {
		return true
	}
	if metadata.StripToBase(p.GetKey()) == n.edge.Caller.BaseID() {
		return true
	}
	// Called through an interface, whose method stands above the body.
	return p.edge != nil && p.edge.Callee.Name == n.edge.Caller.Name && getString(n.tree.meta, n.edge.Caller.RecvType) != ""
}

// handedByCallback reports whether the router the registration at n is made on
// is the one a Route or Group call hands the callback around it, passed on
// through function variables or declared functions that each take it as a
// parameter: `r.Route("/p", func(s chi.Router) { reg(s) })`. The prefix is then
// that of the callback, which the tree has.
//
// It is certain only when every hop hands on a parameter of the function it is
// written in, by its go/types object and never written (OwnParamArgs), the
// function that call invokes is the one the next hop's parameter belongs to,
// and the last one is the literal the Route or Group call receives. A router
// read from a field, a package variable, a local, a call, or a parameter of a
// function around the callback is not followed: where it comes from is not known.
func (n *LazyNode) handedByCallback() bool {
	if n.tree.scopesCallback == nil {
		return false
	}
	// The hop below: a call written in the function the router is a parameter of
	// (the registration itself at first), and the parameter it hands on.
	below, param := n.edge, ""
	if recv := n.edge.Receiver; recv != nil && recv.GetKind() == metadata.KindIdent && n.edge.OwnParamReceiver {
		param = recv.GetName()
	} else {
		return false
	}
	for hops, cur := 0, n.parent; cur != nil && hops < 16; hops, cur = hops+1, cur.parent {
		if cur.edge == nil {
			return false
		}
		if cur.isArgument {
			if n.tree.scopesCallback(cur.edge) {
				// The callback literal is the function the hop below is written in.
				return cur.arg != nil && cur.arg.GetKind() == metadata.KindFuncLit &&
					metadata.StripToBase(cur.GetKey()) == below.Caller.BaseID()
			}
			if cur.edge == below {
				continue // the frame of the call already read
			}
			return false
		}
		// A call of the function the hop below is written in, handing it the router
		// as that parameter.
		given, ok := cur.edge.ParamArgMap[param]
		i := -1
		if ok && cur.edge.Callee.BaseID() == below.Caller.BaseID() {
			i = slices.IndexFunc(cur.edge.Args, func(a *metadata.CallArgument) bool {
				return a != nil && a.GetKind() == metadata.KindIdent && a.GetName() == given.GetName() && a.GetPosition() == given.GetPosition()
			})
		}
		if i < 0 || !cur.edge.OwnParamArg(i) {
			return false
		}
		below, param = cur.edge, given.GetName()
	}
	return false
}

// pathUnknown reports whether the registration at n was reached through a
// function variable and shows a parameter of its own function as a placeholder,
// because no single argument gives it: `for _, p := range paths { f(g, p) }`.
func (n *LazyNode) pathUnknown(path string) bool {
	if n.edge == nil || n.edge.Capture != nil ||
		!slices.ContainsFunc(n.edge.Args, func(a *metadata.CallArgument) bool { return readsPathParam(a, path) }) {
		return false
	}
	// Placed beneath the group it is given, the registration no longer hangs
	// beneath the call: then the calls of its function tell.
	calls := n.tree.meta.Callees[n.edge.Caller.BaseID()]
	return n.viaVar || len(calls) > 0 && !slices.ContainsFunc(calls, func(c *metadata.CallGraphEdge) bool { return !c.ThroughVariable })
}

// dropPathlessCopies removes a copy of a registration that cannot know its path.
// The group made in the call `f(r.Group("/p"), "/a")` is also listed beneath r,
// and there no call of f says what its path parameter is: that copy reads
// `/p/{p}`. It goes only when the copy beneath the call of f has the path, for
// the same registration and prefix.
func dropPathlessCopies(routes []*RouteInfo) []*RouteInfo {
	type key struct{ site, mount string }
	known := map[key]bool{}
	pathless := make([]bool, len(routes))
	for i, r := range routes {
		n, ok := r.Node.(*LazyNode)
		if !ok || n.edge == nil {
			continue
		}
		pathless[i] = slices.ContainsFunc(n.edge.Args, func(a *metadata.CallArgument) bool {
			return readsPathParam(a, r.Path)
		})
		if !pathless[i] && n.beneathCallOf(&n.edge.Caller) {
			known[key{registrationSite(r), r.MountPath}] = true
		}
	}
	if len(known) == 0 {
		return routes
	}
	out := make([]*RouteInfo, 0, len(routes))
	for i, r := range routes {
		if pathless[i] && known[key{registrationSite(r), r.MountPath}] && !r.Node.(*LazyNode).beneathCallOf(&r.Node.GetEdge().Caller) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// readsPathParam reports whether arg, or an operand of it (`"/z"+p`), is a
// parameter that path shows as a placeholder.
func readsPathParam(arg *metadata.CallArgument, path string) bool {
	if arg == nil {
		return false
	}
	if arg.GetKind() == metadata.KindBinary {
		return readsPathParam(arg.X, path) || readsPathParam(arg.Fun, path)
	}
	return arg.Param && strings.Contains(path, "{"+arg.GetName()+"}")
}

// beneathCallOf reports whether a call of fn is among n's ancestors.
func (n *LazyNode) beneathCallOf(fn *metadata.Call) bool {
	for p := n.parent; p != nil; p = p.parent {
		if !p.isArgument && p.edge != nil && p.edge.Callee.BaseID() == fn.BaseID() {
			return true
		}
	}
	return false
}

var _ interface {
	groupUnknownAt(*metadata.CallGraphEdge) bool
} = (*LazyTree)(nil)

// hasAncestorEdge reports whether a node above n is the call edge.
func (n *LazyNode) hasAncestorEdge(edge *metadata.CallGraphEdge) bool {
	for cur := n.parent; cur != nil; cur = cur.parent {
		if cur.edge == edge && !cur.isArgument {
			return true
		}
	}
	return false
}

// copiedProducerID is the producer of the router a helper's argument stands for
// where the variable holds a plain copy of it, and "" where it does not. Such
// an argument hangs where the helper is called, not under that router's node,
// so what the router carries (its middleware) does not reach it by containment
// (#1199).
func (n *LazyNode) copiedProducerID() string {
	if !n.isArgument || n.arg == nil || n.edge == nil || n.tree.copyWrites == nil {
		return ""
	}
	rels := n.tree.argWrites[argSite{n.edge, n.arg.GetName()}]
	// Another write that already places the argument beneath it is the one it
	// stands for: the copy's router does not carry over, whatever the order.
	if slices.ContainsFunc(rels, func(rel *metadata.AssignmentLink) bool {
		return !n.tree.copyWrites[rel] && n.hasAncestorEdge(rel.Edge)
	}) {
		return ""
	}
	for _, rel := range rels {
		if n.tree.copyWrites[rel] && !n.tree.addsPrefix(rel) && !n.hasAncestorEdge(rel.Edge) {
			return producerKeyOf(rel)
		}
	}
	var found string
	for _, id := range n.argProducerIDs() {
		e := n.tree.groupWriteAt[id]
		if e == nil {
			continue
		}
		if n.hasAncestorEdge(e) {
			return "" // already placed by the node it hangs under
		}
		if found == "" && n.tree.copyEdges[e] && !n.tree.edgeAddsPrefix(e) {
			found = id
		}
	}
	return found
}
