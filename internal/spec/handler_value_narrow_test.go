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
	"strings"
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

// Each alternative is a whole handler's pairing, already composed: the merge
// must be member by member and per media type, or a member one side shares
// with the other hides the rest of that side.
func TestComposeAlternativeResponseMembers(t *testing.T) {
	ref := func(typ string) *Schema { return &Schema{Ref: "#/components/schemas/" + typ} }
	composed := func(types ...string) *ResponseInfo {
		r := &ResponseInfo{StatusCode: 200, ContentType: "application/json", BodyType: types[0], OneOfTypes: types, Schema: &Schema{}}
		for _, typ := range types {
			r.Schema.AnyOf = append(r.Schema.AnyOf, ref(typ))
		}
		return r
	}
	refsOf := func(s *Schema) []string {
		var out []string
		for _, m := range append([]*Schema{s}, s.AnyOf...) {
			if m.Ref != "" {
				out = append(out, strings.TrimPrefix(m.Ref, "#/components/schemas/"))
			}
		}
		return out
	}
	for _, tc := range []struct {
		name      string
		cur, next *ResponseInfo
	}{
		{"same primary type", composed("A", "B"), composed("A", "C")},
		{"overlapping member", composed("A", "B"), composed("B", "C")},
	} {
		got := composeAlternativeResponse(tc.cur, tc.next)
		if refs := refsOf(got.Schema); !slices.Equal(refs, []string{"A", "B", "C"}) {
			t.Errorf("%s: want anyOf [A B C], got %v", tc.name, refs)
		}
		if !slices.Equal(got.OneOfTypes, []string{"A", "B", "C"}) {
			t.Errorf("%s: OneOfTypes = %v, want [A B C]", tc.name, got.OneOfTypes)
		}
	}

	// JSON A from one handler, XML B from the other: B is an XML
	// representation, not a JSON alternative.
	jsonA := &ResponseInfo{StatusCode: 200, ContentType: "application/json", BodyType: "A", Schema: ref("A")}
	xmlB := &ResponseInfo{StatusCode: 200, ContentType: "application/xml", BodyType: "B", Schema: ref("B")}
	got := composeAlternativeResponse(jsonA, xmlB)
	if got.Schema.Ref != "#/components/schemas/A" || len(got.Schema.AnyOf) != 0 {
		t.Errorf("media: JSON must stay A alone, got %+v", got.Schema)
	}
	if x := got.Alternates["application/xml"]; x == nil || x.Ref != "#/components/schemas/B" {
		t.Errorf("media: want XML B as an alternate, got %v", got.Alternates)
	}
	if !slices.Equal(got.OneOfTypes, []string{"A", "B"}) {
		t.Errorf("media: OneOfTypes = %v, want [A B]", got.OneOfTypes)
	}
	// The same Go type under a second media type is still a second
	// representation.
	xmlA := &ResponseInfo{StatusCode: 200, ContentType: "application/xml", BodyType: "A", Schema: ref("A")}
	if got := composeAlternativeResponse(jsonA, xmlA); got.Alternates["application/xml"] == nil {
		t.Errorf("media: XML A dropped beside JSON A, got %+v", got)
	}
	// Equal bodies stay one body.
	if got := composeAlternativeResponse(jsonA, &ResponseInfo{StatusCode: 200, ContentType: "application/json", BodyType: "A", Schema: ref("A")}); len(got.Schema.AnyOf) != 0 || len(got.OneOfTypes) != 0 {
		t.Errorf("equal bodies must not compose, got %+v", got)
	}
	// A bare scalar is a resolved body: its media type stays beside the
	// other's. The generic object fallback still adds nothing.
	jsonText := &ResponseInfo{StatusCode: 202, ContentType: "application/json", BodyType: "string", Schema: &Schema{Type: "string"}}
	xmlText := &ResponseInfo{StatusCode: 202, ContentType: "application/xml", BodyType: "string", Schema: &Schema{Type: "string"}}
	if got := composeAlternativeResponse(jsonText, xmlText); got.Schema.Type != "string" || got.Alternates["application/xml"] == nil {
		t.Errorf("scalar: want JSON and XML strings, got %+v", got)
	}
	fallback := &ResponseInfo{StatusCode: 202, ContentType: "application/xml", BodyType: "interface{}", Schema: &Schema{Type: "object"}}
	if got := composeAlternativeResponse(jsonText, fallback); got.Schema.Type != "string" || len(got.Alternates) != 0 {
		t.Errorf("fallback: the object fallback must add nothing to a scalar, got %+v", got)
	}
	// A typed map beside a scalar under one media type: both stay, in either
	// order.
	jsonMap := &ResponseInfo{StatusCode: 202, ContentType: "application/json", BodyType: "map[string]string", Schema: &Schema{Type: "object", AdditionalProperties: &Schema{Type: "string"}}}
	for _, pair := range [][2]*ResponseInfo{{jsonText, jsonMap}, {jsonMap, jsonText}} {
		got := composeAlternativeResponse(pair[0], pair[1])
		var hasMap, hasString bool
		for _, m := range append([]*Schema{got.Schema}, got.Schema.AnyOf...) {
			hasMap = hasMap || (m.Type == "object" && m.AdditionalProperties != nil)
			hasString = hasString || m.Type == "string"
		}
		if !hasMap || !hasString {
			t.Errorf("map: want the map and the string composed, got %+v", got.Schema)
		}
	}
}

func TestAlternativeBodyResolved(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    *ResponseInfo
		want bool
	}{
		{"nil", nil, false},
		{"no schema", &ResponseInfo{}, false},
		{"object fallback", &ResponseInfo{Schema: &Schema{Type: "object"}}, false},
		{"string", &ResponseInfo{Schema: &Schema{Type: "string"}}, true},
		{"binary", &ResponseInfo{Schema: &Schema{Type: "string", Format: "binary"}}, true},
		{"integer", &ResponseInfo{Schema: &Schema{Type: "integer"}}, true},
		{"ref", &ResponseInfo{Schema: &Schema{Ref: "#/components/schemas/A"}}, true},
		{"typed map", &ResponseInfo{Schema: &Schema{Type: "object", AdditionalProperties: &Schema{Type: "string"}}}, true},
		{"any map", &ResponseInfo{Schema: &Schema{Type: "object", AdditionalProperties: &Schema{}}}, true},
		{"empty schema", &ResponseInfo{Schema: &Schema{}}, false},
	} {
		if got := alternativeBodyResolved(tc.r); got != tc.want {
			t.Errorf("%s: alternativeBodyResolved = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Headers merge apart from the body: an equal body must not drop the other
// handler's headers, and a value they disagree on is no one's example.
func TestComposeAlternativeResponseHeaders(t *testing.T) {
	write := func(name, example string, line int) ResponseHeaderWrite {
		return ResponseHeaderWrite{Name: name, Example: example, origins: []headerSetAt{{top: codePos{file: "h.go", line: line}, example: example}}}
	}
	a := &ResponseInfo{StatusCode: 200, BodyType: "A", Schema: &Schema{Ref: "#/components/schemas/A"},
		Headers: map[string]ResponseHeaderWrite{"X-Mode": write("X-Mode", "a", 1), "X-Same": write("X-Same", "s", 2)}}
	b := &ResponseInfo{StatusCode: 200, BodyType: "A", Schema: &Schema{Ref: "#/components/schemas/A"},
		Headers: map[string]ResponseHeaderWrite{"X-Mode": write("X-Mode", "b", 3), "X-Same": write("X-Same", "s", 4), "X-Only-B": write("X-Only-B", "1", 5)}}
	got := composeAlternativeResponse(a, b)
	if h, ok := got.Headers["X-Mode"]; !ok || h.Example != "" {
		t.Errorf("X-Mode: want documented with no example, got %+v (ok=%v)", h, ok)
	}
	if h := got.Headers["X-Same"]; h.Example != "s" {
		t.Errorf("X-Same: an agreed value keeps its example, got %q", h.Example)
	}
	if _, ok := got.Headers["X-Only-B"]; !ok {
		t.Errorf("X-Only-B: a header only the second handler sets was dropped, got %v", got.Headers)
	}
	if len(a.Headers) != 2 || a.Headers["X-Mode"].Example != "a" {
		t.Errorf("the first alternative's headers were mutated: %v", a.Headers)
	}
}

func TestTakesAddressOf(t *testing.T) {
	meta := &metadata.Metadata{StringPool: metadata.NewStringPool()}
	ident := func(name string) *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(metadata.KindIdent)
		a.SetName(name)
		return a
	}
	addr := func(x *metadata.CallArgument) *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(metadata.KindUnary)
		a.SetValue("&")
		a.X = x
		return a
	}
	sel := func(x *metadata.CallArgument) *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(metadata.KindSelector)
		a.X = x
		a.Sel = ident("f")
		return a
	}
	call := func(args ...*metadata.CallArgument) *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(metadata.KindCall)
		a.Fun = ident("wrap")
		a.Args = args
		return a
	}
	for _, tc := range []struct {
		name string
		arg  *metadata.CallArgument
		want bool
	}{
		{"&h", addr(ident("h")), true},
		{"&h.f", addr(sel(ident("h"))), true},
		{"wrap(&h)", call(addr(ident("h"))), true},
		{"h", ident("h"), false},
		{"&other", addr(ident("other")), false},
		{"&other.h", addr(sel(ident("other"))), false},
		{"wrap(h)", call(ident("h")), false},
	} {
		if got := takesAddressOf(tc.arg, "h"); got != tc.want {
			t.Errorf("%s: takesAddressOf = %v, want %v", tc.name, got, tc.want)
		}
	}
}
