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
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// parseBody parses a function body snippet and returns the blocks collected
// from it, plus the fileset, so a test can also assert positions.
func parseBody(t *testing.T, body string) ([]Block, *token.FileSet, *ast.FuncDecl) {
	t.Helper()
	src := "package p\n\nfunc h() {\n" + body + "\n}\n"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "h.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "h" {
			return collectBlocks(fn.Body, fset, nil), fset, fn
		}
	}
	t.Fatal("function h not found")
	return nil, nil, nil
}

// shape renders the blocks as "kind:parent:group" in order, which is the whole
// structure this file is about and reads far better than field-by-field asserts.
func shape(blocks []Block) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		parts = append(parts, string(b.Kind)+":"+itoa(b.Parent)+":"+itoa(b.Group))
	}
	return strings.Join(parts, " ")
}

func itoa(n int) string {
	if n == 0 {
		return "-"
	}
	return string(rune('0' + n))
}

func TestCollectBlocksShapes(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "if without else",
			body: "if x() {\n  a()\n}",
			want: "if:-:1",
		},
		{
			// The whole chain is ONE group: every arm is an alternative, and
			// none is nested in another. This is the relation the collector
			// exists for.
			name: "if else-if else chain",
			body: "if x() {\n a()\n} else if y() {\n b()\n} else {\n c()\n}",
			want: "if:-:1 if:-:1 else:-:1",
		},
		{
			name: "two independent ifs get distinct groups",
			body: "if x() {\n a()\n}\nif y() {\n b()\n}",
			want: "if:-:1 if:-:2",
		},
		{
			// A nested if is a region INSIDE the outer arm (parent 1) and its
			// own conditional (group 2) — nesting and exclusivity are separate.
			name: "nested if",
			body: "if x() {\n if y() {\n  a()\n }\n}",
			want: "if:-:1 if:1:2",
		},
		{
			name: "switch cases share a group, default included",
			body: "switch v() {\ncase 1:\n a()\ncase 2:\n b()\ndefault:\n c()\n}",
			want: "case:-:1 case:-:1 default:-:1",
		},
		{
			name: "type switch",
			body: "switch v().(type) {\ncase int:\n a()\ndefault:\n b()\n}",
			want: "case:-:1 default:-:1",
		},
		{
			name: "select",
			body: "select {\ncase <-ch():\n a()\ndefault:\n b()\n}",
			want: "case:-:1 default:-:1",
		},
		{
			// A loop body is exclusive with nothing, so it carries no group. A
			// for's post statement is a loop region of its own.
			name: "for and range bodies carry no group",
			body: "for i := 0; i < 3; i++ {\n a()\n}\nfor range s() {\n b()\n}",
			want: "scope:-:- loop:-:- loop:-:- loop:-:-",
		},
		{
			// The initializer's names end with the statement, and the scope is
			// not a branch: it has no group and nothing is parented to it.
			name: "if init opens a scope, else-if init another",
			body: "if a := f(); a {\n x()\n} else if b := g(); b {\n y()\n} else {\n z()\n}",
			want: "scope:-:- if:-:1 scope:-:- if:-:1 else:-:1",
		},
		{
			name: "switch and type switch inits open a scope",
			body: "switch a := f(); a {\ncase 1:\n x()\n}\nswitch b := g(); v := b.(type) {\ncase int:\n _ = v\n}",
			// The type switch's guard declares v for the statement too.
			want: "scope:-:- case:-:1 scope:-:- scope:-:- case:-:2",
		},
		{
			name: "a := range clause opens a scope, an = clause does not",
			body: "for i, v := range xs {\n _ = v\n}\nfor i, v = range xs {\n}",
			want: "scope:-:- loop:-:- loop:-:-",
		},
		{
			name: "no init, no scope",
			body: "if x() {\n a()\n}\nswitch {\ncase true:\n}\nfor {\n}",
			want: "if:-:1 case:-:2 loop:-:-",
		},
		{
			name: "bare block",
			body: "{\n a()\n}",
			want: "block:-:-",
		},
		{
			name: "function literal body is a region",
			body: "f(func() {\n a()\n})",
			want: "func:-:-",
		},
		{
			// The shape behind issue #382: control flow inside a closure is
			// recorded, parented to the closure's body.
			name: "conditional inside a function literal",
			body: "f(func() {\n if x() {\n  a()\n } else {\n  b()\n }\n})",
			want: "func:-:- if:1:1 else:1:1",
		},
		{
			name: "literal in an if arm is parented to the arm",
			body: "if x() {\n f(func() {\n  a()\n })\n}",
			want: "if:-:1 func:1:-",
		},
		{
			name: "labeled statement is transparent",
			body: "loop:\nfor {\n a()\n}",
			want: "loop:-:-",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blocks, _, _ := parseBody(t, tc.body)
			if got := shape(blocks); got != tc.want {
				t.Errorf("blocks =\n  %q\nwant\n  %q", got, tc.want)
			}
		})
	}
}

// TestCollectBlocksRangesAreColumnPrecise pins the reason ranges carry columns:
// on a one-line `if`, the arm and the code around it share every line, so a
// line-only range cannot answer containment. Written as a containment assertion
// rather than as literal numbers so it states the property, not the layout.
func TestCollectBlocksRangesAreColumnPrecise(t *testing.T) {
	// The call in the init runs before the arm; the call in the body is inside
	// it. Both sit on the same line.
	src := "if err := before(); err != nil { inside() }"
	blocks, fset, fn := parseBody(t, src)
	if len(blocks) != 2 || blocks[0].Kind != BlockScope {
		t.Fatalf("want a scope and an arm, got %d (%s)", len(blocks), shape(blocks))
	}
	arm := blocks[1]
	if arm.StartLine != arm.EndLine {
		t.Fatalf("this fixture is meant to be one line, got %d..%d", arm.StartLine, arm.EndLine)
	}

	var before, inside token.Position
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if ident, ok := call.Fun.(*ast.Ident); ok {
			switch ident.Name {
			case "before":
				before = fset.Position(ident.Pos())
			case "inside":
				inside = fset.Position(ident.Pos())
			}
		}
		return true
	})
	if before.Line == 0 || inside.Line == 0 {
		t.Fatal("did not find both calls")
	}
	if contains(arm, before) {
		t.Errorf("call in the if's init reported as inside the arm (line-only ranges would say this)")
	}
	if !contains(arm, inside) {
		t.Errorf("call in the if's body reported as outside the arm")
	}
}

// TestCollectBlocksRunLaterParts guards the two statements written outside the
// region they run in: a for's post statement runs after each pass of the body,
// not before it and not once, and a select's communication runs only on its
// own arm.
func TestCollectBlocksRunLaterParts(t *testing.T) {
	src := "for i := 0; i < 3; post() {\n inBody()\n}\nselect {\ncase v = <-recv():\n _ = v\ndefault:\n}"
	blocks, fset, fn := parseBody(t, src)
	at := map[string]token.Position{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if ident, ok := call.Fun.(*ast.Ident); ok {
				at[ident.Name] = fset.Position(ident.Pos())
			}
		}
		return true
	})
	holding := func(name string) []BlockKind {
		var kinds []BlockKind
		for _, b := range blocks {
			if contains(b, at[name]) {
				kinds = append(kinds, b.Kind)
			}
		}
		return kinds
	}
	// The scope holds the whole for statement; the post sits in one loop
	// region more, and it is not the body's.
	if got := holding("post"); len(got) != 2 || got[1] != BlockLoop {
		t.Errorf("post statement held by %v, want the for's scope and its own loop region", got)
	}
	if got := holding("inBody"); len(got) != 2 || got[1] != BlockLoop {
		t.Errorf("body call held by %v, want the for's scope and the body's loop region", got)
	}
	for _, b := range blocks {
		if b.Kind == BlockLoop && contains(b, at["post"]) && contains(b, at["inBody"]) {
			t.Errorf("one loop region holds both the post statement and the body")
		}
	}
	if got := holding("recv"); len(got) != 1 || got[0] != BlockCase {
		t.Errorf("select communication held by %v, want its case arm", got)
	}
}

// TestCollectBlocksHead pins where a loop repeats from: the condition, else the
// post statement, and nothing for a loop that repeats its body alone.
func TestCollectBlocksHead(t *testing.T) {
	for src, want := range map[string]SourcePoint{
		"for i := 0; i < 3; i++ {\n body()\n}":     {Line: 4, Col: 13},
		"for i := 0; ; i++ {\n body()\n}":          {Line: 4, Col: 15},
		"for ok() {\n body()\n}":                   {Line: 4, Col: 5},
		"for {\n body()\n}":                        {},
		"for range 3 {\n body()\n}":                {},
		"for i := range list() {\n body(i)\n}":     {},
		"if ok() {\n body()\n}":                    {},
		"for i := 0; i < 3; func() { i++ }() {\n}": {Line: 4, Col: 13},
	} {
		blocks, _, _ := parseBody(t, src)
		var got []SourcePoint
		for _, b := range blocks {
			if b.Head != (SourcePoint{}) {
				got = append(got, b.Head)
			}
		}
		switch {
		case want == SourcePoint{}:
			if len(got) != 0 {
				t.Errorf("%q: heads %v, want none", src, got)
			}
		case len(got) != 1 || got[0] != want:
			t.Errorf("%q: heads %v, want only %v", src, got, want)
		}
	}
}

// TestCollectBlocksStopsEarly pins which loops need not get to their last turn,
// by the line of the source each starts on.
func TestCollectBlocksStopsEarly(t *testing.T) {
	for src, want := range map[string][]int{
		"for range 3 {\n body()\n}":                                           nil,
		"for range 3 {\n break\n}":                                            {1},
		"for range 3 {\n if ok() { break }\n body()\n}":                       {1},
		"for range 3 {\n if ok() { continue }\n body()\n}":                    nil,
		"for range 3 {\n if ok() { return }\n body()\n}":                      {1},
		"for range 3 {\n if ok() { goto end }\n}\nend:\nbody()":               {1},
		"for range 3 {\n func() { return }()\n}":                              nil,
		"for range 3 {\n switch {\n case ok(): break\n }\n}":                  nil,
		"for range 3 {\n switch {\n case ok(): fallthrough\n default:\n }\n}": nil,
		"for range 3 {\n switch {\n case ok(): continue\n }\n}":               nil,
		"a: for range 3 {\n switch {\n case ok(): break a\n }\n}":             {1},
		"for range 3 {\n for range 3 {\n break\n }\n}":                        {2},
		"a: for range 3 {\n for range 3 {\n continue a\n }\n}":                {2},
		"a: for range 3 {\n for range 3 {\n break a\n }\n}":                   {1, 2},
		"a: switch {\n case ok():\n for range 3 {\n break a\n }\n}":           {3},
		"for range 3 {\n func() {\n for range 3 {\n return\n }\n }()\n}":      {3},
	} {
		blocks, _, _ := parseBody(t, src)
		var got []int
		for _, b := range blocks {
			if b.StopsEarly {
				got = append(got, b.StartLine-3) // parseBody writes three lines ahead
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: the loops on lines %v stop early, want %v", src, got, want)
		}
	}
}

// contains is the containment test a consumer of Block would write.
func contains(b Block, pos token.Position) bool {
	afterStart := pos.Line > b.StartLine || (pos.Line == b.StartLine && pos.Column >= b.StartCol)
	beforeEnd := pos.Line < b.EndLine || (pos.Line == b.EndLine && pos.Column <= b.EndCol)
	return afterStart && beforeEnd
}

// TestCollectBlocksExclusivity demonstrates the question the group answers: two
// statements that cannot both run, though they are adjacent in source order.
func TestCollectBlocksExclusivity(t *testing.T) {
	blocks, _, _ := parseBody(t, "if x() {\n a()\n} else {\n b()\n}\nif y() {\n c()\n}")
	if len(blocks) != 3 {
		t.Fatalf("want 3 blocks, got %d (%s)", len(blocks), shape(blocks))
	}
	ifArm, elseArm, other := blocks[0], blocks[1], blocks[2]
	if ifArm.Group != elseArm.Group {
		t.Errorf("if and else arms must share a group: %d vs %d", ifArm.Group, elseArm.Group)
	}
	if other.Group == ifArm.Group {
		t.Errorf("an unrelated if must not share the first chain's group")
	}
	if ifArm.Group == 0 || other.Group == 0 {
		t.Errorf("conditional arms must carry a group, got %d and %d", ifArm.Group, other.Group)
	}
}

// TestCollectBlocksTerminates pins the fact that makes Go's dominant idiom
// legible: an arm that exits means nothing after its conditional runs when the
// arm did, so the two are alternatives even though only one is inside an arm.
//
// Only syntactic certainty counts. A call that never returns by convention
// (os.Exit, log.Fatal) is not one — deciding that needs the type checker, the
// answer would be a guess for any project-local wrapper, and a wrong
// "terminates" turns sequential statements into alternatives.
func TestCollectBlocksTerminates(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []bool // per block, in source order
	}{
		{"arm ending in return", "if x() {\n a()\n return\n}", []bool{true}},
		{"arm falling through", "if x() {\n a()\n}", []bool{false}},
		{"panic ends an arm", "if x() {\n panic(\"no\")\n}", []bool{true}},
		{"a call that merely looks final does not", "if x() {\n exit()\n}", []bool{false}},
		{"else returns, if does not", "if x() {\n a()\n} else {\n return\n}", []bool{false, true}},
		// A branch statement leaves the region without ending the path: after a
		// `break` the statement following the switch runs, which is exactly
		// what "terminates" must not claim.
		{"break does not end a case", "switch v() {\ncase 1:\n a()\n break\ncase 2:\n b()\n}", []bool{false, false}},
		{"fallthrough does not", "switch v() {\ncase 1:\n a()\n fallthrough\ncase 2:\n b()\n}", []bool{false, false}},
		{"continue does not end a loop body", "for x() {\n continue\n}", []bool{false}},
		{"return inside a case does", "switch v() {\ncase 1:\n return\ncase 2:\n b()\n}", []bool{true, false}},
		{"empty arm", "if x() {\n}", []bool{false}},
		// As in go/types, trailing empty statements do not hide the final one.
		{"trailing empty statements after a return", "if x() {\n return; ;\n}", []bool{true}},
		{"trailing empty statements after a panic", "if x() {\n panic(\"no\"); ;\n}", []bool{true}},
		{"a labeled return", "if x() {\n goto L\n L: return\n}", []bool{true, false}},
		{"an arm of only empty statements", "if x() {\n ; ;\n}", []bool{false}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blocks, _, _ := parseBody(t, tc.body)
			if len(blocks) != len(tc.want) {
				t.Fatalf("got %d blocks (%s), want %d", len(blocks), shape(blocks), len(tc.want))
			}
			for i, want := range tc.want {
				if blocks[i].Terminates != want {
					t.Errorf("block %d (%s): Terminates = %v, want %v",
						i, blocks[i].Kind, blocks[i].Terminates, want)
				}
			}
		})
	}
}

// TestCollectBlocksLeaves pins where a `break` or `continue` ending a region
// lands, resolved as Go resolves it: an unlabeled continue leaves the innermost
// loop, an unlabeled break the innermost loop, switch or select — so a break in
// a case inside a loop ends the case — and a label names its statement. A
// branch whose target is the region itself skips nothing and records nothing,
// and so does fallthrough. A goto is a block of its own, which leaves nothing:
// where it lands is not followed.
func TestCollectBlocksLeaves(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []int // Block.Leaves per block, in source order
	}{
		{"continue in an arm leaves the loop body",
			"for x() {\n if y() {\n continue\n }\n a()\n}", []int{0, 1}},
		{"break in an arm leaves the loop body",
			"for x() {\n if y() {\n break\n }\n a()\n}", []int{0, 1}},
		{"a range loop is a loop",
			"for range xs() {\n if y() {\n continue\n }\n}", []int{0, 1}},
		{"break in a case inside a loop leaves the case, not the loop",
			"for x() {\n switch v() {\n case 1:\n  if y() {\n   break\n  }\n  a()\n }\n b()\n}", []int{0, 0, 2}},
		{"continue in a case leaves the loop",
			"for x() {\n switch v() {\n case 1:\n  continue\n }\n b()\n}", []int{0, 1}},
		{"break in a select clause leaves the clause",
			"for {\n select {\n case <-ch:\n  if y() {\n   break\n  }\n  a()\n }\n}", []int{0, 0, 2}},
		{"break in a type switch leaves the clause",
			"for {\n switch v.(type) {\n case int:\n  if y() {\n   break\n  }\n  a()\n }\n}", []int{0, 0, 2}},
		{"labeled continue leaves the outer loop",
			"outer:\nfor x() {\n for y() {\n  if z() {\n   continue outer\n  }\n }\n a()\n}", []int{0, 0, 1}},
		{"labeled break leaves the outer loop",
			"outer:\nfor x() {\n for y() {\n  if z() {\n   break outer\n  }\n }\n a()\n}", []int{0, 0, 1}},
		{"labeled break of a switch from a loop in its case",
			"sw:\nswitch v() {\ncase 1:\n for x() {\n  if y() {\n   break sw\n  }\n }\n a()\n}", []int{0, 0, 1}},
		{"a for loop's post region is not the body",
			"for i := 0; i < 1; i++ {\n if y() {\n continue\n }\n a()\n}", []int{0, 0, 0, 3}},
		{"a branch ending its own loop body records nothing",
			"for x() {\n a()\n continue\n}", []int{0}},
		{"a break ending its own case records nothing",
			"switch v() {\ncase 1:\n a()\n break\n}", []int{0}},
		{"a goto leaves nothing",
			"for x() {\n if y() {\n goto done\n }\n a()\n}\ndone:\n b()", []int{0, 0, 0}},
		{"fallthrough records nothing",
			"for x() {\n switch v() {\n case 1:\n  fallthrough\n case 2:\n }\n}", []int{0, 0, 0}},
		{"a literal's branches stay inside it",
			"for x() {\n f := func() {\n  for {\n   if y() {\n    break\n   }\n  }\n }\n if z() {\n  continue\n }\n f()\n}", []int{0, 0, 0, 3, 1}},
		{"trailing empty statements after a continue",
			"for x() {\n if y() {\n continue; ;\n }\n a()\n}", []int{0, 1}},
		{"trailing empty statements after a break",
			"for x() {\n if y() {\n break; ;\n }\n a()\n}", []int{0, 1}},
		{"a branch with no target records nothing",
			"if x() {\n break\n}", []int{0}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blocks, _, _ := parseBody(t, tc.body)
			if len(blocks) != len(tc.want) {
				t.Fatalf("got %d blocks (%s), want %d", len(blocks), shape(blocks), len(tc.want))
			}
			for i, want := range tc.want {
				if blocks[i].Leaves != want {
					t.Errorf("block %d (%s): Leaves = %d, want %d", i, blocks[i].Kind, blocks[i].Leaves, want)
				}
				if blocks[i].Terminates {
					t.Errorf("block %d (%s): a branch must not count as terminating", i, blocks[i].Kind)
				}
			}
		})
	}
}

// TestCollectBlocksFallsThrough records which switch cases run on into the
// next clause, the fact that keeps a fallthrough chain from reading as
// alternatives.
func TestCollectBlocksFallsThrough(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []bool // Block.FallsThrough per block, in source order
	}{
		{"a case ending in fallthrough",
			"switch v() {\ncase 1:\n a()\n fallthrough\ncase 2:\n b()\n}", []bool{true, false}},
		{"a chain into default",
			"switch v() {\ncase 1:\n fallthrough\ncase 2:\n fallthrough\ndefault:\n}", []bool{true, true, false}},
		{"a case ending otherwise",
			"switch v() {\ncase 1:\n a()\ncase 2:\n break\n}", []bool{false, false}},
		{"a fallthrough-ended case inside an arm is the case's, not the arm's",
			"if x() {\n switch v() {\n case 1:\n  fallthrough\n case 2:\n }\n}", []bool{false, true, false}},
		{"trailing empty statements after the fallthrough",
			"switch v() {\ncase 1:\n fallthrough; ;\ncase 2:\n}", []bool{true, false}},
		{"a labeled fallthrough",
			"switch v() {\ncase 1:\n goto L\n L: M: fallthrough\ncase 2:\n}", []bool{true, false, false}},
		{"an empty case body",
			"switch v() {\ncase 1:\n ;\ncase 2:\n}", []bool{false, false}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blocks, _, _ := parseBody(t, tc.body)
			if len(blocks) != len(tc.want) {
				t.Fatalf("got %d blocks (%s), want %d", len(blocks), shape(blocks), len(tc.want))
			}
			for i, want := range tc.want {
				if blocks[i].FallsThrough != want {
					t.Errorf("block %d (%s): FallsThrough = %v, want %v", i, blocks[i].Kind, blocks[i].FallsThrough, want)
				}
			}
		})
	}
}

func TestCollectBlocksNilSafety(t *testing.T) {
	if got := collectBlocks(nil, token.NewFileSet(), nil); got != nil {
		t.Errorf("nil body: want nil, got %v", got)
	}
	if got := collectBlocks(&ast.BlockStmt{}, nil, nil); got != nil {
		t.Errorf("nil fileset: want nil, got %v", got)
	}
	if got := collectBlocks(&ast.BlockStmt{}, token.NewFileSet(), nil); got != nil {
		t.Errorf("empty body: want nil, got %v", got)
	}
	// A synthesized switch with no clause list: the parser never produces one,
	// but metadata is also built over nodes this package synthesizes, and a
	// collector that panicked there would take a whole run down.
	synthetic := &ast.BlockStmt{List: []ast.Stmt{
		&ast.SwitchStmt{},
		&ast.SelectStmt{},
	}}
	if got := collectBlocks(synthetic, token.NewFileSet(), nil); got != nil {
		t.Errorf("switch/select without a body: want nil, got %v", got)
	}
}

// TestBlockSurvivesYAMLRoundTrip guards the 1-BASED encoding of Parent and
// Group. Metadata is written and read back (LoadMetadata), and these fields are
// omitempty, so a plain 0-based index would serialize "the first block" and
// "no parent" identically — reading back a nesting relation that was never
// written. The zero value has to mean "none" for that reason, and this test
// fails if anyone re-bases the indices.
func TestBlockSurvivesYAMLRoundTrip(t *testing.T) {
	blocks, _, _ := parseBody(t, "if x() {\n if y() {\n  a()\n } else {\n  b()\n }\n}")
	if got := shape(blocks); got != "if:-:1 if:1:2 else:1:2" {
		t.Fatalf("fixture shape changed: %q", got)
	}

	data, err := yaml.Marshal(blocks)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back []Block
	if err := yaml.Unmarshal(data, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got := shape(back); got != shape(blocks) {
		t.Errorf("round trip changed the structure:\n got %q\nwant %q\nyaml:\n%s",
			shape(back), shape(blocks), data)
	}
	// The outermost arm has no parent, so its field must be absent rather than
	// written as an index some reader would resolve to a block.
	if strings.Contains(strings.SplitN(string(data), "- kind: if", 2)[1][:60], "parent:") {
		t.Errorf("a parentless block serialized a parent field:\n%s", data)
	}
}

func TestBodyEndLine(t *testing.T) {
	src := "package p\n\nfunc h() {\n a()\n}\n\nfunc noBody()\n"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "h.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var withBody, without *ast.FuncDecl
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fn.Name.Name == "h" {
			withBody = fn
		} else {
			without = fn
		}
	}
	if got := bodyEndLine(withBody, fset); got != 5 {
		t.Errorf("bodyEndLine = %d, want 5 (the closing brace)", got)
	}
	if got := bodyEndLine(without, fset); got != 0 {
		t.Errorf("declaration without a body: bodyEndLine = %d, want 0", got)
	}
	if got := bodyEndLine(nil, fset); got != 0 {
		t.Errorf("nil declaration: bodyEndLine = %d, want 0", got)
	}
}

// TestMethodRecordsBlocks pins issue #617: a method records its control-flow
// regions exactly as a function with the same body does. Methods used to record
// none, which left every control-flow query blind inside a method handler.
func TestMethodRecordsBlocks(t *testing.T) {
	const body = `{
	if bad {
		fail()
		return
	}
	for range 3 {
		fail()
	}
	succeed()
}`
	// The function and the method sit on lines that differ by a fixed offset,
	// so their ranges must agree once that offset is taken out.
	src := "package main\n\ntype API struct{}\n\ntype Doer interface{ Do(bad bool) }\n\n" +
		"func guard(bad bool) " + body + "\n\n" +
		"func (a *API) guard(bad bool) " + body + "\n\n" +
		"func fail()    {}\nfunc succeed() {}\n"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "guard.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{},
		Defs:  map[*ast.Ident]types.Object{},
		Uses:  map[*ast.Ident]types.Object{},
	}
	if _, err := (&types.Config{}).Check("main", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	pkgs := map[string]map[string]*ast.File{"main": {"guard.go": file}}
	md := GenerateMetadata(pkgs, map[*ast.File]*types.Info{file: info}, map[string]string{"main": "main"}, fset)

	var f *File
	for _, file := range md.SortedFiles("main") {
		f = file
	}
	if f == nil {
		t.Fatal("no file recorded for package main")
	}
	fn := f.Functions["guard"]
	if fn == nil || len(fn.Blocks) == 0 {
		t.Fatalf("function guard recorded no blocks: %+v", fn)
	}
	api := f.Types["API"]
	if api == nil || len(api.Methods) != 1 {
		t.Fatalf("want one method on API, got %+v", api)
	}
	m := api.Methods[0]
	if got, want := shape(m.Blocks), shape(fn.Blocks); got != want {
		t.Fatalf("method blocks %q, want the function's %q", got, want)
	}
	offset := m.Blocks[0].StartLine - fn.Blocks[0].StartLine
	if offset <= 0 {
		t.Fatalf("method blocks start at line %d, function's at %d: the method's own body was not walked",
			m.Blocks[0].StartLine, fn.Blocks[0].StartLine)
	}
	for i := range fn.Blocks {
		want := fn.Blocks[i]
		want.StartLine += offset
		want.EndLine += offset
		if m.Blocks[i] != want {
			t.Errorf("method block %d = %+v, want %+v", i, m.Blocks[i], want)
		}
	}

	// The method's EndLine bounds its body exactly as the function's does.
	if fn.EndLine == 0 || m.EndLine != fn.EndLine+offset {
		t.Errorf("method EndLine = %d, want the function's %d shifted by %d", m.EndLine, fn.EndLine, offset)
	}

	// An interface method has no body, so no regions and no end.
	for _, im := range f.Types["Doer"].Methods {
		if len(im.Blocks) != 0 || im.EndLine != 0 {
			t.Errorf("interface method recorded a body: blocks %+v, end line %d", im.Blocks, im.EndLine)
		}
	}
}

// TestCollectBlocksScopeExtent pins where an initializer's scope ends: with the
// whole statement, every else arm included, and not a line earlier or later.
func TestCollectBlocksScopeExtent(t *testing.T) {
	blocks, fset, fn := parseBody(t, "if h := f(); h != nil {\n a()\n} else {\n b()\n}\nafter()")
	scope := blocks[0]
	if scope.Kind != BlockScope {
		t.Fatalf("first block is %s, want scope", scope.Kind)
	}
	at := map[string]token.Position{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok {
				at[id.Name] = fset.Position(id.Pos())
			}
		}
		return true
	})
	for name, want := range map[string]bool{"f": true, "a": true, "b": true, "after": false} {
		if got := contains(scope, at[name]); got != want {
			t.Errorf("scope contains %s() = %v, want %v", name, got, want)
		}
	}
}

// TestCollectBlocksScopeOnlyForDefine pins that only a `:=` initializer opens a
// scope: a plain `=` writes to an existing variable that outlives the
// statement, and a call-only initializer declares nothing.
func TestCollectBlocksScopeOnlyForDefine(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"define", "if h := f(); h != nil {\n a()\n}", true},
		{"assign", "if h = f(); h != nil {\n a()\n}", false},
		{"call", "if f(); true {\n a()\n}", false},
		{"switch assign", "switch h = f(); h {\n}", false},
	} {
		blocks, _, _ := parseBody(t, tc.body)
		got := false
		for _, b := range blocks {
			got = got || b.Kind == BlockScope
		}
		if got != tc.want {
			t.Errorf("%s: scope recorded = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// An arm that ends the program ends its region as a return does. The callee is
// judged by what it is, not by its spelling: a local called log is not the
// package.
func TestCollectBlocksCallsThatNeverReturn(t *testing.T) {
	m := metadataFor(t, `package main

import (
	"log"
	"os"
	stdlog "log"
)

type quiet struct{}

func (quiet) Fatal(string) {}

func fail() { os.Exit(1) }

func exits(n int, l *log.Logger) {
	if n == 0 { os.Exit(1) }
	if n == 1 { stdlog.Fatalf("%d", n) }
	if n == 2 { l.Fatalln(n) }
}

func goesOn(n int) {
	log := quiet{}
	if n == 0 { log.Fatal("no") }
	if n == 1 { fail() }
}

func main() { exits(1, nil); goesOn(1) }
`)
	for name, want := range map[string]bool{"exits": true, "goesOn": false} {
		var fn *Function
		for _, pkg := range m.Packages {
			for _, f := range pkg.Files {
				if f.Functions[name] != nil {
					fn = f.Functions[name]
				}
			}
		}
		if fn == nil || len(fn.Blocks) == 0 {
			t.Fatalf("%s has no blocks", name)
		}
		for i, b := range fn.Blocks {
			if b.Terminates != want {
				t.Errorf("%s: block %d Terminates = %v, want %v", name, i, b.Terminates, want)
			}
		}
	}
}
