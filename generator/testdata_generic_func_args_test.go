// Copyright 2027 Ehab Terra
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
	"encoding/json"
	"strings"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// A generic helper whose only work is calling its function parameter is called
// under a type argument its caller does not have. Nothing in the helper itself
// is read: what is behind it is what it is handed, and a cheaper filter must
// keep that in every form (issue #1320). The `once` helpers beside them only
// build something.
func TestTestdata_GenericFuncArgs(t *testing.T) {
	out := loadTestdata(t, "generic_func_args", intspec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for path, name := range map[string]string{
		"/closure":   "Closure",
		"/named":     "Named",
		"/method":    "Method",
		"/forwarded": "Forwarded", // the caller's helper hands on what it was given
		"/relayed":   "Relayed",   // the same, under another type argument
		"/typed":     "Typed",     // the same, with a named function type
		"/tx":        "Tx",
	} {
		op := opFor(pathItem(t, out, path), "POST")
		if op == nil || op.RequestBody == nil {
			t.Errorf("POST %s: no request body", path)
			continue
		}
		b, _ := json.Marshal(op.RequestBody.Content["application/json"].Schema)
		if !strings.HasSuffix(string(b), "_"+name+`"}`) {
			t.Errorf("POST %s body = %s, want %s", path, b, name)
		}
	}

	// A closure held in a variable: the response is read. The request body is
	// not, which this records (#1327).
	if variable := opFor(pathItem(t, out, "/variable"), "POST"); variable != nil && variable.RequestBody != nil {
		t.Error("POST /variable: the request body is read now; assert it")
	}
	if held := opFor(pathItem(t, out, "/held"), "POST"); held == nil || held.RequestBody != nil {
		t.Error("POST /held: a named function held in a variable is read now (#1327); assert its body")
	}
	op := opFor(pathItem(t, out, "/variable"), "POST")
	if op == nil {
		t.Fatal("POST /variable is not documented")
	}
	if resp, ok := op.Responses["200"]; !ok {
		t.Error("POST /variable: no 200 response")
	} else if b, _ := json.Marshal(resp.Content["application/json"].Schema); !strings.HasSuffix(string(b), `_Variable"}`) {
		t.Errorf("POST /variable response = %s, want Variable", b)
	}
}
