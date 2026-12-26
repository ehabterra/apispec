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
	// sites lists the calls of each function, by its BaseID.
	sites map[string][]*metadata.CallGraphEdge
	memo  map[*metadata.AssignmentLink][]string
	// open holds the links being read, and cyclic says a read met one of them:
	// what a function passes back to itself is what it was given, not another
	// value.
	open   map[*metadata.AssignmentLink]bool
	cyclic bool
}

func (t *LazyTree) newStoredArgs(rels []*metadata.AssignmentLink) *storedArgs {
	s := &storedArgs{
		t:     t,
		rels:  make(map[recvKey]*metadata.AssignmentLink, len(rels)),
		sites: map[string][]*metadata.CallGraphEdge{},
		memo:  map[*metadata.AssignmentLink][]string{},
		open:  map[*metadata.AssignmentLink]bool{},
	}
	for _, rel := range rels {
		s.rels[recvKey{
			name: getString(t.meta, rel.Assignment.VariableName),
			pkg:  getString(t.meta, rel.Assignment.Pkg),
			fn:   getString(t.meta, rel.Assignment.Func),
		}] = rel
		if rel.StoredParam != "" {
			s.sites[rel.Edge.Callee.BaseID()] = nil
		}
	}
	if len(s.sites) == 0 {
		return s
	}
	for i := range t.meta.CallGraph {
		edge := &t.meta.CallGraph[i]
		id := edge.Callee.BaseID()
		if _, stores := s.sites[id]; stores {
			s.sites[id] = append(s.sites[id], edge)
		}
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
	param := rel.StoredParam
	if param == "" {
		return nil, false
	}
	if ids, done := s.memo[rel]; done {
		return ids, true
	}
	if s.open[rel] {
		s.cyclic = true
		return []string{}, true
	}
	s.open[rel] = true
	defer delete(s.open, rel)
	outer := s.cyclic
	defer func() { s.cyclic = outer }()

	params := s.params(rel)
	// The link is kept by name. Where a `var` or a range clause declares another
	// variable of that name, a use of it may be of either, and only what a call
	// produced can be placed (producerMayReach).
	name := getString(s.t.meta, rel.Assignment.VariableName)
	alone := len(bodyOfCall(s.t.meta, &rel.Edge.Callee).varDecls[name]) == 0
	sites := []*metadata.CallGraphEdge{rel.Edge}
	if rel.Assignment.Lhs.GetKind() == metadata.KindIdent {
		sites = append(sites, s.sites[rel.Edge.Callee.BaseID()]...)
	}
	ids, read := []string{}, false
	for _, site := range sites {
		s.cyclic = false
		var other []string
		for _, p := range params {
			for _, id := range s.passed(site, p, alone) {
				if !slices.Contains(other, id) {
					other = append(other, id)
				}
			}
		}
		switch {
		case s.cyclic, read && slices.Equal(ids, other):
			continue
		case !read:
			ids, read = other, true
			continue
		}
		if ids = commonBases(ids, other); len(ids) == 0 {
			break
		}
	}
	s.memo[rel] = ids
	return ids, true
}

// params returns the parameters rel's variable may hold: the one its last write
// stores, and one an earlier write stores where no later write is certain to
// replace it (`m := p; if x { m = q }`).
func (s *storedArgs) params(rel *metadata.AssignmentLink) []string {
	params := []string{rel.StoredParam}
	if rel.Assignment.Lhs.GetKind() != metadata.KindIdent {
		return params
	}
	flow := s.t.contextProvider().controlFlow()
	writes := rel.Edge.AssignmentMap[getString(s.t.meta, rel.Assignment.VariableName)]
	for i := len(writes) - 1; i >= 0; i-- {
		value := &writes[i].Value
		if writes[i].Func != rel.Assignment.Func || writes[i].Pkg != rel.Assignment.Pkg {
			continue
		}
		if name := value.GetName(); value.GetKind() == metadata.KindIdent && !slices.Contains(params, name) {
			if _, bound := rel.Edge.ParamArgMap[name]; bound {
				params = append(params, name)
			}
		}
		// A write in no branch replaces everything before it.
		pos := assignmentPos(s.t.meta, &writes[i])
		if flow.dominates(pos, codePos{file: pos.file, line: math.MaxInt, col: 1}) {
			break
		}
	}
	return params
}

// passed returns the producers of what the call at site passes for param. A
// function passed by name is its own producer, and is returned when named is set.
func (s *storedArgs) passed(site *metadata.CallGraphEdge, param string, named bool) []string {
	arg, bound := site.ParamArgMap[param]
	if !bound {
		return []string{}
	}
	scope := recvKey{pkg: getString(s.t.meta, site.Caller.Pkg), fn: getString(s.t.meta, site.Caller.Name)}
	if fn := s.function(&arg, scope); named && fn != "" {
		return []string{fn}
	}
	return appendArgProducers([]string{}, []*metadata.CallArgument{&arg}, scope, s.held)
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
