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
	"regexp"
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// requestOrigin is what a parameter read's receiver was shown to come from.
type requestOrigin int

const (
	// requestOriginUnknown could not be placed, so the parameter is kept:
	// only what provably is not the request is dropped (golden rule #7).
	requestOriginUnknown requestOrigin = iota
	// requestOriginRequest traces to a value of a RequestContext type.
	requestOriginRequest
	// requestOriginElsewhere was built where the request never reached it —
	// `url.Parse(cfg)`, `url.Values{}`, the query of a URL the handler made.
	requestOriginElsewhere
)

// maxRequestOriginHops bounds the walk back through chains, assignments,
// selectors and parameter bindings; it is also what ends a cycle.
const maxRequestOriginHops = 16

// readsOutsideRequest reports whether a parameter read is PROVABLY made on
// something other than the request, so it names no parameter of this
// operation (issue #552).
//
// `url.Values` sits on both sides the way `http.Header` does (#543): it is the
// request's query, and also the query of any URL a handler parses, builds or
// forwards. `Get` on it matched on the type alone, so gitea's
// `u.Query().Get("clientname")` — read off a Redis connection URI — was
// documented as a query parameter of every operation that reached the code
// that opens the connection.
//
// The value is followed back through what each call is made on: a method's
// result is its receiver's (`r.URL.Query()` → `r.URL` → `r`), a field its
// owner's, a variable its assignment's, a parameter its caller's argument.
// Anything whose static type is a configured RequestContext type is the
// request. A composite literal, or a plain function none of whose arguments
// trace to the request (`url.Parse(connString)`), is elsewhere — and only
// that drops the read.
func (p *ParamPatternMatcherImpl) readsOutsideRequest(node TrackerNodeInterface) bool {
	if p == nil || node == nil || node.GetEdge() == nil || p.cfg == nil {
		return false
	}
	requestTypes := compileAll(p.cfg.Framework.RequestContext.TypeRegexes)
	if len(requestTypes) == 0 {
		return false // no request types configured: nothing to prove against
	}
	w := requestOriginWalker{cp: p.contextProvider, requestTypes: requestTypes}
	if w.chainedOnResponseHelper(node.GetEdge().ChainParent) {
		return true
	}
	if p.pattern.ExcludeRecvOriginRegex != "" {
		if re, err := cachedRegex(p.pattern.ExcludeRecvOriginRegex); err == nil {
			w.foreignType = re
		}
	}
	return w.callOrigin(node.GetEdge(), node, 0) == requestOriginElsewhere
}

// compileAll compiles the patterns that are valid, skipping the rest.
func compileAll(patterns []string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(patterns))
	for _, pat := range patterns {
		if re, err := cachedRegex(pat); err == nil {
			out = append(out, re)
		}
	}
	return out
}

type requestOriginWalker struct {
	cp           ContextProvider
	requestTypes []*regexp.Regexp
	// foreignType is the pattern's ExcludeRecvOriginRegex: a value of such a
	// type is the other side of an exchange wherever the walk meets it — a
	// *http.Response a client call returned, the server's own writer — however
	// it was built (issue #569). It has to be asked here, not only of the
	// receiver's immediate origin: `resp.Header` reaches a helper as a
	// parameter, and a request built with `http.NewRequestWithContext(r.Context(),
	// …)` is handed the request's context, so its response otherwise traces to
	// the request.
	foreignType *regexp.Regexp

	outboundBuilt bool
}

// callOrigin places what a call is made on: the root of its chain, then that
// root's recorded receiver.
//
// Each link of the chain is a call in its own right, and its arguments are
// asked on the way up: `reader{}.values(r).Get("q")` roots at a literal, but
// the link it passes through was handed the request (review of #553).
func (w requestOriginWalker) callOrigin(call *metadata.CallGraphEdge, node TrackerNodeInterface, hops int) requestOrigin {
	for call != nil && call.ChainParent != nil && hops < maxRequestOriginHops {
		call = call.ChainParent
		hops++
		for _, a := range call.Args {
			if w.valueOrigin(a, node, hops+1) == requestOriginRequest {
				return requestOriginRequest
			}
		}
	}
	if call == nil || call.Receiver == nil || hops >= maxRequestOriginHops {
		return requestOriginUnknown
	}
	return w.valueOrigin(call.Receiver, node, hops+1)
}

// valueOrigin places one value, evaluated in node's frame.
func (w requestOriginWalker) valueOrigin(arg *metadata.CallArgument, node TrackerNodeInterface, hops int) requestOrigin {
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar || arg.GetKind() == metadata.KindParen) {
		arg = arg.X
	}
	if arg == nil || node == nil || node.GetEdge() == nil || hops >= maxRequestOriginHops {
		return requestOriginUnknown
	}
	if w.foreignType != nil && w.foreignType.MatchString(arg.GetType()) {
		return requestOriginElsewhere
	}
	if w.outboundBuilt && buildsOutboundRequest(arg) {
		return requestOriginElsewhere
	}
	if origin, ok := w.sentOrigin(arg, hops); ok {
		return origin
	}
	// A variable's TYPE is the last thing asked, not the first: a
	// *http.Request is not necessarily THE request. `req, _ :=
	// http.NewRequest(…)` and a helper handed one are outbound requests, and
	// reading their query is not reading this operation's (review of #553).
	// Everything else that carries a request type — a field (`c.Request`), a
	// method result (`c.Request()`) — is the context's own request.
	if arg.GetKind() != metadata.KindIdent && w.isRequestType(arg) {
		return requestOriginRequest
	}
	edge := node.GetEdge()
	switch arg.GetKind() {
	case metadata.KindIdent:
		if rhs := latestAssignment(w.cp, edge, arg.GetName()); rhs != nil {
			return w.valueOrigin(rhs, node, hops+1)
		}
		if resolved, at := resolveArgThroughParams(arg, node); resolved != nil && resolved != arg && at != nil {
			return w.valueOrigin(resolved, at, hops+1)
		}
		// A parameter the tree path does not bind. Since #546 a helper's calls
		// on a bound parameter hang under the argument's PRODUCER rather than
		// under the helper's call site, so the parent frame names the
		// producer's parameters, not this one. The call graph still says what
		// every caller passes for it — the frame-blind rung paramValueFromCallSites
		// reads for a path.
		if origin, ok := w.paramOriginFromCallers(arg.GetName(), edge, hops); ok {
			return origin
		}
		// Unassigned and bound by no caller: the handler's own request
		// parameter, which the framework hands in, is recognised by its type.
		if w.isRequestType(arg) {
			return requestOriginRequest
		}
		// A PACKAGE-level variable is set at start-up, never per request — a
		// connection string, a base URL from configuration.
		if w.isPackageVar(arg.GetPkg(), arg.GetName()) {
			return requestOriginElsewhere
		}
		return requestOriginUnknown
	case metadata.KindSelector:
		// `setting.Cache.Conn`: a package-level variable reached through its
		// package qualifier, which is as much configuration as a bare one.
		if x := arg.X; x != nil && x.GetKind() == metadata.KindIdent && x.GetType() == "" && arg.Sel != nil {
			if w.isPackageVar(arg.GetPkg(), arg.Sel.GetName()) {
				return requestOriginElsewhere
			}
		}
		return w.valueOrigin(arg.X, node, hops+1)
	case metadata.KindCompositeLit:
		return requestOriginElsewhere
	case metadata.KindCall:
		if w.answersResponseHeader(w.calledHelper(arg)) {
			return requestOriginElsewhere
		}
		fun := arg.Fun
		// A METHOD's result belongs to its receiver; handleSelector records a
		// receiver type only for a method, which is what tells `u.Query()` from
		// the package-qualified `url.Parse(…)`.
		//
		// Its arguments are asked first: a method handed the request can build
		// its result from it whatever it is called on — `reader{}.values(r)` —
		// so any argument tracing to the request makes the result the request's
		// (review of #553). Only then does the receiver decide.
		if fun != nil && fun.GetKind() == metadata.KindSelector && fun.ReceiverType != nil {
			for _, a := range arg.Args {
				if w.valueOrigin(a, node, hops+1) == requestOriginRequest {
					return requestOriginRequest
				}
			}
			return w.valueOrigin(fun.X, node, hops+1)
		}
		// A plain function builds a NEW value. It is the request's only when
		// an argument shows it was handed the request's data —
		// `url.ParseQuery(r.URL.RawQuery)` — and otherwise it is not the
		// request's query, whether or not every argument can be placed:
		// gitea's `ToRedisURI(connection)` is handed a connection string
		// through several configuration parameters, and still builds a URL
		// that is not the request's.
		//
		// This is the rule the write side already applies to a destination
		// (reachesWriter): a constructor none of whose arguments reach the
		// writer builds something that is not the response, even when an
		// argument cannot be followed — `bytes.NewBufferString(s)` is a
		// buffer whatever s is.
		for _, a := range arg.Args {
			if w.valueOrigin(a, node, hops+1) == requestOriginRequest {
				return requestOriginRequest
			}
		}
		return requestOriginElsewhere
	case metadata.KindLiteral:
		return requestOriginElsewhere
	}
	return requestOriginUnknown
}

type headerSide int

const (
	headerSideResponse headerSide = 1 << iota
	headerSideRequest
	headerSideOther
)

const maxHeaderHelperHops = 4

type helperRef struct{ pkg, recv, name string }

func (w requestOriginWalker) chainedOnResponseHelper(call *metadata.CallGraphEdge) bool {
	if call == nil || !call.StaticCallee {
		return false
	}
	return w.answersResponseHeader(helperRef{
		pkg:  w.cp.GetString(call.Callee.Pkg),
		recv: w.cp.GetString(call.Callee.RecvType),
		name: w.cp.GetString(call.Callee.Name),
	})
}

func (w requestOriginWalker) answersResponseHeader(ref helperRef) bool {
	sides := w.helperSides(ref, 0)
	return sides&headerSideResponse != 0 && sides&headerSideOther == 0
}

func (w requestOriginWalker) calledHelper(call *metadata.CallArgument) helperRef {
	fun := call.Fun
	for fun != nil && (fun.GetKind() == metadata.KindIndex || fun.GetKind() == metadata.KindIndexList) {
		fun = fun.X
	}
	if fun == nil {
		return helperRef{}
	}
	switch fun.GetKind() {
	case metadata.KindIdent:
		if !fun.Local && !fun.Param {
			return helperRef{pkg: fun.GetPkg(), name: fun.GetName()}
		}
	case metadata.KindSelector:
		if fun.Sel == nil {
			break
		}
		if t := fun.ReceiverType; t != nil {
			return helperRef{pkg: t.GetPkg(), recv: t.GetName(), name: fun.Sel.GetName()}
		}
		if x := fun.X; x != nil && x.GetKind() == metadata.KindIdent && x.GetType() == "" {
			return helperRef{pkg: fun.Sel.GetPkg(), name: fun.Sel.GetName()}
		}
	}
	return helperRef{}
}

func (w requestOriginWalker) helperReturns(ref helperRef) [][]metadata.CallArgument {
	impl, ok := w.cp.(*ContextProviderImpl)
	if !ok || impl.meta == nil || ref.pkg == "" || ref.name == "" {
		return nil
	}
	if ref.recv == "" {
		if fn := impl.meta.FunctionInPackage(ref.pkg, ref.name); fn != nil && !fn.NakedReturn && !fn.ResultDefer {
			return fn.Returns
		}
		return nil
	}
	t := impl.meta.TypeInPackage(ref.pkg, strings.TrimPrefix(ref.recv, "*"))
	if t == nil {
		return nil
	}
	for i := range t.Methods {
		if m := &t.Methods[i]; w.cp.GetString(m.Name) == ref.name && !m.NakedReturn && !m.ResultDefer {
			return m.Returns
		}
	}
	return nil
}

func (w requestOriginWalker) helperSides(ref helperRef, hops int) headerSide {
	returns := w.helperReturns(ref)
	if len(returns) == 0 || hops >= maxHeaderHelperHops {
		return headerSideOther
	}
	var sides headerSide
	for _, values := range returns {
		if len(values) != 1 {
			return headerSideOther
		}
		sides |= w.returnedSide(&values[0], hops)
	}
	return sides
}

func (w requestOriginWalker) returnedSide(value *metadata.CallArgument, hops int) headerSide {
	for value != nil && value.GetKind() == metadata.KindParen {
		value = value.X
	}
	if value == nil {
		return headerSideOther
	}
	switch value.GetKind() {
	case metadata.KindSelector:
		if value.Sel != nil && value.Sel.GetName() == "Header" {
			if t := value.X.TypeRef().Core(); t.IsNamed() && t.Pkg == "net/http" && t.Name == "Request" {
				return headerSideRequest
			}
		}
	case metadata.KindCall:
		ref := w.calledHelper(value)
		if ref == (helperRef{pkg: "net/http", recv: "ResponseWriter", name: "Header"}) {
			return headerSideResponse
		}
		return w.helperSides(ref, hops+1)
	}
	return headerSideOther
}

// paramOriginFromCallers places a parameter of the function edge is written in
// by what its callers pass for it: the request if any caller hands it the
// request's data, elsewhere if every caller hands it something built
// elsewhere, and no answer otherwise — including when some caller does not
// bind the name at all, which means it is not a parameter.
func (w requestOriginWalker) paramOriginFromCallers(name string, edge *metadata.CallGraphEdge, hops int) (requestOrigin, bool) {
	if edge == nil {
		return requestOriginUnknown, false
	}
	return w.originFromCallersOf(name, edge.Caller.BaseID(), hops)
}

func (w requestOriginWalker) originFromCallersOf(name, function string, hops int) (requestOrigin, bool) {
	impl, ok := w.cp.(*ContextProviderImpl)
	if !ok || impl.meta == nil || name == "" || hops >= maxRequestOriginHops {
		return requestOriginUnknown, false
	}
	callers := impl.meta.Callees[function]
	if len(callers) == 0 {
		return requestOriginUnknown, false
	}
	elsewhere := true
	for _, call := range callers {
		bound, ok := call.ParamArgMap[name]
		if !ok {
			return requestOriginUnknown, false
		}
		switch w.valueOrigin(&bound, callSiteFrame{edge: call}, hops+1) {
		case requestOriginRequest:
			return requestOriginRequest, true
		case requestOriginUnknown:
			elsewhere = false
		}
	}
	if elsewhere {
		return requestOriginElsewhere, true
	}
	return requestOriginUnknown, false
}

func (w requestOriginWalker) sentOrigin(arg *metadata.CallArgument, hops int) (requestOrigin, bool) {
	impl, ok := w.cp.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return requestOriginUnknown, false
	}
	read := impl.meta.SentAt(arg)
	if len(read.Calls) == 0 {
		return requestOriginUnknown, false
	}
	if slices.ContainsFunc(read.URLTypes, func(t string) bool { return matchAny(w.requestTypes, t) }) {
		return requestOriginRequest, true
	}
	for _, position := range read.Calls {
		edges := impl.callsAt(position)
		if len(edges) == 0 {
			return requestOriginUnknown, false
		}
		for _, edge := range edges {
			for _, a := range edge.Args {
				if w.valueOrigin(a, callSiteFrame{edge: edge}, hops+1) == requestOriginRequest {
					return requestOriginRequest, true
				}
			}
		}
	}
	return requestOriginElsewhere, true
}

func (c *ContextProviderImpl) callsAt(position int) []*metadata.CallGraphEdge {
	if c.edgesAt == nil {
		c.edgesAt = map[int][]*metadata.CallGraphEdge{}
		for i := range c.meta.CallGraph {
			c.meta.Guard().Check()
			edge := &c.meta.CallGraph[i]
			c.edgesAt[edge.Position] = append(c.edgesAt[edge.Position], edge)
		}
	}
	return c.edgesAt[position]
}

func buildsOutboundRequest(arg *metadata.CallArgument) bool {
	if arg.GetKind() != metadata.KindCall || arg.Fun == nil || arg.Fun.GetKind() != metadata.KindSelector || arg.Fun.Sel == nil {
		return false
	}
	name := arg.Fun.Sel.GetName()
	return arg.Fun.Sel.GetPkg() == "net/http" && (name == "NewRequest" || name == "NewRequestWithContext")
}

// callSiteFrame evaluates a value at a call site with no tree path above it:
// assignments resolve in the caller's scope, and a parameter of the caller is
// followed through the call graph again rather than through a parent node.
type callSiteFrame struct{ edge *metadata.CallGraphEdge }

func (f callSiteFrame) GetKey() string                      { return "" }
func (f callSiteFrame) GetParent() TrackerNodeInterface     { return nil }
func (f callSiteFrame) GetChildren() []TrackerNodeInterface { return nil }
func (f callSiteFrame) GetEdge() *metadata.CallGraphEdge    { return f.edge }
func (f callSiteFrame) GetArgument() *metadata.CallArgument { return nil }
func (f callSiteFrame) GetTypeParamMap() map[string]string  { return nil }

// isPackageVar reports whether pkg declares a package-level variable or
// constant named name.
func (w requestOriginWalker) isPackageVar(pkg, name string) bool {
	impl, ok := w.cp.(*ContextProviderImpl)
	if !ok || impl.meta == nil || pkg == "" || name == "" {
		return false
	}
	p, ok := impl.meta.Packages[pkg]
	if !ok || p == nil {
		return false
	}
	for _, fileName := range impl.meta.SortedFileNames(pkg) {
		if f := p.Files[fileName]; f != nil {
			if _, ok := f.Variables[name]; ok {
				return true
			}
		}
	}
	return false
}

// isRequestType reports whether the value's static type is a configured
// RequestContext type.
func (w requestOriginWalker) isRequestType(arg *metadata.CallArgument) bool {
	for _, t := range []string{arg.GetResolvedType(), arg.GetType()} {
		if t != "" && matchAny(w.requestTypes, t) {
			return true
		}
	}
	return false
}
