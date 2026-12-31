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
	"sort"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// This file decides WHICH methods of a project's own types are route wrappers,
// from everything each of them registers; deriveWrapper then says what one
// registration forwards.
//
// A derived pattern stands for the whole call: the call site is documented as
// one registration, and nothing below it is looked at for another. So it may
// only replace a method that registers one route. Judging a method by the first
// registration found in it documented this as a single route and lost the
// other, leaving that route's response on the one that stayed (issue #850):
//
//	func (s *srv) two(p string, f http.HandlerFunc) {
//		s.r.Get(p, f)
//		s.r.Get(p+"/get", get)
//	}
//
// Left underived, both are documented where they are written, with p and f read
// through the call's arguments, as a plain function doing the same always was.

// routePart is one call of a registration with the pattern that matches it. A
// registration is usually one call; gorilla/mux spreads one over a chain
// (`r.HandleFunc(p, h).Methods("GET")`).
type routePart struct {
	matcher *RoutePatternMatcherImpl
	edge    *metadata.CallGraphEdge
}

// registrarCall is one call, written in a method, that registers a route or
// leads to a function that does.
type registrarCall struct {
	edge *metadata.CallGraphEdge
	// matcher is the configured pattern the call matches, nil for none.
	matcher *RoutePatternMatcherImpl
	// callees are the methods of this module the call may name (one per
	// receiver form), which may turn out to be wrappers themselves.
	callees []string
	// inClosure marks a call written in a function literal. Its arguments are
	// in the literal's scope, so it is counted and never derived from.
	inClosure bool
}

// registrarMethod is a method of an in-module type and the registrar calls
// written in it.
type registrarMethod struct {
	wrapperMethod
	calls []registrarCall
}

// methodKey names a method regardless of whether its receiver is written as a
// pointer, the tolerance recvTypeRegexFor gives a derived pattern.
func methodKey(fqRecv, name string) string {
	i := strings.LastIndex(fqRecv, ".")
	return fqRecv[:i+1] + strings.TrimPrefix(fqRecv[i+1:], "*") + "." + name
}

// detectRouteWrappers derives a route pattern for every method that registers
// its caller's route, keyed by method. An entry whose method registers more
// than that, or something a pattern cannot carry, is incomplete.
//
// A method is settled once every wrapper it calls is, so what it is taken for
// depends on the calls it contains and never on the order the call graph lists
// them in, nor on how many layers down a second registration was found.
func detectRouteWrappers(meta *metadata.Metadata, cp ContextProvider, params *paramIndex, cfg *APISpecConfig) map[string]DetectedWrapper {
	found := map[string]DetectedWrapper{}
	methods, order := registrarMethods(meta, cp, cfg)

	settled := make(map[string]*RoutePatternMatcherImpl, len(methods)) // nil: no wrapper
	settle := func(key string) *RoutePatternMatcherImpl {
		w, ok := methodWrapper(cp, params, key, methods[key], settled)
		if !ok {
			return nil
		}
		found[key] = w
		if !w.Complete {
			return nil
		}
		return newDerivedMatcher(cp, w.Pattern)
	}
	waits := func(key string) bool {
		for _, c := range methods[key].calls {
			for _, callee := range c.callees {
				if _, done := settled[callee]; !done && callee != key && methods[callee] != nil && c.matcher == nil {
					return true
				}
			}
		}
		return false
	}

	pending := order
	for len(pending) > 0 {
		var next []string
		for _, key := range pending {
			if waits(key) {
				next = append(next, key)
				continue
			}
			settled[key] = settle(key)
		}
		if len(next) == len(pending) {
			// Only methods that call each other in a circle, or call into one,
			// are left. None of their calls can be read as one registration, so
			// each is judged with those calls counted as registrations of their
			// own, whichever of them comes first.
			for _, key := range next {
				settle(key)
			}
			break
		}
		pending = next
	}
	return found
}

// newDerivedMatcher matches calls to a derived wrapper. Like every matcher that
// reads a method's own registrations, it carries no config: which hosts or
// routes a project excludes is no concern of what a call forwards.
func newDerivedMatcher(cp ContextProvider, p RoutePattern) *RoutePatternMatcherImpl {
	return NewRoutePatternMatcher(p, &APISpecConfig{}, cp)
}

// registrarMethods collects the registrar calls of every in-module method, with
// the method keys in first-call order.
func registrarMethods(meta *metadata.Metadata, cp ContextProvider, cfg *APISpecConfig) (map[string]*registrarMethod, []string) {
	matchers := make([]*RoutePatternMatcherImpl, 0, len(cfg.Framework.RoutePatterns))
	for _, p := range cfg.Framework.RoutePatterns {
		matchers = append(matchers, newDerivedMatcher(cp, p))
	}
	mounts := make([]*MountPatternMatcherImpl, 0, len(cfg.Framework.MountPatterns))
	for _, p := range cfg.Framework.MountPatterns {
		mounts = append(mounts, NewMountPatternMatcher(p, &APISpecConfig{}, cp))
	}
	routeMatcher := func(edge *metadata.CallGraphEdge) *RoutePatternMatcherImpl {
		for _, m := range matchers {
			if m.MatchEdge(edge) {
				return m // the first match is the framework's own
			}
		}
		return nil
	}

	type written struct {
		w         *wrapperMethod
		edge      *metadata.CallGraphEdge
		matcher   *RoutePatternMatcherImpl
		inClosure bool
	}
	var calls []written
	registers := false
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		w, inClosure := wrapperMethodOf(meta, cp, edge), false
		if w == nil {
			if w, inClosure = enclosingWrapperMethod(meta, cp, edge), true; w == nil {
				continue
			}
		}
		m := routeMatcher(edge)
		registers = registers || (m != nil && !inClosure)
		calls = append(calls, written{w, edge, m, inClosure})
	}
	if !registers {
		return nil, nil // nothing to derive from, so nothing to weigh it against
	}

	// A mount counts as well as a route: it registers routes of its own, or it
	// puts a prefix on the one the method registers, and a derived pattern says
	// neither.
	mounted := func(edge *metadata.CallGraphEdge) bool {
		node := newEdgeNode(edge)
		return slices.ContainsFunc(mounts, func(m *MountPatternMatcherImpl) bool { return m.MatchNode(node) })
	}
	reach := routeReachSet(meta, func(edge *metadata.CallGraphEdge) bool {
		return routeMatcher(edge) != nil || mounted(edge)
	})

	methods := map[string]*registrarMethod{}
	var order []string
	for _, c := range calls {
		if c.matcher == nil && !reach[c.edge.Callee.BaseID()] && !mounted(c.edge) {
			continue
		}
		key := methodKey(c.w.fqRecv(), c.w.name)
		m := methods[key]
		if m == nil {
			m = &registrarMethod{wrapperMethod: *c.w}
			methods[key] = m
			order = append(order, key)
		}
		call := registrarCall{edge: c.edge, matcher: c.matcher, inClosure: c.inClosure}
		for _, recv := range recvForms(cp, &c.edge.Callee) {
			call.callees = append(call.callees, methodKey(recv, cp.GetString(c.edge.Callee.Name)))
		}
		m.calls = append(m.calls, call)
	}
	return methods, order
}

// enclosingWrapperMethod returns the in-module method whose body contains the
// function literal a call is written in, or nil.
func enclosingWrapperMethod(meta *metadata.Metadata, cp ContextProvider, edge *metadata.CallGraphEdge) *wrapperMethod {
	if edge.ParentFunction == nil {
		return nil
	}
	return inModuleMethod(meta, cp, edge.ParentFunction)
}

// methodWrapper derives the one pattern that stands for everything a method
// registers, or reports false when it registers nothing of its own. settled
// holds the wrappers among the methods it calls.
func methodWrapper(cp ContextProvider, params *paramIndex, key string, m *registrarMethod, settled map[string]*RoutePatternMatcherImpl) (DetectedWrapper, bool) {
	var parts []routePart
	var recursive []*metadata.CallGraphEdge
	others := false // registrations the method's own parameters do not describe
	for _, c := range m.calls {
		matcher := c.matcher
		if matcher == nil && slices.Contains(c.callees, key) {
			recursive = append(recursive, c.edge)
			continue
		}
		for i := 0; matcher == nil && i < len(c.callees); i++ {
			matcher = settled[c.callees[i]]
		}
		if matcher == nil || c.inClosure {
			others = true
			continue
		}
		parts = append(parts, routePart{matcher: matcher, edge: c.edge})
	}
	if len(parts) == 0 {
		return DetectedWrapper{}, false
	}

	var regs []DetectedWrapper
	for _, chain := range registrations(parts) {
		regs = append(regs, deriveWrapper(cp, params, &m.wrapperMethod, chain))
	}
	out, one := oneRegistration(regs)
	// A method that calls itself registers the same route again only when it
	// hands every role on in place: `r.parent.Get(p, h)` does, `s.add(p+"/x", h)`
	// does not.
	for _, edge := range recursive {
		if !one {
			break
		}
		again := deriveWrapper(cp, params, &m.wrapperMethod, []routePart{{newDerivedMatcher(cp, out.Pattern), edge}})
		one = again.Complete && rolesKey(again.Pattern) == rolesKey(out.Pattern)
	}
	out.Complete = one && !others
	return out, true
}

// oneRegistration reduces the registrations of one method to the route they all
// register, and reports whether they do: `if quiet { r.Put(p, h) } else {
// r.With(logged).Put(p, h) }` is one route, two verbs on one path are two.
//
// A registration whose verb nobody can read, on the path and handler another
// one registers, names no operation the document could add: it would be the
// default verb stated beside the real one (golden rule #7). It is set aside.
// That is how a registrar splitting a list of verbs reads:
//
//	if strings.Contains(methods, ",") {
//		for m := range strings.SplitSeq(methods, ",") {
//			r.chi.Method(strings.TrimSpace(m), p, h) // unreadable
//		}
//	} else {
//		r.chi.Method(methods, p, h) // the caller's verbs
//	}
//
// When it is not one registration, the one returned names the method in the
// report, preferring one whose path and handler were read.
func oneRegistration(regs []DetectedWrapper) (DetectedWrapper, bool) {
	var one, report *DetectedWrapper
	ok := true
	for i := range regs {
		r := &regs[i]
		switch {
		case !r.placed():
			ok = false
			continue
		case report == nil:
			report = r
		case placeKey(r.Pattern) != placeKey(report.Pattern):
			ok = false
		}
		switch {
		case r.verbUnread:
		case !r.Complete:
			ok = false
		case one == nil:
			one = r
		case rolesKey(r.Pattern) != rolesKey(one.Pattern):
			ok = false
		}
	}
	switch {
	case ok && one != nil:
		return *one, true
	case report != nil:
		return *report, false
	default:
		return regs[0], false
	}
}

// registrations groups the calls of one method into registrations. Calls
// chained onto each other are one registration for as long as each adds a role
// the chain has not stated: `HandleFunc(p, h).Methods("GET")` adds the verb,
// while the second call of `Get(p, h).Put(p, h)` states a path again and
// begins another.
func registrations(parts []routePart) [][]routePart {
	depth := func(e *metadata.CallGraphEdge) int {
		n := 0
		for e = e.ChainParent; e != nil && n < maxChainHops; e = e.ChainParent {
			n++
		}
		return n
	}
	// The head of a chain comes first, whatever order the calls are listed in.
	parts = slices.Clone(parts)
	sort.SliceStable(parts, func(i, j int) bool { return depth(parts[i].edge) < depth(parts[j].edge) })

	var out [][]routePart
	at := map[string]int{} // call -> the registration it belongs to
	for _, part := range parts {
		reg := -1
		// Matched by identity, not by pointer: ChainParent is taken while the
		// call graph is still being appended to.
		for e, hops := part.edge.ChainParent, 0; e != nil && hops < maxChainHops; e, hops = e.ChainParent, hops+1 {
			if i, ok := at[e.Callee.ID()]; ok {
				reg = i
				break
			}
		}
		if reg < 0 || slices.ContainsFunc(out[reg], part.repeats) {
			reg = len(out)
			out = append(out, nil)
		}
		out[reg] = append(out[reg], part)
		at[part.edge.Callee.ID()] = reg
	}
	return out
}

// repeats reports whether two calls state the same role, so they cannot belong
// to one registration.
func (p routePart) repeats(q routePart) bool {
	a, b := &p.matcher.pattern, &q.matcher.pattern
	return (a.PathFromArg && b.PathFromArg) || (a.HandlerFromArg && b.HandlerFromArg) || (a.carriesVerb() && b.carriesVerb())
}

// carriesVerb reports whether the pattern names a place the verb is read from.
func (p *RoutePattern) carriesVerb() bool {
	return p.Method != "" || p.MethodFromCall || p.MethodFromHandler || p.MethodFromArg || p.MethodFromPath
}

// verbRole is where one registration's verb comes from, in terms of the method
// it is written in.
type verbRole struct {
	kind verbKind
	// verb is the fixed verb (verbFixed).
	verb string
	// arg is the parameter the verb is forwarded from (verbParam).
	arg int
}

type verbKind int

const (
	// verbNone: the registration states no verb, so it serves every one.
	verbNone verbKind = iota
	// verbFixed: the method writes the verb itself.
	verbFixed
	// verbParam: the method's caller names the verb.
	verbParam
	// verbUnreadable: the verb is a value the analysis cannot know, like a
	// local chosen at run time.
	verbUnreadable
	// verbUncarried: the verb is known, and no derived pattern can state it —
	// several at once, or one no OpenAPI path item holds.
	verbUncarried
)

// verbOf reads the verb of one call of a registration. It follows the order
// extractRouteDetails reads a route's verb in, and reads it the same way, so a
// verb is derived exactly where the registration itself would document it.
func verbOf(params *paramIndex, w *wrapperMethod, part routePart) verbRole {
	m, edge, inner := part.matcher, part.edge, part.matcher.pattern
	switch {
	case inner.Method != "":
		return verbRole{kind: verbFixed, verb: strings.ToUpper(inner.Method)}
	case inner.MethodFromCall:
		// Through the pattern's own mapping: gin spells the call GET, chi Get,
		// and a project's config may name it anything.
		if verb, ok := m.methodFromFunctionName(m.contextProvider.GetString(edge.Callee.Name), inner.MethodExtraction); ok {
			return verbRole{kind: verbFixed, verb: verb}
		}
		return verbRole{kind: verbUnreadable}
	case inner.MethodFromPath:
		return pathVerb(m.contextProvider, params, w, argAt(edge, inner.PathArgIndex))
	}

	idx := innerVerbArgIndex(inner)
	arg := argAt(edge, idx)
	if arg == nil {
		return verbRole{}
	}
	// A call that only qualifies a chain with its verb (mux's
	// `Methods("GET", "PUT")`) may list several, one argument each.
	if !inner.PathFromArg && !inner.HandlerFromArg && (len(edge.Args) > 1 || spreadArgOf(edge) != nil) {
		return verbRole{kind: verbUncarried}
	}
	node := newEdgeNode(edge)
	if split := m.splitVerbsAt(edge, node, idx); split != nil {
		// The derived pattern reads a parameter's own list at its commas
		// (verbsFromArg), so beside a registration that forwards the text whole
		// this one adds nothing. Split at anything else, the text is only read
		// where the split is written.
		if split.sep == "," || split.sep == "" {
			return verbRole{kind: verbUnreadable}
		}
		return verbRole{kind: verbUncarried}
	}
	if i, ok := params.indexOf(w, arg); ok && !forwardsAsPlace(params, w, part, i) {
		return verbRole{kind: verbParam, arg: i}
	}
	switch verbs := m.verbsAt(edge, node); {
	case len(verbs) == 1:
		return verbRole{kind: verbFixed, verb: verbs[0]}
	case len(verbs) > 1, m.namesOnlyUnservableVerbs(edge, node):
		return verbRole{kind: verbUncarried}
	case !inner.MethodFromArg && (inner.PathFromArg || inner.HandlerFromArg):
		// The pattern never said its verb is there: the index is only the
		// default, and the argument may be anything.
		return verbRole{}
	}
	return verbRole{kind: verbUnreadable}
}

// forwardsAsPlace reports whether a parameter already feeds the registration's
// path or handler. A verb computed from one of those (`Method(verbFor(p), p,
// h)`) is not the caller naming a verb.
func forwardsAsPlace(params *paramIndex, w *wrapperMethod, part routePart, param int) bool {
	inner := part.matcher.pattern
	if inner.PathFromArg {
		if i, ok := params.indexOf(w, argAt(part.edge, inner.PathArgIndex)); ok && i == param {
			return true
		}
	}
	if hi, ok := part.matcher.handlerArgIndex(part.edge); ok {
		if i, ok := params.indexOf(w, argAt(part.edge, hi)); ok && i == param {
			return true
		}
	}
	return false
}

// pathVerb reads the verb a method writes in front of the path it registers:
// the `"GET "` of `mux.HandleFunc("GET "+p, h)`, directly or through a local
// holding the whole pattern. No such text means the method states no verb.
//
// The text has to be the one thing the pattern starts with. A method that picks
// between two (`full := "GET "+p; if write { full = "POST "+p }`), or writes one
// only on some branch, registers a verb that depends on the run.
func pathVerb(cp ContextProvider, params *paramIndex, w *wrapperMethod, arg *metadata.CallArgument) verbRole {
	texts := 0
	for _, e := range pathExprs(params, w, arg) {
		texts += countVerbPrefixes(e, wrapperExprDepth)
	}
	if verb, ok := leadingVerb(cp, params, w, arg); ok && texts <= 1 {
		return verbRole{kind: verbFixed, verb: verb}
	}
	if texts > 0 {
		return verbRole{kind: verbUnreadable}
	}
	return verbRole{}
}

// leadingVerb returns the verb the text at the start of a path expression
// names, following a local to its value when it is assigned once.
func leadingVerb(cp ContextProvider, params *paramIndex, w *wrapperMethod, arg *metadata.CallArgument) (string, bool) {
	for hops := 0; arg != nil && hops < wrapperExprDepth; hops++ {
		switch arg.GetKind() {
		case metadata.KindParen, metadata.KindBinary:
			arg = arg.X // the left operand is what the text starts with
			continue
		case metadata.KindIdent:
			if slices.Contains(params.paramsOf(w), arg.GetName()) {
				return "", false // the caller's text
			}
			if assigns := params.assignmentsOf(w, arg.GetName()); len(assigns) > 0 {
				if len(assigns) > 1 {
					return "", false
				}
				value := assigns[0].Value
				arg = &value
				continue
			}
		}
		// A literal, or a constant this project declares.
		text, ok := cp.ConstantValue(arg)
		if !ok {
			return "", false
		}
		return verbPrefix(text)
	}
	return "", false
}

// countVerbPrefixes counts the verb-and-space literals an expression contains.
func countVerbPrefixes(arg *metadata.CallArgument, depth int) int {
	if arg == nil || depth <= 0 {
		return 0
	}
	n := 0
	if v := arg.GetValue(); arg.GetKind() == metadata.KindLiteral && len(v) > 2 && (v[0] == '"' || v[0] == '`') && isVerbPrefixLiteral(v) {
		n++
	}
	for _, child := range []*metadata.CallArgument{arg.X, arg.Sel, arg.Fun} {
		n += countVerbPrefixes(child, depth-1)
	}
	for _, a := range arg.Args {
		n += countVerbPrefixes(a, depth-1)
	}
	return n
}
