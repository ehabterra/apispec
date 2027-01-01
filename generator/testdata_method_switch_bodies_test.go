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

	"github.com/ehabterra/apispec/internal/spec"
)

// Every arm of an r.Method dispatch keeps the body it reads. One body was kept
// for the whole handler, so the last arm in the source took it and the other
// verbs were documented as taking none (issue #834).
func TestTestdata_MethodSwitchBodies(t *testing.T) {
	const none, create, update = "", "CreateReq", "UpdateReq"
	type bodies map[string]string // verb -> body type

	for _, tc := range []struct {
		fixture string
		cfg     *spec.APISpecConfig
		want    map[string]bodies
	}{
		{"method_switch_bodies_http", spec.DefaultHTTPConfig(), map[string]bodies{
			"/helpers":         {"POST": create, "PUT": update, "GET": none},
			"/inline":          {"POST": create, "PUT": update},
			"/shared-helper":   {"POST": create, "PUT": update},
			"/same-helper":     {"POST": create, "PUT": create, "DELETE": none},
			"/ahead":           {"POST": create, "PUT": create},
			"/not-for-get":     {"GET": none, "POST": create},
			"/either-verb":     {"POST": create, "PUT": create, "DELETE": none},
			"/either-verb-arm": {"GET": none, "DELETE": none},
			"/guarded-default": {"POST": create},
			"/refuse-others":   {"POST": create, "PUT": create},
			"/default":         {"GET": none, "POST": create},
			"/after-get":       {"GET": none},
			"/method":          {"POST": create, "PUT": update},
			"/closure":         {"POST": create, "PUT": update},
			"/explicit":        {"POST": create, "PUT": update, "GET": none},
		}},
		{"method_switch_bodies_gin", spec.DefaultGinConfig(), map[string]bodies{
			"/items":    {"POST": create, "PUT": update},
			"/ahead":    {"POST": create, "PUT": create},
			"/explicit": {"POST": create, "PUT": update},
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			out := loadTestdata(t, tc.fixture, tc.cfg)
			noDanglingRefs(t, out)
			noUnresolvedPlaceholders(t, out)
			for path, verbs := range tc.want {
				item, ok := out.Paths[path]
				if !ok {
					t.Errorf("no path %s", path)
					continue
				}
				for verb, want := range verbs {
					op := operationFor(&item, verb)
					if op == nil {
						t.Errorf("%s has no %s operation", path, verb)
						continue
					}
					got := none
					if op.RequestBody != nil {
						got = "a body with no JSON component"
						if s := op.RequestBody.Content["application/json"].Schema; s != nil && s.Ref != "" {
							got = s.Ref[strings.LastIndexAny(s.Ref, "_/")+1:]
						}
					}
					if got != want {
						t.Errorf("%s %s body = %q, want %q", verb, path, got, want)
					}
				}
			}
		})
	}
}

// A guard around the dispatch lets POST in; the default arm inside it does not,
// so the header that arm sets is not POST's.
func TestTestdata_MethodSwitchBodies_GuardedDefaultHeader(t *testing.T) {
	out := loadTestdata(t, "method_switch_bodies_http", spec.DefaultHTTPConfig())
	item := out.Paths["/guarded-default"]
	op := operationFor(&item, "POST")
	if op == nil {
		t.Fatal("/guarded-default has no POST operation")
	}
	for status, resp := range op.Responses {
		if _, ok := resp.Headers["X-Default"]; ok {
			t.Errorf("POST %s has the default arm's X-Default header", status)
		}
	}
}
