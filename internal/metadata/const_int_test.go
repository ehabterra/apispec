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

// TestArgParamsStatusIsTheProvedValueOfTheWholeArgument: the status recorded for
// an argument is the type checker's value of the whole expression. A name that
// looks like a status, a variable, a method on a constant, and any expression
// that merely starts with a constant (a sum, a product, a difference, a
// comparison) have their own value or none; numbers in any base, a conversion
// and constant arithmetic are exact.
func TestArgParamsStatusIsTheProvedValueOfTheWholeArgument(t *testing.T) {
	meta := metadataFor(t, `package p

type Status int

func (s Status) String() string { return "x" }

const unauth Status = 401
const base = 401
const StatusUnauthorized = 200

func use(a ...any) {}

func main() {
	n, code := 3, 401
	use(base, unauth, StatusUnauthorized, code, 401, 0x191, 0401, int(401), 200+201, unauth.String(), unauth.String, base+n, base*n, base == n, base-401, base-201, 7)
}
`)
	for i := range meta.CallGraph {
		edge := &meta.CallGraph[i]
		if meta.StringPool.GetString(edge.Callee.Name) != "use" {
			continue
		}
		// 0401 is octal (257), so not a refusal; 200 is a status of its own value.
		wants := []int{401, 401, 200, 0, 401, 401, 257, 401, 401, 0, 0, 0, 0, 0, 0, 200, 0}
		for j, w := range wants {
			if got := (*edge.ArgParams)[j].Status; got != w {
				t.Errorf("arg %d: status %d, want %d", j, got, w)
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
