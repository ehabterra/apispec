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
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
	intspec "github.com/ehabterra/apispec/internal/spec"
)

// TestTestdata_WrapperHandlerChi: routes registered through a router whose
// methods wrap the handler, some where the walk comes to and some that only the
// router model finds. Each has its own handler's parameters, statuses and
// summary (issues #1314 and #1319), read at the call that names the handler.
//
// Each of these routes is read by itself, so a limit of one copy must not make
// one of them spend what the next one needs (issue #1292). The routes the walk
// comes to keep what the limit leaves them.
//
// GET /objects/{hash} and PUT and PATCH /orders show the wrapper's 403 only: a
// wrapped value that is registered twice, or in a loop, is not followed into the
// handler, in a function called by its name either.
func TestTestdata_WrapperHandlerChi(t *testing.T) {
	want := map[string]string{
		"GET /first":              "getFirst first,Authorization 200,403,404 returns",
		"GET /second":             "getSecond second,Authorization 202,403 takes",
		"POST /items":             "create Authorization 201,403 makes",
		"PUT /orders":             "putOrders Authorization 403 ",
		"PATCH /orders":           "patchOrders Authorization 403 ",
		"GET /deep":               "getDeep deep,Authorization 403,409 is",
		"GET /objects/{hash}":     "getObjectsByHash Authorization,hash 403 ",
		"OPTIONS /objects/{hash}": "optionsObjectsByHash Authorization,hash 403 ",
		"GET /walked":             "getWalked walked,Authorization 200,403 is",
		"GET /walked-deep":        "getWalkedDeep walked_deep,Authorization 201,403 is",
	}
	got := wrapperOperations(t, "wrapper_handler_chi", intspec.DefaultMaxInstancesPerKey)
	if !maps.Equal(got, want) {
		t.Errorf("operations %v, want %v", got, want)
	}
	limited := wrapperOperations(t, "wrapper_handler_chi", 1)
	for at, w := range want {
		if strings.HasPrefix(at, "GET /walked") || at == "GET /deep" {
			continue
		}
		if limited[at] != w {
			t.Errorf("with a limit of one copy, %s is %q, want %q", at, limited[at], w)
		}
	}
}

// TestTestdata_SharedWrapper: routes of one wrapper, some followed by name and
// some not, each with a handler of its own (issue #1319).
func TestTestdata_SharedWrapper(t *testing.T) {
	want := map[string]string{
		"GET /walked":      "getFirst first_key 200 returns",
		"GET /walked-deep": "getDeepFirst deep_first 201 is",
		"GET /second":      "getSecond second_key 202 takes",
		"GET /third":       "getThird third_key 409 refuses",
		"GET /deep":        "getDeepSecond deep_second 404 is",
	}
	for _, framework := range []string{"nethttp", "gin", "echo"} {
		t.Run(framework, func(t *testing.T) {
			got := wrapperOperations(t, "shared_wrapper_"+framework, intspec.DefaultMaxInstancesPerKey)
			if !maps.Equal(got, want) {
				t.Errorf("operations %v, want %v", got, want)
			}
		})
	}
}

// wrapperOperations says of each operation of a fixture its handler, parameter
// names, statuses and the first word of the summary.
func wrapperOperations(t *testing.T, fixture string, limit int) map[string]string {
	t.Helper()
	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = filepath.Join("..", "testdata", fixture)
	cfg.MaxInstancesPerKey = limit
	out, err := engine.NewEngine(cfg).GenerateOpenAPI()
	if err != nil {
		t.Fatal(fmt.Errorf("%s: %w", fixture, err))
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	got := map[string]string{}
	for _, at := range operationSet(out) {
		verb, path, _ := strings.Cut(at, " ")
		op := opAt(t, out, verb, path)
		var params []string
		for _, p := range op.Parameters {
			params = append(params, p.Name)
		}
		words := strings.Fields(op.Summary)
		first := ""
		if len(words) > 1 {
			first = words[1]
		}
		got[at] = strings.Join([]string{
			op.OperationID[strings.LastIndexByte(op.OperationID, '.')+1:],
			strings.Join(params, ","),
			strings.Join(slices.Sorted(maps.Keys(op.Responses)), ","),
			first,
		}, " ")
	}
	return got
}
