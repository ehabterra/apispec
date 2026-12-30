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

// TestConstIntIsProvedByTheTypeChecker: an argument carries an integer value
// only when go/types proved it a constant, whatever it is called; a variable
// holding the same number, or a constant spelled like another, does not
// borrow one.
func TestConstIntIsProvedByTheTypeChecker(t *testing.T) {
	meta := metadataFor(t, `package p

const denied = 401
const StatusUnauthorized = 200

func use(a ...int) {}

func main() {
	code := 401
	use(denied, StatusUnauthorized, code, 7)
}
`)
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		if meta.StringPool.GetString(edge.Callee.Name) != "use" {
			continue
		}
		// A bare literal is read from its text, as before.
		wants := []int{401, 200, 0, 0}
		for j, w := range wants {
			a := edge.Args[j]
			if got, _ := meta.ConstStatusOf(a); got != w {
				t.Errorf("arg %d (%s): got %d, want %d", j, a.GetName(), got, w)
			}
		}
		return
	}
	t.Fatal("no use call found")
}

// TestConstStatusIsOnlyTheConstantItself: an outer expression that starts where
// the constant does (a method on it, a sum, a product, a comparison, a
// difference) is not a status, and does not borrow the constant's value.
func TestConstStatusIsOnlyTheConstantItself(t *testing.T) {
	meta := metadataFor(t, `package p

type Status int

func (s Status) String() string { return "x" }

const unauth Status = 401
const base = 401

func use(a ...any) {}

func main() {
	n := 3
	use(unauth, unauth.String, unauth.String(), base+n, base*n, base == n, base-401, base)
}
`)
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		if meta.StringPool.GetString(edge.Callee.Name) != "use" {
			continue
		}
		// The constant itself answers; every expression around it does not.
		wants := []int{401, 0, 0, 0, 0, 0, 0, 401}
		for j, w := range wants {
			if got, _ := meta.ConstStatusOf(edge.Args[j]); got != w {
				t.Errorf("arg %d (%s): got %d, want %d", j, edge.Args[j].GetKind(), got, w)
			}
		}
		return
	}
	t.Fatal("no use call found")
}

// TestArgParamsAreTheDeclaredParameters: the type each argument is passed to,
// read from the callee's signature, so `any` and `...any` can be told from a
// writer and an integer without naming a package.
func TestArgParamsAreTheDeclaredParameters(t *testing.T) {
	meta := metadataFor(t, `package p

import (
	"fmt"
	"net/http"
)

type Code int

func send(w http.ResponseWriter, c Code, msg string) {}

func main() {
	var w http.ResponseWriter
	send(w, 401, "x")
	fmt.Sprint(w, 401)
	_ = len("no status here")
}
`)
	type got struct {
		typ     string
		integer bool
	}
	seen := map[string][]got{}
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		name := meta.StringPool.GetString(edge.Callee.Name)
		if edge.ArgParams == nil {
			continue
		}
		for _, p := range *edge.ArgParams {
			seen[name] = append(seen[name], got{meta.StringPool.GetString(p.Type), p.Integer})
		}
	}
	if len(seen["len"]) != 0 {
		t.Errorf("a call with no status constant records nothing, got %v", seen["len"])
	}
	if s := seen["send"]; len(s) != 3 || s[0].typ != "net/http.ResponseWriter" || s[0].integer || !s[1].integer || s[1].typ != "p.Code" && s[1].typ != "Code" {
		t.Errorf("send: %v", s)
	}
	if s := seen["Sprint"]; len(s) != 2 || s[0].integer || s[1].integer || s[0].typ != "any" && s[0].typ != "interface{}" {
		t.Errorf("Sprint takes any for both: %v", s)
	}
}
