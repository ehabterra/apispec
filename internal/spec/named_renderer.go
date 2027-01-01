// Copyright 2027 Ehab Terra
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

// A catch-all (DestFromAnyArg) goes by a helper's name alone: `JSON(w, x, …)`
// sends x with the default status. That is a guess for a helper whose body is not
// read, and what a helper's own body says wins over it (issue #1290).

// namedBodyArg is the argument a catch-all takes for the body. In `JSON(w, r, v)`
// the request is none, and the value follows it. It is past the last argument when
// there is no value.
func (r *ResponsePatternMatcherImpl) namedBodyArg(edge *metadata.CallGraphEdge) int {
	i := r.pattern.TypeArgIndex
	for i >= 0 && i < len(edge.Args) && r.destResolver.isExchange(edge.Args[i]) {
		i++
	}
	return i
}

// namedByStatus reports whether what the catch-all idx takes for the body of the
// call is the status.
func (e *Extractor) namedByStatus(idx int16, edge *metadata.CallGraphEdge) bool {
	r, ok := e.responseMatchers[idx].(*ResponsePatternMatcherImpl)
	return ok && e.passesStatus(edge, r.namedBodyArg(edge))
}

// passesStatus reports whether the call's argument i is the status the callee
// sends, so that `JSON(w, 201, user)` has no integer body.
func (e *Extractor) passesStatus(edge *metadata.CallGraphEdge, i int) bool {
	if edge == nil || i < 0 || i >= len(edge.Args) || edge.Args[i] == nil {
		return false
	}
	for name, given := range edge.ParamArgMap {
		if given.Position == edge.Args[i].Position && given.ID() == edge.Args[i].ID() &&
			e.sendsAsStatus(edge.Callee.BaseID(), name, map[[2]string]bool{}) {
			return true
		}
	}
	return false
}

// sendsAsStatus reports whether fn gives its parameter to a call that takes a
// status there, itself or through a function it passes it to. A local of the
// same name is not the parameter.
func (e *Extractor) sendsAsStatus(fn, param string, seen map[[2]string]bool) bool {
	if seen[[2]string{fn, param}] {
		return false
	}
	seen[[2]string{fn, param}] = true
	is := func(a *metadata.CallArgument) bool {
		if inner, ok := conversionOperand(a); ok {
			a = inner
		}
		return a != nil && a.GetKind() == metadata.KindIdent && a.Param && a.GetName() == param
	}
	for _, edge := range e.tree.GetMetadata().Callers[fn] {
		if idx := e.responseMatcherIndex(edgeOnlyNode{edge: edge}); idx >= 0 {
			p, ok := e.responseMatchers[idx].GetPattern().(ResponsePattern)
			if ok && p.StatusFromArg && p.StatusArgIndex >= 0 && p.StatusArgIndex < len(edge.Args) && is(edge.Args[p.StatusArgIndex]) {
				return true
			}
		}
		for name, given := range edge.ParamArgMap {
			if is(&given) && e.sendsAsStatus(edge.Callee.BaseID(), name, seen) {
				return true
			}
		}
	}
	return false
}

// matchedByName reports whether the response of the node's call is known only by
// the callee's name.
func (e *Extractor) matchedByName(node TrackerNodeInterface) bool {
	idx := e.responseMatcherIndex(node)
	if idx < 0 {
		return false
	}
	p, ok := e.responseMatchers[idx].GetPattern().(ResponsePattern)
	return ok && p.DestFromAnyArg
}

// sitesBelow reports whether a statement was reached through the call at the end
// of at.
func sitesBelow(sites, at []codePos) bool {
	return len(sites) > len(at) && slices.Equal(sites[:len(at)], at)
}

// writtenByCode reports whether f, known only by a helper's name, is the response
// of a write in the helper's own code. That write keeps its status. The media type
// is the name's (`HTML(w, page)`) when it is bytes, unless a Content-Type write
// declares one.
func writtenByCode(f *ResponseInfo, at []codePos, g *ResponseInfo, sites []codePos) bool {
	if f.BodyType != g.BodyType || !sitesBelow(sites, at) {
		return false
	}
	if g.RawBytes && !g.MediaTypeDeclared {
		g.ContentType, g.MediaTypeDeclared, g.mediaTypeByName = f.ContentType, true, true
	}
	return true
}
