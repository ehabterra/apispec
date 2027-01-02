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

// readsTheSameEveryPass reports whether a call goes on with a recursion and
// hands it nothing that can change what is read below it: a function, not a
// method, of the caller's own component, given only literals, the response
// writer and the request. An error helper that answers 406 by calling the
// writer again is such a call, and it is the same under every error a handler
// sends (issue #1297). A helper that is handed a status, a value to write or a
// receiver can read differently on every pass, and is not; nor is a call with
// type parameters, whose types depend on who calls it.
//
// This bounds the copies of the tree. It goes when handlers are read by their
// data flow, which reads a function once and not once per path to it.
func (e *Extractor) readsTheSameEveryPass(meta *metadata.Metadata) func(*metadata.CallGraphEdge) bool {
	var carriers []*regexp.Regexp
	for _, pattern := range slices.Concat(
		e.cfg.Framework.ResponseContext.WriterTypeRegexes, e.cfg.Framework.RequestContext.TypeRegexes,
	) {
		if re, err := regexp.Compile(pattern); err == nil {
			carriers = append(carriers, re)
		}
	}
	memo := map[*metadata.CallGraphEdge]bool{}
	carries := func(arg *metadata.CallArgument) bool {
		return arg.GetKind() == metadata.KindLiteral || slices.ContainsFunc(carriers, func(re *regexp.Regexp) bool {
			return re.MatchString(arg.GetType())
		})
	}
	return func(edge *metadata.CallGraphEdge) bool {
		if edge == nil || len(carriers) == 0 {
			return false
		}
		same, known := memo[edge]
		if !known {
			same = meta.StringPool.GetString(edge.Callee.RecvType) == "" &&
				len(edge.TypeParamMap) == 0 &&
				e.callGraphSCC(meta).SameComponent(edge.Caller.BaseID(), edge.Callee.BaseID()) &&
				!slices.ContainsFunc(edge.Args, func(arg *metadata.CallArgument) bool { return !carries(arg) })
			memo[edge] = same
		}
		return same
	}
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
