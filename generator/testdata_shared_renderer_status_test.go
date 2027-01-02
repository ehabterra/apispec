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
	"path/filepath"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
)

// A Content-Type set unless one is already set, before a status given by the
// caller, goes with that status: the error pages are not on the 200.
func TestTestdata_SharedRendererStatus(t *testing.T) {
	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = filepath.Join("..", "testdata", "shared_renderer_status")
	out, err := engine.NewEngine(cfg).GenerateOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	op := opAt(t, out, "POST", "/reset")
	for status, want := range map[string][]string{
		"200": {"application/json"},
		"404": {"text/html; charset=utf-8"},
		"500": {"text/html; charset=utf-8"},
	} {
		resp, ok := op.Responses[status]
		if !ok {
			t.Errorf("POST /reset: no %s response", status)
			continue
		}
		var got []string
		for mediaType := range resp.Content {
			got = append(got, mediaType)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("POST /reset %s: content %v, want %v", status, got, want)
		}
	}
}
