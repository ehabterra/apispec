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

package metadata

import (
	"go/ast"
	"go/types"
	"testing"
)

// A call a function literal makes on a variable of the function around it
// records where the variable is declared and whether the literal runs where it
// is written (issue #1061). What the literal declares itself, a field and a
// package variable are not captured.
func TestCallEdgeRecordsCapture(t *testing.T) {
	file, info, fset := sweepTypeCheck(t, `package p

type R struct{ F *R }

func (r *R) Get(p string) {}

var pkg = &R{}

func param(g *R) {
	func() { g.Get("param") }()
}

func main() {
	g := &R{}
	func() { g.Get("spot") }()
	with(func() { g.Get("arg") })
	add := func() { g.Get("stored") }
	add()
	scoped := func() { g.Get("scoped") }
	with(func() { scoped() })
	defer func() { g.Get("deferred") }()
	go func() { g.Get("started") }()
	_ = func() { g.Get("discarded") }
	var kept = func() { g.Get("kept") }
	with(func() { kept() })
	var _ = func() { g.Get("dropped") }
	var one, two = func() { g.Get("one") }, (func() { g.Get("two") })
	one()
	with(two)
	table := []func(){func() { g.Get("listed") }}
	table[0]()
	(func() { g.Get("paren") })()
	func() { own := &R{}; own.Get("own") }()
	func() { pkg.Get("pkg") }()
	func() { g.F.Get("field") }()
	func() { func() { g.Get("nested") }() }()
	func(g *R) { g.Get("shadow") }(g)
	g.Get("direct")
	a, b := &R{}, &R{}
	defer func() { a.Get("copied") }()
	a = b
	for a = range map[*R]bool{} {
	}
	at := &R{}
	defer func() { at.Get("addressed") }()
	point(&at)
	defer with(func() { g.Get("defer-handed") })
	go with(func() { g.Get("go-handed") })
}

func point(**R) {}

func with(f func()) { f() }
`)
	meta := GenerateMetadata(
		map[string]map[string]*ast.File{"p": {"sweep.go": file}},
		map[*ast.File]*types.Info{file: info},
		map[string]string{"sweep.go": "p"},
		fset,
	)
	type want struct {
		from                 string
		late, handed, absent bool
		rewritten            bool
	}
	for arg, w := range map[string]*want{
		"param":        {from: "param"},
		"spot":         {from: "main"},
		"arg":          {from: "main", handed: true},
		"stored":       {from: "main", late: true},
		"scoped":       {from: "main", late: true, handed: true},
		"deferred":     {from: "main", late: true},
		"started":      {from: "main", late: true},
		"discarded":    {absent: true},
		"kept":         {from: "main", late: true, handed: true},
		"dropped":      {absent: true},
		"one":          {from: "main", late: true},
		"two":          {from: "main", late: true, handed: true},
		"listed":       {from: "main", late: true},
		"paren":        {from: "main"},
		"defer-handed": {from: "main", late: true, handed: true},
		"go-handed":    {from: "main", late: true, handed: true},
		"copied":       {from: "main", late: true, rewritten: true},
		"addressed":    {from: "main", late: true, rewritten: true},
		"own":          nil,
		"pkg":          nil,
		"field":        nil,
		"nested":       {from: "main"},
		"shadow":       nil,
		"direct":       nil,
	} {
		var got *CallGraphEdge
		for i := range meta.CallGraph {
			e := &meta.CallGraph[i]
			if len(e.Args) == 1 && e.Args[0].GetValue() == `"`+arg+`"` || len(e.Args) == 1 && e.Args[0].GetValue() == arg {
				got = e
			}
		}
		if got == nil {
			t.Errorf("%s: no call recorded", arg)
			continue
		}
		switch {
		case w == nil || w.absent:
			if got.Capture != nil {
				t.Errorf("%s: captured, but the literal does not read a variable of a function around it", arg)
			}
		case got.Capture == nil:
			t.Errorf("%s: not recorded as captured", arg)
		default:
			if name := meta.StringPool.GetString(got.Capture.From.Name); name != w.from {
				t.Errorf("%s: declared in %q, want %q", arg, name, w.from)
			}
			if (len(got.Capture.HandedTo) > 0) != w.handed {
				t.Errorf("%s: handed to %v, want handed = %v", arg, got.Capture.HandedTo, w.handed)
			}
			if got.Capture.Rewritten != w.rewritten {
				t.Errorf("%s: rewritten = %v, want %v", arg, got.Capture.Rewritten, w.rewritten)
			}
			if got.Capture.Late != w.late {
				t.Errorf("%s: late = %v, want %v", arg, got.Capture.Late, w.late)
			}
		}
	}
}
