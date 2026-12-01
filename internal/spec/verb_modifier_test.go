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

import "testing"

// A call chained after a verb-only call (mux `.Methods("GET")`) must not start a
// registration of its own: it would lack the verb and take the POST default
// (issue #691). Calls that carry a path or handler themselves, and chains whose
// ancestor is not a verb modifier, are unaffected.
func TestContinuesVerbModifier(t *testing.T) {
	meta := exSweepMeta()
	cp := NewContextProvider(meta)
	cfg := &APISpecConfig{}

	methods := NewRoutePatternMatcher(RoutePattern{CallRegex: `^Methods$`, MethodFromHandler: true, MethodArgIndex: 0}, cfg, cp)
	path := NewRoutePatternMatcher(RoutePattern{CallRegex: `^Path$`, PathFromArg: true, MethodArgIndex: -1}, cfg, cp)
	handle := NewRoutePatternMatcher(RoutePattern{CallRegex: `^Handle$`, PathFromArg: true, HandlerFromArg: true, MethodFromHandler: true, MethodArgIndex: -1}, cfg, cp)
	e := &Extractor{routeMatchers: []RoutePatternMatcher{methods, path, handle}}

	head := sweepEdge(meta, "main", "app", "Methods", "app", "", "", sweepLit(meta, `"GET"`))
	mid := sweepEdge(meta, "main", "app", "Path", "app", "", "")
	mid.ChainParent = head
	tail := sweepEdge(meta, "main", "app", "HandlerFunc", "app", "", "")
	tail.ChainParent = mid

	if !methods.IsVerbModifier(head, nil) {
		t.Error("Methods should be a verb modifier")
	}
	// A verb that does not resolve (a helper parameter) leaves nothing for the
	// chain to inherit, so the head is not a modifier and the continuation
	// extracts on its own rather than the chain being dropped.
	if methods.IsVerbModifier(sweepEdge(meta, "main", "app", "Methods", "app", "", "", sweepIdent(meta, "method")), nil) {
		t.Error("Methods with an unresolved verb must not suppress its continuation")
	}
	if path.IsVerbModifier(mid, nil) || handle.IsVerbModifier(sweepEdge(meta, "main", "app", "Handle", "app", "", ""), nil) {
		t.Error("a call carrying a path or handler is not a verb modifier")
	}

	if e.continuesVerbModifier(sweepNode(head)) {
		t.Error("the head of the chain is the registration, not a continuation")
	}
	if !e.continuesVerbModifier(sweepNode(mid)) || !e.continuesVerbModifier(sweepNode(tail)) {
		t.Error("calls chained after Methods continue its registration")
	}

	// Receiver-first: the ancestor is Path, which carries a path, so Methods is
	// not suppressed.
	m2 := sweepEdge(meta, "main", "app", "Methods", "app", "", "")
	p2 := sweepEdge(meta, "main", "app", "Path", "app", "", "")
	m2.ChainParent = p2
	if e.continuesVerbModifier(sweepNode(m2)) {
		t.Error("a chain headed by Path is not suppressed")
	}
}
