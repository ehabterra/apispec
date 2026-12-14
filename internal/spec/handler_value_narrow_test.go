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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

const narrowSrc = `package main

type Handler interface{ ServeHTTP() }

type a struct{}

func (a) ServeHTTP() {}

type b struct{}

func (b) ServeHTTP() {}

type embeds struct{ Handler }

func handle(h Handler) {}

func one() {
	var h Handler = a{}
	handle(h)
}

func last() {
	h := Handler(a{})
	h = b{}
	handle(h)
}

func branch(c bool) {
	var h Handler = a{}
	if c {
		h = b{}
	}
	handle(h)
}

func param(h Handler) { handle(h) }

func fromIface(g Handler) {
	h := g
	handle(h)
}

func noMethod() {
	var h Handler = embeds{}
	handle(h)
}

func main() {
	one()
	last()
	branch(true)
	param(a{})
	fromIface(b{})
	noMethod()
}
`

// TestHandlerValueMethodKeysNarrows pins issue #793 at the resolver: an
// interface-typed local is narrowed to the value its assignment provably holds
// at the call, and keeps the fan-out to every implementer whenever that value
// is not pinned — a branch, a parameter, another interface value — never one
// implementer picked by order (golden rule #7).
func TestHandlerValueMethodKeysNarrows(t *testing.T) {
	meta := typedMeta(t, narrowSrc)
	cp := NewContextProvider(meta)
	methods := []string{"ServeHTTP"}
	both := []string{"main.a.ServeHTTP", "main.b.ServeHTTP"}

	for _, tc := range []struct {
		caller string
		want   []string
	}{
		{"one", []string{"main.a.ServeHTTP"}},
		// Every assignment dominates the call, so the last one is the value.
		{"last", []string{"main.b.ServeHTTP"}},
		{"branch", both},
		{"param", both},
		{"fromIface", both},
		// The value is concrete but declares no ServeHTTP of its own: the
		// embedded interface serves, and what it holds is unknown.
		{"noMethod", nil},
	} {
		t.Run(tc.caller, func(t *testing.T) {
			edge := handleCallIn(t, meta, tc.caller)
			got := handlerValueMethodKeys(meta, cp, methods, edge, edge.Args[0])
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// handleCallIn returns the edge of the handle call written in caller.
func handleCallIn(t *testing.T, meta *metadata.Metadata, caller string) *metadata.CallGraphEdge {
	t.Helper()
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if meta.StringPool.GetString(e.Callee.Name) == "handle" && meta.StringPool.GetString(e.Caller.Name) == caller {
			return e
		}
	}
	t.Fatalf("no handle call in %s", caller)
	return nil
}

// TestComposeAlternativeResponses pins how alternative handlers' responses
// fold together (issue #793): different bodies under one status alternate, an
// identical body stays single, and a status only one alternative sends is
// still documented.
func TestComposeAlternativeResponses(t *testing.T) {
	body := func(status int, typ string) *ResponseInfo {
		return &ResponseInfo{StatusCode: status, BodyType: typ, Schema: &Schema{Ref: "#/components/schemas/" + typ}}
	}
	acc := composeAlternativeResponses(nil, map[string]*ResponseInfo{"200": body(200, "A"), "404": body(404, "NotFound")})
	acc = composeAlternativeResponses(acc, map[string]*ResponseInfo{"200": body(200, "B"), "404": body(404, "NotFound")})
	acc = composeAlternativeResponses(acc, map[string]*ResponseInfo{"200": body(200, "A"), "201": body(201, "C")})

	ok := acc["200"]
	if ok == nil || len(ok.Schema.AnyOf) != 2 || ok.Schema.AnyOf[0].Ref != "#/components/schemas/A" || ok.Schema.AnyOf[1].Ref != "#/components/schemas/B" {
		t.Fatalf("200: want anyOf [A, B] in alternative order, got %+v", ok)
	}
	if !slices.Equal(ok.OneOfTypes, []string{"A", "B"}) {
		t.Errorf("200: OneOfTypes = %v, want [A B] so both register as components", ok.OneOfTypes)
	}
	if nf := acc["404"]; nf == nil || nf.Schema.Ref != "#/components/schemas/NotFound" || len(nf.Schema.AnyOf) != 0 {
		t.Errorf("404: the body both alternatives send must stay single, got %+v", nf)
	}
	if c := acc["201"]; c == nil || c.BodyType != "C" {
		t.Errorf("201: a status one alternative sends must be documented, got %+v", c)
	}
}
