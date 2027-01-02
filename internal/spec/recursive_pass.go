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
	"regexp"
	"slices"

	"github.com/ehabterra/apispec/internal/metadata"
)

// recursivePasses are the two questions the tree asks of the calls of a
// recursion (issue #1297).
//
// same: whether a call goes on with a recursion and hands it nothing that can
// change what is read below it: a function, not a method, of the caller's own
// component, given only literals, the response writer and the request. An error
// helper that answers 406 by calling the writer again is such a call, and it is
// the same under every error a handler sends. A helper that is handed a status,
// a value to write or a receiver can read differently on every pass, and is
// not; nor is a call with type parameters, whose types depend on who calls it.
//
// keepsCopy: whether a call written in a handler has passes of its own. An arm
// of a method dispatch gets the responses of the calls written in it, and a call
// that hands on a writer or a request other than the handler's own parameters
// (a recorder, say) sends nothing to the client.
//
// This bounds the copies of the tree. It goes when handlers are read by their
// data flow, which reads a function once and not once per path to it.
func (e *Extractor) recursivePasses(meta *metadata.Metadata) (same, keepsCopy func(*metadata.CallGraphEdge) bool) {
	var carriers []*regexp.Regexp
	for _, pattern := range slices.Concat(
		e.cfg.Framework.ResponseContext.WriterTypeRegexes, e.cfg.Framework.RequestContext.TypeRegexes,
	) {
		if re, err := regexp.Compile(pattern); err == nil {
			carriers = append(carriers, re)
		}
	}
	matches := func(typ string) bool {
		return slices.ContainsFunc(carriers, func(re *regexp.Regexp) bool { return re.MatchString(typ) })
	}
	carrier := func(arg *metadata.CallArgument) bool { return matches(arg.GetType()) }
	// A declared parameter names its type's package apart from the type.
	declared := func(param *metadata.CallArgument) bool {
		if param == nil {
			return false
		}
		if pkg := param.GetPkg(); pkg != "" {
			return matches(pkg + "." + param.GetType())
		}
		return matches(param.GetType())
	}
	memo := map[*metadata.CallGraphEdge]bool{}
	same = func(edge *metadata.CallGraphEdge) bool {
		if edge == nil || len(carriers) == 0 {
			return false
		}
		is, known := memo[edge]
		if !known {
			is = meta.StringPool.GetString(edge.Callee.RecvType) == "" &&
				len(edge.TypeParamMap) == 0 &&
				e.callGraphSCC(meta).SameComponent(edge.Caller.BaseID(), edge.Callee.BaseID()) &&
				!slices.ContainsFunc(edge.Args, func(arg *metadata.CallArgument) bool {
					return arg.GetKind() != metadata.KindLiteral && !carrier(arg)
				})
			memo[edge] = is
		}
		return is
	}
	keepsCopy = func(edge *metadata.CallGraphEdge) bool {
		if dispatchesOnMethod(edge) {
			return true
		}
		params := meta.CalleeParams(edge)
		for i, arg := range edge.Args {
			// A recorder is not the writer's type; the parameter it fills is.
			if (carrier(arg) || i < len(params) && declared(params[i])) && !isParameter(arg) {
				return true
			}
		}
		return false
	}
	return same, keepsCopy
}

// dispatchesOnMethod reports whether the function a call is written in branches
// on the request's method.
func dispatchesOnMethod(edge *metadata.CallGraphEdge) bool {
	fn, method := frameDecl(edge.Caller)
	if fn != nil && len(fn.MethodDispatch) > 0 || method != nil && method.Dispatch != nil {
		return true
	}
	_, literal := edge.Caller.Meta.LitDispatch[edge.Caller.BaseID()]
	return literal
}
