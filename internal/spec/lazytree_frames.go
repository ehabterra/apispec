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

// Invocation frames (issue #685).
//
// A call claimed away from the function it is written in leaves that
// function's invocations behind, and with them every binding they give its
// parameters. `func Plugin(path string, h gin.HandlerFunc) { server.API.GET(path,
// h) }` belongs under the Group call that produced server.API, but its path and
// handler are whatever each call site of Plugin passes: hung there directly it
// documented one /api/{path}, and left in Plugin's body it documented every
// path without the prefix.
//
// An invocation frame is the call site carried along: one node per call into
// the function, hung beneath the producer, whose edge is that call. Beneath it
// the claimed call reads its parameters exactly as it would inside the call
// (argViaParent and boundSpec read the parent's ParamArgMap), so two call sites
// stay two routes with their own paths and handlers. When the call site itself
// passes on its caller's parameter (`func Nested(p string) { Plugin(p, OK) }`),
// its frame hangs beneath the frames of that caller's call sites in turn, so
// the binding resolves one invocation at a time, as it does in the body.
//
// A frame is an argument-shaped node made for the purpose: argument nodes are
// already frames to the walk (readsAsStatement reads nothing off one hung away
// from its call), they open an instance scope, and their per-path children
// (forwardedSpecs) are what the prune's index enumerates. It plans nothing of
// its own; everything it holds is listed through forwardSpecs. Frames are
// shared by every claimed call that runs in the same invocation of the same
// owner, so they are linear in call sites, not in the chains through them.

// invFrameKey identifies an invocation frame: the claim it belongs to and the
// call site it stands for. Two claims on one call site have two frames, since
// each hangs beneath its own producer and lists only its own calls.
type invFrameKey struct {
	owner *metadata.AssignmentLink
	inv   *metadata.CallGraphEdge
}

// framableKey is invocationFramer's memo key: a function and the hops spent
// reaching it.
type framableKey struct {
	fn   string
	hops int
}

// invocationFramer hangs claimed calls beneath frames of their invocations.
// frameNames is readsFrame's memo, shared with the claim that found the calls.
type invocationFramer struct {
	t          *LazyTree
	frameNames map[string]map[string]bool
	framable   map[framableKey]bool
}

// hang hangs edges, all made in fn and claimed for owner, beneath place inside
// a frame per invocation of fn, and claims them. It reports false, changing
// nothing, when some chain of call sites binding fn's parameters does not end
// within maxReturnHops — a function that reaches the claimed call through
// itself — so the calls keep their invocation instead of reading a parameter
// no frame binds.
func (f *invocationFramer) hang(owner *metadata.AssignmentLink, fn string, edges []*metadata.CallGraphEdge, place returnPlace) bool {
	if len(edges) == 0 || !f.ends(fn, 0) {
		return false
	}
	t := f.t
	children := make([]childSpec, 0, len(edges))
	for _, e := range edges {
		k := strings.TrimPrefix(e.Callee.ID(), "*")
		children = append(children, childSpec{key: k, keyID: t.internKey(k), edge: e})
		t.claimed[e] = true
	}
	var tops []childSpec
	f.under(owner, fn, children, &tops)
	if len(place.path) == 0 {
		t.bindingFrames[place.key] = append(t.bindingFrames[place.key], tops...)
	} else if len(tops) > 0 {
		t.bindSpecs(place, tops)
	}
	return true
}

// under lists children beneath the frame of every invocation of fn, and hangs
// each new frame where that invocation's own reads are bound: beneath place
// (appended to tops) when it reads nothing its caller's invocation binds,
// beneath the frames of its caller's invocations otherwise.
func (f *invocationFramer) under(owner *metadata.AssignmentLink, fn string, children []childSpec, tops *[]childSpec) {
	t := f.t
	for _, inv := range t.meta.Callees[fn] {
		frame, fresh := t.invocationFrame(owner, inv)
		t.forwardSpecs[frame.arg] = append(t.forwardSpecs[frame.arg], children...)
		if !fresh {
			continue // already hung, by another function the same invocation reaches
		}
		if t.readsFrame(inv, f.frameNames) {
			f.under(owner, inv.Caller.BaseID(), []childSpec{frame}, tops)
			continue
		}
		*tops = append(*tops, frame)
	}
}

// ends reports whether every chain of call sites above fn whose arguments read
// their caller's invocation ends within the hops that remain. Memoized per
// function and hop count, as reachesExternalCall is: an answer cut short deep
// in one chain must not stand for a shallower one, and the hop count ends a
// cycle on its own.
func (f *invocationFramer) ends(fn string, hops int) bool {
	if hops >= maxReturnHops {
		return false
	}
	k := framableKey{fn: fn, hops: hops}
	if v, ok := f.framable[k]; ok {
		return v
	}
	ok := true
	for _, inv := range f.t.meta.Callees[fn] {
		if f.t.readsFrame(inv, f.frameNames) && !f.ends(inv.Caller.BaseID(), hops+1) {
			ok = false
			break
		}
	}
	f.framable[k] = ok
	return ok
}

// invocationFrame returns owner's frame for the call site inv, reporting
// whether it was made now. The argument is one pointer per frame, as a node's
// identity compares its argument by pointer (specIdentity); its key is the
// call's, marked, so the frames of two call sites never share an instance
// count or a cycle-guard handle, and never pass for the call itself. The key
// names the owner too — its producer and variable — because instance counts
// are per key within a scope, and the frames two claims give one call site
// usually sit in the same one (the wiring's): sharing a key, the cap would
// drop the second claim's frame, and with it calls already claimed away from
// the body that would otherwise have listed them.
func (t *LazyTree) invocationFrame(owner *metadata.AssignmentLink, inv *metadata.CallGraphEdge) (childSpec, bool) {
	k := invFrameKey{owner: owner, inv: inv}
	if spec, ok := t.invFrames[k]; ok {
		return spec, false
	}
	arg := metadata.NewCallArgument(t.meta)
	key := "frame:" + strings.TrimPrefix(inv.Callee.ID(), "*") +
		" for " + owner.AssignmentKey.Pkg + "." + owner.AssignmentKey.Name + "=" + producerKeyOf(owner)
	spec := childSpec{key: key, keyID: t.internKey(key), arg: arg, argEdge: inv, argType: classifyArgument(arg)}
	t.invFrames[k] = spec
	t.frameArgs[arg] = true
	return spec, true
}

// resultEscapes reports whether e's value outlives its statement: assigned to
// a variable, or returned by the function it is written in. Where such a
// value is placed is read from the call's own position in the tree (returned,
// parentPath), which a frame would hide, so those calls are not framed.
func (t *LazyTree) resultEscapes(e *metadata.CallGraphEdge, assigned map[*metadata.CallGraphEdge]bool) bool {
	if assigned[e] {
		return true
	}
	for _, ret := range t.bodyOf(&e.Caller).returns {
		for i := range ret {
			if t.bodyEdge(&e.Caller, ret[i]) == e {
				return true
			}
		}
	}
	return false
}
