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
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_SplitVerbList pins issue #1242: verbs split out of one string
// are the caller's, whether the parts are spread into the registration or
// registered one by one in a loop. Every one of these routes was a POST, or on
// echo missing, and nothing said so. A list that cannot be read is reported
// instead of documented (golden rule #7).
func TestTestdata_SplitVerbList(t *testing.T) {
	for _, tc := range []struct {
		name, dir string
		cfg       *spec.APISpecConfig
		want      map[string][]string
		// unread are the paths reported for verbs nobody can read.
		unread []string
	}{
		{
			name: "mux", dir: "split_verb_list", cfg: spec.DefaultMuxConfig(),
			want: map[string][]string{
				"/spread-one":   {"GET"},
				"/spread":       {"GET", "PUT"},
				"/spread-dav":   {"GET"},
				"/spread-const": {"GET", "HEAD"},
				"/loop-one":     {"GET"},
				"/loop":         {"GET", "DELETE"},
				"/seq":          {"GET", "PUT"},
				"/held":         {"PUT", "PATCH"},
				"/held-loop":    {"PUT", "DELETE"},
				"/pipes":        {"PUT", "DELETE"},
				"/outer":        {"GET", "PATCH"},
				"/first":        {"PUT", "PATCH"},
				"/tidied":       {"GET", "PUT"},
				"/local":        {"PATCH", "DELETE"},
				"/plain":        {"PATCH", "DELETE"},
				"/each":         {"GET", "PATCH"},
				"/inline":       {"GET", "PUT"},
				"/joined":       {"GET", "PUT"},
				"/copied":       {"GET", "PUT"},
				// "GET, PUT" is split into "GET" and " PUT", which mux never matches.
				"/spaced": {"GET"},
				// The handler's own switch names the verbs of an unread list.
				"/dispatch": {"GET", "DELETE"},
				// The loop variable is not the variable registered after the loop,
				// which no split is behind: it keeps the default it had.
				"/shadowed": {"POST"},
			},
			unread: []string{
				"/unknown-declared", "/unknown-first", "/unknown-grown", "/unknown-loop", "/unknown-reassigned",
				"/unknown-rest", "/unknown-rewritten", "/unknown-shortened", "/unknown-spread",
			},
		},
		{
			name: "chi", dir: "split_verb_list", cfg: spec.DefaultChiConfig(),
			want: map[string][]string{
				"/chi-one":        {"GET"},
				"/chi-two":        {"PUT", "DELETE"},
				"/chi-dav":        {"GET"},
				"/chi-either-one": {"GET"},
				"/chi-either":     {"GET", "PATCH"},
			},
			unread: []string{"/chi-group/x", "/chi-unknown"},
		},
		{
			name: "echo", dir: "split_verb_list_echo", cfg: spec.DefaultEchoConfig(),
			want: map[string][]string{
				"/match":      {"PUT", "DELETE"},
				"/pipes":      {"PUT", "DELETE"},
				"/add":        {"GET", "PUT"},
				"/either":     {"PUT", "PATCH"},
				"/either-one": {"GET"},
			},
			unread: []string{"/unknown"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gen := NewGenerator(tc.cfg)
			out, err := gen.GenerateFromDirectory(filepath.Join("..", "testdata", tc.dir))
			if err != nil {
				t.Fatalf("GenerateFromDirectory: %v", err)
			}
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			assertExactVerbs(t, out, tc.want)
			if len(out.Paths) != len(tc.want) {
				t.Errorf("got %d paths, want %d: %v", len(out.Paths), len(tc.want), mapPathKeys(out.Paths))
			}

			var unread []string
			for _, r := range gen.UnresolvedPaths() {
				if !strings.Contains(r.Reason, "split out of a text") {
					t.Errorf("%s: reason %q does not name the split", r.Path, r.Reason)
				}
				unread = append(unread, r.Path)
			}
			slices.Sort(unread)
			if !slices.Equal(unread, tc.unread) {
				t.Errorf("reported %v, want %v", unread, tc.unread)
			}
		})
	}
}
