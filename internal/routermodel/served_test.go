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

package routermodel

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var pathParam = regexp.MustCompile(`\{[^/]*\}|[:*][^/]+`)

// TestServedRoutes holds the model to the routes that programs written after it
// serve: testdata/served/NAME.go is the program and NAME.txt what its router
// listed, with every branch taken. Seven come from reviews of fixes of the engine
// (#1247 to #1250, #1257, #882), so nothing in the model was made for them. The
// odd_go and compare ones use unusual Go, and loop_exit pins a mistake they found.
func TestServedRoutes(t *testing.T) {
	programs, err := filepath.Glob("testdata/served/*.go")
	if err != nil || len(programs) == 0 {
		t.Fatalf("no programs: %v", err)
	}
	for _, file := range programs {
		name := strings.TrimSuffix(filepath.Base(file), ".go")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			list, err := os.ReadFile(strings.TrimSuffix(file, ".go") + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			module := "chi_with_report"
			if strings.HasSuffix(name, "_gin") {
				module = "append_chain_handler_gin"
			}
			res := analyze(t, module, string(src))
			var got []string
			for _, r := range res.Routes {
				if r.Unknown != "" {
					t.Errorf("%v %s is marked not known: %s", r.Verbs, r.Path, r.Unknown)
				}
				verbs := r.Verbs
				if len(verbs) == 0 {
					verbs = []string{"ANY"}
				}
				for _, v := range verbs {
					got = append(got, v+" "+pathParam.ReplaceAllString(r.Path, "{}"))
				}
			}
			slices.Sort(got)
			got = slices.Compact(got)
			want := strings.Split(strings.TrimSpace(string(list)), "\n")
			if !slices.Equal(got, want) {
				t.Errorf("got\n  %s\nwant\n  %s\nnotes %v", strings.Join(got, "\n  "), strings.Join(want, "\n  "), res.Notes)
			}
		})
	}
}

// TestReadRoutes pins routes that no running program can list: a part of them is
// only known at run time, or what counts is the middleware in front. The lists
// were checked by reading the programs.
func TestReadRoutes(t *testing.T) {
	for name, module := range map[string]string{
		"unknown_chi": "append_spread_handler", "limits_chi": "append_spread_handler",
		"lists_chi": "append_spread_handler", "helpers_chi": "append_spread_handler", "groups_gin": "append_chain_handler_gin", "mounts_nethttp": "", "limits_nethttp": "", "names_nethttp": "", "helpers_mux": "chained_methods_subrouter", "groups_echo": "echo",
		"kinds_gin": "append_chain_handler_gin", "use_list_fiber": "append_chain_handler_fiber",
		"value_nethttp": "", "use_path_fiber": "append_chain_handler_fiber",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			file := filepath.Join("testdata", "read", name)
			src, err := os.ReadFile(file + ".go")
			if err != nil {
				t.Fatal(err)
			}
			res := analyze(t, module, string(src))
			if len(res.Routes) == 0 {
				t.Fatalf("no routes; does the module build it? %v", res.Notes)
			}
			if *update {
				write(t, file+".txt", strings.Join(lines(res), "\n")+"\n")
				return
			}
			list, err := os.ReadFile(file + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			want(t, res, strings.Split(strings.TrimSpace(string(list)), "\n")...)
		})
	}
}
