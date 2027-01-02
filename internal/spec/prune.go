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

// Barren-subtree pruning (issue #318).
//
// The lazy tree materializes one node per PATH, so a callee reached along many
// paths is rebuilt once per path: measured on a 163-route service, 12,882
// distinct callee keys unfold into 7,147,505 nodes. Of those, 6,930,424 (97.6%)
// sit in subtrees that match no pattern at all — the walk builds 7.1M nodes to
// consult 104K.
//
// Those subtrees can be skipped outright, and soundly rather than heuristically,
// because of a property the extractor already documents and relies on for its
// per-edge matcher memos: every matcher family's MatchNode is a pure function of
// the CALL EDGE, and only extraction depends on a node's ancestry. So "does this
// subtree contain anything a matcher would accept" is a property of content
// identity, not of path — which is exactly what a per-path unfolding cannot
// exploit on its own.
//
// The answer is therefore computed once over the PLAN graph (content identities,
// of which there are thousands) instead of over the unfolded tree (millions).
// A node that can reach a match is still built, so provenance resolution walking
// UP from a matching node is unaffected: nothing it can reach is ever pruned.

// specIdentity returns the plan-memo key the node built from this spec would
// have. It must agree with planFor's key exactly, or the reachability answer
// would be recorded against an identity the expansion never asks about.
func specIdentity(spec childSpec) planKey {
	if spec.arg != nil {
		return planKey{key: spec.keyID, edge: spec.argEdge, arg: spec.arg, isArg: true}
	}
	return planKey{key: spec.keyID, edge: spec.edge, isArg: false}
}

// specEdge is the edge the node built from this spec would carry — the argument's
// own edge for an argument child, the callee edge otherwise, mirroring the
// assignments GetChildren makes.
func specEdge(spec childSpec) *metadata.CallGraphEdge {
	if spec.arg != nil {
		return spec.argEdge
	}
	return spec.edge
}

// specNode builds the throwaway node an identity's plan is computed from. It has
// no parent, which is safe by buildPlan's own contract: "Nothing here may depend
// on the node's parent — per-path concerns live in GetChildren."
func (t *LazyTree) specNode(spec childSpec) *LazyNode {
	n := &LazyNode{tree: t, key: spec.keyID}
	if spec.arg != nil {
		n.edge, n.arg, n.argType, n.isArgument = spec.argEdge, spec.arg, spec.argType, true
		return n
	}
	n.edge = spec.edge
	return n
}

// canReachMatch reports whether the subtree of the node this spec would create
// can contain any node a matcher accepts. False means the subtree is provably
// empty of anything the spec generation reads, so it need not be built.
//
// Answers true when pruning is not in force, so the guard is inert unless a
// predicate has been supplied.
func (t *LazyTree) canReachMatch(spec childSpec) bool {
	if t.edgeMatches == nil {
		return true
	}
	if !t.reachBuilt {
		t.buildReachIndex()
	}
	return t.reach[specIdentity(spec)]
}

// canReachCut reports whether the subtree of the node this spec would create
// holds a call that lost an argument the document needed. Such a subtree is
// built even when nothing else in it matches, so that the call is reported if,
// and only if, the walk gets to it (issue #1212).
func (t *LazyTree) canReachCut(spec childSpec) bool {
	return len(t.reachCut) > 0 && t.reachCut[specIdentity(spec)]
}

// buildReachIndex computes, for every content identity reachable from the roots,
// whether its subtree can reach a matcher-accepted edge.
//
// Two passes, both linear:
//
//  1. Enumerate the identities and record REVERSE edges (child -> parents),
//     seeding the identities whose own edge matches.
//  2. Propagate backwards from the seeds. Reachability is a least fixpoint over
//     an OR, and running it backwards from the matches reaches exactly the
//     identities with a path to one — with no special handling for cycles, which
//     a forward DFS with memoization would get wrong (a node whose only route to
//     a match runs through a back edge would cache a premature false).
func (t *LazyTree) buildReachIndex() {
	if t.reachBuilt || t.edgeMatches == nil {
		return
	}
	t.reachBuilt = true
	t.buildRelations()

	// Roots are identities too: one that cannot reach a match is not worth
	// expanding either.
	specOf := map[planKey]childSpec{}
	roots := make([]planKey, 0, len(t.roots))
	for _, r := range t.roots {
		// buildRelations creates every root as a bare-key node, so a root is
		// never an argument and the identity is the key alone.
		root, ok := r.(*LazyNode)
		if !ok {
			continue
		}
		spec := childSpec{key: t.keyString(root.key), keyID: root.key, edge: root.edge, arg: root.arg, argType: root.argType}
		id := specIdentity(spec)
		specOf[id] = spec
		roots = append(roots, id)
	}

	childrenOf := func(id planKey) []planKey {
		t.meta.Guard().Check()
		// Every id computeReach can ask about was registered here or as a root
		// before it was handed back, so the lookup always finds its spec.
		spec := specOf[id]
		// planFor memoizes, so the plans built here are the same objects the
		// expansion will use — this warms the memo rather than duplicating it.
		plan := t.planFor(t.specNode(spec))
		var bound []returnBinding
		if spec.arg == nil && int(spec.keyID) < len(t.returnBound) {
			bound = t.returnBound[spec.keyID]
		}
		n := len(plan)
		for _, b := range bound {
			n += len(b.specs)
		}
		if spec.arg != nil {
			n += len(t.forwardSpecs[spec.arg]) + len(t.inlineSpecs[spec.arg])
		}
		out := make([]planKey, 0, n)
		add := func(child childSpec) {
			childID := specIdentity(child)
			if _, seen := specOf[childID]; !seen {
				specOf[childID] = child
			}
			out = append(out, childID)
			// A forwarded parameter is substituted per path when the child is
			// materialised (LazyNode.boundSpec), which produces an identity no
			// plan lists. Enumerate those too, or this index answers with the
			// zero value for every one of them and the prune skips the subtree
			// — which is how a handler passed through a wrapper lost its
			// responses (issue #466).
			for _, sub := range t.boundSpecVariants(child) {
				subID := specIdentity(sub)
				if _, seen := specOf[subID]; !seen {
					specOf[subID] = sub
				}
				out = append(out, subID)
			}
		}
		for _, child := range plan {
			add(child)
		}
		// Edges bound beneath a returned producer are per-path children
		// (LazyNode.returnBoundSpecs); every binding is enumerated, since the
		// identity is the same whichever invocation's copy it is. Read in
		// place: the plan is the memoised one and is never appended to.
		for _, b := range bound {
			for _, child := range b.specs {
				add(child)
			}
		}
		// Likewise what a forwarded binding hangs beneath an argument frame
		// (LazyNode.forwardedSpecs), whichever copy is the frame.
		if spec.arg != nil {
			for _, child := range t.forwardSpecs[spec.arg] {
				add(child)
			}
			for _, child := range t.inlineSpecs[spec.arg] {
				add(child)
			}
			// And the producer copies a mounted argument materialises
			// (LazyNode.producerCopies), whichever invocation's they are.
			for _, child := range t.producerCopySpecs(t.specNode(spec)) {
				add(child)
			}
		}
		return out
	}
	matches := func(id planKey) bool {
		spec, ok := specOf[id]
		return ok && t.edgeMatches(specEdge(spec))
	}

	index := newReachIndex(childrenOf, matches)
	index.add(roots)
	t.reach = index.reach

	// The arguments MaxArgsPerFunction left out are nobody's children, so they
	// are not in the answer above, and a caller must not count as reaching a
	// match through one. Judging them can plan further calls that are cut.
	//
	// Such a call is not expanded when it is only below a cut argument, so what
	// it loses counts for the call around it: cutAround holds, for each cut call,
	// the ones it was met below (issue #1262).
	cutAround := map[*metadata.CallGraphEdge][]*metadata.CallGraphEdge{}
	var cuts *reachIndex
	next := 0
	judge := func(added []planKey) {
		var mattering []*metadata.CallGraphEdge
		for ; next < len(t.cutArgEdges); next++ {
			edge := t.cutArgEdges[next]
			var starts []planKey
			// A parameter is judged with the values it can have too, like an
			// argument that is read: a handler passed through a helper is one.
			var specs []childSpec
			for _, cut := range t.cutArgs[edge] {
				specs = append(append(specs, cut), t.boundSpecVariants(cut)...)
			}
			for _, spec := range specs {
				id := specIdentity(spec)
				if _, seen := specOf[id]; !seen {
					specOf[id] = spec
				}
				// A plain argument carries the edge of the call it is passed to, so
				// it "matches" whenever that call does, a literal included. What
				// counts is what hangs below it.
				if spec.argEdge == edge {
					for _, below := range childrenOf(id) {
						// The routes a helper registers follow the router it is
						// passed, wherever in the call that is, so none is lost.
						if spec.argType == ArgTypeVariable && t.registers(specOf[below].edge) {
							continue
						}
						starts = append(starts, below)
					}
				} else {
					starts = append(starts, id)
				}
			}
			var owners []*metadata.CallGraphEdge
			reach := computeReach(starts, childrenOf, func(id planKey) bool {
				if owner := t.specNode(specOf[id]).argOwnerEdge(); owner != nil {
					owners = append(owners, owner)
				}
				return matches(id)
			})
			// Asked only now: a call is known to be cut once it has been planned.
			for _, owner := range owners {
				if _, cut := t.cutArgs[owner]; cut {
					cutAround[owner] = append(cutAround[owner], edge)
				}
			}
			if slices.ContainsFunc(starts, func(id planKey) bool { return reach[id] }) {
				mattering = append(mattering, edge)
			}
		}
		grew := false
		for len(mattering) > 0 {
			t.meta.Guard().Check()
			edge := mattering[len(mattering)-1]
			mattering = mattering[:len(mattering)-1]
			if t.argCutMatters[edge] {
				continue
			}
			if t.argCutMatters == nil {
				t.argCutMatters = map[*metadata.CallGraphEdge]bool{}
			}
			t.argCutMatters[edge], grew = true, true
			mattering = append(mattering, cutAround[edge]...)
		}
		switch {
		case grew:
			// Calls walked before can lead to one of the new ones.
			cuts = newReachIndex(childrenOf, func(id planKey) bool {
				return t.argCutMatters[t.specNode(specOf[id]).argOwnerEdge()]
			})
			cuts.add(roots)
			t.reachCut = cuts.reach
		case cuts != nil:
			cuts.add(added)
		}
	}
	judge(nil)

	t.reachAdd = func(spec childSpec) {
		id := specIdentity(spec)
		if _, seen := specOf[id]; !seen {
			specOf[id] = spec
		}
		roots = append(roots, id)
		index.add([]planKey{id})
		judge([]planKey{id})
	}
}

// computeReach returns the identities with a path to one that matches.
func computeReach(roots []planKey, childrenOf func(planKey) []planKey, matches func(planKey) bool) map[planKey]bool {
	index := newReachIndex(childrenOf, matches)
	index.add(roots)
	return index.reach
}

// reachIndex answers, for the identities below the ones it was given, which of
// them have a path to a match. It can be given more later: a call that no root
// leads to is read on its own (LazyTree.CallNode).
//
// Enumerate forwards recording REVERSE edges, then propagate backwards from the
// matches. Backwards is what makes cycles a non-issue: a forward DFS with
// memoization caches a premature false for a node whose only route to a match
// runs through a back edge that was still in progress (X -> Y -> X with X -> M
// wrongly answers false for Y), so it would need SCC condensation or repeated
// passes to be correct. Propagating from the matches needs neither.
type reachIndex struct {
	childrenOf func(planKey) []planKey
	matches    func(planKey) bool
	reach      map[planKey]bool
	seen       map[planKey]bool
	rev        map[planKey][]planKey
}

func newReachIndex(childrenOf func(planKey) []planKey, matches func(planKey) bool) *reachIndex {
	return &reachIndex{
		childrenOf: childrenOf, matches: matches,
		reach: map[planKey]bool{}, seen: map[planKey]bool{}, rev: map[planKey][]planKey{},
	}
}

func (r *reachIndex) add(roots []planKey) {
	var seeds, frontier []planKey
	mark := func(id planKey) {
		if !r.reach[id] {
			r.reach[id] = true
			seeds = append(seeds, id)
		}
	}
	visit := func(id planKey) {
		if r.seen[id] {
			return
		}
		r.seen[id] = true
		frontier = append(frontier, id)
		if r.matches(id) {
			mark(id)
		}
	}
	for _, id := range roots {
		visit(id)
	}
	for len(frontier) > 0 {
		id := frontier[len(frontier)-1]
		frontier = frontier[:len(frontier)-1]
		for _, child := range r.childrenOf(id) {
			r.rev[child] = append(r.rev[child], id)
			visit(child)
			// Known to reach from an earlier call, so no seed of this one
			// comes up to id.
			if r.reach[child] {
				mark(id)
			}
		}
	}
	for len(seeds) > 0 {
		id := seeds[len(seeds)-1]
		seeds = seeds[:len(seeds)-1]
		for _, parent := range r.rev[id] {
			mark(parent)
		}
	}
}

// edgeOnlyNode presents a bare call edge as a TrackerNodeInterface, so a
// matcher family can be evaluated for an edge before any node exists for it.
//
// Sound because of the property this whole mechanism rests on, stated at the
// extractor's per-edge matcher memos: every MatchNode implementation reads only
// GetEdge(). The remaining methods answer as an unparented, childless node, so a
// matcher that started consulting ancestry would see "no ancestry" and — since
// every such check is a further condition to satisfy — match no MORE than the
// real node would. The prune stays an over-approximation either way.
type edgeOnlyNode struct{ edge *metadata.CallGraphEdge }

func (n edgeOnlyNode) GetKey() string                      { return "" }
func (n edgeOnlyNode) GetParent() TrackerNodeInterface     { return nil }
func (n edgeOnlyNode) GetChildren() []TrackerNodeInterface { return nil }
func (n edgeOnlyNode) GetEdge() *metadata.CallGraphEdge    { return n.edge }
func (n edgeOnlyNode) GetArgument() *metadata.CallArgument { return nil }
func (n edgeOnlyNode) GetTypeParamMap() map[string]string  { return nil }

// edgeMatchesAnyFamily reports whether any configured matcher accepts the edge.
// It is the base case of the barren-subtree prune: an edge no family accepts
// contributes nothing to the spec, and a subtree of only such edges contributes
// nothing at all.
//
// EVERY family that the extraction walk consults has to be represented here. A
// family left out would make the prune drop subtrees that family would have
// matched — routes going quietly missing, which is the failure mode this guards.
func (e *Extractor) edgeMatchesAnyFamily(edge *metadata.CallGraphEdge) bool {
	if edge == nil {
		return false
	}
	node := edgeOnlyNode{edge: edge}
	for _, m := range e.routeMatchers {
		if m.MatchNode(node) {
			return true
		}
	}
	for _, m := range e.mountMatchers {
		if m.MatchNode(node) {
			return true
		}
	}
	for _, m := range e.securityMatchers {
		if m.MatchNode(node) {
			return true
		}
	}
	for _, m := range e.requestMatchers {
		if m.MatchNode(node) {
			return true
		}
	}
	for _, m := range e.responseMatchers {
		if m.MatchNode(node) {
			return true
		}
	}
	for _, m := range e.paramMatchers {
		if m.MatchNode(node) {
			return true
		}
	}
	// The upgrade patterns are read off the same walk (issue #371).
	if e.upgradeKind(node) != "" {
		return true
	}
	return len(e.tree.GetMetadata().RequestIndexReads(edge.Callee.BaseID())) > 0
}

// enableBarrenPruning hands the tree the matcher-derived predicate, memoized per
// edge because the reachability build asks once per identity and edges repeat
// across them. A tree that does not support pruning ignores this.
func (e *Extractor) enableBarrenPruning() {
	lazy, ok := e.tree.(*LazyTree)
	if !ok {
		return
	}
	memo := map[*metadata.CallGraphEdge]bool{}
	lazy.SetEdgeMatcher(func(edge *metadata.CallGraphEdge) bool {
		if v, ok := memo[edge]; ok {
			return v
		}
		v := e.edgeMatchesAnyFamily(edge)
		memo[edge] = v
		return v
	})
	lazy.SetMountPrefix(e.addsMountPrefix)
	lazy.SetScopesCallback(e.scopesCallback)
	lazy.wiresNothing = e.wiresNothing(lazy.GetMetadata())
	lazy.samePass = e.readsTheSameEveryPass(lazy.GetMetadata())
	lazy.dispatchesOnMethod = dispatchesOnMethod
}

// addsMountPrefix reports whether the call is a mount or group whose path is not
// empty. A path only a caller knows reads as a placeholder here, and counts.
func (e *Extractor) addsMountPrefix(edge *metadata.CallGraphEdge) bool {
	mount, ok := e.executeMountPattern(edgeOnlyNode{edge: edge})
	return ok && len(mountSegments(mount.Path)) > 0
}

// scopesCallback reports whether the call runs the function it is handed on a
// router it makes: a mount, or any other call on the framework's own router type,
// as the mount patterns name it. The second is what covers chi's `r.Group(fn)`,
// which mounts nothing. A project's own helper is neither, whatever its name.
func (e *Extractor) scopesCallback(edge *metadata.CallGraphEdge) bool {
	if _, ok := e.executeMountPattern(edgeOnlyNode{edge: edge}); ok {
		return true
	}
	return slices.ContainsFunc(e.cfg.Framework.MountPatterns, func(p MountPattern) bool {
		return (p.RecvType != "" || p.RecvTypeRegex != "") &&
			matchesRecvType(e.contextProvider, &edge.Callee, p.RecvType, p.RecvTypeRegex)
	})
}
