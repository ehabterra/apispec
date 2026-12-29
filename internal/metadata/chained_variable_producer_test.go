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

import "testing"

// TestChainedVariableLinksLastCall checks that a variable assigned a chain of
// calls is linked to the LAST call of it (#1184). Every call of
// `s := b.Add(1).Add(2).Add(3)` names s as its variable, and the value s holds is
// the third Add; the others are only its receivers. Linking the first lost
// the second prefix of every router built this way in a function other than main.
//
// The call in an argument is the other half: `s := b.Add(c.Sub(b))` has
// two calls too, but the inner one is not on the receiver chain and must
// not take the link from the outer one.
func TestChainedVariableLinksLastCall(t *testing.T) {
	meta := metadataFor(t, `package p

import "time"

type B struct{}

func (b *B) Step(s string) *B { return b }

func three(b time.Time) time.Time {
	s := b.Add(1).Add(2).Add(3)
	return s
}

func arg(b, c time.Time) time.Time {
	s := b.Add(c.Sub(b))
	return s
}

func own(b *B) *B {
	s := b.Step("a").Step("b").Step("c")
	return s
}

func oneLine(b time.Time) time.Time {
//line gen.go:5
	s := b.Add(1).Add(2).Add(3)
	return s
}

func main() {
	b := &B{}
	three(time.Time{})
	arg(time.Time{}, time.Time{})
	own(b)
	oneLine(time.Time{})
}
`)
	var checked int
	for key, link := range meta.GetAssignmentRelationships() {
		if key.Name != "s" || link.Edge == nil {
			continue
		}
		fn := meta.StringPool.GetString(link.Edge.Caller.Name)
		callee := meta.StringPool.GetString(link.Edge.Callee.Name)
		switch fn {
		case "three":
			checked++
			depth := 0
			for p := link.Edge.ChainParent; p != nil; p = p.ChainParent {
				depth++
			}
			if callee != "Add" || depth != 2 {
				t.Errorf("three: s is linked to %s with %d chain parents; want the third Add, which has two", callee, depth)
			}
		case "own", "oneLine":
			// a chain that starts in the project (#1215), and one whose links
			// share a position, keep the link to the first call
			checked++
			if link.Edge.ChainParent != nil {
				t.Errorf("%s: s is linked to a later %s; want the first call", fn, callee)
			}
		case "arg":
			checked++
			if callee != "Add" {
				t.Errorf("arg: s is linked to %s; want the outer Add, the call in its argument is not on the receiver chain", callee)
			}
		}
	}
	if checked != 4 {
		t.Fatalf("expected links for s in all four functions, checked %d", checked)
	}
}
