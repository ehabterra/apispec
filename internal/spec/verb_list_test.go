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
	"reflect"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// TestVerbsFromListLiteral pins the `[]string{...}` verb read behind
// Match(methods, path, h) (issue #772): elements in list order, deduplicated,
// a known non-verb skipped, and any element that is not statically known
// making the whole list unknown rather than a partial guess.
func TestVerbsFromListLiteral(t *testing.T) {
	m := wireNameMeta()
	matcher := NewRoutePatternMatcher(
		RoutePattern{CallRegex: "^Match$", MethodFromArg: true, PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2},
		&APISpecConfig{}, NewContextProvider(m),
	)

	// A stdlib constant carries its value but is no project constant.
	stdlib := metadata.NewCallArgument(m)
	stdlib.SetKind(metadata.KindSelector)
	stdlib.SetValue("GET")
	stdlib.Sel = metadata.NewCallArgument(m)
	stdlib.Sel.SetKind(metadata.KindIdent)
	stdlib.Sel.SetName("MethodGet")

	unknown := metadata.NewCallArgument(m)
	unknown.SetKind(metadata.KindIdent)
	unknown.SetName("verb")

	list := func(elts ...*metadata.CallArgument) *metadata.CallArgument {
		l := metadata.NewCallArgument(m)
		l.SetKind(metadata.KindCompositeLit)
		l.Args = elts
		return l
	}

	tests := []struct {
		name      string
		arg       *metadata.CallArgument
		want      []string
		wantKnown bool
	}{
		{"literals in order", list(verbArg(m, "POST"), verbArg(m, "get")), []string{"POST", "GET"}, true},
		{"stdlib constant", list(stdlib, verbArg(m, "PUT")), []string{"GET", "PUT"}, true},
		{"duplicates emit once", list(verbArg(m, "GET"), verbArg(m, "GET")), []string{"GET"}, true},
		{"unservable element is skipped", list(verbArg(m, "GET"), verbArg(m, "PROPFIND")), []string{"GET"}, true},
		{"only unservable elements", list(verbArg(m, "PROPFIND")), nil, true},
		{"unknown element voids the list", list(verbArg(m, "GET"), unknown), nil, false},
		{"not a list", verbArg(m, "GET"), nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, known := matcher.verbsFromList(tc.arg)
			if !reflect.DeepEqual(got, tc.want) || known != tc.wantKnown {
				t.Errorf("verbsFromList = %v, %v; want %v, %v", got, known, tc.want, tc.wantKnown)
			}
		})
	}

	edge := &metadata.CallGraphEdge{Args: []*metadata.CallArgument{list(verbArg(m, "PROPFIND")), verbArg(m, "/x"), verbArg(m, "h")}}
	if !matcher.namesOnlyUnservableVerbs(edge, &TrackerNode{key: "only", CallGraphEdge: edge}) {
		t.Error("a list of only unservable verbs names no operation")
	}
	edge.Args[0] = list(verbArg(m, "GET"), verbArg(m, "PROPFIND"))
	if matcher.namesOnlyUnservableVerbs(edge, &TrackerNode{key: "mixed", CallGraphEdge: edge}) {
		t.Error("a mixed list keeps its servable verb")
	}
	edge.Args[0] = list(unknown)
	if !matcher.namesOnlyUnservableVerbs(edge, &TrackerNode{key: "unknown", CallGraphEdge: edge}) {
		t.Error("an unreadable list documents no operation, not a guessed POST")
	}

	// A slice-typed variable resolves through its single assignment; one that
	// has none in scope is an unreadable list and withdraws the operation.
	held := metadata.NewCallArgument(m)
	held.SetKind(metadata.KindIdent)
	held.SetName("methods")
	held.SetType("[]string")
	edge.Args[0] = held
	edge.AssignmentMap = map[string][]metadata.Assignment{"methods": {{Value: *list(verbArg(m, "GET"), verbArg(m, "PUT"))}}}
	if matcher.namesOnlyUnservableVerbs(edge, &TrackerNode{key: "held", CallGraphEdge: edge}) {
		t.Error("a variable bound to a readable list resolves to its verbs")
	}
	edge.AssignmentMap = nil
	if !matcher.namesOnlyUnservableVerbs(edge, &TrackerNode{key: "held-unresolved", CallGraphEdge: edge}) {
		t.Error("an unresolved slice variable documents no operation")
	}
	edge.Args[0] = list()
	if !matcher.namesOnlyUnservableVerbs(edge, &TrackerNode{key: "empty", CallGraphEdge: edge}) {
		t.Error("an empty list serves no verb")
	}
}
