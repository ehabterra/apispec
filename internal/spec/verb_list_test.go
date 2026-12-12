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

// TestVerbListShapes pins the spellings of a verb list that must read the same
// as the plain literal, and the ones that must not be read at all: a list that
// is parenthesised, keyed or of a named slice type, and a variable whose
// elements are written after its initializer. A shape that cannot be read
// withdraws the route; it never falls to the POST default.
func TestVerbListShapes(t *testing.T) {
	m := wireNameMeta()
	m.Packages["example.com/pkg/verbs"] = &metadata.Package{
		Types: map[string]*metadata.Type{"Methods": {Target: m.StringPool.Get("[]string")}},
	}
	matcher := NewRoutePatternMatcher(
		RoutePattern{CallRegex: "^Match$", MethodFromArg: true, PathFromArg: true, HandlerFromArg: true, PathArgIndex: 1, HandlerArgIndex: 2},
		&APISpecConfig{}, NewContextProvider(m),
	)

	list := func(elts ...*metadata.CallArgument) *metadata.CallArgument {
		l := metadata.NewCallArgument(m)
		l.SetKind(metadata.KindCompositeLit)
		l.Args = elts
		return l
	}
	keyed := func(key string, val *metadata.CallArgument) *metadata.CallArgument {
		k := metadata.NewCallArgument(m)
		k.SetKind(metadata.KindKeyValue)
		k.X = metadata.NewCallArgument(m)
		k.X.SetKind(metadata.KindLiteral)
		k.X.SetValue(key)
		k.Fun = val
		return k
	}
	paren := func(x *metadata.CallArgument) *metadata.CallArgument {
		p := metadata.NewCallArgument(m)
		p.SetKind(metadata.KindParen)
		p.X = x
		return p
	}
	ident := func(name, typ string) *metadata.CallArgument {
		v := metadata.NewCallArgument(m)
		v.SetKind(metadata.KindIdent)
		v.SetName(name)
		v.SetType(typ)
		return v
	}
	assign := func(v *metadata.CallArgument) []metadata.Assignment {
		return []metadata.Assignment{{Value: *v}}
	}
	indexWrite := metadata.Assignment{Lhs: *func() *metadata.CallArgument {
		ix := metadata.NewCallArgument(m)
		ix.SetKind(metadata.KindIndex)
		ix.X = ident("methods", "[]string")
		return ix
	}()}

	tests := []struct {
		name      string
		arg       *metadata.CallArgument
		assigns   map[string][]metadata.Assignment
		want      []string
		withdrawn bool
	}{
		{"parenthesised literal", paren(list(verbArg(m, "PUT"))), nil, []string{"PUT"}, false},
		{"parenthesised ident", paren(ident("methods", "[]string")),
			map[string][]metadata.Assignment{"methods": assign(list(verbArg(m, "GET")))}, []string{"GET"}, false},
		{"keyed list reads in index order", list(keyed("1", verbArg(m, "PUT")), keyed("0", verbArg(m, "GET"))), nil, []string{"GET", "PUT"}, false},
		{"mixed keyed and unkeyed", list(verbArg(m, "POST"), keyed("2", verbArg(m, "PUT"))), nil, []string{"POST", "PUT"}, false},
		{"key that is not a literal int", list(keyed("idx", verbArg(m, "GET"))), nil, nil, true},
		{"negative key", list(keyed("-1", verbArg(m, "GET"))), nil, nil, true},
		{"element written after the initializer", ident("methods", "[]string"),
			map[string][]metadata.Assignment{"methods": assign(list(verbArg(m, "GET"))), "[]string[0]": {indexWrite}}, nil, true},
		{"named slice with one initializer", ident("methods", "example.com/pkg/verbs-->Methods"),
			map[string][]metadata.Assignment{"methods": assign(list(verbArg(m, "PUT")))}, []string{"PUT"}, false},
		{"named slice that cannot be read", ident("methods", "example.com/pkg/verbs-->Methods"), nil, nil, true},
		{"named non-slice keeps the default", ident("methods", "example.com/pkg/verbs-->Missing"), nil, nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			edge := &metadata.CallGraphEdge{
				Args:          []*metadata.CallArgument{tc.arg, verbArg(m, "/x"), verbArg(m, "h")},
				AssignmentMap: tc.assigns,
			}
			node := &TrackerNode{key: tc.name, CallGraphEdge: edge}
			if got := matcher.namesOnlyUnservableVerbs(edge, node); got != tc.withdrawn {
				t.Errorf("withdrawn = %v, want %v", got, tc.withdrawn)
			}
			if tc.withdrawn {
				return
			}
			if got := matcher.verbsAt(edge, node); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("verbsAt = %v, want %v", got, tc.want)
			}
		})
	}
}
