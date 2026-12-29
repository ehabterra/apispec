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
// `s := template.New("a").Delims(...).Option(...)` names s as its variable, and the value s holds is
// the last call; the others are only its receivers. Linking the first lost
// the second prefix of every router built this way in a function other than main.
//
// Only chains made of library calls move the link: one that starts with a
// function of the project keeps the first call (#1215).
//
// The call in an argument is the other half: `s := base.Lookup(template.New("x").Name())` has
// two chains too, but the inner one is not on the receiver chain and must
// not take the link from the outer one.
func TestChainedVariableLinksLastCall(t *testing.T) {
	meta := metadataFor(t, `package p

import "text/template"

func three() *template.Template {
	s := template.New("a").Delims("{", "}").Option("x")
	return s
}

func arg(base *template.Template) *template.Template {
	s := base.Lookup(template.New("x").Name())
	return s
}

func main() {
	three()
	arg(nil)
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
			if callee != "Option" || depth != 2 {
				t.Errorf("three: s is linked to %s with %d chain parents; want the third call, which has two", callee, depth)
			}
		case "arg":
			checked++
			if callee != "Lookup" {
				t.Errorf("arg: s is linked to %s; want the outer Lookup, the call in its argument is not on the receiver chain", callee)
			}
		}
	}
	if checked != 2 {
		t.Fatalf("expected links for s in three and arg, checked %d", checked)
	}
}
