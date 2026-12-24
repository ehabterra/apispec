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
	"slices"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

func TestTestdata_FormIndexReads(t *testing.T) {
	out := loadTestdata(t, "form_index_reads", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/list", []string{"query status array"}},
		{"/twice", []string{"query first array", "query tag array"}},
		{"/inline", []string{"query label array", "query state array", "query tag array"}},
		{"/method", []string{"query owner array"}},
		{"/direct", []string{"query direct array"}},
		{"/accessor-first", []string{"query q string", "query sort string"}},
		{"/index-first", []string{"query q string", "query sort string"}},
		{"/writes", nil},
		{"/unknown", nil},
		{"/concatenated", []string{"header X string", "query abc array", "query subtag array"}},
		{"/wrapped", nil},
		{"/literal", []string{"query literal array"}},
		{"/outgoing", nil},
		{"/derived", nil},
		{"/cloned", []string{"query cloned array", "query cloned_query array"}},
		{"/pair", []string{"query left array", "query second_in array", "query second_query_in array"}},
		{"/shared", []string{"query ours array", "query passed array"}},
		{"/adapted", []string{"query adapted array"}},
		{"/served", []string{"query helped array"}},
	} {
		op := opFor(out.Paths[tc.path], "GET")
		if op == nil {
			t.Errorf("GET %s missing; have %v", tc.path, mapPathKeys(out.Paths))
			continue
		}
		var got []string
		for _, p := range op.Parameters {
			got = append(got, p.In+" "+p.Name+" "+p.Schema.Type)
			if p.Schema.Type == "array" && (p.Schema.Items == nil || p.Schema.Items.Type != "string") {
				t.Errorf("GET %s %s items = %+v, want string", tc.path, p.Name, p.Schema.Items)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("GET %s parameters = %v, want %v", tc.path, got, tc.want)
		}
	}

	submit := opFor(out.Paths["/submit"], "POST")
	if submit == nil || submit.RequestBody == nil {
		t.Fatalf("POST /submit has no request body")
	}
	if len(submit.Parameters) != 1 || submit.Parameters[0].Name != "page" || submit.Parameters[0].In != "query" {
		t.Errorf("POST /submit parameters = %+v, want the query page", submit.Parameters)
	}
	body := submit.RequestBody.Content["application/x-www-form-urlencoded"].Schema
	if body == nil || len(body.Properties) != 1 || body.Properties["ids"] == nil || body.Properties["ids"].Type != "array" {
		t.Errorf("POST /submit body = %+v, want the array ids", body)
	}
}
