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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_DiscardOverwrite locks in issue #1042: a body written to a
// variable that was overwritten with io.Discard is not the response, and a body
// that can still reach the response writer stays.
func TestTestdata_DiscardOverwrite(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "discard_overwrite", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	for _, path := range []string{
		"/discardThenWriter",
		"/alias",
		"/encoderVariable",
		"/encoderReassigned",
		"/conditional",
		"/switched",
		"/discardAfter",
		"/jumped",
		"/looped",
		"/loopArms",
		"/ranged",
		"/reassignedByClosure",
		"/readByClosure",
		"/deferred",
		"/initStatement",
		"/takenWithWrite",
		"/postStatement",
		"/rendererLater",
		"/rendererLog",
		// A statement that reads the destination and overwrites it.
		"/chained",
		"/chainedBlank",
		"/chainedFirst",
		"/chainedNested",
		"/chainedField",
		"/chainedIndex",
		"/chainedComposite",
		"/chainedLines",
		"/chainedEncoder",
		"/chainedIf",
		"/chainedDefine",
		"/chainedLoop",
		"/chainedThenNext",
		"/replacedByArgument",
		"/chainedArm",
		"/chainedSwitch",
		"/chainedVarDecl",
		"/chainedTwice",
		"/chainedLiteral",
		"/chainedMethod",
		"/chainedParameter",
		// Writes that do not cover every path to the read.
		"/methodParallel",
		"/methodLater",
		"/methodBranch",
		"/methodShort",
		"/branchParameter",
	} {
		if s := responseSchemaOf(t, out, path, "GET", "200"); !strings.HasSuffix(s.Ref, "_Item") {
			t.Errorf("GET %s 200: schema = %+v, want a $ref to Item", path, s)
		}
	}

	for _, path := range []string{
		"/overwritten",
		"/armOverwritten",
		"/aliasOfDiscard",
		"/deferredCall",
		"/nextStatement",
		"/statementAfter",
		"/discardThenChain",
		"/methodReplaced",
	} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Fatalf("GET %s: operation missing", path)
		}
		if resp, ok := op.Responses["200"]; ok {
			t.Errorf("GET %s: 200 = %+v, want none", path, resp)
		}
		if _, ok := op.Responses["204"]; !ok {
			t.Errorf("GET %s: 204 missing; have %v", path, responseCodesOf(op.Responses))
		}
	}
}
