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
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_WriteSinkAppend covers issue #1018: appending JSON whitespace to
// a marshalled document leaves its type, in each spelling of the append.
func TestTestdata_WriteSinkAppend(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "write_sink_append", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	for _, tc := range []struct{ path, typ string }{
		{"/byte", "Byte"},
		{"/string-spread", "StringSpread"},
		{"/converted-spread", "ConvertedSpread"},
		{"/several", "Several"},
		{"/constant", "Constant"},
		{"/nested", "Nested"},
		{"/assigned", "Assigned"},
		{"/reassigned", "Reassigned"},
		{"/returned", "Returned"},
		{"/returned-var", "ReturnedVar"},
		{"/appended-call", "AppendedCall"},
		// A fallback for a failed marshal keeps the type, as before #1018.
		{"/helper-fallback", "HelperFallback"},
		// An alias keeps what its source held when it was appended to.
		{"/alias-kept", "First"},
		{"/alias-chain", "First"},
		{"/helper-alias", "HelperAlias"},
		// A named byte constant is as known as its literal.
		{"/named-byte", "NamedByte"},
		{"/typed-byte", "TypedByte"},
	} {
		op := opFor(out.Paths[tc.path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", tc.path, mapPathKeys(out.Paths))
			continue
		}
		if !responseRefsAt(op.Responses, "200", tc.typ) {
			t.Errorf("GET %s: expected 200 to ref %s, got %+v", tc.path, tc.typ, op.Responses["200"].Content)
		}
	}

	// Appending anything else makes different bytes: the marshalled value no
	// longer describes them.
	for _, tc := range []struct{ path, typ string }{
		{"/other-bytes", "OtherBytes"},
		{"/other-literal", "OtherLiteral"},
		{"/mixed", "Mixed"},
		{"/other-reassigned", "OtherReassigned"},
		{"/prefixed", "Prefixed"},
		{"/alias-kept", "Second"},
		{"/alias-chain", "Second"},
		// A helper's returned local is what reaches the return.
		{"/helper-dirty", "HelperDirty"},
		{"/helper-dirty-self", "HelperDirtySelf"},
		{"/helper-dirty-branch", "HelperDirtyBranch"},
		{"/helper-dirty-later", "HelperDirtyLater"},
		{"/helper-replaced", "HelperReplaced"},
		{"/named-brace", "NamedBrace"},
		// A variable may hold anything by the time it is appended.
		{"/variable-byte", "VariableByte"},
	} {
		op := opFor(out.Paths[tc.path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", tc.path, mapPathKeys(out.Paths))
			continue
		}
		if responseRefsAt(op.Responses, "200", tc.typ) {
			t.Errorf("GET %s: 200 must not ref %s", tc.path, tc.typ)
		}
	}
}
