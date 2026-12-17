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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// valueIndexOf maps a VALUE role — a response body, a decode destination —
// only to an argument that IS a parameter, where indexOf settles for one that
// mentions it. `http.Error(w, "bad "+p, 400)` with `p := req.URL.Path` mentions
// `req`; mapping its body there documented *http.Request as the response of
// every caller (issue #659).
//
// The expressions are built by hand because the kinds that matter — a type
// conversion above all — are only told apart with type information; the
// locals they name come from parsed source so the assignment hops are real.
func TestParamIndexValueIndexOf(t *testing.T) {
	src := `package p

type R struct{}

func (r *R) M(w W, v any, code int, req *Req, env any, dflt any, keep any) {
	alias := v
	twice := alias
	both := v
	both = code
	same := v
	same = alias
	built := req.URL
	mixed := v
	mixed = "fallback"
	loopA := loopB
	loopB := loopA
	env = &Envelope{Data: env}
	viaEnv := env
	dflt = 0
	k := keep
	keep = k
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	meta := metadata.GenerateMetadata(
		map[string]map[string]*ast.File{"p": {"p.go": file}},
		nil, map[string]string{"p": "p"}, fset,
	)

	arg := func(kind, name string) *metadata.CallArgument {
		a := metadata.NewCallArgument(meta)
		a.SetKind(kind)
		if name != "" {
			a.SetName(name)
		}
		return a
	}
	ident := func(name string) *metadata.CallArgument { return arg(metadata.KindIdent, name) }
	wrap := func(kind, value string, x *metadata.CallArgument) *metadata.CallArgument {
		a := arg(kind, "")
		if value != "" {
			a.SetValue(value)
		}
		a.X = x
		return a
	}
	selector := func(x *metadata.CallArgument, sel string) *metadata.CallArgument {
		a := wrap(metadata.KindSelector, "", x)
		a.Sel = ident(sel)
		return a
	}
	call := func(kind string, fun *metadata.CallArgument, args ...*metadata.CallArgument) *metadata.CallArgument {
		a := arg(kind, "")
		a.Fun = fun
		a.Args = args
		return a
	}
	literal := arg(metadata.KindLiteral, "")
	literal.SetValue(`"bad "`)
	concat := wrap(metadata.KindBinary, "+", literal)
	concat.Fun = ident("v")
	assert := wrap(metadata.KindTypeAssert, "", ident("v"))
	assert.Fun = ident("T")

	const (
		v    = 1
		code = 2
		none = -1
	)
	cases := []struct {
		name string
		arg  *metadata.CallArgument
		want int
	}{
		{"the parameter itself", ident("v"), v},
		{"another parameter", ident("code"), code},
		{"its address", wrap(metadata.KindUnary, "&", ident("v")), v},
		{"its dereference", wrap(metadata.KindStar, "", ident("v")), v},
		{"parenthesised", wrap(metadata.KindParen, "", ident("v")), v},
		{"a type assertion of it", assert, v},
		{"a conversion of it", call(metadata.KindTypeConversion, ident("string"), ident("v")), v},
		{"through a local", ident("alias"), v},
		{"through two locals, by address", wrap(metadata.KindUnary, "&", ident("twice")), v},
		{"every assignment the same parameter", ident("same"), v},
		{"a parameter re-pointed at itself through a local", ident("keep"), 6},

		{"a field of it", selector(ident("req"), "URL"), none},
		{"a local holding a field of it", ident("built"), none},
		{"a string built from it", concat, none},
		{"a call over it", call(metadata.KindCall, ident("sink"), ident("code")), none},
		{"a negation is a new value", wrap(metadata.KindUnary, "-", ident("code")), none},
		{"an index into it", wrap(metadata.KindIndex, "", ident("v")), none},
		{"assigned two different parameters", ident("both"), none},
		{"one assignment builds its own value", ident("mixed"), none},
		{"a cycle of locals", ident("loopA"), none},
		{"a name the method never binds", ident("ghost"), none},
		{"a parameter the method overwrites with its own value", ident("env"), none},
		{"a local holding an overwritten parameter", ident("viaEnv"), none},
		{"a parameter given a default", ident("dflt"), none},
		{"no argument", nil, none},
	}
	idx := newParamIndex(meta)
	w := &wrapperMethod{pkg: "p", recvType: "*R", name: "M"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := idx.valueIndexOf(w, tc.arg)
			if tc.want == none {
				if ok {
					t.Errorf("valueIndexOf mapped to parameter %d, want no mapping", got)
				}
				return
			}
			if !ok || got != tc.want {
				t.Errorf("valueIndexOf = (%d, %v), want (%d, true)", got, ok, tc.want)
			}
		})
	}

	// The roles that stay permissive still see through what valueIndexOf
	// rejects: indexOf maps the built string to the parameter it mentions.
	if got, ok := idx.indexOf(w, concat); !ok || got != v {
		t.Errorf("indexOf(\"bad \"+v) = (%d, %v), want (%d, true) — the path and handler roles rely on it", got, ok, v)
	}
	// A method that does not exist has nothing to map to.
	if _, ok := idx.valueIndexOf(&wrapperMethod{pkg: "p", recvType: "*R", name: "Nope"}, ident("v")); ok {
		t.Error("an unknown method mapped a value role")
	}
}

// indexOf follows a local to the parameter it was made from, and does not take
// one for the parameter because it shares the name: a method registering
// `h := pick()` was derived as forwarding its caller's handler (issue #850).
func TestParamIndexIndexOfLocal(t *testing.T) {
	meta := typedMeta(t, `package main

type H func()

func pick() H         { return nil }
func wrap(h H) H      { return h }
func reg(p string, h H) {}
func set(h *H)          {}

var all []H

type R struct{ last, h H }

func (r *R) Param(p string, h H)   { reg(p, h) }
func (r *R) Own(p string, h H)     { if h := pick(); h != nil { reg(p, h) } }
func (r *R) InCall(p string, h H)  { if h := pick(); h != nil { reg(p, wrap(h)) } }
func (r *R) Late(p string, h H)    { h = wrap(h); r.last = h; if h := pick(); h != nil { reg(p, h) } }
func (r *R) Wrapped(p string, h H) { if h := wrap(h); h != nil { reg(p, h) } }
func (r *R) Same(p string, h H)    { { h := h; reg(p, h) } }
func (r *R) Twice(p string, h H)   { { h := h; h = wrap(h); reg(p, h) } }
func (r *R) Dropped(p string, h H) { { h := h; h = pick(); reg(p, h) } }
func (r *R) Field(p string, h H)   { if h := r.h; h != nil { reg(p, h) } }
func (r *R) Made(p string)         { h := pick(); reg(p, h) }
func (r *R) Last(p string, h ...H) { if h := h[len(h)-1]; h != nil { reg(p, h) } }
func (r *R) Typed(p string, h any) { switch h := h.(type) { case H: reg(p, h) } }
func (r *R) Other(p string, h H)   { g := wrap(h); reg(p, g) }
func (r *R) Var(p string, h H)     { { var h = wrap(h); reg(p, h) } }
func (r *R) Each(p string, h ...H) { for _, h := range h { reg(p, h) } }

// The local registered is declared beside one that does hold the parameter.
func (r *R) VarOwn(p string, h H)   { { h := h; r.last = h }; { var h H = pick(); reg(p, h) } }
func (r *R) VarEmpty(p string, h H) { { h := h; r.last = h }; { var h H; set(&h); reg(p, h) } }
func (r *R) EachOwn(p string, h H)  { { h := h; r.last = h }; for _, h := range all { reg(p, h) } }
func (r *R) EachSet(p string, h H)  { { h := h; for _, h = range all { reg(p, h) } } }

func main() {}
`)
	idx := newParamIndex(meta)
	for name, want := range map[string]bool{
		"Param": true, "Wrapped": true, "Last": true, "Typed": true, "Other": true,
		"Same": true, "Twice": true, "Var": true, "Each": true,
		"Own": false, "InCall": false, "Late": false, "Dropped": false, "Field": false, "Made": false,
		"VarOwn": false, "VarEmpty": false, "EachOwn": false, "EachSet": false,
	} {
		var arg *metadata.CallArgument
		for i := range meta.CallGraph {
			if e := &meta.CallGraph[i]; getString(meta, e.Caller.Name) == name && getString(meta, e.Callee.Name) == "reg" {
				arg = e.Args[1]
			}
		}
		if arg == nil {
			t.Errorf("%s: no call to reg recorded", name)
			continue
		}
		i, ok := idx.indexOf(&wrapperMethod{pkg: "main", recvType: "*R", name: name}, arg)
		if ok != want || (ok && i != 1) {
			t.Errorf("%s: indexOf = (%d, %v), want a match with h: %v", name, i, ok, want)
		}
	}
}
