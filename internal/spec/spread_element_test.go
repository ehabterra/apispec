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

const spreadElementSrc = `package main

type R struct{}

func (r *R) Get(p string, h ...any) {}

type C struct {
	r *R
	p string
	h []any
}

func (c *C) Get(h ...any)      { c.r.Get(c.p, append(c.h, h...)...) }
func (c *C) NoSpread(h ...any) { c.r.Get(c.p, append(c.h, h)...) }
func (c *C) One(h any)         { c.r.Get(c.p, append(c.h, h)...) }
func (c *C) Fwd(h ...any)      { c.r.Get(c.p, h...) }
func (c *C) Shadow(h ...any) {
	append := func(s []any, v ...any) []any { return s }
	c.r.Get(c.p, append(c.h, h...)...)
}

func a() {}
func b() {}

func main() {
	c := &C{}
	c.Get(a, b)
	c.Get()
	c.NoSpread(a, b)
	c.One(b)
	c.Fwd(a, b)
	hs := []any{a, b}
	c.Get(hs...)
	c.Shadow(a, b)
}
`

// TestLastSpreadElement covers issue #612 at the layer that reads it: which
// value a chain spread into a variadic registrar ends with, and where that
// value is written. Every unknown answer is nil — never the parameter's first
// binding, which is the middleware.
func TestLastSpreadElement(t *testing.T) {
	meta := typedMeta(t, spreadElementSrc)
	cp := NewContextProvider(meta)
	name := func(c metadata.Call) string { return meta.StringPool.GetString(c.Name) }

	// The registration each wrapper method makes, by method name.
	reg := map[string]*metadata.CallGraphEdge{}
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if name(e.Callee) == "Get" && meta.StringPool.GetString(e.Callee.RecvType) != "" &&
			name(e.Caller) != "main" && spreadArgOf(e) != nil {
			reg[name(e.Caller)] = e
		}
	}
	// main's invocations of them, in source order.
	var invs []*metadata.CallGraphEdge
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if name(e.Caller) == "main" && reg[name(e.Callee)] != nil {
			invs = append(invs, e)
		}
	}
	type want struct {
		method string
		elem   string // "" when the last element is not known
		outer  bool
	}
	cases := []want{
		{"Get", "b", true},      // append(c.h, h...) with h = (a, b)
		{"Get", "", false},      // no handler: the stored chain, a field
		{"NoSpread", "", false}, // append(c.h, h): the slice h is one element
		{"One", "h", false},     // append(c.h, h): h is the element, in C.One
		{"Fwd", "b", true},      // h... forwarded untouched
		{"Get", "", false},      // c.Get(hs...): one more frame, not followed
		{"Shadow", "", false},   // a local named append is not the builtin
	}
	if len(invs) != len(cases) {
		t.Fatalf("found %d invocations, want %d", len(invs), len(cases))
	}
	for i, w := range cases {
		inv := invs[i]
		if got := name(inv.Callee); got != w.method {
			t.Fatalf("invocation %d is %s, want %s", i, got, w.method)
		}
		call := reg[w.method]
		elem, outer := lastSpreadElement(cp, call, inv, chainView{})
		got := ""
		if elem != nil {
			got = elem.GetName()
		}
		if got != w.elem || (elem != nil && outer != w.outer) {
			t.Errorf("%s (invocation %d): last element %q outer=%v, want %q outer=%v", w.method, i, got, outer, w.elem, w.outer)
		}
	}

	// Without a frame, nothing about the variadic parameter is known.
	if elem, _ := lastSpreadElement(cp, reg["Get"], nil, chainView{}); elem != nil {
		t.Errorf("no frame: last element %q, want none", elem.GetName())
	}
}
