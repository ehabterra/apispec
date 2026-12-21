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
