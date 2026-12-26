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
		{"/inline", []string{"query label array", "query state array"}},
		{"/posted", nil},
		{"/both", []string{"query both array", "query mixed array"}},
		{"/tags", nil},
		{"/method", []string{"query owner array"}},
		{"/direct", []string{"query direct array"}},
		{"/accessor-first", []string{"query q string", "query sort string"}},
		{"/index-first", []string{"query q string", "query sort string"}},
		{"/writes", nil},
		{"/writes-other", []string{"query first_only array"}},
		{"/written-by-helper", []string{"query external array"}},
		{"/called-directly", []string{"query called array"}},
		{"/unknown", nil},
		{"/concatenated", []string{"header X string", "query abc array", "query plain array", "query subtag array"}},
		{"/wrapped", nil},
		{"/literal", []string{"query literal array"}},
		{"/outgoing", nil},
		{"/derived", nil},
		{"/cloned", []string{"query cloned array", "query cloned_query array"}},
		{"/pair", []string{"query left array", "query second_in array", "query second_query_in array"}},
		{"/shared", []string{"query ours array", "query passed array"}},
		{"/adapted", []string{"query adapted array"}},
		{"/served", []string{"query helped array"}},
		{"/fields", []string{"query direct array", "query form array", "query queried array", "query returned array"}},
		{"/field-writes", []string{"query kept array", "query written array"}},
		{"/field-outgoing", []string{"query accessor string", "query direct array", "query helper array"}},
		{"/nested", []string{"query labels array"}},
		{"/nested-deep", []string{"query deep array"}},
		{"/nested-helpers", []string{"query forwarded array", "query returned array"}},
		{"/nested-method", []string{"query owner array"}},
		{"/nested-condition", []string{"query condition array"}},
		{"/nested-range", []string{"query ranged array"}},
		{"/nested-twice", []string{"query left array", "query right array"}},
		{"/nested-expression", []string{"query length array", "query spread array"}},
		{"/nested-outgoing", nil},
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

	nested := opFor(out.Paths["/nested-posted"], "POST")
	if nested == nil || nested.RequestBody == nil {
		t.Fatalf("POST /nested-posted has no request body")
	}
	ids := nested.RequestBody.Content["application/x-www-form-urlencoded"].Schema
	if len(nested.Parameters) != 0 || ids == nil || len(ids.Properties) != 1 || ids.Properties["ids"] == nil {
		t.Errorf("POST /nested-posted parameters = %+v, body = %+v, want only the body ids", nested.Parameters, ids)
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

	both := opFor(out.Paths["/both"], "POST")
	if both == nil || both.RequestBody == nil {
		t.Fatalf("POST /both has no request body")
	}
	body = both.RequestBody.Content["application/x-www-form-urlencoded"].Schema
	if body == nil || len(body.Properties) != 2 || body.Properties["both"] == nil || body.Properties["mixed"] == nil {
		t.Errorf("POST /both body = %+v, want both and mixed", body)
	}
	if len(both.Parameters) != 1 || both.Parameters[0].Name != "mixed" || both.Parameters[0].In != "query" {
		t.Errorf("POST /both parameters = %+v, want the query mixed", both.Parameters)
	}

	decoded := opFor(out.Paths["/json"], "POST")
	if decoded == nil || decoded.RequestBody == nil {
		t.Fatalf("POST /json has no request body")
	}
	if _, ok := decoded.RequestBody.Content["application/json"]; !ok || len(decoded.RequestBody.Content) != 1 {
		t.Errorf("POST /json content = %+v, want only application/json", decoded.RequestBody.Content)
	}
	if len(decoded.Parameters) != 1 || decoded.Parameters[0].Name != "form" || decoded.Parameters[0].In != "query" {
		t.Errorf("POST /json parameters = %+v, want the query form", decoded.Parameters)
	}

	tagged := opFor(out.Paths["/tags"], "POST")
	if tagged == nil || tagged.RequestBody == nil {
		t.Fatalf("POST /tags has no request body")
	}
	body = tagged.RequestBody.Content["application/x-www-form-urlencoded"].Schema
	if body == nil || len(body.Properties) != 1 || body.Properties["tags"] == nil || body.Properties["tags"].Type != "array" {
		t.Errorf("POST /tags body = %+v, want the array tags", body)
	}
	for _, method := range []string{"GET", "POST", "DELETE"} {
		op := opFor(out.Paths["/tags"], method)
		if op == nil {
			t.Errorf("%s /tags missing", method)
			continue
		}
		if len(op.Parameters) != 0 {
			t.Errorf("%s /tags parameters = %+v, want none", method, op.Parameters)
		}
		if method != "POST" && op.RequestBody != nil {
			t.Errorf("%s /tags body = %+v, want none", method, op.RequestBody)
		}
	}

	fieldsPosted := opFor(out.Paths["/fields-posted"], "POST")
	if fieldsPosted == nil || fieldsPosted.RequestBody == nil {
		t.Fatalf("POST /fields-posted has no request body")
	}
	body = fieldsPosted.RequestBody.Content["application/x-www-form-urlencoded"].Schema
	if body == nil || len(body.Properties) != 1 || body.Properties["posted"] == nil || body.Properties["posted"].Type != "array" {
		t.Errorf("POST /fields-posted body = %+v, want the array posted", body)
	}
}

func TestTestdata_FormIndexReadsThroughContext(t *testing.T) {
	for _, name := range []string{"form_index_reads_gin", "form_index_reads_echo"} {
		t.Run(name, func(t *testing.T) {
			out := loadTestdata(t, name, nil)
			noDanglingRefs(t, out)

			search := opFor(out.Paths["/search"], "GET")
			if search == nil {
				t.Fatalf("GET /search missing; have %v", mapPathKeys(out.Paths))
			}
			var got []string
			for _, p := range search.Parameters {
				got = append(got, p.In+" "+p.Name+" "+p.Schema.Type)
			}
			slices.Sort(got)
			want := []string{"query accessor string", "query form array", "query helper array", "query query array"}
			if !slices.Equal(got, want) {
				t.Errorf("GET /search parameters = %v, want %v", got, want)
			}

			submit := opFor(out.Paths["/submit"], "POST")
			if submit == nil || submit.RequestBody == nil {
				t.Fatalf("POST /submit has no request body")
			}
			body := submit.RequestBody.Content["application/x-www-form-urlencoded"].Schema
			if body == nil || len(body.Properties) != 1 || body.Properties["posted"] == nil || body.Properties["posted"].Type != "array" {
				t.Errorf("POST /submit body = %+v, want the array posted", body)
			}
			if len(submit.Parameters) != 0 {
				t.Errorf("POST /submit parameters = %+v, want none", submit.Parameters)
			}
		})
	}
}
