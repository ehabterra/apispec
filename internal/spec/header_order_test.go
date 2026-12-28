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
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// headerOrderSrc has the shapes the order of two statements turns on: branches,
// early exits, calls that always run and calls that may not, and one helper
// reached from several places.
const headerOrderSrc = `package main

var ok bool

func h() {
	st()
	if ok {
		st()
		a()
		return
	}
	a()
	if ok {
		b()
	} else {
		st()
	}
	b()
	st()
}

func a() {
	b()
	if ok {
		st()
	}
	c()
	st()
}

func b() {
	if ok {
		c()
		return
	}
	st()
	c()
}

func c() {
	st()
	if ok {
		st()
	}
}

func st() {}
`

// pointsOf returns every st() of the source with each chain h reaches it on.
func pointsOf(t *testing.T, src string) (chains []string, at []stmtPos) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "h.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	type call struct {
		name string
		pos  codePos
	}
	calls := map[string][]call{}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				p := fset.Position(c.Pos())
				calls[fn.Name.Name] = append(calls[fn.Name.Name], call{c.Fun.(*ast.Ident).Name, codePos{file: "h.go", line: p.Line, col: p.Column}})
			}
			return true
		})
	}
	var walk func(fn, chain string)
	walk = func(fn, chain string) {
		for _, c := range calls[fn] {
			if c.name == "st" {
				chains = append(chains, chain)
				at = append(at, stmtPos{at: c.pos, inner: c.pos, caller: "main." + fn})
				continue
			}
			next := callID(c.name, c.pos.line, c.pos.col)
			if chain != "" {
				next = chain + chainSep + next
			}
			walk(c.name, next)
		}
	}
	walk("h", "")
	return chains, at
}

// TestHeaderOrderAgreesWithPairs asks the index what the rule says of each pair:
// in the innermost frame two statements share, the one's point comes before the
// other's, and the frames below always go on to it.
func TestHeaderOrderAgreesWithPairs(t *testing.T) {
	flow := blockIndexOf(t, map[string]string{"h.go": headerOrderSrc})
	reaches := func(_ string, earlier, later codePos, post bool) bool {
		if post {
			return flow.postFollows(earlier, later)
		}
		return flow.alwaysFollows(earlier, later)
	}
	chains, at := pointsOf(t, headerOrderSrc)
	if len(chains) < 30 {
		t.Fatalf("only %d points", len(chains))
	}

	alwaysRuns := func(chain, frame string, at codePos) bool {
		for _, step := range framesBelow(chain, frame, at) {
			entry := flow.declEntry(step.pos)
			if !entry.valid() || !reaches(step.chain, entry, step.pos, false) {
				return false
			}
		}
		return true
	}
	// points returns where the two run in the frame they share.
	points := func(i, j int) (string, codePos, codePos) {
		if chains[i] == chains[j] {
			x, y := framePositions(at[i], at[j])
			return chains[i], x, y
		}
		frame := commonFrame(chains[i], chains[j])
		return frame, pointIn(chains[i], frame, at[i].at), pointIn(chains[j], frame, at[j].at)
	}
	runsBefore := func(i, j int) bool {
		frame, x, y := points(i, j)
		return x != y && flow.dominates(x, y) && alwaysRuns(chains[i], frame, at[i].at)
	}
	follows := func(i, j int) bool {
		frame, x, y := points(i, j)
		return x != y && reaches(frame, x, y, true) && alwaysRuns(chains[j], frame, at[j].at)
	}

	rng := rand.New(rand.NewSource(1))
	goes, never := 0, 0
	for round := range 40 {
		order := newHeaderOrder(flow, reaches)
		type response struct {
			point  int
			slot   string
			defers bool
		}
		var responses []response
		commits := map[int]bool{} // point -> went to another writer
		for i := range chains {
			if rng.Intn(4) == 0 {
				r := response{i, fmt.Sprint(200 + rng.Intn(4)), rng.Intn(3) == 0}
				responses = append(responses, r)
				order.addResponse(order.point(chains[i], at[i]), r.slot, r.defers)
			}
			if rng.Intn(12) == 0 {
				detached := rng.Intn(3) == 0
				commits[i] = detached
				order.addCommit(order.point(chains[i], at[i]), func() bool { return detached })
			}
		}
		for i := range chains {
			want := map[string]bool{}
			for _, r := range responses {
				if runsBefore(i, r.point) || r.defers && follows(r.point, i) {
					want[r.slot] = true
				}
			}
			wantDead := false
			for c, detached := range commits {
				wantDead = wantDead || !detached && runsBefore(c, i)
			}

			h := order.point(chains[i], at[i])
			got := map[string]bool{}
			order.slotsOf(h, got)
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("round %d, %v on %q: goes with %v, want %v", round, at[i].at, chains[i], got, want)
			}
			if d := order.dead(h); d != wantDead {
				t.Errorf("round %d, %v on %q: dead = %v, want %v", round, at[i].at, chains[i], d, wantDead)
			}
			goes += len(want)
			if wantDead {
				never++
			}
		}
	}
	if goes == 0 || never == 0 {
		t.Fatalf("the rounds decide nothing: %d slots, %d dead", goes, never)
	}
}

// TestHeaderOrderSharesCopies: 40,000 copies of a responder, each a header write
// and a response, are a few entries of the handler's frame. Compared in pairs
// they are 1.6 billion questions (issue #1079).
func TestHeaderOrderSharesCopies(t *testing.T) {
	flow := blockIndexOf(t, map[string]string{"h.go": headerOrderSrc})
	asked := 0
	order := newHeaderOrder(flow, func(_ string, earlier, later codePos, _ bool) bool {
		asked++
		return flow.alwaysFollows(earlier, later)
	})
	const copies = 40000
	header := codePos{file: "h.go", line: 36, col: 2} // st() in c
	points := make([]*orderedPoint, copies)
	for i := range points {
		// Every copy runs through one of h's calls, in a frame of its own.
		chain := callID("a", 11, 2) + chainSep + fmt.Sprintf("main.b%d@h.go:22:2", i) + chainSep + callID("c", 35, 2)
		points[i] = order.point(chain, stmtPos{at: header, inner: header, caller: "main.c"})
		order.addResponse(points[i], "200", false)
		order.addCommit(points[i], func() bool { return false })
	}
	for _, p := range points {
		order.slotsOf(p, map[string]bool{})
		order.dead(p)
	}
	if n := len(order.responses[0].below) + len(order.commits[0].below); n != 2 {
		t.Errorf("the handler's frame holds %d entries for one call, want 2", n)
	}
	if limit := 4 * copies; asked > limit {
		t.Errorf("%d questions asked of control flow, want at most %d", asked, limit)
	}
}

// TestWriteIndex: a write answers for the frames it was reached through, and for
// no frame whose chain only starts with the same text.
func TestWriteIndex(t *testing.T) {
	x := newWriteIndex()
	a, b := callID("a", 11, 2), callID("b", 22, 2)
	inA := codePos{file: "h.go", line: 24, col: 3}
	for _, chain := range []string{a + "0", a + chainSep + b, a + "0" + chainSep + b} {
		x.add(chain, inA)
	}
	region := metadata.Block{StartLine: 23, EndLine: 25}
	for chain, want := range map[string]bool{
		"": true, a: true, a + chainSep + b: true, a + "0": true,
		b: false, a + chainSep: false, a + "1": false,
	} {
		if got := x.writesIn("h.go", chain, region); got != want {
			t.Errorf("writesIn(%q) = %v, want %v", chain, got, want)
		}
	}
	if x.writesIn("h.go", a, metadata.Block{StartLine: 30, EndLine: 31}) || x.writesIn("g.go", a, region) {
		t.Error("a write outside the region answers for it")
	}
	if !slices.IsSorted(x.at[inA].chains) {
		t.Error("chains not sorted")
	}
}
