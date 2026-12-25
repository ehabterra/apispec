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

// maxForwardDepth bounds a chain of writers each forwarding to the next.
const maxForwardDepth = 4

// forwardsStatus reports whether a call is made on a project's own writer that
// passes the status on to the writer a pattern names (#657). A type that wraps
// a ResponseWriter, records the status and forwards WriteHeader sends exactly
// what it is given, so `b.Resp.WriteHeader(status)` IS the status write, at the
// frame the body is written in. Seen only at the forwarded call inside the
// wrapper, the status sat one function deeper than the body, and the two never
// paired.
//
// What counts is read from the method, not from the type's name: its body must
// call the pattern's own call on a receiver the pattern names (or on another
// forwarder), handing it the parameter that carries the status as it stands. A
// method that reassigns the parameter before the call sends another code than
// the one given, which is not known, so it is not a forward; one that only
// records the status writes nowhere (a recorder or a buffer).
func forwardsStatus(cp ContextProvider, p *ResponsePattern, call *metadata.Call, depth int) bool {
	if !p.StatusFromArg || p.StatusArgIndex < 0 || p.CallRegex == "" || call == nil || call.Meta == nil || depth > maxForwardDepth {
		return false
	}
	// Only a call that writes nothing but the status: a project's
	// `JSON(code, v)` may send v inside an envelope, and only the call inside it
	// shows what is sent.
	if p.TypeFromArg || p.TypeFromResult || p.TextBody {
		return false
	}
	meta := call.Meta
	if getString(meta, call.RecvType) == "" {
		return false
	}
	re, err := cachedRegex(p.CallRegex)
	if err != nil || !re.MatchString(getString(meta, call.Name)) {
		return false
	}
	_, m := frameDecl(*call)
	if m == nil {
		return forwardedByAllImplementers(cp, p, call, depth)
	}
	if p.StatusArgIndex >= len(m.Signature.Args) || m.Signature.Args[p.StatusArgIndex] == nil {
		return false
	}
	param := m.Signature.Args[p.StatusArgIndex].GetName()
	if param == "" || param == "_" || len(m.AssignmentMap[param]) > 0 ||
		slices.Contains(m.AddressedParams, param) || slices.Contains(m.ShadowedParams, param) {
		return false
	}
	forwards := false
	for _, inner := range meta.Callers[call.BaseID()] {
		if inner == nil || p.StatusArgIndex >= len(inner.Args) || inner.Args[p.StatusArgIndex] == nil {
			continue
		}
		if !re.MatchString(getString(meta, inner.Callee.Name)) {
			continue
		}
		if !matchesRecvType(cp, &inner.Callee, p.RecvType, p.RecvTypeRegex) && !forwardsStatus(cp, p, &inner.Callee, depth+1) {
			continue
		}
		// Every write it makes must send the code given: one that sends another
		// on some path (`w.WriteHeader(500)`) is not known to send this one.
		if a := inner.Args[p.StatusArgIndex]; a.GetKind() != metadata.KindIdent || a.GetName() != param {
			return false
		}
		forwards = true
	}
	return forwards
}

// writtenByCaller reports whether node's call is the one a forwarder makes
// inside itself, entered by a call that counts as the write already. Entered by
// one that does not (an interface some implementer of which only records), this
// call is the only one that says a status is sent.
func writtenByCaller(cp ContextProvider, p *ResponsePattern, node TrackerNodeInterface) bool {
	edge := node.GetEdge()
	if !forwardsStatus(cp, p, &edge.Caller, 0) {
		return false
	}
	for parent := node.GetParent(); parent != nil; parent = parent.GetParent() {
		if into := parent.GetEdge(); into != nil {
			return getString(into.Callee.Meta, into.Callee.Name) != getString(edge.Caller.Meta, edge.Caller.Name) ||
				matchesRecvType(cp, &into.Callee, p.RecvType, p.RecvTypeRegex) || forwardsStatus(cp, p, &into.Callee, 0)
		}
	}
	return true
}

// forwardedByAllImplementers is forwardsStatus for a call made on a project's
// own interface: the value behind it is any of the types that implement it, so
// the call is the status write only when there is one and every one of them
// forwards it. A single implementer that does not (a recorder behind the same
// interface) leaves the call ambiguous, and an ambiguous one claims nothing
// (golden rule #7).
func forwardedByAllImplementers(cp ContextProvider, p *ResponsePattern, call *metadata.Call, depth int) bool {
	meta := call.Meta
	recv := strings.TrimPrefix(getString(meta, call.RecvType), "*")
	t := meta.TypeInPackage(getString(meta, call.Pkg), recv)
	if t == nil || t.Kind != meta.StringPool.Get("interface") || len(t.ImplementedBy) == 0 {
		return false
	}
	for _, key := range t.ImplementedBy {
		pkg, name, ok := splitTypeKey(getString(meta, key))
		if !ok {
			return false
		}
		impl := &metadata.Call{Meta: meta, Pkg: meta.StringPool.Get(pkg), RecvType: meta.StringPool.Get(name), Name: call.Name}
		if !forwardsStatus(cp, p, impl, depth+1) {
			return false
		}
	}
	return true
}
