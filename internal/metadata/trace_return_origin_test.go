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

package metadata_test

import (
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// callReturnOriginFixture assigns a variable from helpers whose return value
// is not a variable — a composite literal, a value literal, a call — beside
// helpers returning a variable, and one returning either of two (issue #640).
var callReturnOriginFixture = testModule{
	Name: "callreturn",
	Files: map[string]interface{}{
		"main.go": `package main

import "callreturn/app"

func main() { app.Build() }
`,
		"app/app.go": `package app

import "errors"

type Router struct{ prefix string }

type Factory struct{}

func New() *Router { return &Router{prefix: ""} }

func NewVal() Router { return Router{prefix: ""} }

func (r *Router) Group(p string) *Router { return &Router{prefix: r.prefix + p} }

func Passed(r *Router) *Router { return r.Group("/p") }

func (f *Factory) Make() *Router { return &Router{} }

func NamedCall() *Router { x := New(); return x }

func WithErr(bad bool) (*Router, error) {
	y := New()
	if bad {
		return nil, errors.New("bad")
	}
	return y, nil
}

// LitLocal builds its router in a local: no call produced it (issue #712).
func LitLocal() *Router { z := &Router{prefix: ""}; return z }

// LitThenCall assigns a literal and then a call to the returned local.
func LitThenCall(alt bool) *Router {
	k := &Router{prefix: ""}
	if alt {
		k = New()
	}
	return k
}

// Def gives its parameter a literal only when none was passed.
func Def(dp *Router) *Router {
	if dp == nil {
		dp = &Router{prefix: ""}
	}
	return dp
}

// Holder returns a field; the local of the same name is not what it returns.
type Holder struct{ router *Router }

func (h *Holder) Get() *Router {
	router := &Router{prefix: ""}
	_ = router
	return h.router
}

// OrNew reassigns its receiver a literal when it is nil.
func (r *Router) OrNew() *Router {
	if r == nil {
		r = &Router{prefix: ""}
	}
	return r
}

// NamedRes holds its literal in a named result and returns it bare.
func NamedRes() (res *Router) {
	res = &Router{prefix: ""}
	return
}

func Pick(a, b *Router, alt bool) *Router {
	if alt {
		return a
	}
	return b
}

func use(r *Router) {}

func Build() {
	r := New()
	use(r)
	v := NewVal()
	use(&v)
	g := Passed(r)
	use(g)
	f := &Factory{}
	m := f.Make()
	use(m)
	n := NamedCall()
	use(n)
	w, _ := WithErr(false)
	use(w)
	l := LitLocal()
	use(l)
	lc := LitThenCall(true)
	use(lc)
	d0 := New()
	d := Def(d0)
	use(d)
	h := &Holder{}
	fr := h.Get()
	use(fr)
	rv := New()
	ro := rv.OrNew()
	use(ro)
	nr := NamedRes()
	use(nr)
	a := New()
	b := New()
	p := Pick(a, b, true)
	use(p)
}
`,
	},
}

// TestTraceVariableOriginReturnedValue pins where a trace through a helper's
// return stops. A returned variable is followed into the helper; a returned
// call or literal has no name there, so the origin is the caller's own
// variable, whose assignment is the producer. The trace used to descend
// anyway and come back with "" for a call and with the literal's TYPE name
// ("Router", in the helper) for &Router{...} — neither a variable any scope
// declares, so no producer lookup keyed on the answer could match.
func TestTraceVariableOriginReturnedValue(t *testing.T) {
	cfg := exportModules(t, []testModule{callReturnOriginFixture})
	meta := generateMetaOnce(t, cfg)

	const pkg = "callreturn/app"
	type answer struct{ variable, pkg, fn string }
	cases := []struct {
		name     string
		variable string
		want     answer
		literal  bool // an origin value is reported
	}{
		{"composite literal address", "r", answer{"r", pkg, "Build"}, true},
		{"composite literal value", "v", answer{"v", pkg, "Build"}, true},
		{"returned call", "g", answer{"g", pkg, "Build"}, true},
		{"method returning a literal", "m", answer{"m", pkg, "Build"}, true},
		// A returned variable is still followed, to its own assignment.
		{"returned local", "n", answer{"x", pkg, "NamedCall"}, false},
		{"returned local beside a nil", "w", answer{"y", pkg, "WithErr"}, false},
		// Two return statements, two parameters: following the first would
		// pick one router of the two (golden rule #7).
		{"one of two returns", "p", answer{"p", pkg, "Build"}, false},
		// A returned local that only ever holds a literal has no producer in
		// the helper either, so it ends at the caller's variable (issue #712).
		{"returned local holding a literal", "l", answer{"l", pkg, "Build"}, true},
		// A literal and then a call: a call may have produced it, so it is
		// still followed into the helper.
		{"returned local holding a literal then a call", "lc", answer{"k", pkg, "LitThenCall"}, false},
		// A parameter given a default literal keeps the answer it had.
		{"parameter with a default literal", "d", answer{"dp", pkg, "Build"}, false},
		// A method receiver is not in the signature, so one reassigned a literal
		// takes the shortcut; main followed it to the callee's `r`, which no
		// call produced either (this is the one shape the guards do not hold).
		{"receiver reassigned a literal", "ro", answer{"ro", pkg, "Build"}, true},
		// A named result that only holds a literal and is returned bare keeps
		// main's answer: the bare return is skipped, so the decision falls to
		// the recorded return value.
		{"named result holding a literal", "nr", answer{"nr", pkg, "Build"}, true},
		// A field read is not the same-named local beside it. The answer is main's
		// (the trace follows the field name to that local, an older gap), kept.
		{"field read beside a same-named local", "fr", answer{"router", pkg, "Get"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, p, typ, fn := metadata.TraceVariableOrigin(tc.variable, "Build", pkg, meta)
			if got := (answer{v, p, fn}); got != tc.want {
				t.Fatalf("traced %q to %+v, want %+v", tc.variable, got, tc.want)
			}
			if tc.literal && typ == nil {
				t.Errorf("traced %q with no origin value", tc.variable)
			}
		})
	}
}
