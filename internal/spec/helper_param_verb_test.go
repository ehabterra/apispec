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

// verbCallInHelper builds `<callee>(args...)` written inside `register`, under
// an invocation `register(...)` that binds the helper's parameters to bound.
func verbCallInHelper(meta *metadata.Metadata, callee string, bound map[string]*metadata.CallArgument, args ...*metadata.CallArgument) (*metadata.CallGraphEdge, TrackerNodeInterface) {
	invocation := edgeBetween(meta, "app", "main", "app", "register")
	if len(bound) > 0 {
		invocation.ParamArgMap = map[string]metadata.CallArgument{}
		for name, arg := range bound {
			invocation.ParamArgMap[name] = *arg
		}
	}
	edge := edgeBetween(meta, "app", "register", "mux", callee)
	edge.Args = args
	return edge, &pathNode{edge: edge, parent: &pathNode{edge: invocation}}
}

// TestVerbsAtHelperParameter pins issue #694 at the matcher: a verb that
// reaches the registration as a helper's parameter is read as the caller
// passed it, through both verb reads (MethodFromArg and the implicit
// MethodArgIndex), and a value that names no verb stays unresolved.
func TestVerbsAtHelperParameter(t *testing.T) {
	meta := newTestMeta()
	cp := NewContextProvider(meta)
	cfg := &APISpecConfig{}
	getenv := metadata.NewCallArgument(meta)
	getenv.SetKind(metadata.KindCall)

	patterns := map[string]RoutePattern{
		// mux `r.Methods(m)`: the implicit index on a verb-only call.
		"implicit": {CallRegex: `^Methods$`, MethodFromHandler: true, MethodArgIndex: 0},
		// chi `r.Method(m, path, h)`: the implicit index beside path and handler.
		"implicit beside path": {CallRegex: `^Methods$`, PathFromArg: true, HandlerFromArg: true, MethodArgIndex: 0, PathArgIndex: 1, HandlerArgIndex: 2},
		// A derived wrapper's verb read.
		"from arg": {CallRegex: `^Methods$`, MethodFromArg: true, MethodArgIndex: 0},
	}
	tests := []struct {
		name  string
		bound *metadata.CallArgument
		want  []string
	}{
		{"a verb", concatLit(meta, "DELETE"), []string{"DELETE"}},
		{"lower case", concatLit(meta, "put"), []string{"PUT"}},
		{"not a verb", concatLit(meta, "everything"), nil},
		{"a runtime value", getenv, nil},
		{"no binding", nil, nil},
	}
	for pname, p := range patterns {
		matcher := NewRoutePatternMatcher(p, cfg, cp)
		for _, tc := range tests {
			t.Run(pname+"/"+tc.name, func(t *testing.T) {
				bound := map[string]*metadata.CallArgument{}
				if tc.bound != nil {
					bound["m"] = tc.bound
				}
				edge, node := verbCallInHelper(meta, "Methods", bound,
					concatIdent(meta, "m"), concatLit(meta, "/x"), concatIdent(meta, "h"))
				if got := matcher.verbsAt(edge, node); !reflect.DeepEqual(got, tc.want) {
					t.Errorf("verbsAt = %v, want %v", got, tc.want)
				}
			})
		}
	}

	// The implicit index defaults to 0, which on a verb-less pattern is the
	// path: it is not a verb argument and is not followed into the caller, even
	// when the caller happens to pass something verb-shaped.
	path := NewRoutePatternMatcher(RoutePattern{CallRegex: `^Path$`, PathFromArg: true, PathArgIndex: 0}, cfg, cp)
	edge, node := verbCallInHelper(meta, "Path", map[string]*metadata.CallArgument{"p": concatLit(meta, "GET")}, concatIdent(meta, "p"))
	if got := path.verbsAt(edge, node); got != nil {
		t.Errorf("a path argument was read as the verb: %v", got)
	}
	if got := path.verbsAt(&metadata.CallGraphEdge{}, nil); got != nil {
		t.Errorf("a call without the argument names no verb: %v", got)
	}
}

// TestIsVerbModifierHelperParameter: the head of a mux chain is a verb
// modifier at the invocation where its parameter verb resolves, and not where
// it does not — there the continuation has to document the route itself.
func TestIsVerbModifierHelperParameter(t *testing.T) {
	meta := newTestMeta()
	methods := NewRoutePatternMatcher(RoutePattern{CallRegex: `^Methods$`, MethodFromHandler: true, MethodArgIndex: 0}, &APISpecConfig{}, NewContextProvider(meta))

	for _, tc := range []struct {
		name  string
		bound *metadata.CallArgument
		want  bool
	}{
		{"the caller passes a verb", concatLit(meta, "PATCH"), true},
		{"the caller passes a non-verb", concatLit(meta, "everything"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			head, _ := verbCallInHelper(meta, "Methods", nil, concatIdent(meta, "m"))
			_, continuation := verbCallInHelper(meta, "Path", map[string]*metadata.CallArgument{"m": tc.bound})
			if got := methods.IsVerbModifier(head, continuation); got != tc.want {
				t.Errorf("IsVerbModifier = %v, want %v", got, tc.want)
			}
		})
	}
}

// keyedNode is a pathNode with a key of its own.
type keyedNode struct {
	pathNode
	key string
}

func (n *keyedNode) GetKey() string { return n.key }

// TestInvocationArgs: a registration hanging from the arguments its helpers
// were handed is named by them, nearest first; one hanging from a call is not.
func TestInvocationArgs(t *testing.T) {
	meta := newTestMeta()
	router := concatIdent(meta, "r")

	producer := &keyedNode{key: "NewRouter@main.go:5"}
	outer := &keyedNode{pathNode: pathNode{arg: router, parent: producer}, key: ".r@main.go:9"}
	inner := &keyedNode{pathNode: pathNode{arg: router, parent: outer}, key: ".r@main.go:3"}

	reg := &pathNode{parent: inner}
	if got, want := invocationArgs(reg), chainSep+".r@main.go:3"+chainSep+".r@main.go:9"; got != want {
		t.Errorf("invocationArgs = %q, want %q", got, want)
	}
	if got := invocationArgs(&pathNode{parent: producer}); got != "" {
		t.Errorf("a registration under its router's producer keyed %q, want none", got)
	}
	if got := invocationArgs(&pathNode{}); got != "" {
		t.Errorf("a root keyed %q, want none", got)
	}
}
