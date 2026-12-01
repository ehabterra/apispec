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

// verbLastInvocation builds `router.HandleFunc("/x", h).Methods(<verb>)`
// written inside `reg(m string)` on a router reg was not handed, under the
// invocation `reg(<passed>)` at pos. The chain link is a copy of the head's
// edge, as the call graph hands it out, so it matches by identity only.
func verbLastInvocation(meta *metadata.Metadata, pos string, passed, verb *metadata.CallArgument) (reg, head *TrackerNode) {
	regEdge := sweepEdge(meta, "setup", "app", "reg", "app", "", pos, passed)
	regEdge.ParamArgMap = map[string]metadata.CallArgument{"m": *passed}
	headEdge := sweepEdge(meta, "reg", "app", "HandleFunc", "mux", "Router", "reg.go:2:2",
		sweepLit(meta, `"/x"`), sweepIdent(meta, "h"))
	link := *headEdge
	methodsEdge := sweepEdge(meta, "reg", "app", "Methods", "mux", "Route", "reg.go:2:2", verb)
	methodsEdge.ChainParent = &link

	reg = &TrackerNode{CallGraphEdge: regEdge}
	head = &TrackerNode{CallGraphEdge: headEdge, Parent: reg}
	head.Children = []*TrackerNode{{CallGraphEdge: methodsEdge, Parent: reg}}
	reg.Children = []*TrackerNode{head}
	return reg, head
}

// TestChainForwardsParam: a registration whose chain reads a parameter of the
// helper it is written in forwards it, though its own arguments are literals.
// A literal verb, an unbound name, or no chain at all forwards nothing.
func TestChainForwardsParam(t *testing.T) {
	meta := exSweepMeta()
	m := sweepIdent(meta, "m")
	for _, tc := range []struct {
		name string
		verb *metadata.CallArgument
		want bool
	}{
		{"parameter verb", m, true},
		{"literal verb", sweepLit(meta, `"GET"`), false},
		{"unbound name", sweepIdent(meta, "other"), false},
	} {
		_, head := verbLastInvocation(meta, "setup.go:3:2", sweepLit(meta, `"PUT"`), tc.verb)
		if got := chainForwardsParam(head); got != tc.want {
			t.Errorf("%s: chainForwardsParam = %v, want %v", tc.name, got, tc.want)
		}
	}

	_, head := verbLastInvocation(meta, "setup.go:3:2", sweepLit(meta, `"PUT"`), m)
	head.Children = nil
	if chainForwardsParam(head) {
		t.Error("a registration with no chain forwards its helper's parameter")
	}
}

// TestRouteHeadReadsItsInvocation: two invocations of `reg(m)` reach the same
// head under the same call site; the head reads its verb from its own reg call,
// so it reads from two frames. Without a route matcher on the head the chain is
// not consulted and nothing changes.
func TestRouteHeadReadsItsInvocation(t *testing.T) {
	meta := exSweepMeta()
	m := sweepIdent(meta, "m")
	var regs, heads [2]*TrackerNode
	for i, pos := range []string{"setup.go:3:2", "setup.go:4:2"} {
		regs[i], heads[i] = verbLastInvocation(meta, pos, sweepLit(meta, []string{`"PUT"`, `"PATCH"`}[i]), m)
	}

	cfg := &APISpecConfig{Framework: FrameworkConfig{RoutePatterns: []RoutePattern{{
		CallRegex: `^HandleFunc$`, HandlerArgIndex: 1,
	}}}}
	ext := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), cfg)
	for i := range heads {
		read, _ := ext.forwardingFrames(heads[i], fwdFrame{at: regs[i]})
		if read.at != TrackerNodeInterface(regs[i]) {
			t.Errorf("invocation %d: head reads from %+v, want its reg call", i, read)
		}
	}

	plain := NewExtractor(NewMockTrackerTree(meta, metadata.TrackerLimits{}), &APISpecConfig{})
	if read, _ := plain.forwardingFrames(heads[0], fwdFrame{at: regs[0]}); read.at != nil {
		t.Errorf("a non-registration consulted its chain: reads from %+v", read)
	}
}

// TestMergeRouteExtractionUnionsVerbs pins the merge of two registrations of
// one route whose verb sets share only their first verb: the match is on
// Method, so the rest of the second set must be folded in, once each, and the
// slice the first set came from must not be written through.
func TestMergeRouteExtractionUnionsVerbs(t *testing.T) {
	split := []string{"GET", "POST", "spare"}
	existing := &RouteInfo{Method: split[0], ExtraMethods: split[1:2], Response: map[string]*ResponseInfo{}}

	mergeRouteExtraction(existing, &RouteInfo{Method: "GET", ExtraMethods: []string{"DELETE", "POST"}})
	mergeRouteExtraction(existing, &RouteInfo{Method: "PUT"})
	mergeRouteExtraction(existing, &RouteInfo{Method: "GET"})

	if want := []string{"POST", "DELETE", "PUT"}; !reflect.DeepEqual(existing.ExtraMethods, want) {
		t.Errorf("ExtraMethods = %v, want %v", existing.ExtraMethods, want)
	}
	if split[2] != "spare" {
		t.Errorf("the merge wrote into the slice the first verb set was split from: %v", split)
	}

	single := &RouteInfo{Method: "GET", Response: map[string]*ResponseInfo{}}
	mergeRouteExtraction(single, &RouteInfo{Method: "GET"})
	if single.ExtraMethods != nil {
		t.Errorf("a single-verb route gained verbs: %v", single.ExtraMethods)
	}
}
