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
	"strconv"
	"testing"
)

// inheritedSrc lays out the frames the cases walk: h is the handler, helper the
// frame its call at line 12 opens, and inner the one helper's call at line 23
// opens. Line numbers are load-bearing.
const inheritedSrc = `package main

func h(bad bool) {
	status()
	if bad {
		status()
		return
	}
	if bad {
		status()
	}
	helper()
	status()
	f := func() {
		status()
		helper()
	}
	f()
}

func helper() {
	status()
	inner()
}

func inner()  {}
func status() {}
`

// callID is an instance ID for a call at line:col of h.go, shaped as the
// tracker writes them.
func callID(name string, line, col int) string {
	return "main." + name + "@h.go:" + strconv.Itoa(line) + ":" + strconv.Itoa(col)
}

func TestSameDecl(t *testing.T) {
	idx := blockIndexOf(t, map[string]string{"h.go": inheritedSrc})
	pos := func(line int) codePos { return codePos{file: "h.go", line: line, col: 2} }
	cases := []struct {
		name string
		a, b codePos
		want bool
	}{
		{"two statements of h", pos(4), pos(12), true},
		{"a literal is part of the declaration it is written in", pos(4), pos(15), true},
		{"h and helper", pos(12), pos(22), false},
		{"a function with no branch is still a declaration", pos(22), pos(23), true},
		{"another file", pos(4), codePos{file: "g.go", line: 12, col: 2}, false},
		{"no position", pos(4), codePos{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := idx.sameDecl(tc.a, tc.b); got != tc.want {
				t.Errorf("sameDecl(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

// TestInheritedWrite pins the ancestor-frame lookup pairing uses for a body
// whose own frame wrote no status (issue #622): the nearest frame with a write
// ahead of its call decides, and only a write that dominates the call is in
// effect.
func TestInheritedWrite(t *testing.T) {
	idx := blockIndexOf(t, map[string]string{"h.go": inheritedSrc})
	pos := func(line int) codePos { return codePos{file: "h.go", line: line, col: 2} }
	toHelper := callID("helper", 12, 2)
	toInner := toHelper + chainSep + callID("inner", 23, 2)
	// The handler's writes in source order: above everything, in the
	// early-return arm, in a branch the call does not always follow, after the
	// call, and inside the literal.
	top, arm, branch, after := pos(4), pos(6), pos(10), pos(13)

	cases := []struct {
		name      string
		chain     string
		writes    map[string][]codePos
		wantFrame string
		wantIdx   int
	}{
		{
			name:    "the write above the call is in effect",
			chain:   toHelper,
			writes:  map[string][]codePos{"": {top, after}},
			wantIdx: 0,
		},
		{
			// The arm returns before the call, so the write above it decides.
			name:    "a write on an early-return arm is skipped",
			chain:   toHelper,
			writes:  map[string][]codePos{"": {top, arm}},
			wantIdx: 0,
		},
		{
			// The call may or may not have passed the 400: undetermined, and
			// the write above it does not get through.
			name:    "a write in a branch the call does not always follow decides nothing",
			chain:   toHelper,
			writes:  map[string][]codePos{"": {top, branch}},
			wantIdx: -1,
		},
		{
			name:    "a write after the call is not in effect",
			chain:   toHelper,
			writes:  map[string][]codePos{"": {after}},
			wantIdx: -1,
		},
		{
			name:    "two frames out",
			chain:   toInner,
			writes:  map[string][]codePos{"": {top}},
			wantIdx: 0,
		},
		{
			// helper's own write above its call to inner is the nearest.
			name:      "the nearest frame decides",
			chain:     toInner,
			writes:    map[string][]codePos{"": {top}, toHelper: {pos(22)}},
			wantFrame: toHelper,
			wantIdx:   0,
		},
		{
			name:    "a call from inside a literal",
			chain:   callID("helper", 16, 3),
			writes:  map[string][]codePos{"": {pos(15)}},
			wantIdx: 0,
		},
		{
			// Dominance answers permissively across functions, so a write the
			// index cannot place in the call's declaration decides nothing.
			name:    "a write in another declaration",
			chain:   toHelper,
			writes:  map[string][]codePos{"": {pos(22)}},
			wantIdx: -1,
		},
		{
			name:    "no write anywhere",
			chain:   toInner,
			writes:  map[string][]codePos{},
			wantIdx: -1,
		},
		{
			name:    "the handler's own frame inherits nothing",
			chain:   "",
			writes:  map[string][]codePos{"": {top}},
			wantIdx: -1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frame, i, _ := inheritedWrite(idx, tc.chain, tc.writes)
			if i != tc.wantIdx || (i >= 0 && frame != tc.wantFrame) {
				t.Errorf("inheritedWrite(%q) = (%q, %d), want (%q, %d)", tc.chain, frame, i, tc.wantFrame, tc.wantIdx)
			}
		})
	}
}

// TestFramesBelow pins how a fact inherited from an outer frame is followed
// back down to the statement that inherits it (issue #665): each frame below
// with the call it goes on through, and the statement itself in the last.
func TestFramesBelow(t *testing.T) {
	toHelper := callID("helper", 12, 2)
	toInner := toHelper + chainSep + callID("inner", 23, 2)
	body := codePos{file: "h.go", line: 26, col: 2}
	cases := []struct {
		name         string
		chain, frame string
		want         []chainPos
	}{
		{"from the handler, one frame down", toHelper, "", []chainPos{{toHelper, body}}},
		{"from the handler, two frames down", toInner, "", []chainPos{
			{toHelper, codePos{file: "h.go", line: 23, col: 2}},
			{toInner, body},
		}},
		{"from a helper frame", toInner, toHelper, []chainPos{{toInner, body}}},
		{"the statement's own frame", toInner, toInner, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := framesBelow(tc.chain, tc.frame, body)
			if len(got) != len(tc.want) {
				t.Fatalf("framesBelow(%q, %q) = %v, want %v", tc.chain, tc.frame, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("framesBelow(%q, %q)[%d] = %v, want %v", tc.chain, tc.frame, i, got[i], tc.want[i])
				}
			}
		})
	}
}

// TestDeclEntry pins the position a declaration is entered at: from it,
// alwaysFollows answers whether a statement runs whenever its function does.
func TestDeclEntry(t *testing.T) {
	idx := blockIndexOf(t, map[string]string{"h.go": inheritedSrc})
	pos := func(line int) codePos { return codePos{file: "h.go", line: line, col: 2} }
	cases := []struct {
		name   string
		at     codePos
		want   codePos
		always bool
	}{
		{"a statement on every path", pos(12), codePos{file: "h.go", line: 3, col: 1}, true},
		{"a statement in a branch", pos(10), codePos{file: "h.go", line: 3, col: 1}, false},
		{"a function with no branch", pos(23), codePos{file: "h.go", line: 21, col: 1}, true},
		{"outside every declaration", pos(1), codePos{}, false},
		{"another file", codePos{file: "g.go", line: 4, col: 2}, codePos{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := idx.declEntry(tc.at)
			if got != tc.want {
				t.Fatalf("declEntry(%v) = %v, want %v", tc.at, got, tc.want)
			}
			if got.valid() && idx.alwaysFollows(got, tc.at) != tc.always {
				t.Errorf("alwaysFollows(%v, %v) = %v, want %v", got, tc.at, !tc.always, tc.always)
			}
		})
	}
}
