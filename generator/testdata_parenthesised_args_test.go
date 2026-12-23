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

package generator

import (
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ParenthesisedArgs locks in issue #884: a parenthesised
// registration argument is the value inside the parentheses. Before the fix
// `func f(e *gin.Engine, p string, h gin.HandlerFunc) { e.POST(p, (h)) }`
// dropped `/x` entirely, while the same body as a method documented it.
//
// Every route is asserted on its path, its verb and its handler's response, so
// a dropped route, a `{path}` placeholder or a handler left as its type fails
// as loudly as a missing path. The 201/200 split distinguishes the two
// handlers: createItem answers 201, listItems answers 200.
func TestTestdata_ParenthesisedArgs(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "parenthesised_args", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	assertExactOperations(t, out, map[string][]string{
		"/x":           {"POST"},
		"/call-paren":  {"POST"},
		"/conv-inner":  {"POST"},
		"/paren-conv":  {"POST"},
		"/paren-path":  {"POST"},
		"/paren-both":  {"POST"},
		"/method":      {"POST"},
		"/direct":      {"POST"},
		"/direct-path": {"POST"},
		"/mw":          {"GET"},
		// Parenthesised receivers keep their group prefix.
		"/v1/grouped": {"GET"},
		"/v2/inline":  {"GET"},
		// A parenthesised group handed to a helper keeps its prefix.
		"/grp/r": {"GET"},
		"/v/r":   {"GET"},
	})

	for _, tc := range []struct {
		path, method, status string
	}{
		{"/x", "POST", "201"},
		{"/call-paren", "POST", "200"},
		{"/conv-inner", "POST", "201"},
		{"/paren-conv", "POST", "201"},
		{"/paren-path", "POST", "201"},
		{"/paren-both", "POST", "201"},
		{"/method", "POST", "201"},
		{"/direct", "POST", "201"},
		{"/direct-path", "POST", "200"},
		{"/mw", "GET", "200"},
		{"/v1/grouped", "GET", "200"},
		{"/v2/inline", "GET", "200"},
		{"/grp/r", "GET", "200"},
		{"/v/r", "GET", "200"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			op := opFor(out.Paths[tc.path], tc.method)
			if op == nil {
				t.Fatalf("%s %s missing; have %v", tc.method, tc.path, mapPathKeys(out.Paths))
			}
			if _, ok := op.Responses[tc.status]; !ok || len(op.Responses) != 1 {
				t.Errorf("responses = %v, want the handler's %s alone", keysOf(op.Responses), tc.status)
			}
			if strings.Contains(op.OperationID, "HandlerFunc") {
				t.Errorf("operationId = %q names the handler's type, not the handler", op.OperationID)
			}
		})
	}
}
