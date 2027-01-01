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

package spec

import (
	"regexp"
	"testing"
)

// TestDynamicParamNameRoundTrip pins the PascalCase + "Param" mangling so
// dynamicParamComponentName / refTargetName stay symmetric. ensureAllPathParams
// relies on this symmetry to recognise that a $ref covers a placeholder.
func TestDynamicParamNameRoundTrip(t *testing.T) {
	cases := []string{"mountPoint", "prefix", "x", "userID", "BaseUri", "Path", "path", "Étage", "étage", "éÉ", "caféPath", "名前", "a𐐀b", "uE9"}
	// The only characters OpenAPI allows in a component key.
	validKey := regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	refs := map[string]string{}
	for _, name := range cases {
		ref := dynamicParamRef(name)
		got := refTargetName(ref)
		if got != name {
			t.Errorf("round-trip for %q: ref=%q decoded=%q", name, ref, got)
		}
		if key := dynamicParamComponentName(name); !validKey.MatchString(key) {
			t.Errorf("component key %q for %q is not a valid OpenAPI key", key, name)
		}
		if other, dup := refs[ref]; dup {
			t.Errorf("%q and %q share the component %q", name, other, ref)
		}
		refs[ref] = name
	}
}

// TestAppendDynamicParamRefs_AddsAndDedupes ensures $ref entries are appended
// only once even when the same placeholder shows up in multiple sources, and
// that an inline param with the same name suppresses the $ref.
func TestAppendDynamicParamRefs_AddsAndDedupes(t *testing.T) {
	// Empty start: two dynamics produce two $refs.
	out := appendDynamicParamRefs(nil, []string{"mountPoint", "mountPoint", "version"})
	if len(out) != 2 {
		t.Fatalf("expected 2 params, got %d", len(out))
	}
	if out[0].Ref != "#/components/parameters/MountPointParam" {
		t.Errorf("first ref %q", out[0].Ref)
	}
	if out[1].Ref != "#/components/parameters/VersionParam" {
		t.Errorf("second ref %q", out[1].Ref)
	}

	// An inline param with matching name suppresses the $ref.
	existing := []Parameter{{Name: "mountPoint", In: "path", Required: true, Schema: &Schema{Type: "string"}}}
	out = appendDynamicParamRefs(existing, []string{"mountPoint"})
	if len(out) != 1 {
		t.Fatalf("expected inline to suppress $ref, got %d params", len(out))
	}
	if out[0].Ref != "" {
		t.Errorf("expected inline param preserved, got ref %q", out[0].Ref)
	}
}

// TestEnsureAllPathParams_RecognisesRef checks that a $ref-only entry counts
// as "covered" so ensureAllPathParams doesn't add a duplicate inline declaration
// for the same {name} in the path. Without this, the spec would carry both a
// $ref and an x-warning inline param for every dynamic placeholder.
func TestEnsureAllPathParams_RecognisesRef(t *testing.T) {
	params := []Parameter{{Ref: "#/components/parameters/MountPointParam"}}
	got := ensureAllPathParams("/{mountPoint}/{id}", params, nil, nil)

	// Expect: original $ref kept, plus one inline for {id}. No duplicate for mountPoint.
	if len(got) != 2 {
		t.Fatalf("expected 2 params (ref + id), got %d: %+v", len(got), got)
	}
	var sawRef, sawID bool
	for _, p := range got {
		if p.Ref == "#/components/parameters/MountPointParam" {
			sawRef = true
		}
		if p.Name == "id" {
			sawID = true
		}
	}
	if !sawRef || !sawID {
		t.Errorf("expected to see both $ref and inline id: %+v", got)
	}
}

// TestAddDynamicPathParamComponents_RegistersOnce ensures each unique
// placeholder appears exactly once in components.parameters, even when many
// routes share the same name (the typical case: every operation under a
// dynamic-mount prefix references the same placeholder).
func TestAddDynamicPathParamComponents_RegistersOnce(t *testing.T) {
	routes := []*RouteInfo{
		{DynamicParams: []string{"mountPoint"}},
		{DynamicParams: []string{"mountPoint"}},
		{DynamicParams: []string{"mountPoint", "version"}},
	}
	var components Components
	addDynamicPathParamComponents(&components, routes)

	if components.Parameters == nil {
		t.Fatal("expected components.Parameters populated")
	}
	if len(components.Parameters) != 2 {
		t.Fatalf("expected 2 unique components, got %d", len(components.Parameters))
	}
	mp, ok := components.Parameters["MountPointParam"]
	if !ok || mp.Name != "mountPoint" || mp.In != "path" || !mp.Required {
		t.Errorf("MountPointParam missing or malformed: %+v", mp)
	}
	if _, ok := components.Parameters["VersionParam"]; !ok {
		t.Errorf("VersionParam missing")
	}
}
