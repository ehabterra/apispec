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
	"github.com/ehabterra/apispec/internal/metadata"
)

// returnedResult is one result of a function.
type returnedResult struct {
	fn   string // the function's BaseID
	slot int
}

// producerVar is a variable given a result of the producer producer.
type producerVar struct{ producer, name string }

// returnedFunctionKeys lists the functions and methods the function c names
// returns by name as its result number slot (issue #1148):
//
//	func newShow() http.HandlerFunc          { return show }
//	func (a *api) Show() http.HandlerFunc    { return a.show }
//
// Their bodies are what the returned value does. A returned literal needs no
// key: it is written in the constructor, whose own body leads to it
// (ParentFunctions). A constructor that returns one of several functions lists
// them all, as one that returns one of several literals does. One that returns
// another constructor's result is followed into that one. Each is read once, so
// the work is bounded by the constructors there are, however they call each
// other.
func (t *LazyTree) returnedFunctionKeys(c *metadata.Call, slot int) []string {
	if c == nil {
		return nil
	}
	first := returnedResult{fn: c.BaseID(), slot: slot}
	if keys, ok := t.returnedFuncs[first]; ok {
		return keys
	}
	var keys []string
	calls := []*metadata.Call{c}
	results := []returnedResult{first}
	seen := map[returnedResult]bool{first: true}
	for i := 0; i < len(results); i++ {
		for _, ret := range t.bodyOf(calls[i]).returns {
			at := results[i].slot
			// `return pair()` passes every result on.
			passedOn := len(ret) == 1 && ret[0].GetKind() == metadata.KindCall
			if at >= len(ret) && !passedOn {
				continue
			}
			value := &ret[min(at, len(ret)-1)]
			for value.GetKind() == metadata.KindTypeConversion && len(value.Args) == 1 && value.Args[0] != nil {
				value = value.Args[0]
			}
			if value.GetKind() != metadata.KindCall {
				keys = appendUniqueStrings(keys, t.functionValueKeys(value)...)
				continue
			}
			edge := t.bodyEdge(calls[i], *value)
			if edge == nil {
				continue
			}
			next := returnedResult{fn: edge.Callee.BaseID()}
			if len(ret) == 1 {
				next.slot = at
			}
			if !seen[next] {
				seen[next] = true
				calls, results = append(calls, &edge.Callee), append(results, next)
			}
		}
	}
	if t.returnedFuncs == nil {
		t.returnedFuncs = map[returnedResult][]string{}
	}
	t.returnedFuncs[first] = keys
	return keys
}

// functionValueKeys returns the base IDs of the function or method value names.
// A variable names no function: what it holds is another question.
func (t *LazyTree) functionValueKeys(value *metadata.CallArgument) []string {
	if pkg, recv, name := selectedMethod(value); name != "" {
		key := pkg + "." + metadata.DeclaredReceiver(recv) + "." + name
		keys := t.implementerKeys(pkg, recv, name)
		if len(t.edgesFor(key)) > 0 {
			keys = append([]string{key}, keys...)
		}
		return keys
	}
	if value.GetKind() == metadata.KindSelector {
		value = value.Sel
	}
	if value == nil || value.GetKind() != metadata.KindIdent || namesVariable(value) ||
		t.meta.FunctionInPackage(value.GetPkg(), value.GetName()) == nil {
		return nil
	}
	return []string{value.GetPkg() + "." + value.GetName()}
}
