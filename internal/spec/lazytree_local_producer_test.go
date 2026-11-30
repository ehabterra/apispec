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
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// localProducerSrc is issue #649's shape: two handlers registered as values —
// nothing calls them, so their locals have no assignment link — share the
// producer requestValues, and only getItem hands its value to readVerbose.
const localProducerSrc = `package main

type Values map[string][]string

func (v Values) Get(k string) string { return "" }

// Source is an interface so Parse has no body, as url.ParseQuery has none to
// the analysis: the origin trace stops at the Parse call inside requestValues.
type Source interface{ Parse(q string) (Values, error) }

type Req struct {
	Raw string
	Src Source
}

type Mux interface{ Handle(p string, h func(*Req)) }

func NewMux() Mux { return nil }

func requestValues(r *Req) Values {
	v, _ := r.Src.Parse(r.Raw)
	return v
}

func readVerbose(values Values) { _ = values.Get("verbose") }

func listItems(r *Req) {
	v := requestValues(r)
	_ = v
}

func getItem(r *Req) {
	v := requestValues(r)
	readVerbose(v)
}

func literal(r *Req) {
	v := Values{}
	readVerbose(v)
}

func reassigned(r *Req) {
	v := requestValues(r)
	v = requestValues(r)
	readVerbose(v)
}

func param(v Values) { readVerbose(v) }

func aliased(r *Req) {
	base := requestValues(r)
	v := base
	readVerbose(v)
}

func aliasedParam(base Values) {
	v := base
	readVerbose(v)
}

func main() {
	m := NewMux()
	m.Handle("/items", listItems)
	m.Handle("/items/{id}", getItem)
}
`

// TestLazyTreeBoundCallsStayInTheBindingInvocation covers issue #649 at the
// tracker layer. getItem's binding moves readVerbose's values.Get under the
// value's producer, the Parse call inside requestValues — a node every
// invocation of requestValues has a copy of. The call must hang only beneath
// the copy in getItem's invocation, never beneath listItems' copy, and still
// be reached once from getItem.
func TestLazyTreeBoundCallsStayInTheBindingInvocation(t *testing.T) {
	meta := localProducerMeta(t)
	tree := NewLazyTree(meta, metadata.TrackerLimits{
		MaxNodesPerTree: 10000, MaxChildrenPerNode: 100, MaxArgsPerFunction: 100,
		MaxNestedArgsDepth: 10, MaxRecursionDepth: 100,
	})

	// handler: the handler argument the node sits beneath; underParse: the
	// node is beneath a Parse call.
	gets := map[string]int{}
	parses := map[string]int{}
	var walk func(n TrackerNodeInterface, handler string, underParse bool, depth int)
	walk = func(n TrackerNodeInterface, handler string, underParse bool, depth int) {
		if depth > 20 {
			return
		}
		if a := n.GetArgument(); a != nil && (a.GetName() == "listItems" || a.GetName() == "getItem") {
			handler = a.GetName()
		}
		if e := n.GetEdge(); e != nil && n.GetArgument() == nil {
			switch getString(meta, e.Callee.Name) {
			case "Parse":
				parses[handler]++
				underParse = true
			case "Get":
				if !underParse {
					t.Errorf("values.Get under %s sits outside the producer the binding moved it to", handler)
				}
				gets[handler]++
			}
		}
		for _, c := range n.GetChildren() {
			walk(c, handler, underParse, depth+1)
		}
	}
	for _, root := range tree.GetRoots() {
		walk(root, "", false, 0)
	}
	if parses["listItems"] == 0 || parses["getItem"] == 0 {
		t.Fatalf("each handler must reach its own copy of the producer: %v", parses)
	}
	if gets["getItem"] != 1 {
		t.Errorf("values.Get reached %d times from getItem, want 1", gets["getItem"])
	}
	if gets["listItems"] != 0 {
		t.Errorf("values.Get reached %d times from listItems, which never calls readVerbose", gets["listItems"])
	}
}

// TestLocalProducerHonestCases covers what localProducer says of a local that
// holds no one call's result: no producer, rather than the origin trace's guess
// into another body (golden rule #7). A parameter is not a local at all, and an
// alias names the local it copies instead of answering for it.
func TestLocalProducerHonestCases(t *testing.T) {
	meta := localProducerMeta(t)
	tree := NewLazyTree(meta, metadata.TrackerLimits{MaxArgsPerFunction: 100})
	cases := map[string]struct {
		local, producer bool
		alias           string
	}{
		"getItem":      {local: true, producer: true},
		"literal":      {local: true},
		"reassigned":   {local: true},
		"param":        {},
		"aliased":      {local: true, alias: "base"},
		"aliasedParam": {local: true, alias: "base"},
	}
	for fn, want := range cases {
		var caller *metadata.Call
		for i := range meta.CallGraph {
			if e := &meta.CallGraph[i]; getString(meta, e.Caller.Name) == fn && getString(meta, e.Callee.Name) == "readVerbose" {
				caller = &e.Caller
			}
		}
		if caller == nil {
			t.Fatalf("%s: no readVerbose call", fn)
		}
		e, _, alias, local := tree.localProducer("v", caller)
		if local != want.local || (e != nil) != want.producer || alias != want.alias {
			t.Errorf("%s: localProducer = (edge %v, alias %q, local %v), want producer %v, alias %q, local %v",
				fn, e != nil, alias, local, want.producer, want.alias, want.local)
		}
		if e != nil && getString(meta, e.Callee.Name) != "requestValues" {
			t.Errorf("%s: producer %s, want the caller's own requestValues call", fn, e.Callee.ID())
		}
	}

	// The local an alias copies answers for it: a call's result in aliased, a
	// parameter (not a local) in aliasedParam.
	for fn, want := range map[string]bool{"aliased": true, "aliasedParam": false} {
		var caller *metadata.Call
		for i := range meta.CallGraph {
			if e := &meta.CallGraph[i]; getString(meta, e.Caller.Name) == fn && getString(meta, e.Callee.Name) == "readVerbose" {
				caller = &e.Caller
			}
		}
		e, _, _, local := tree.localProducer("base", caller)
		if local != want || (e != nil) != want {
			t.Errorf("%s: localProducer(base) = (edge %v, local %v), want producer and local %v", fn, e != nil, local, want)
		}
	}
}

// localProducerMeta type-checks localProducerSrc. The package gets no import
// path so the metadata's file key is the parsed file's own name: the callee
// body lookup that records a helper's assignments on its call edges (the
// producer link the binding follows) finds the file only then.
func localProducerMeta(t *testing.T) *metadata.Metadata {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", localProducerSrc, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	if _, err := (&types.Config{}).Check("main", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	meta := metadata.GenerateMetadata(map[string]map[string]*ast.File{"main": {"main.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"main": ""}, fset)
	meta.BuildCallGraphMaps()
	return meta
}
