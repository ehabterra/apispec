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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// pathCallee describes the body of a function a path operand calls.
type pathCallee struct {
	returns   [][]metadata.CallArgument
	assigns   map[string][]metadata.Assignment
	addressed []string
	shadowed  []string
	naked     bool
}

// installCallee records fn in package app of meta and returns the call graph
// edge a call to it made.
func installCallee(meta *metadata.Metadata, name string, body pathCallee) *metadata.CallGraphEdge {
	meta.Packages = map[string]*metadata.Package{
		"app": {Files: map[string]*metadata.File{
			"app.go": {Functions: map[string]*metadata.Function{
				name: {
					Name:            meta.StringPool.Get(name),
					Pkg:             meta.StringPool.Get("app"),
					Returns:         body.returns,
					AssignmentMap:   body.assigns,
					NakedReturn:     body.naked,
					AddressedParams: body.addressed,
					ShadowedParams:  body.shadowed,
				},
			}},
		}},
	}
	return &metadata.CallGraphEdge{
		Caller: metadata.Call{Meta: meta, Name: meta.StringPool.Get("main"), Pkg: meta.StringPool.Get("app"), RecvType: -1},
		Callee: metadata.Call{Meta: meta, Name: meta.StringPool.Get(name), Pkg: meta.StringPool.Get("app"), RecvType: -1},
	}
}

// pathCall builds `name(<bound>)`, binding the callee's parameter res.
func pathCall(meta *metadata.Metadata, name string, edge *metadata.CallGraphEdge, bound map[string]metadata.CallArgument) *metadata.CallArgument {
	call := metadata.NewCallArgument(meta)
	call.SetKind(metadata.KindCall)
	call.Fun = concatIdent(meta, name)
	call.Edge = edge
	call.ParamArgMap = bound
	return call
}

// runtimeCall builds a call expression whose value only exists at runtime:
// `strings.TrimRight(u.EscapedPath(), "/")`.
func runtimeCall(meta *metadata.Metadata, args ...*metadata.CallArgument) *metadata.CallArgument {
	call := metadata.NewCallArgument(meta)
	call.SetKind(metadata.KindCall)
	call.Fun = concatSelector(meta, "strings", "TrimRight")
	call.Args = args
	return call
}

// parenOf builds `(inner)`.
func parenOf(meta *metadata.Metadata, inner *metadata.CallArgument) *metadata.CallArgument {
	p := metadata.NewCallArgument(meta)
	p.SetKind(metadata.KindParen)
	p.X = inner
	return p
}

// rets wraps single-valued return statements.
func rets(values ...*metadata.CallArgument) [][]metadata.CallArgument {
	out := make([][]metadata.CallArgument, len(values))
	for i, v := range values {
		out[i] = []metadata.CallArgument{*v}
	}
	return out
}

// TestCallResultPath covers the ladder rung for a path built by a call
// (issue #686): `r.Group(conf.BaseUri("/api/v1"))`, where the method returns
// its argument, or a configured base path followed by it.
func TestCallResultPath(t *testing.T) {
	bound := func(meta *metadata.Metadata) map[string]metadata.CallArgument {
		return map[string]metadata.CallArgument{"res": *concatLit(meta, "/api/v1")}
	}
	cases := []struct {
		name string
		body func(meta *metadata.Metadata) pathCallee
		want string // "" means the rung must decline
	}{
		{"bare parameter or runtime base + parameter resolves to the argument", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(
				concatIdent(meta, "res"),
				concatOf(meta, runtimeCall(meta, concatLit(meta, "/")), concatIdent(meta, "res")),
			)}
		}, "/api/v1"},
		{"a field read as the base resolves too", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(
				concatIdent(meta, "res"),
				concatOf(meta, concatSelector(meta, "c", "base"), concatIdent(meta, "res")),
			)}
		}, "/api/v1"},
		{"the bare parameter alone resolves", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(concatIdent(meta, "res"))}
		}, "/api/v1"},
		{"two different literals decline", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(concatLit(meta, "/a"), concatLit(meta, "/b"))}
		}, ""},
		{"a runtime value unrelated to the parameter declines", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(concatSelector(meta, "c", "prefix"))}
		}, ""},
		{"no bare-parameter return declines", func(meta *metadata.Metadata) pathCallee {
			// The base is on every path through the body: dropping it would
			// claim a path the server never serves.
			return pathCallee{returns: rets(
				concatOf(meta, runtimeCall(meta), concatIdent(meta, "res")),
			)}
		}, ""},
		{"a constant prefix declines", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(
				concatIdent(meta, "res"),
				concatOf(meta, concatLit(meta, "/v0"), concatIdent(meta, "res")),
			)}
		}, ""},
		{"a parenthesized constant prefix declines", func(meta *metadata.Metadata) pathCallee {
			// `("/v0") + res`: the parentheses do not make the segment a
			// runtime value.
			return pathCallee{returns: rets(
				concatIdent(meta, "res"),
				concatOf(meta, parenOf(meta, concatLit(meta, "/v0")), concatIdent(meta, "res")),
			)}
		}, ""},
		{"an unclassified prefix kind declines", func(meta *metadata.Metadata) pathCallee {
			// An index expression is neither a call nor a field read; it may
			// hold anything, so it is not assumed to be runtime.
			idx := metadata.NewCallArgument(meta)
			idx.SetKind(metadata.KindIndex)
			idx.X = concatSelector(meta, "c", "parts")
			return pathCallee{returns: rets(
				concatIdent(meta, "res"),
				concatOf(meta, idx, concatIdent(meta, "res")),
			)}
		}, ""},
		{"a parenthesized runtime prefix and bare parameter resolve", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(
				parenOf(meta, concatIdent(meta, "res")),
				concatOf(meta, parenOf(meta, runtimeCall(meta)), concatIdent(meta, "res")),
			)}
		}, "/api/v1"},
		{"a prefix that is another parameter or a local declines", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(
				concatIdent(meta, "res"),
				concatOf(meta, concatIdent(meta, "base"), concatIdent(meta, "res")),
			)}
		}, ""},
		{"a prefix that reads the parameter declines", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(
				concatIdent(meta, "res"),
				concatOf(meta, runtimeCall(meta, concatIdent(meta, "res")), concatIdent(meta, "res")),
			)}
		}, ""},
		{"the parameter not last declines", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(
				concatIdent(meta, "res"),
				concatOf(meta, concatIdent(meta, "res"), runtimeCall(meta)),
			)}
		}, ""},
		{"a reassigned parameter declines", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{
				returns: rets(concatIdent(meta, "res")),
				assigns: map[string][]metadata.Assignment{"res": {assignTo(meta, "res", concatLit(meta, "/x"))}},
			}
		}, ""},
		{"a parameter whose address the body takes declines", func(meta *metadata.Metadata) pathCallee {
			// `rewrite(&res)` can write through the address without an
			// assignment, so the returned res may not be what was passed.
			return pathCallee{returns: rets(concatIdent(meta, "res")), addressed: []string{"res"}}
		}, ""},
		{"a parameter a body declaration shadows declines", func(meta *metadata.Metadata) pathCallee {
			// `var res = "/x"; return res` in a branch returns the local, and
			// a method's AssignmentMap holds no var declaration to show it.
			return pathCallee{returns: rets(concatIdent(meta, "res")), shadowed: []string{"res"}}
		}, ""},
		{"another parameter's shadow does not decline", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(concatIdent(meta, "res")), shadowed: []string{"out"}}
		}, "/api/v1"},
		{"another parameter's address does not decline", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(concatIdent(meta, "res")), addressed: []string{"out"}}
		}, "/api/v1"},
		{"a code-point conversion of the parameter declines", func(meta *metadata.Metadata) pathCallee {
			// `string(rune(n))` is the character n names, not n's digits.
			conv := metadata.NewCallArgument(meta)
			conv.SetKind(metadata.KindTypeConversion)
			conv.Args = []*metadata.CallArgument{concatIdent(meta, "res")}
			conv.Conversion = metadata.ConversionCodePoint
			return pathCallee{returns: rets(conv)}
		}, ""},
		{"a text-keeping conversion of the parameter resolves", func(meta *metadata.Metadata) pathCallee {
			conv := metadata.NewCallArgument(meta)
			conv.SetKind(metadata.KindTypeConversion)
			conv.Args = []*metadata.CallArgument{concatIdent(meta, "res")}
			return pathCallee{returns: rets(conv)}
		}, "/api/v1"},
		{"a naked return declines", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: rets(concatIdent(meta, "res")), naked: true}
		}, ""},
		{"a multi-valued return declines", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{returns: [][]metadata.CallArgument{{*concatIdent(meta, "res"), *concatIdent(meta, "err")}}}
		}, ""},
		{"no return statements decline", func(meta *metadata.Metadata) pathCallee {
			return pathCallee{}
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			meta := newTestMeta()
			b := &BasePatternMatcher{contextProvider: NewContextProvider(meta)}
			edge := installCallee(meta, "BaseUri", tc.body(meta))
			call := pathCall(meta, "BaseUri", edge, bound(meta))
			node := &pathNode{edge: edge}

			v, ok := b.callResultPath(call, node, codePos{}, 0)
			if tc.want == "" {
				if ok {
					t.Errorf("want the rung to decline, got %q", v)
				}
				return
			}
			if !ok || v != tc.want {
				t.Errorf("got (%q, %v), want (%q, true)", v, ok, tc.want)
			}
			// Frame-free (a call-site rung) reads a literal argument the same.
			if v, ok := b.callResultPath(call, nil, codePos{}, 0); !ok || v != tc.want {
				t.Errorf("frame-free: got (%q, %v), want (%q, true)", v, ok, tc.want)
			}
		})
	}
}

// TestCallResultPathArgument covers what the call site passes: the argument is
// resolved by the ladder, and a value it cannot read declines rather than
// putting a placeholder inside a resolved prefix.
func TestCallResultPathArgument(t *testing.T) {
	setup := func(bound map[string]metadata.CallArgument) (*BasePatternMatcher, *metadata.CallArgument, *metadata.CallGraphEdge) {
		meta := newTestMeta()
		b := &BasePatternMatcher{contextProvider: NewContextProvider(meta)}
		edge := installCallee(meta, "BaseUri", pathCallee{returns: rets(concatIdent(meta, "res"))})
		if bound == nil {
			bound = map[string]metadata.CallArgument{}
		}
		return b, pathCall(meta, "BaseUri", edge, bound), edge
	}

	t.Run("a concatenated argument folds", func(t *testing.T) {
		meta := newTestMeta()
		arg := concatOf(meta, concatLit(meta, "/api"), concatLit(meta, "/v1"))
		b, call, edge := setup(nil)
		call.ParamArgMap["res"] = *arg
		if v, ok := b.callResultPath(call, &pathNode{edge: edge}, codePos{}, 0); !ok || v != "/api/v1" {
			t.Errorf("got (%q, %v), want (\"/api/v1\", true)", v, ok)
		}
	})

	t.Run("an unreadable argument declines", func(t *testing.T) {
		meta := newTestMeta()
		b, call, edge := setup(nil)
		call.ParamArgMap["res"] = *concatIdent(meta, "unknown")
		if v, ok := b.callResultPath(call, &pathNode{edge: edge}, codePos{}, 0); ok {
			t.Errorf("want no value for an unreadable argument, got %q", v)
		}
		if v, ok := b.callResultPath(call, nil, codePos{}, 0); ok {
			t.Errorf("frame-free: want no value for a frame-dependent argument, got %q", v)
		}
	})

	t.Run("a call that binds nothing declines", func(t *testing.T) {
		b, call, edge := setup(nil)
		if v, ok := b.callResultPath(call, &pathNode{edge: edge}, codePos{}, 0); ok {
			t.Errorf("want no value, got %q", v)
		}
	})

	t.Run("guards", func(t *testing.T) {
		meta := newTestMeta()
		b, call, edge := setup(map[string]metadata.CallArgument{"res": *concatLit(meta, "/x")})
		if _, ok := b.callResultPath(nil, nil, codePos{}, 0); ok {
			t.Error("nil call must not resolve")
		}
		if _, ok := b.callResultPath(concatLit(meta, "/x"), nil, codePos{}, 0); ok {
			t.Error("a non-call must not resolve here")
		}
		if _, ok := b.callResultPath(call, &pathNode{edge: edge}, codePos{}, maxPathVarDepth); ok {
			t.Error("the depth bound must stop the walk")
		}
		call.Edge = nil
		if _, ok := b.callResultPath(call, nil, codePos{}, 0); ok {
			t.Error("a call with no edge and no frame to find one in must not resolve")
		}
		other := &BasePatternMatcher{contextProvider: &stubContextProvider{}}
		if _, ok := other.callResultPath(call, nil, codePos{}, 0); ok {
			t.Error("no metadata means no callee body to read")
		}
	})
}

// TestCallResultPathInLadder pins the rung where the ladder asks it: a call as
// the whole path, as an operand, and as a variable's assigned value. Before
// issue #686 each of these was a {placeholder} for the whole call.
func TestCallResultPathInLadder(t *testing.T) {
	meta := newTestMeta()
	b := &BasePatternMatcher{contextProvider: NewContextProvider(meta)}
	edge := installCallee(meta, "BaseUri", pathCallee{returns: rets(
		concatIdent(meta, "res"),
		concatOf(meta, runtimeCall(meta), concatIdent(meta, "res")),
	)})
	call := pathCall(meta, "BaseUri", edge, map[string]metadata.CallArgument{"res": *concatLit(meta, "/api/v1")})
	node := &pathNode{edge: edge}

	if path, dyn := b.resolvePathArg(call, node); path != "/api/v1" || len(dyn) != 0 {
		t.Errorf("whole path: got (%q, %v), want (\"/api/v1\", none)", path, dyn)
	}
	if path, dyn := b.resolvePathArg(concatOf(meta, call, concatLit(meta, "/items")), node); path != "/api/v1/items" || len(dyn) != 0 {
		t.Errorf("operand: got (%q, %v), want (\"/api/v1/items\", none)", path, dyn)
	}
	a := assignTo(meta, "base", call)
	if v, ok := b.assignedPathValue(&a, node, 0); !ok || v != "/api/v1" {
		t.Errorf("assigned: got (%q, %v), want (\"/api/v1\", true)", v, ok)
	}
	if v, ok := b.callSiteArgValue(call, 0); !ok || v != "/api/v1" {
		t.Errorf("call-site argument: got (%q, %v), want (\"/api/v1\", true)", v, ok)
	}

	// A callee the rule refuses keeps the placeholder, named and reported.
	two := installCallee(meta, "Pick", pathCallee{returns: rets(concatLit(meta, "/a"), concatLit(meta, "/b"))})
	pick := pathCall(meta, "Pick", two, map[string]metadata.CallArgument{"res": *concatLit(meta, "/x")})
	if path, dyn := b.resolvePathArg(pick, &pathNode{edge: two}); path != "{Pick}" || len(dyn) != 1 {
		t.Errorf("refused: got (%q, %v), want the placeholder", path, dyn)
	}
}

// TestCallEdgeAt covers finding the edge of a call recorded without one — an
// assignment's right-hand side — by its position in the enclosing function.
func TestCallEdgeAt(t *testing.T) {
	meta := newTestMeta()
	site := installCallee(meta, "BaseUri", pathCallee{})
	call := pathCall(meta, "BaseUri", nil, nil)
	call.SetPosition("app.go:10:9")

	found := &metadata.CallGraphEdge{
		Caller:   site.Caller,
		Callee:   site.Callee,
		Position: meta.StringPool.Get("app.go:10:9"),
	}
	elsewhere := &metadata.CallGraphEdge{
		Caller:   site.Caller,
		Callee:   site.Callee,
		Position: meta.StringPool.Get("app.go:20:9"),
	}
	meta.Callers = map[string][]*metadata.CallGraphEdge{site.Caller.BaseID(): {elsewhere, found}}
	node := &pathNode{edge: site}

	if got := callEdgeAt(meta, call, node); got != found {
		t.Errorf("got %v, want the edge at the call's position", got)
	}
	if got := callEdgeAt(meta, call, nil); got != nil {
		t.Error("no frame means nowhere to look")
	}
	meta.Callers[site.Caller.BaseID()] = append(meta.Callers[site.Caller.BaseID()], found)
	if got := callEdgeAt(meta, call, node); got != nil {
		t.Error("two candidates at one position are not one callee")
	}
	unnamed := pathCall(meta, "", nil, nil)
	if got := callEdgeAt(meta, unnamed, node); got != nil {
		t.Error("a call with no callee name has no edge to match")
	}
}
