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
	"fmt"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// TestMountStripWrapper_HandlerParamAndReturnedRouter covers issue #1249:
// a router hidden behind an interface type such as net/http.Handler — either as
// a helper's parameter or as a function's declared return type — is still
// recognized as a router by MountPatternMatcherImpl when the underlying value
// resolves unambiguously to one, while non-routers and ambiguous shapes stay
// declined.
func TestMountStripWrapper_HandlerParamAndReturnedRouter(t *testing.T) {
	meta := exSweepMeta()
	const (
		ginEngine = "*github.com/gin-gonic/gin.Engine"
		file      = "main.go"
	)
	pool := meta.StringPool

	typedIdent := func(name, typ string) *metadata.CallArgument {
		a := sweepIdent(meta, name)
		a.SetType(typ)
		return a
	}
	identCall := func(name, typ string, args ...*metadata.CallArgument) *metadata.CallArgument {
		fun := sweepIdent(meta, name)
		fun.SetPkg("app")
		c := metadata.NewCallArgument(meta)
		c.SetKind(metadata.KindCall)
		c.SetType(typ)
		c.Fun = fun
		c.Args = args
		return c
	}
	selCall := func(pkg, fn, typ string, args ...*metadata.CallArgument) *metadata.CallArgument {
		sel := sweepIdent(meta, fn)
		sel.SetPkg(pkg)
		fun := metadata.NewCallArgument(meta)
		fun.SetKind(metadata.KindSelector)
		fun.Sel = sel
		c := metadata.NewCallArgument(meta)
		c.SetKind(metadata.KindCall)
		c.SetType(typ)
		c.Fun = fun
		c.Args = args
		return c
	}
	strip := func(prefix string, inner *metadata.CallArgument) *metadata.CallArgument {
		return selCall("net/http", "StripPrefix", "net/http.Handler", sweepLit(meta, `"`+prefix+`"`), inner)
	}
	wrapH := func(inner *metadata.CallArgument) *metadata.CallArgument {
		return selCall("github.com/gin-gonic/gin", "WrapH", "github.com/gin-gonic/gin.HandlerFunc", inner)
	}
	fileServer := func() *metadata.CallArgument {
		return selCall("net/http", "FileServer", "net/http.Handler", sweepLit(meta, `"."`))
	}
	nilArg := func() metadata.CallArgument {
		a := sweepIdent(meta, "nil")
		return *a
	}
	assign := func(line int, v *metadata.CallArgument) metadata.Assignment {
		return metadata.Assignment{Value: *v, Position: pool.Get(fmt.Sprintf("%s:%d:2", file, line))}
	}

	paramIdent := func(name string) *metadata.CallArgument {
		a := typedIdent(name, "net/http.Handler")
		a.Param = true
		return a
	}

	meta.Packages = map[string]*metadata.Package{
		"app": {Files: map[string]*metadata.File{
			file: {Functions: map[string]*metadata.Function{
				"main": {Position: pool.Get(file + ":1:1"), EndLine: 200},
				"versioned": {
					Position: pool.Get(file + ":20:1"),
					EndLine:  40,
					Signature: metadata.CallArgument{
						Args: []*metadata.CallArgument{paramIdent("sub")},
					},
				},
				"outer": {
					Position: pool.Get(file + ":45:1"),
					EndLine:  60,
					Signature: metadata.CallArgument{
						Args: []*metadata.CallArgument{paramIdent("sub")},
					},
				},
				"condOverwrite": {
					Position: pool.Get(file + ":65:1"),
					EndLine:  85,
					Signature: metadata.CallArgument{
						Args: []*metadata.CallArgument{paramIdent("sub")},
					},
					AssignmentMap: map[string][]metadata.Assignment{
						"sub": {assign(70, fileServer())},
					},
					Blocks: []metadata.Block{{
						Kind:      metadata.BlockIf,
						StartLine: 69, StartCol: 2,
						EndLine: 71, EndCol: 3,
						Group: 1,
					}},
				},
				// Returns a concrete *gin.Engine behind http.Handler.
				"users": {
					Returns: [][]metadata.CallArgument{{*typedIdent("e", ginEngine)}},
				},
				// Returns a router via another helper returning http.Handler.
				"usersChain": {
					Returns: [][]metadata.CallArgument{{*identCall("users", "net/http.Handler")}},
				},
				// Returns a router through a local http.Handler variable.
				"usersViaLocal": {
					Returns: [][]metadata.CallArgument{{*typedIdent("out", "net/http.Handler")}},
					AssignmentMap: map[string][]metadata.Assignment{
						"out": {assign(102, typedIdent("e", ginEngine))},
					},
				},
				// Early return nil alongside concrete router return.
				"usersOrNil": {
					Returns: [][]metadata.CallArgument{
						{nilArg()},
						{*typedIdent("e", ginEngine)},
					},
				},
				// Ambiguous: router on one branch, FileServer on another.
				"maybe": {
					Returns: [][]metadata.CallArgument{
						{*typedIdent("e", ginEngine)},
						{*fileServer()},
					},
				},
				// Naked return: cannot trust Returns alone.
				"nakedUsers": {
					NakedReturn: true,
					Returns:     [][]metadata.CallArgument{{*typedIdent("e", ginEngine)}},
				},
				// Deferred closure may rewrite result slot 0.
				"rewrittenUsers": {
					Returns:       [][]metadata.CallArgument{{*typedIdent("e", ginEngine)}},
					InterfaceVars: &metadata.InterfaceVars{RewrittenResults: []int{0}},
				},
				// Local variable is unset (declared without initializer).
				"unsetLocal": {
					Returns: [][]metadata.CallArgument{{*typedIdent("out", "net/http.Handler")}},
					LocalDecls: map[string]metadata.LocalDecl{
						"out": {Unset: true},
					},
					AssignmentMap: map[string][]metadata.Assignment{
						"out": {assign(120, typedIdent("e", ginEngine))},
					},
				},
				// Middleware that returns its parameter: must NOT be taken for a
				// router on its own so handlerWalk inspects its argument.
				"logged": {
					Signature: metadata.CallArgument{
						Args: []*metadata.CallArgument{paramIdent("next")},
					},
					Returns: [][]metadata.CallArgument{{*paramIdent("next")}},
				},
				// Always returns a non-router.
				"staticFiles": {
					Returns: [][]metadata.CallArgument{{*fileServer()}},
				},
			}},
		}},
	}

	ginCfg := DefaultGinConfig()
	var ginStripMount *MountPatternMatcherImpl
	for _, p := range ginCfg.Framework.MountPatterns {
		if len(p.StripWrappers) > 0 {
			ginStripMount = NewMountPatternMatcher(p, ginCfg, NewContextProvider(meta))
			break
		}
	}
	if ginStripMount == nil {
		t.Fatal("missing stripped mount pattern in DefaultGinConfig")
	}

	anyEdge := func(caller string, line int, path string, handler *metadata.CallArgument) *metadata.CallGraphEdge {
		return sweepEdge(meta, caller, "app", "Any", "github.com/gin-gonic/gin", "*Engine",
			fmt.Sprintf("%s:%d:2", file, line), sweepLit(meta, `"`+path+`"`), handler)
	}
	callHelper := func(caller, callee string, line int, arg *metadata.CallArgument) *metadata.CallGraphEdge {
		e := sweepEdge(meta, caller, "app", callee, "app", "", fmt.Sprintf("%s:%d:2", file, line), arg)
		e.ParamArgMap = map[string]metadata.CallArgument{"sub": *arg}
		return e
	}
	withParent := func(child, parent *TrackerNode) *TrackerNode {
		child.Parent = parent
		return child
	}

	t.Run("returned http.Handler functions", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			inner      *metadata.CallArgument
			wantMount  bool
			wantRouter string
		}{
			{"direct return of router", identCall("users", "net/http.Handler"), true, ""},
			{"chained http.Handler helper", identCall("usersChain", "net/http.Handler"), true, ""},
			{"return through local http.Handler", identCall("usersViaLocal", "net/http.Handler"), true, ""},
			{"early return nil plus router", identCall("usersOrNil", "net/http.Handler"), true, ""},
			{"middleware around returned router unwraps to inner call", identCall("logged", "net/http.Handler", identCall("users", "net/http.Handler")), true, ""},
			{"middleware around concrete router keeps router ident", identCall("logged", "net/http.Handler", typedIdent("r", ginEngine)), true, "r"},
			{"non-router function", identCall("staticFiles", "net/http.Handler"), false, ""},
			{"ambiguous router or non-router return", identCall("maybe", "net/http.Handler"), false, ""},
			{"naked return declined", identCall("nakedUsers", "net/http.Handler"), false, ""},
			{"rewritten result slot declined", identCall("rewrittenUsers", "net/http.Handler"), false, ""},
			{"unset local declined", identCall("unsetLocal", "net/http.Handler"), false, ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				node := sweepNode(anyEdge("main", 150, "/d/*p", wrapH(strip("/d", tc.inner))))
				if got := ginStripMount.MatchNode(node); got != tc.wantMount {
					t.Fatalf("MatchNode = %v, want %v", got, tc.wantMount)
				}
				if !tc.wantMount {
					return
				}
				info := ginStripMount.ExtractMount(node)
				if info.Path != "/d" {
					t.Errorf("Path = %q, want /d", info.Path)
				}
				if tc.wantRouter != "" && (info.RouterArg == nil || info.RouterArg.GetName() != tc.wantRouter) {
					t.Errorf("RouterArg = %v, want %q", info.RouterArg, tc.wantRouter)
				}
			})
		}
	})

	t.Run("helper parameter with http.Handler type", func(t *testing.T) {
		versionedAny := func(inner *metadata.CallArgument) *metadata.CallGraphEdge {
			return anyEdge("versioned", 25, "/v/*p", wrapH(strip("/v", inner)))
		}
		for _, tc := range []struct {
			name      string
			node      *TrackerNode
			wantMount bool
		}{
			{
				name:      "caller passes concrete router",
				node:      withParent(sweepNode(versionedAny(paramIdent("sub"))), sweepNode(callHelper("main", "versioned", 160, typedIdent("u", ginEngine)))),
				wantMount: true,
			},
			{
				name:      "caller passes http.Handler function returning router",
				node:      withParent(sweepNode(versionedAny(paramIdent("sub"))), sweepNode(callHelper("main", "versioned", 161, identCall("users", "net/http.Handler")))),
				wantMount: true,
			},
			{
				name:      "caller passes non-router FileServer",
				node:      withParent(sweepNode(versionedAny(paramIdent("sub"))), sweepNode(callHelper("main", "versioned", 162, fileServer()))),
				wantMount: false,
			},
			{
				name: "two-hop parameter forwarding",
				node: withParent(
					sweepNode(versionedAny(paramIdent("sub"))),
					withParent(
						sweepNode(callHelper("outer", "versioned", 50, paramIdent("sub"))),
						sweepNode(callHelper("main", "outer", 163, identCall("users", "net/http.Handler"))),
					),
				),
				wantMount: true,
			},
			{
				name:      "stacked StripPrefix across helper boundary declined",
				node:      withParent(sweepNode(versionedAny(paramIdent("sub"))), sweepNode(callHelper("main", "versioned", 164, strip("/inner", identCall("users", "net/http.Handler"))))),
				wantMount: false,
			},
			{
				name:      "two routers passed in one argument declined",
				node:      withParent(sweepNode(versionedAny(paramIdent("sub"))), sweepNode(callHelper("main", "versioned", 165, identCall("either", "net/http.Handler", typedIdent("a", ginEngine), typedIdent("b", ginEngine))))),
				wantMount: false,
			},
			{
				name:      "conditionally overwritten parameter declined",
				node:      withParent(sweepNode(anyEdge("condOverwrite", 75, "/v/*p", wrapH(strip("/v", paramIdent("sub"))))), sweepNode(callHelper("main", "condOverwrite", 166, identCall("users", "net/http.Handler")))),
				wantMount: false,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got := ginStripMount.MatchNode(tc.node); got != tc.wantMount {
					t.Fatalf("MatchNode = %v, want %v", got, tc.wantMount)
				}
				if !tc.wantMount {
					return
				}
				info := ginStripMount.ExtractMount(tc.node)
				if info.Path != "/v" {
					t.Errorf("Path = %q, want /v", info.Path)
				}
				if info.RouterArg == nil || info.RouterArg.GetName() != "sub" {
					t.Errorf("RouterArg = %v, want parameter ident \"sub\" in helper frame", info.RouterArg)
				}
			})
		}
	})

	t.Run("non-stripped gated mount with parameter", func(t *testing.T) {
		pattern := MountPattern{
			CallRegex:          `^Use$`,
			PathFromArg:        true,
			RouterFromArg:      true,
			PathArgIndex:       0,
			RouterArgIndex:     1,
			IsMount:            true,
			RouterArgTypeRegex: mountableRouterTypeRegex,
		}
		m := NewMountPatternMatcher(pattern, &APISpecConfig{}, NewContextProvider(meta))

		useEdge := sweepEdge(meta, "versioned", "app", "Use", "example.com/r", "*App", file+":30:2", sweepLit(meta, `"/v"`), paramIdent("sub"))
		mounted := withParent(sweepNode(useEdge), sweepNode(callHelper("main", "versioned", 170, identCall("users", "net/http.Handler"))))
		if !m.MatchNode(mounted) {
			t.Error("expected non-stripped gated mount to match when parameter resolves to a router")
		}
		plain := withParent(sweepNode(useEdge), sweepNode(callHelper("main", "versioned", 171, fileServer())))
		if m.MatchNode(plain) {
			t.Error("expected non-stripped gated mount to decline non-router parameter")
		}
	})
}
