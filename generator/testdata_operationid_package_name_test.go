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

// TestTestdata_OperationIDPackageName guards the default operationId of a
// handler whose package name differs from its directory (`package uipkg` in
// ui/): the import path must appear once, not twice (#909). A package whose
// name equals its directory is the control and keeps its id.
func TestTestdata_OperationIDPackageName(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "operationid_package_name", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := map[string]string{
		"/fn":         "example.com/opid/ui.Fn",
		"/thing":      "example.com/opid/ui.Get",
		"/ui":         "example.com/opid/ui.Handler",
		"/same":       "example.com/opid/same.Plain",
		"/same-value": "example.com/opid/same.Value",
		// Reached unaliased and through an alias (`w`): the rendered name
		// comes from the package, not from how the importer spells it.
		"/unaliased": "example.com/opid/go-widgets.Show",
		"/aliased":   "example.com/opid/go-widgets.Other",
		// A major-version directory is part of the import path (#940), whether
		// the package is named after its parent, itself or neither, and for a
		// handler registered from inside the package too.
		"/v2-show":  "example.com/opid/v2.Show",
		"/v2-local": "example.com/opid/v2.local",
		"/v3-get":   "example.com/opid/cl/v3.Get",
		"/v1-list":  "example.com/opid/api/v1.List",
	}
	seen := map[string]string{}
	for path, id := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing", path)
			continue
		}
		op := opFor(item, "GET")
		if op == nil {
			t.Errorf("GET %s missing", path)
			continue
		}
		if op.OperationID != id {
			t.Errorf("GET %s operationId = %q, want %q", path, op.OperationID, id)
		}
	}

	if opFor(out.Paths["/v2-literal"], "GET") == nil {
		t.Error("GET /v2-literal missing")
	}

	// The handler's declaration is looked up by the same name, so its doc
	// comment is found as well.
	for path, summary := range map[string]string{
		"/v2-show":  "Show is a handler in a major-version directory.",
		"/v2-local": "local is registered from inside its own package.",
	} {
		if op := opFor(out.Paths[path], "GET"); op == nil || op.Summary != summary {
			t.Errorf("GET %s operation = %+v, want summary %q", path, op, summary)
		}
	}

	// So are the verbs of its `switch r.Method`.
	for verb, status := range map[string]string{"GET": "200", "POST": "201"} {
		op := opFor(out.Paths["/v2-users"], verb)
		if op == nil {
			t.Errorf("%s /v2-users missing", verb)
			continue
		}
		if id := "example.com/opid/v2.Users_" + verb; op.OperationID != id {
			t.Errorf("%s /v2-users operationId = %q, want %q", verb, op.OperationID, id)
		}
		if _, ok := op.Responses[status]; !ok || len(op.Responses) != 1 {
			t.Errorf("%s /v2-users responses = %v, want only %s", verb, op.Responses, status)
		}
	}

	// A generic type written in place renders its package the same way, so its
	// component is the declared type and not an unresolved one.
	if op := opFor(out.Paths["/v2-page"], "GET"); op == nil {
		t.Error("GET /v2-page missing")
	} else {
		const page = "example_com_opid_v2_Page_Item"
		if sch := op.Responses["200"].Content["application/json"].Schema; sch == nil || sch.Ref != "#/components/schemas/"+page {
			t.Errorf("GET /v2-page schema = %+v, want a $ref to %q", sch, page)
		}
		if c := out.Components.Schemas[page]; c == nil || c.Properties["items"] == nil {
			t.Errorf("component %q = %+v, want its items property", page, c)
		}
	}

	// Change-detector, not a spec: a method handler renders `<path>.<pkg>.H.List`,
	// repeating the package segment. That shape is known and tracked
	// separately; this only pins that the import path itself is not doubled.
	for path, prefix := range map[string]string{"/list": "example.com/opid/ui.", "/same-list": "example.com/opid/same."} {
		op := opFor(out.Paths[path], "GET")
		if op == nil || !strings.HasPrefix(op.OperationID, prefix) || !strings.HasSuffix(op.OperationID, ".H.List") {
			t.Errorf("GET %s operationId = %v, want %s…H.List", path, op, prefix)
		}
	}

	for path, item := range out.Paths {
		op := opFor(item, "GET")
		if op == nil {
			continue
		}
		if strings.Count(op.OperationID, "example.com/opid") > 1 {
			t.Errorf("GET %s operationId %q repeats the import path", path, op.OperationID)
		}
		if prev, dup := seen[op.OperationID]; dup {
			t.Errorf("operationId %q shared by %s and %s", op.OperationID, prev, path)
		}
		seen[op.OperationID] = path
	}
}
