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
		literal  bool // the origin type is the returned value itself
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
