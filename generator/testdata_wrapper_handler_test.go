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
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestTestdata_WrapperHandlerChi: routes that only the router model finds,
// registered by a wrapper that has the name of a registration and registers
// below with its own value of the handler. The outer call says which handler
// serves the route, and what is read below it adds to that (issue #1314).
func TestTestdata_WrapperHandlerChi(t *testing.T) {
	g := NewGenerator(nil)
	out, err := g.GenerateFromDirectory(filepath.Join("..", "testdata", "wrapper_handler_chi"))
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := map[string]string{
		"GET /first":  "getFirst 200 403 404",
		"GET /second": "getSecond 200 403 404",
		"GET /third":  "getThird 200 403 404",
		"POST /items": "create 201 403",
	}
	got := map[string]string{}
	for _, at := range operationSet(out) {
		verb, path, _ := strings.Cut(at, " ")
		op := opAt(t, out, verb, path)
		var codes []string
		for code := range op.Responses {
			codes = append(codes, code)
		}
		slices.Sort(codes)
		got[at] = op.OperationID[strings.LastIndexByte(op.OperationID, '.')+1:] + " " + strings.Join(codes, " ")
	}
	if !maps.Equal(got, want) {
		t.Errorf("operations %v, want %v", got, want)
	}
}
