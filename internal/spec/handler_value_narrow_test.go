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

func handle(h Handler) bool { return h != nil }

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

type never struct{}

func (never) ServeHTTP() {}

func pick(c bool) Handler {
	if c {
		return a{}
	}
	return b{}
}

func pickLocal(c bool) Handler {
	h := pick(c)
	return h
}

func pickNil(c bool) (Handler, error) {
	if c {
		return nil, nil
	}
	return b{}, nil
}

func forward(c bool) (Handler, error) { return pickNil(c) }

func naked(c bool) (h Handler) {
	h = a{}
	return
}

func deferred() (h Handler) {
	defer func() { h = b{} }()
	return a{}
}

func recursive(n int) Handler {
	if n > 0 {
		return recursive(n - 1)
	}
	return a{}
}

func same(h Handler) Handler { return h }

func orA(h Handler) Handler {
	if h == nil {
		h = a{}
	}
	return h
}

func kept(h Handler) Handler {
	store(&h)
	return h
}

func store(*Handler) {}

type box struct{ h Handler }

func (box) make() Handler { return b{} }

type maker interface{ make() Handler }

var pkgVar Handler = a{}

func branchOnly(c bool) {
	var h Handler
	if c {
		h = a{}
	} else {
		h = b{}
	}
	handle(h)
}

func overwritten(c bool) {
	var h Handler = never{}
	h = a{}
	if c {
		h = b{}
	}
	handle(h)
}

func below() {
	var h Handler = a{}
	handle(h)
	h = b{}
}

func belowInLoop() {
	var h Handler = a{}
	for i := 0; i < 2; i++ {
		handle(h)
		h = b{}
	}
}

func resetInLoop() {
	var h Handler
	for i := 0; i < 2; i++ {
		h = a{}
		handle(h)
		h = b{}
	}
}

func loopPost() {
	var h Handler = a{}
	for i := 0; i < 2; h = (b{}) {
		handle(h)
		i++
	}
}

func loopPostReads() {
	var h Handler = a{}
	for i := 0; i < 2; handle(h) {
		h = b{}
		i++
	}
}

func loopPostReadsOwn() {
	for i := 0; i < 2; i++ {
		var h Handler = a{}
		for j := 0; j < 2; handle(h) {
			j++
		}
		h = never{}
	}
}

func loopCondReads() {
	var h Handler = a{}
	for i := 0; i < 2 && handle(h); i++ {
		h = b{}
	}
}

func nilShadowed() { handle(pickNamedNil()) }

func pickNamedNil() Handler {
	var nil Handler = b{}
	return nil
}

func nilTyped() { handle(pickTypedNil()) }

func pickTypedNil() Handler {
	type nil interface{ ServeHTTP() }
	{
		var nil nil = b{}
		return nil
	}
}

func otherArm(c bool) {
	var h Handler = a{}
	if c {
		h = b{}
		return
	}
	handle(h)
}

func closureWrite() {
	var h Handler = a{}
	func() { h = b{} }()
	handle(h)
}

func closureWriteAbove() {
	var h Handler
	swap := func() { h = b{} }
	h = a{}
	swap()
	handle(h)
}

func closureRead() {
	var h Handler = a{}
	reg := func() { handle(h) }
	h = b{}
	reg()
}

func callResult()      { handle(pick(true)) }
func callLocal()       { handle(pickLocal(true)) }
func callSame()        { handle(same(b{})) }
func callOr()          { handle(orA(b{})) }
func callKept()        { handle(kept(b{})) }
func callNaked()       { handle(naked(true)) }
func callDeferred()    { handle(deferred()) }
func callRecursive()   { handle(recursive(2)) }
func callMethod()      { handle(box{}.make()) }
func callDispatch()    { var m maker = box{}; handle(m.make()) }
func callFuncVar()     { pick := func(bool) Handler { return a{} }; handle(pick(true)) }
func callFuncParam(pick func(bool) Handler) { handle(pick(true)) }
func fieldRead(x box) { h := x.h; handle(h) }
func pkgRead()         { handle(pkgVar) }
func converted()       { h := (Handler)(b{}); handle(h) }

func tuple() {
	h, _ := forward(true)
	handle(h)
}

func addressed() {
	var h Handler = a{}
	p := &h
	*p = b{}
	handle(h)
}

func ranged() {
	for _, h := range []Handler{a{}, b{}} {
		handle(h)
	}
}

func redeclared(c bool) {
	var h Handler = a{}
	if c {
		h = b{}
	}
	{
		var h Handler = never{}
		same(h)
	}
	handle(h)
}

func halfRead(c bool) {
	var h Handler = a{}
	if c {
		h = embeds{}
	}
	handle(h)
}

func copied(c bool) {
	var g Handler = a{}
	h := g
	if c {
		h = pick(c)
	}
	handle(h)
}

func (box) method(c bool) {
	var h Handler = a{}
	if c {
		h = b{}
	}
	handle(h)
}

func noMethod() {
	var h Handler = embeds{}
	handle(h)
}

// wrap holds its argument in a value with no body to read, as a middleware's
// func does.
func wrap(h Handler) Handler { return embeds{h} }

func wrapEither(g, h Handler) Handler {
	if g == nil {
		return embeds{h}
	}
	return embeds{same(g)}
}

// wrapFirst is given a handler it has no use for.
func wrapFirst(g, h Handler) Handler { return embeds{same(g)} }

// wrapFirstOf is wrapFirst with any number of them.
func wrapFirstOf(g Handler, rest ...Handler) Handler { return embeds{same(g)} }

func wrapAnyOf(g Handler, rest ...Handler) Handler {
	if g == nil {
		return embeds{rest[0]}
	}
	return embeds{same(g)}
}

func wrapBlanks(_, g Handler, _ ...Handler) Handler { return embeds{same(g)} }

func wrapSecond(g, h Handler) Handler { return embeds{same(h)} }

func two(g, h Handler) (Handler, Handler) { return g, h }

func (box) wrapSecond(g, h Handler) Handler { return embeds{same(h)} }

func (box) first(g, h Handler) Handler { return g }

func (box) wrapFirst(g, h Handler) Handler { return embeds{same(g)} }

func dropFirst(g Handler, rest ...Handler) Handler { return embeds{rest[0]} }

func (box) dropFirst(g Handler, rest ...Handler) Handler { return embeds{rest[0]} }

func (box) dropBlank(_ Handler, rest ...Handler) Handler { return embeds{rest[0]} }

func (box) dropRest(g Handler, _ ...Handler) Handler { return embeds{same(g)} }

func (box) dropBlanks(_ Handler, g Handler, _ ...Handler) Handler { return embeds{same(g)} }

func wrapNamed(g, _ Handler) Handler { return embeds{same(g)} }

func wrapHeld(h Handler) Handler { return wrapBox(box{h: h}) }

func wrapBox(x box) Handler { return embeds{x.h} }

func first(g, h Handler) Handler { return g }

func fresh(h Handler) Handler { return a{} }

func wrapMore(n int, h Handler) Handler {
	if n > 0 {
		return wrapMore(n-1, wrap(h))
	}
	return h
}

func wrapVar()                         { h := wrap(b{}); handle(h) }
func wrapParam(f func(Handler) Handler) { h := f(b{}); handle(h) }
func wrapInside()                      { h := wrapHeld(b{}); handle(h) }
func wrapTwice()                       { h := wrap(wrap(b{})); handle(h) }
func wrapBoth()                        { h := wrapEither(a{}, b{}); handle(h) }
func wrapUnread()                      { h := wrapFirst(a{}, b{}); handle(h) }
func wrapUnreadUnknown()               { h := wrapFirst(a{}, pkgVar); handle(h) }
func wrapUnreadRest()                  { h := wrapFirstOf(a{}, b{}, never{}); handle(h) }
func wrapUnreadSpread(hs []Handler)    { h := wrapFirstOf(a{}, hs...); handle(h) }
func wrapRest()                        { h := wrapAnyOf(a{}, a{}, b{}); handle(h) }
func wrapUnreadBlanks()                { h := wrapBlanks(never{}, a{}); handle(h) }
func wrapUnreadResults()               { h := wrapSecond(two(a{}, b{})); handle(h) }
func wrapUnreadExpr()                  { h := box.wrapSecond(box{}, a{}, b{}); handle(h) }
func wrapUnreadExprFirst()             { h := box.wrapFirst(box{}, a{}, b{}); handle(h) }
func dropFirstFunc()                   { h := dropFirst(never{}, a{}, b{}); handle(h) }
func dropFirstMethod()                 { h := box{}.dropFirst(never{}, a{}, b{}); handle(h) }
func dropFirstExpr()                   { h := box.dropFirst(box{}, never{}, a{}, b{}); handle(h) }
func dropBlankExpr()                   { h := box.dropBlank(box{}, never{}, a{}, b{}); handle(h) }
func dropRestExpr()                    { h := box.dropRest(box{}, a{}, b{}, never{}); handle(h) }
func dropBlanksExpr()                  { h := box.dropBlanks(box{}, never{}, a{}, b{}, never{}); handle(h) }
func givenExpr()                       { h := box.first(box{}, a{}, b{}); handle(h) }
func wrapBlank()                       { h := wrapNamed(a{}, b{}); handle(h) }
func wrapKnown() { h := wrapEither(b{}, pkgVar); handle(h) }
func wrapUnknown() { h := wrap(pkgVar); handle(h) }
func wrapNone()                        { h := wrap(nil); handle(h) }
func givenFirst()                      { h := first(a{}, b{}); handle(h) }
func givenUnused()                     { h := fresh(b{}); handle(h) }
func wrapRecursive()                   { h := wrapMore(2, b{}); handle(h) }

func rewrap() {
	var h Handler = a{}
	h = wrap(h)
	handle(h)
	h = never{}
}

func wrapBranch(c bool) {
	var h Handler = b{}
	if c {
		h = wrap(h)
	}
	handle(h)
}

func wrapLoop() {
	var h Handler = b{}
	for i := 0; i < 2; i++ {
		h = wrap(h)
	}
	handle(h)
}

func wrapBeside(c bool) {
	var h Handler = a{}
	if c {
		h = wrap(pkgVar)
	}
	handle(h)
}

func with(h Handler, f func(Handler)) { f(h) }

func shadowParam() {
	var h Handler = a{}
	with(b{}, func(h Handler) { handle(h) })
	same(h)
}

func shadowDecl(c bool) {
	var h Handler = a{}
	same(h)
	{
		var h Handler
		if c {
			h = b{}
		}
		handle(h)
	}
}

func shadowWritten() {
	var h Handler = a{}
	same(h)
	{
		h := Handler(b{})
		handle(h)
	}
}

func shadowParamWritten() {
	var h Handler = a{}
	with(h, func(h Handler) {
		h = b{}
		handle(h)
	})
}

// inlineMw is the usual inline middleware: its parameter takes the name of the
// handler it is given.
func inlineMw(c bool) {
	var h Handler = a{}
	if c {
		h = b{}
	}
	mw := func(h Handler) Handler { return wrap(h) }
	handle(mw(h))
}

// inlineMwWrites's closure writes its own h, never the one around it.
func inlineMwWrites() {
	var h Handler = a{}
	mw := func(h Handler) Handler { h = never{}; return h }
	same(mw(h))
	handle(h)
}

func inlineMwParam(h Handler) {
	mw := func(h Handler) Handler { h = wrap(h); return h }
	same(mw(nil))
	handle(h)
}

func viaInlineMwParam(h Handler) Handler {
	mw := func(h Handler) Handler { h = never{}; return h }
	same(mw(nil))
	return h
}

func callInlineMwParam() { handle(viaInlineMwParam(b{})) }

// paramAndDecl reads its parameter beside an assigned variable of its name.
func paramAndDecl(h Handler) Handler {
	{
		h := Handler(never{})
		same(h)
	}
	return h
}

func callParamAndDecl() { handle(paramAndDecl(b{})) }

// shadowHalfWritten may keep what its closure was passed.
func shadowHalfWritten(c bool) {
	var h Handler = a{}
	with(h, func(h Handler) {
		if c {
			h = b{}
		}
		handle(h)
	})
}

func shadowRange(hs []Handler) {
	var h Handler = a{}
	for _, h := range hs {
		same(h)
	}
	handle(h)
}

func shadowAddress() {
	var h Handler = a{}
	{
		var h Handler = b{}
		store(&h)
	}
	handle(h)
}

func shadowInit() {
	var h Handler = a{}
	if h := wrap(h); h != nil {
		handle(h)
	}
}

func (box) methodInline(c bool) {
	var h Handler = a{}
	if c {
		h = b{}
	}
	mw := func(h Handler) Handler { h = never{}; return h }
	handle(same(h))
	mw(h)
}

var shared Handler = a{}

func shadowPackageVar() {
	{
		shared := Handler(b{})
		same(shared)
	}
	handle(shared)
}

func clauseVar(x any, c bool) {
	switch h := x.(type) {
	case Handler:
		if c {
			h = b{}
		}
		handle(h)
	}
}

func clauseVars(x any, c bool) {
	switch h := x.(type) {
	case nil:
		same(nil)
		_ = h
	case Handler:
		if c {
			h = b{}
		}
		handle(h)
	}
}

func jumpBack() {
	var h Handler = a{}
	i := 0
again:
	handle(h)
	h = b{}
	i++
	if i < 2 {
		goto again
	}
}

func jumpOver(c bool) {
	var h Handler = a{}
	if c {
		goto done
	}
	h = b{}
done:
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

// TestHandlerValueMethodKeys pins the answer a handler value resolves to: the
// one implementer it holds (issue #793), the complete set it may hold, or
// none known (issue #814) — and then the fan-out to every implementer is what
// a plan may follow to reach code. never is assigned where it cannot arrive,
// so it belongs to no answer.
func TestHandlerValueMethodKeys(t *testing.T) {
	meta := typedMeta(t, narrowSrc)
	cp := NewContextProvider(meta)
	methods := []string{"ServeHTTP"}
	onlyA := []string{"main.a.ServeHTTP"}
	onlyB := []string{"main.b.ServeHTTP"}
	either := []string{"main.a.ServeHTTP", "main.b.ServeHTTP"}
	all := []string{"main.a.ServeHTTP", "main.b.ServeHTTP", "main.never.ServeHTTP"}

	for _, tc := range []struct {
		caller  string
		want    []string
		bounded bool // else a plan follows every implementer
	}{
		// One value.
		{"one", onlyA, true},
		{"last", onlyB, true}, // every assignment dominates the call
		{"below", onlyA, true},
		{"resetInLoop", onlyA, true},
		{"otherArm", onlyA, true}, // the arm that writes b returns
		{"callSame", onlyB, true},
		{"callMethod", onlyB, true},
		{"converted", onlyB, true},
		{"tuple", onlyB, true}, // nil serves nothing
		// The value is concrete but declares no ServeHTTP of its own: the
		// embedded interface serves, and what it holds is unknown.
		{"noMethod", nil, true},

		// A complete set.
		{"branch", either, true},
		{"branchOnly", either, true},
		{"overwritten", either, true},
		{"belowInLoop", either, true},
		{"loopPost", either, true},
		{"loopPostReads", either, true}, // the body runs before the post statement
		{"loopPostReadsOwn", onlyA, true},
		{"loopCondReads", either, true},
		{"nilShadowed", onlyB, true},
		{"nilTyped", onlyB, true}, // so is its type
		{"closureWrite", either, true},
		{"closureRead", either, true}, // the write below the literal runs first
		{"closureWriteAbove", either, true},
		{"callResult", either, true},
		{"callLocal", either, true},
		{"callOr", either, true},
		{"copied", either, true},
		{"method", either, true}, // a method's var declaration counts

		// A wrapping call is the handlers it is given, read where it is
		// written; what it merely returns needs no such reading.
		{"wrapVar", onlyB, true},
		{"wrapParam", onlyB, true}, // whatever the func is
		{"wrapInside", onlyB, true},
		{"wrapTwice", onlyB, true},
		{"wrapBoth", either, true},
		{"wrapUnread", onlyA, true}, // its callee never names the other
		{"wrapUnreadUnknown", onlyA, true},
		{"wrapUnreadRest", onlyA, true}, // every argument of a variadic parameter
		{"wrapUnreadSpread", onlyA, true},
		{"wrapRest", either, true},
		{"wrapUnreadBlanks", onlyA, true},   // the blank bound is not the variadic one
		{"wrapUnreadResults", either, true}, // which result is which is not told apart
		{"wrapUnreadExpr", onlyB, true},     // the receiver comes first
		{"wrapUnreadExprFirst", onlyA, true},
		{"dropFirstFunc", either, true}, // the unread one is not the variadic one
		{"dropFirstMethod", either, true},
		{"dropFirstExpr", either, true},
		{"dropBlankExpr", either, true},
		{"dropRestExpr", onlyA, true},
		// Two blanks share one binding, so only the argument bound is left out:
		// too many, never too few.
		{"dropBlanksExpr", []string{"main.a.ServeHTTP", "main.never.ServeHTTP"}, true},
		{"wrapBlank", onlyA, true},
		{"rewrap", onlyA, true},
		{"wrapBranch", onlyB, true},
		{"wrapLoop", onlyB, true},
		{"wrapNone", nil, true},
		{"givenFirst", onlyA, true},
		{"givenExpr", onlyA, true},
		{"givenUnused", onlyA, true},
		// One handler of the two is not known: the other still serves.
		{"wrapKnown", onlyB, false},
		{"wrapUnknown", nil, false},
		{"callKept", onlyB, false}, // returned after its address was handed out
		{"wrapBeside", nil, false}, // a may serve, and so may what is not known
		{"wrapRecursive", nil, false},

		// The name is another variable's too.
		{"shadowWritten", onlyB, true},
		{"shadowParamWritten", onlyB, true},
		{"shadowDecl", onlyB, true}, // nil until then, whatever the outer holds
		{"redeclared", either, true},
		{"inlineMw", either, true},
		{"inlineMwWrites", onlyA, true},
		{"callInlineMwParam", onlyB, true},
		{"callParamAndDecl", onlyB, true},
		{"shadowRange", onlyA, true},
		{"shadowAddress", onlyA, true},
		{"shadowInit", onlyA, true},
		{"methodInline", either, true},
		{"shadowParam", nil, false},
		{"shadowHalfWritten", nil, false},
		{"shadowPackageVar", nil, false},
		{"inlineMwParam", nil, false},
		{"clauseVar", nil, false}, // x's own value may serve too
		{"clauseVars", nil, false},

		// A goto carries a write back, or skips it.
		{"jumpBack", either, true},
		{"jumpOver", either, true},

		// Unbounded.
		{"param", nil, false},
		{"fromIface", nil, false},
		{"fieldRead", nil, false},
		{"pkgRead", nil, false},
		{"addressed", nil, false},
		{"callNaked", nil, false},
		{"callDeferred", nil, false},
		{"callRecursive", nil, false},
		{"callDispatch", nil, false},
		{"callFuncVar", nil, false}, // shares its name with a function
		{"callFuncParam", nil, false},
		{"ranged", nil, false},
		{"halfRead", nil, false}, // one of the two bodies cannot be read
	} {
		t.Run(tc.caller, func(t *testing.T) {
			edge := handleCallIn(t, meta, tc.caller)
			serves, reaches := handlerValueMethodKeys(meta, cp, methods, edge, nil, edge.Args[0])
			if !slices.Equal(serves, tc.want) {
				t.Errorf("serves %v, want %v", serves, tc.want)
			}
			want := tc.want
			if !tc.bounded {
				want = all
			}
			reaches = slices.Sorted(slices.Values(reaches))
			if !slices.Equal(reaches, want) {
				t.Errorf("reaches %v, want %v", reaches, want)
			}
		})
	}
}

// handleCallIn returns the edge of the handle call written in caller, or in a
// function literal of its own.
func handleCallIn(t *testing.T, meta *metadata.Metadata, caller string) *metadata.CallGraphEdge {
	t.Helper()
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if meta.StringPool.GetString(e.Callee.Name) != "handle" {
			continue
		}
		if meta.StringPool.GetString(e.Caller.Name) == caller ||
			(e.ParentFunction != nil && meta.StringPool.GetString(e.ParentFunction.Name) == caller) {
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
