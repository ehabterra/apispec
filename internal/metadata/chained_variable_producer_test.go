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
// `s := b.Step("a").Step("b").Step("c")` names s as its variable, and the value s holds is
// the third Step; the others are only its receivers. Linking the first lost
// the second prefix of every router built this way in a function other than main.
//
// The call in an argument is the other half: `s := b.Step(arg.Step("x"))` has
// two Step calls too, but the inner one is not on the receiver chain and must
// not take the link from the outer one.
func TestChainedVariableLinksLastCall(t *testing.T) {
	meta := metadataFor(t, `package p

type B struct{}

func (b *B) Step(s string) *B { return b }

func (b *B) Wrap(x *B) *B { return b }

func three(b *B) *B {
	s := b.Step("a").Step("b").Step("c")
	return s
}

func arg(b, c *B) *B {
	s := b.Wrap(c.Step("x"))
	return s
}

func main() {
	b := &B{}
	three(b)
	arg(b, b)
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
			if callee != "Step" || depth != 2 {
				t.Errorf("three: s is linked to %s with %d chain parents; want the third Step, which has two", callee, depth)
			}
		case "arg":
			checked++
			if callee != "Wrap" {
				t.Errorf("arg: s is linked to %s; want the outer Wrap, the call in its argument is not on the receiver chain", callee)
			}
		}
	}
	if checked != 2 {
		t.Fatalf("expected links for s in three and arg, checked %d", checked)
	}
}
