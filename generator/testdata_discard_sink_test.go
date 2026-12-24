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

// TestTestdata_DiscardSink guards issue #943: an encode into a package-level
// variable that holds io.Discard, or another configured sink, is no response.
// One the variable may hold something else for stays documented.
func TestTestdata_DiscardSink(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "discard_sink", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	drops, keeps := 0, 0
	for _, path := range mapPathKeys(out.Paths) {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s missing", path)
			continue
		}
		if strings.HasPrefix(path, "/keep/") {
			keeps++
			if !responseRefsType(op.Responses, "User") {
				t.Errorf("GET %s: want the User body, got %v", path, keysOf(op.Responses))
			}
			continue
		}
		drops++
		for status, resp := range op.Responses {
			if len(resp.Content) > 0 {
				t.Errorf("GET %s: status %s documents a body nothing sends", path, status)
			}
		}
		if _, ok := op.Responses["204"]; !ok {
			t.Errorf("GET %s: want 204, got %v", path, keysOf(op.Responses))
		}
	}
	if drops != 13 || keeps != 13 {
		t.Errorf("found %d drop and %d keep routes, want 13 and 13", drops, keeps)
	}
}

// TestTestdata_DiscardSinkConfigured checks that the sinks are the config's to
// name: with only os.Stderr listed, io.Discard is an ordinary io.Writer, and a
// config that names none, written before the setting existed, has the default.
func TestTestdata_DiscardSinkConfigured(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sinks []string
		want  map[string]bool // whether a body is documented
	}{
		{"narrowed", []string{`^os\.Stderr$`}, map[string]bool{"/drop/console": false, "/drop/var": true, "/drop/direct": true}},
		{"unset", nil, map[string]bool{"/drop/console": false, "/drop/var": false, "/drop/direct": false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := spec.DefaultHTTPConfig()
			cfg.Framework.ResponseContext.SinkVarRegexes = tc.sinks
			out := loadTestdataWithFixtureConfig(t, "discard_sink", cfg)
			for path, want := range tc.want {
				op := opFor(pathItem(t, out, path), "GET")
				if op == nil {
					t.Fatalf("GET %s missing", path)
				}
				if got := responseRefsType(op.Responses, "Probe"); got != want {
					t.Errorf("GET %s: body documented = %v, want %v", path, got, want)
				}
			}
		})
	}
}
