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
}

func (t *LazyTree) newStoredArgs(rels []*metadata.AssignmentLink) *storedArgs {
	s := &storedArgs{
		t:     t,
		rels:  make(map[recvKey]*metadata.AssignmentLink, len(rels)),
		sites: map[string][]*metadata.CallGraphEdge{},
		memo:  map[*metadata.AssignmentLink][]string{},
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
	s.memo[rel] = []string{} // a parameter passed back to its own function
	ids := s.passed(rel.Edge, param)
	if rel.Assignment.Lhs.GetKind() == metadata.KindIdent {
		for _, site := range s.sites[rel.Edge.Callee.BaseID()] {
			other := s.passed(site, param)
			if slices.Equal(ids, other) {
				continue
			}
			if ids = commonBases(ids, other); len(ids) == 0 {
				break
			}
		}
	}
	s.memo[rel] = ids
	return ids, true
}

// passed returns the producers of what the call at site passes for param.
func (s *storedArgs) passed(site *metadata.CallGraphEdge, param string) []string {
	arg, bound := site.ParamArgMap[param]
	if !bound {
		return []string{}
	}
	scope := recvKey{pkg: getString(s.t.meta, site.Caller.Pkg), fn: getString(s.t.meta, site.Caller.Name)}
	return appendArgProducers([]string{}, []*metadata.CallArgument{&arg}, scope, s.held)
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
