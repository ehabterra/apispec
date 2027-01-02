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
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// receiverClaim is a set of calls made on a variable, owned by the assignment
// that gave the variable its value: the calls hang under that assignment's
// producing call, where its prefix and scope reach them by containment.
type receiverClaim struct {
	rel   *metadata.AssignmentLink
	edges []*metadata.CallGraphEdge
	// local keys the variable's calls in its function (recvEdgeKey); empty for a
	// package variable's claim.
	local string
}

// packageVarClaims claims the calls made on a package-level variable for the
// one call that ever assigned it, wherever those calls are made (issue #582).
//
// The same-scope claim in buildRelations keys a variable by its function, which
// is right for a local and wrong for a package variable: `API =
// engine.Group("/api")` in Setup and `server.API.GET(…)` in another package's
// Register are one variable read from two scopes, and nothing else links them.
// The read is identified by the metadata's ReceiverVar, never by name, so a
// local shadowing the variable keeps its own binding and two packages' `API`
// stay apart.
//
// Edges the same-scope claim already placed (claimedBy) are left where they
// are. A call that reads its invocation (see readsFrame) is returned apart, in
// framed, to hang beneath the producer inside a frame per call site of its
// function (invocationFramer) — unless its value outlives the statement
// (resultEscapes), which keeps it where it is. It also builds pkgVarProducer,
// which an argument naming the variable reads.
func (t *LazyTree) packageVarClaims(rels []*metadata.AssignmentLink, claimedBy map[*metadata.CallGraphEdge]*metadata.AssignmentLink) (claims []receiverClaim, framed []framedClaim, framer *invocationFramer) {
	meta := t.meta
	readers := map[metadata.PackageVar][]*metadata.CallGraphEdge{}
	read := map[metadata.PackageVar]bool{}
	var order []metadata.PackageVar // first-read order, so claims are deterministic
	ordered := map[metadata.PackageVar]bool{}
	framer = &invocationFramer{t: t, frameNames: map[string]map[string]bool{}, framable: map[framableKey]bool{}}
	var assigned map[*metadata.CallGraphEdge]bool
	// Frame-reading reads per variable, grouped by the function making them in
	// first-read order: one claim per function, whose frames they share.
	framedBy := map[metadata.PackageVar]map[string]int{}
	framedReads := map[metadata.PackageVar][]framedClaim{}
	for i := range meta.CallGraph {
		meta.Guard().Check()
		edge := &meta.CallGraph[i]
		for _, pv := range edge.ArgVars {
			if pv != nil {
				read[*pv] = true
			}
		}
		if edge.ReceiverVar == nil {
			continue
		}
		read[*edge.ReceiverVar] = true
		if _, placed := claimedBy[edge]; placed {
			continue
		}
		pv := *edge.ReceiverVar
		if t.readsFrame(edge, framer.frameNames) {
			if assigned == nil {
				assigned = make(map[*metadata.CallGraphEdge]bool, len(rels))
				for _, rel := range rels {
					assigned[rel.Edge] = true
				}
			}
			if t.resultEscapes(edge, assigned) {
				continue
			}
			fn := edge.Caller.BaseID()
			if framedBy[pv] == nil {
				framedBy[pv] = map[string]int{}
			}
			idx, seen := framedBy[pv][fn]
			if !seen {
				idx = len(framedReads[pv])
				framedBy[pv][fn] = idx
				framedReads[pv] = append(framedReads[pv], framedClaim{fn: fn})
			}
			framedReads[pv][idx].edges = append(framedReads[pv][idx].edges, edge)
		} else {
			readers[pv] = append(readers[pv], edge)
		}
		if !ordered[pv] {
			ordered[pv] = true
			order = append(order, pv)
		}
	}
	t.pkgVarProducer = t.packageVarProducers(rels, read)

	for _, pv := range order {
		rel, ok := t.pkgVarProducer[pv]
		if !ok {
			continue
		}
		if len(readers[pv]) > 0 {
			claims = append(claims, receiverClaim{rel: rel, edges: readers[pv]})
		}
		for _, c := range framedReads[pv] {
			c.rel = rel
			framed = append(framed, c)
		}
	}
	return claims, framed, framer
}

// framedClaim is a package variable's frame-reading reads made in one
// function, fn, claimed for the assignment rel (see invocationFramer).
type framedClaim struct {
	rel   *metadata.AssignmentLink
	fn    string
	edges []*metadata.CallGraphEdge
}

// packageVarProducers resolves each read package-level variable to the
// assignment that gave it its value, when exactly one did.
//
// Only a variable with exactly one assignment site in the program has one. Two
// sites — two groups stored in one variable by two setup functions, or by one
// function twice — leave its value to control flow the tree does not model, and
// picking one would put every route under a prefix that may be the other's
// (golden rule #7). An initializer in the declaration counts as a site: it is a
// value too, even though it has no call-graph edge to claim under (#581).
func (t *LazyTree) packageVarProducers(rels []*metadata.AssignmentLink, read map[metadata.PackageVar]bool) map[metadata.PackageVar]*metadata.AssignmentLink {
	if len(read) == 0 {
		return nil
	}
	meta := t.meta

	// Every site that writes a read variable, from every function and method
	// body. Only set sizes are read back, so the map order of the walk cannot
	// reach the output.
	sites := map[metadata.PackageVar]map[int]bool{}
	note := func(assigns map[string][]metadata.Assignment) {
		for _, list := range assigns {
			for i := range list {
				pv := list[i].Target
				if pv == nil || !read[*pv] {
					continue
				}
				if sites[*pv] == nil {
					sites[*pv] = map[int]bool{}
				}
				sites[*pv][list[i].Position] = true
			}
		}
	}
	for _, pkg := range meta.Packages {
		for _, file := range pkg.Files {
			for _, fn := range file.Functions {
				note(fn.AssignmentMap)
			}
			for _, typ := range file.Types {
				for i := range typ.Methods {
					note(typ.Methods[i].AssignmentMap)
				}
			}
		}
	}

	// The producing call of the one site. rels is sorted; disagreeing links
	// mean the site was linked to two calls, which is no single parent either.
	producer := map[metadata.PackageVar]*metadata.AssignmentLink{}
	conflicting := map[metadata.PackageVar]bool{}
	for _, rel := range rels {
		pv := rel.Assignment.Target
		if pv == nil || !read[*pv] || len(sites[*pv]) != 1 {
			continue
		}
		if prev := producer[*pv]; prev != nil && producerKeyOf(prev) != producerKeyOf(rel) {
			conflicting[*pv] = true
		}
		producer[*pv] = rel
	}
	for pv := range conflicting {
		delete(producer, pv)
	}
	for pv := range producer {
		if t.packageVarInitialized(pv) {
			delete(producer, pv)
		}
	}
	return producer
}

// packageVarArgKey is argProducerKey for a call argument naming a
// package-level variable: `Register(server.API)` binds the helper's parameter
// to whatever the one assignment of server.API produced.
func (t *LazyTree) packageVarArgKey(arg metadata.CallArgument, edge *metadata.CallGraphEdge) (string, bool) {
	if rel := t.packageVarArgRel(arg, edge); rel != nil {
		return producerKeyOf(rel), true
	}
	return "", false
}

// packageVarArgRel returns the assignment that produced the package-level
// variable arg names, when it has one. arg is a copy (a ParamArgMap value), so
// it is matched to its place in edge.Args by identity and position.
func (t *LazyTree) packageVarArgRel(arg metadata.CallArgument, edge *metadata.CallGraphEdge) *metadata.AssignmentLink {
	if len(t.pkgVarProducer) == 0 || edge.ArgVars == nil {
		return nil
	}
	id, pos := arg.ID(), arg.Position
	for i, a := range edge.Args {
		if i >= len(edge.ArgVars) || edge.ArgVars[i] == nil || a == nil || a.Position != pos || a.ID() != id {
			continue
		}
		return t.pkgVarProducer[*edge.ArgVars[i]]
	}
	return nil
}

// notePackageVarFrame records a helper binding framed under a package-level
// variable's producer, when b's argument names that variable.
//
// A frame is the binding argument itself, so the same node also sits under its
// own call (`Register(API)`) and, sharing its plan, lists the same helper calls
// there. For a local that copy sits beside the producer; for a package
// variable it sits wherever the helper is called, outside the group, and was a
// second, unprefixed extraction of every route the helper registers — read in
// full, requests and responses, before dropSubsumedMountPrefixes discarded it.
// A service passing its API group to a hundred helpers paid a quarter of its
// mapping time for it.
//
// Leaving it out loses no route a program could serve. The variable has one
// assignment (packageVarProducers), so a call that reads it runs after that
// assignment did, and the frame under its producer is reached wherever the
// producer is. The call-site copy's mounts were never the variable's either:
// they are whatever encloses the helper CALL, not the group it registers on.
func (t *LazyTree) notePackageVarFrame(arg *metadata.CallArgument, b paramBind, edges []*metadata.CallGraphEdge) {
	rel := t.packageVarArgRel(b.arg, b.edge)
	if rel == nil || producerKeyOf(rel) != b.key {
		return
	}
	set := t.pkgVarFramed[arg]
	if set == nil {
		set = map[*metadata.CallGraphEdge]bool{}
		t.pkgVarFramed[arg] = set
	}
	for _, e := range edges {
		set[e] = true
	}
}

// packageVarFramedHere returns the helper calls this node does not list: those
// a package-variable binding framed under the producer, when this node is the
// binding's argument under its own call rather than the frame (see
// notePackageVarFrame). Decided per path, since the two copies share a plan.
func (n *LazyNode) packageVarFramedHere() map[*metadata.CallGraphEdge]bool {
	if !n.isArgument || len(n.tree.pkgVarFramed) == 0 || n.parent == nil || n.parent.isArgument || n.parent.edge != n.edge {
		return nil
	}
	return n.tree.pkgVarFramed[n.arg]
}

// packageVarArgProducerIDs is argProducerIDs for an argument naming a
// package-level variable (`r.Mount("/api", API)`), which the scope-keyed
// lookups miss whenever the variable was assigned in another function — or
// declared with an interface type, as the key carries the argument's type.
//
// The producer's subtree is listed under the argument only where the value
// reaches a call outside the analysed packages: a framework's Mount, whose
// effect on the value the analysis cannot see, so the argument has to stand for
// it. That is the call itself, or an in-module callee that forwards the
// parameter there (`mountAt(Engine, "/api", API)` with `func mountAt(p, path,
// sub) { p.Mount(path, sub) }`): the Mount resolves its argument back through
// the parameter to this call site (#275) and mounts what hangs here, exactly as
// it does for a local passed the same way.
//
// Any other in-module callee binds what it registers on the parameter where it
// does so (bindingFrames, forwardSpecs), and a func-typed variable, whose
// target is unresolved, says nothing about the value. Listing the subtree there
// re-listed every route ever registered on the variable beneath a call that
// registered none of them: a service that passes its API group to a hundred
// helpers and once to a func variable (`registerDocs(API)`) extracted all of
// them a second time, unprefixed, for dropSubsumedMountPrefixes to discard — a
// quarter of its mapping time.
func (n *LazyNode) packageVarArgProducerIDs() []string {
	t := n.tree
	if len(t.pkgVarProducer) == 0 || n.edge == nil || n.edge.ArgVars == nil {
		return nil
	}
	for i, a := range n.edge.Args {
		if a != n.arg || i >= len(n.edge.ArgVars) {
			continue
		}
		pv := n.edge.ArgVars[i]
		if pv == nil {
			return nil
		}
		rel, ok := t.pkgVarProducer[*pv]
		if !ok || !t.reachesExternalCall(n.edge, a, 0) {
			return nil
		}
		key := producerKeyOf(rel)
		return t.withArgProducers(key)
	}
	return nil
}

// reachesExternalCall reports whether arg, passed by edge, reaches a call
// outside the analysed packages as one of its arguments: edge's own callee, or
// — through the parameter it binds — a call the callee's body makes with that
// parameter, followed through further in-module calls up to maxReturnHops.
//
// Only a parameter passed on whole counts. A call on it (`p.Get(…)`) is a
// registration the parameter binding already places, and a callee with no
// body — a func-typed variable — makes no call at all. Nor does a parameter
// the callee assigns: past `g = chi.NewRouter()` the name holds another value,
// and an external call handed it never sees arg (assignsParam, as the return
// resolver rules).
//
// The answer is memoized per function, parameter and hop count. Whether a
// forwarding chain fits in the hops that remain depends on how many were
// spent reaching it, so an answer cut short deep in one lookup must not stand
// for a shallower one. The hop count also ends a cycle (`a(p)` calling `b(p)`
// calling `a(p)`) on its own: each lap is a new key, so no provisional answer
// is ever stored for a helper still being walked, and a call the cycle makes
// after re-entering is still found.
func (t *LazyTree) reachesExternalCall(edge *metadata.CallGraphEdge, arg *metadata.CallArgument, hops int) bool {
	if _, analysed := t.meta.Packages[getString(t.meta, edge.Callee.Pkg)]; !analysed {
		return true
	}
	if hops >= maxReturnHops {
		return false
	}
	param := paramOf(edge, arg)
	if param == "" {
		return false
	}
	fn := edge.Callee.BaseID()
	memoKey := forwardKey{fn: fn, param: param, hops: hops}
	if v, ok := t.pkgVarForwards[memoKey]; ok {
		return v
	}
	if t.pkgVarForwards == nil {
		t.pkgVarForwards = map[forwardKey]bool{}
	}
	reaches := false
	if t.assignsParam(edge, param) {
		t.pkgVarForwards[memoKey] = false
		return false
	}
	for _, inner := range t.meta.Callers[fn] {
		for _, a := range inner.Args {
			if a != nil && a.GetKind() == metadata.KindIdent && a.GetName() == param && t.reachesExternalCall(inner, a, hops+1) {
				reaches = true
				break
			}
		}
		if reaches {
			break
		}
	}
	t.pkgVarForwards[memoKey] = reaches
	return reaches
}

// forwardKey is reachesExternalCall's memo key.
type forwardKey struct {
	fn, param string
	hops      int
}

// paramOf returns the parameter of edge's callee that arg is bound to, or ""
// when the call records no binding for it. ParamArgMap holds copies, so the
// binding is matched by the argument's identity and position.
func paramOf(edge *metadata.CallGraphEdge, arg *metadata.CallArgument) string {
	id, pos := arg.ID(), arg.Position
	for param, bound := range edge.ParamArgMap {
		if bound.Position == pos && bound.ID() == id {
			return param
		}
	}
	return ""
}

// readsFrame reports whether edge reads a value its caller's invocation binds:
// a parameter of the function it is made in, or a local that may hold one.
// Locals count only when some call site binds a parameter of that function.
// Without one, a local can hold nothing an invocation passed — only what the
// function computes itself or reads from package scope — and that resolves
// the same from the function's own assignments wherever the call hangs, so the
// call can be claimed without losing it.
//
// Claimed, a call leaves that invocation for the producer, and its arguments
// are then read from the producer's frames. A same-scope claim never notices,
// as its reads are made where the variable was assigned; a package variable's
// are made anywhere, and `func Plugin(path string, h gin.HandlerFunc) {
// server.API.GET(path, h) }` hung under the Group call documented one route,
// /api/{path}, in place of every path its callers passed. Such a call takes
// its invocation with it instead: a frame per call site under the producer
// (invocationFramer, issue #685).
//
// A func literal argument counts as a read: its body may capture either, and
// nothing recorded on the argument says whether it does.
//
// frameNames memoizes, per function, the names its invocation binds: one
// function often makes every read of a var, and its call sites are listed once.
func (t *LazyTree) readsFrame(edge *metadata.CallGraphEdge, frameNames map[string]map[string]bool) bool {
	fn := edge.Caller.BaseID()
	bound, seen := frameNames[fn]
	if !seen {
		callers := t.meta.Callees[fn]
		for _, c := range callers {
			for name := range c.ParamArgMap {
				if bound == nil {
					bound = map[string]bool{}
				}
				bound[name] = true
			}
		}
		if bound != nil {
			for _, c := range callers {
				for name := range c.AssignmentMap {
					bound[name] = true
				}
			}
		}
		frameNames[fn] = bound
	}
	if len(bound) == 0 {
		return false
	}
	var reads func(a *metadata.CallArgument) bool
	reads = func(a *metadata.CallArgument) bool {
		if a == nil {
			return false
		}
		switch a.GetKind() {
		case metadata.KindIdent:
			return bound[a.GetName()]
		case metadata.KindFuncLit:
			return true
		case metadata.KindSelector:
			return reads(a.X)
		}
		if reads(a.X) || reads(a.Fun) {
			return true
		}
		for _, sub := range a.Args {
			if reads(sub) {
				return true
			}
		}
		return false
	}
	for _, a := range edge.Args {
		if reads(a) {
			return true
		}
	}
	return false
}

// packageVarInitialized reports whether pv's declaration gives it a value
// (`var API = engine.Group("/api")`), alone or as one result of a multi-value
// call (`var _, API = pair()`).
func (t *LazyTree) packageVarInitialized(pv metadata.PackageVar) bool {
	pkg := t.meta.Packages[getString(t.meta, pv.Pkg)]
	if pkg == nil {
		return false
	}
	name := getString(t.meta, pv.Name)
	for _, file := range pkg.Files {
		if v := file.Variables[name]; v != nil && (v.TupleInit || getString(t.meta, v.Value) != "") {
			return true
		}
	}
	return false
}

// packageVarClaim reports whether rel claimed e as a package-level variable
// assigned in another function (packageVarClaims), not as a variable of e's own
// scope.
func (t *LazyTree) packageVarClaim(rel *metadata.AssignmentLink, e *metadata.CallGraphEdge) bool {
	return rel.Assignment.Target != nil && rel.Edge.Caller.BaseID() != e.Caller.BaseID()
}

// producerKeyOf is the node key of the call that produced rel's value.
func producerKeyOf(rel *metadata.AssignmentLink) string {
	return strings.TrimPrefix(rel.Edge.Callee.ID(), "*")
}
