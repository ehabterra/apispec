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
	"sort"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ImplicitStatusCompose locks in issue #829: a body written
// without WriteHeader goes out as the implicit 200, and a status the handler
// writes on ANOTHER branch must neither take that 200 away nor be displaced by
// it.
//
// Two shapes lost a body. A `WriteHeader(res.Status)` nothing can read, on a
// branch that returns, stripped the implicit 200 from every other body of the
// handler, so the operation documented no success response. And a stated 200
// beside an implicit one kept only one body, because only two stated bodies
// composed.
//
// Each shape is checked in both branch orders, and beside the cases that must
// not compose: two bodies that merely defaulted to 200 (#369), an error guard
// under its own status, and a stated status other than 200.
func TestTestdata_ImplicitStatusCompose(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "implicit_status_compose", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	// status -> the component names its body carries, sorted; more than one is
	// an anyOf of exactly those members.
	want := map[string]map[string][]string{
		// The unread write decides only its own branch's body. The other two
		// are implicit 200s that, like /implicit's, do not compose. The unread
		// branch sends `res.Body`, the same Article the 200 documents, so its
		// default repeats a readable body and is dropped; it survived only
		// while the field selector named the type bare, a second component
		// (issue #906).
		"/cached-first": {"200": {"Article"}},
		"/cached-last":  {"200": {"Article"}},
		"/implicit":     {"200": {"Article"}},
		"/stated-first": {"200": {"Article", "ErrorResp"}},
		"/stated-last":  {"200": {"Article", "ErrorResp"}},
		// A stated 200 composes with every body that defaulted to 200, not
		// only with whichever of two implicit bodies the walk kept.
		"/implicit-pair-first": {"200": {"Article", "ErrorResp", "Page"}},
		"/stated-tail-first":   {"200": {"Article", "ErrorResp", "Page"}},
		"/both-stated":         {"200": {"Article", "ErrorResp"}},
		"/early-exit":          {"200": {"Article"}, "400": {"ErrorResp"}},
		"/created":             {"200": {"ErrorResp"}, "201": {"Article"}},
	}
	for path, wantResponses := range want {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Errorf("GET %s: expected operation, missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		wantStatuses := make([]string, 0, len(wantResponses))
		for status := range wantResponses {
			wantStatuses = append(wantStatuses, status)
		}
		sort.Strings(wantStatuses)
		if got := responseCodesOf(op.Responses); !equalStrings(got, wantStatuses) {
			t.Errorf("GET %s: responses %v, want %v", path, got, wantStatuses)
			continue
		}
		for status, wantMembers := range wantResponses {
			if got := bodyMembersOf(op.Responses[status]); !equalStrings(got, wantMembers) {
				t.Errorf("GET %s %s: carries %v, want %v", path, status, got, wantMembers)
			}
		}
	}
}

// bodyMembersOf names the components a response's JSON body references: the
// one it is, or each member of the anyOf it composes, sorted.
func bodyMembersOf(resp intspec.Response) []string {
	media, ok := resp.Content["application/json"]
	if !ok || media.Schema == nil {
		return nil
	}
	if len(media.Schema.AnyOf) == 0 {
		return []string{schemaRefName(media.Schema)}
	}
	got := make([]string, 0, len(media.Schema.AnyOf))
	for _, member := range media.Schema.AnyOf {
		got = append(got, schemaRefName(member))
	}
	sort.Strings(got)
	return got
}
