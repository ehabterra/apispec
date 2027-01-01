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
	"math"
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// A stored parameter (issue #1060).
//
//	func paramCopy(r *gin.Engine, p gin.HandlerFunc) {
//		mw := p
//		r.GET("/x", mw, h)
//	}
//
// No call in the body produces mw: it holds what the invocation passed for p,
// so metadata links it to that invocation (AssignmentLink.StoredParam). The
// call is only where the value came in, though. Read as a producer like any
// other, it stood for every value it was given and for its own body, so mw
// listed what is registered on the router passed for r, and /x documented the
// parameters and responses of the other routes' middleware.

// storedArgs finds the producers of the values stored parameters hold.
type storedArgs struct {
	t *LazyTree
	// rels is the last assignment link of each variable, as producerByVar has it.
	rels map[recvKey]*metadata.AssignmentLink
	memo map[*metadata.AssignmentLink][]string
	// open holds the links being read, and cut says a read met one of them and
	// went on without it. Only a complete read is remembered: another link of
	// the same cycle would otherwise depend on which one was asked first.
	open map[*metadata.AssignmentLink]bool
	cut  bool
}

func (t *LazyTree) newStoredArgs(rels []*metadata.AssignmentLink) *storedArgs {
	s := &storedArgs{
		t:    t,
		rels: make(map[recvKey]*metadata.AssignmentLink, len(rels)),
		memo: map[*metadata.AssignmentLink][]string{},
		open: map[*metadata.AssignmentLink]bool{},
	}
	for _, rel := range rels {
		s.rels[recvKey{
			name: getString(t.meta, rel.Assignment.VariableName),
			pkg:  getString(t.meta, rel.Assignment.Pkg),
			fn:   getString(t.meta, rel.Assignment.Func),
		}] = rel
	}
	return s
}

// producers returns the producers of the value rel's variable holds, and false
// when rel stores no parameter. An empty list says the value is not known.
//
// A local is one variable per invocation while its link keeps a single one, so
// it is read at every call of its function. Calls that pass different functions'
// results leave it unknown (golden rule #7). Calls that pass results of the same
// function agree on that function's body and on nothing else: two routers made by
// one constructor are two routers, so the routes of neither are listed.
func (s *storedArgs) producers(rel *metadata.AssignmentLink) ([]string, bool) {
	if rel.StoredParam == "" {
		return nil, false
	}
	if ids, done := s.memo[rel]; done {
		return ids, true
	}
	if s.open[rel] {
		s.cut = true
		return []string{}, true
	}
	outer := s.cut
	s.cut = false
	s.open[rel] = true

	// The link is kept by name. Where a `var` or a range clause declares another
	// variable of that name, a use of it may be of either, and only what a call
	// produced can be placed (producerMayReach).
	name := getString(s.t.meta, rel.Assignment.VariableName)
	named := len(bodyOfCall(s.t.meta, &rel.Edge.Callee).varDecls[name]) == 0
	params, ids := s.stored(rel)
	for _, param := range params {
		w := &passedWalk{s: s, named: named, seen: map[passedParam]bool{}}
		if rel.Assignment.Lhs.GetKind() == metadata.KindIdent {
			w.param(rel.Edge.Callee.BaseID(), param)
		} else {
			w.site(rel.Edge, param)
		}
		ids = appendNew(ids, w.ids)
	}

	delete(s.open, rel)
	if !s.cut || len(s.open) == 0 {
		s.memo[rel] = ids
		s.cut = false
	}
	s.cut = s.cut || outer
	return ids, true
}

// stored returns the parameters rel's variable may hold: the one its last write
// stores, and one an earlier write stores where no later write is certain to
// replace it (`m := p; if x { m = q }`). ids lists the producers of what such a
// write stores instead where the name is not the parameter's value: a local that
// shadows it, or the parameter after it was assigned another one.
func (s *storedArgs) stored(rel *metadata.AssignmentLink) (params, ids []string) {
	ids = []string{}
	if rel.Assignment.Lhs.GetKind() != metadata.KindIdent {
		return []string{rel.StoredParam}, ids
	}
	flow := s.t.contextProvider().controlFlow()
	body := bodyOfCall(s.t.meta, &rel.Edge.Callee)
	// The function's own record says which writes declare; the edge's does not.
	own, blocks := frameAssignments(rel.Edge.Callee)
	writes := rel.Edge.AssignmentMap[getString(s.t.meta, rel.Assignment.VariableName)]
	add := func(w *metadata.Assignment) {
		value := &w.Value
		name := value.GetName()
		if value.GetKind() != metadata.KindIdent {
			return
		}
		if value.Local || overwritesParam(rel.Edge.Callee, name, assignmentPos(s.t.meta, w)) {
			scope := recvKey{pkg: getString(s.t.meta, rel.Assignment.Pkg), fn: getString(s.t.meta, rel.Assignment.Func)}
			// Every write the copy may see counts: in `p = f(); if x { p = g() }`
			// it holds either, and a p declared in a block above it is another
			// variable.
			copied := assignmentPos(s.t.meta, w)
			sources := own[name]
			var held []string
			for i := len(sources) - 1; i >= 0; i-- {
				src := &sources[i]
				if !writeReachesUse(s.t.meta, src, []codePos{copied}, blocks) || declaredOutOfReach(s.t.meta, src, copied, blocks) {
					continue
				}
				held = appendNew(held, appendArgProducers(nil, []*metadata.CallArgument{&src.Value}, scope, s.held))
				if flow.dominates(assignmentPos(s.t.meta, src), copied) {
					break
				}
			}
			if len(held) == 0 {
				held = s.held(recvKey{name: name, pkg: scope.pkg, fn: scope.fn})
			}
			ids = appendNew(ids, held)
			// `var p = f()` is recorded with the declarations, not the writes.
			decls := body.varDecls[name]
			for i := range decls {
				ids = appendNew(ids, appendArgProducers(nil, []*metadata.CallArgument{&decls[i].Value}, scope, s.held))
			}
			return
		}
		if _, bound := rel.Edge.ParamArgMap[name]; bound {
			params = appendNew(params, []string{name})
		}
	}
	add(rel.Assignment)
	for i := len(writes) - 1; i >= 0; i-- {
		if writes[i].Func != rel.Assignment.Func || writes[i].Pkg != rel.Assignment.Pkg {
			continue
		}
		add(&writes[i])
		// A write in no branch replaces everything before it.
		pos := assignmentPos(s.t.meta, &writes[i])
		if flow.dominates(pos, codePos{file: pos.file, line: math.MaxInt, col: 1}) {
			break
		}
	}
	return params, ids
}

// passedParam is one parameter of one function, by its BaseID.
type passedParam struct{ fn, name string }

// passedWalk collects what the calls of a function pass for a parameter. A call
// that passes on a parameter of its own function says nothing itself: what that
// function is given is read instead, so a value handed down through helpers is
// found where it starts, and a function that calls itself adds no value.
type passedWalk struct {
	s     *storedArgs
	named bool // a function passed by name counts as a producer
	seen  map[passedParam]bool
	read  bool // ids holds what a call passes
	ids   []string
}

// param reads every call of fn. A function nothing calls is given nothing.
func (w *passedWalk) param(fn, name string) {
	p := passedParam{fn: fn, name: name}
	if w.seen[p] {
		return
	}
	w.seen[p] = true
	calls := w.s.t.meta.Callees[fn]
	if len(calls) == 0 && strings.Contains(fn, metadata.FuncLitPrefix) {
		w.add(nil) // run by a call the graph does not show
	}
	for _, site := range calls {
		if w.site(site, name); w.read && len(w.ids) == 0 {
			return // no value common to all calls
		}
	}
}

// site reads what the call at site passes for the parameter name.
func (w *passedWalk) site(site *metadata.CallGraphEdge, name string) {
	s := w.s
	arg, bound := site.ParamArgMap[name]
	if !bound {
		w.add(nil)
		return
	}
	scope := recvKey{pkg: getString(s.t.meta, site.Caller.Pkg), fn: getString(s.t.meta, site.Caller.Name)}
	if arg.GetKind() == metadata.KindIdent {
		if arg.Param && !overwritesParam(site.Caller, arg.GetName(), callPoint(site).pos) {
			w.param(s.declaring(site, &arg), arg.GetName())
			return
		}
		rel := s.rels[recvKey{name: arg.GetName(), pkg: scope.pkg, fn: scope.fn}]
		if rel != nil && s.open[rel] {
			// What a function passes back to itself is what it was given.
			s.cut = true
			return
		}
	}
	if fn := s.function(&arg, scope); w.named && fn != "" {
		w.add([]string{fn})
		return
	}
	w.add(appendArgProducers([]string{}, []*metadata.CallArgument{&arg}, scope, s.held))
}

// add narrows ids to what they have in common with the producers of one more call.
func (w *passedWalk) add(ids []string) {
	if !w.read {
		w.ids, w.read = ids, true
	} else if !slices.Equal(w.ids, ids) {
		w.ids = commonBases(w.ids, ids)
	}
}

// declaring returns the function whose parameter arg names at site: the caller,
// or for a call in a function literal the function the literal is written in,
// where every call of the literal is known and passes it nothing. What a literal's
// own parameters are called is not recorded.
func (s *storedArgs) declaring(site *metadata.CallGraphEdge, arg *metadata.CallArgument) string {
	caller := site.Caller.BaseID()
	calls := s.t.meta.Callees[caller]
	if site.ParentFunction == nil || len(calls) == 0 {
		return caller
	}
	for _, call := range calls {
		if len(call.Args) > 0 {
			return caller
		}
	}
	return site.ParentFunction.BaseID()
}

// appendNew appends to ids those of more it does not hold yet.
func appendNew(ids, more []string) []string {
	for _, id := range more {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// function returns the key of a function or method a call passes by name (`two`,
// `pkg.Two`, `h.Show`). No call produces such a value: its own body is what it
// does.
func (s *storedArgs) function(arg *metadata.CallArgument, scope recvKey) string {
	if pkg, recv, name := selectedMethod(arg); name != "" {
		return pkg + "." + metadata.DeclaredReceiver(recv) + "." + name
	}
	if arg.GetKind() == metadata.KindSelector {
		arg = arg.Sel
	}
	if arg == nil || arg.GetKind() != metadata.KindIdent || arg.Local || arg.Param ||
		s.rels[recvKey{name: arg.GetName(), pkg: scope.pkg, fn: scope.fn}] != nil ||
		s.t.meta.FunctionInPackage(arg.GetPkg(), arg.GetName()) == nil {
		return ""
	}
	return arg.GetPkg() + "." + arg.GetName()
}

// held returns the producers of what the variable k names holds.
func (s *storedArgs) held(k recvKey) []string {
	rel := s.rels[k]
	if rel == nil {
		return nil
	}
	if ids, ok := s.producers(rel); ok {
		return ids
	}
	return []string{producerKeyOf(rel)}
}

// commonBases returns the functions a and b both name, without the call sites,
// when they name the same ones in the same order.
func commonBases(a, b []string) []string {
	if len(a) != len(b) {
		return []string{}
	}
	out := make([]string, len(a))
	for i := range a {
		out[i] = metadata.StripToBase(a[i])
		if out[i] != metadata.StripToBase(b[i]) {
			return []string{}
		}
	}
	return out
}
