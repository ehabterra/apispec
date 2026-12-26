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

// maxReturnedHops caps how many constructors a returned function is followed
// through (`func a() H { return b() }`).
const maxReturnedHops = 8

// returnedFunctionKeys lists the functions and methods the function c names
// returns by name (issue #1148):
//
//	func newShow() http.HandlerFunc          { return show }
//	func (a *api) Show() http.HandlerFunc    { return a.show }
//
// Their bodies are what the returned value does. A returned literal needs no
// key: it is written in the constructor, whose own body leads to it
// (ParentFunctions). A constructor that returns one of several functions lists
// them all, as one that returns one of several literals does. Where two of its
// results are functions, which one the value is cannot be said here, and none
// is listed.
func (t *LazyTree) returnedFunctionKeys(c *metadata.Call) []string {
	if c == nil {
		return nil
	}
	fn := c.BaseID()
	if keys, ok := t.returnedFuncs[fn]; ok {
		return keys
	}
	if t.returnedFuncs == nil {
		t.returnedFuncs = map[string][]string{}
	}
	keys := t.collectReturned(c, 0)
	t.returnedFuncs[fn] = keys
	return keys
}

func (t *LazyTree) collectReturned(c *metadata.Call, hops int) []string {
	var keys []string
	slot := -1
	for _, ret := range t.bodyOf(c).returns {
		for i := range ret {
			for _, key := range t.functionValueKeys(c, &ret[i], hops) {
				if slot >= 0 && slot != i {
					return nil
				}
				slot = i
				if !slices.Contains(keys, key) {
					keys = append(keys, key)
				}
			}
		}
	}
	return keys
}

// functionValueKeys returns the base IDs of the function or method value names,
// through a conversion (`http.HandlerFunc(show)`) and through a constructor that
// returns it. value is written in the body of the function c names. A variable
// names no function: what it holds is another question.
func (t *LazyTree) functionValueKeys(c *metadata.Call, value *metadata.CallArgument, hops int) []string {
	if value.GetKind() == metadata.KindTypeConversion && len(value.Args) == 1 && value.Args[0] != nil {
		value = value.Args[0]
	}
	if value.GetKind() == metadata.KindCall {
		edge := t.bodyEdge(c, *value)
		if edge == nil || hops >= maxReturnedHops {
			return nil
		}
		return t.collectReturned(&edge.Callee, hops+1)
	}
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
