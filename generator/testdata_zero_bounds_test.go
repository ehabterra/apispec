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
	"encoding/json"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_ZeroBounds guards issue #929: a bound of 0 is a real constraint.
// `validate:"min=0,max=0"` emits `minimum: 0` / `maximum: 0` (and the length
// forms on a string), an unsigned field carries `minimum: 0`, and a field with
// no declared bound emits none of the bound keywords. The item counts of a list
// follow the same rule (issue #969).
func TestTestdata_ZeroBounds(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "zero_bounds", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	// The route whose body carries the struct is part of the document.
	if post := opFor(pathItem(t, out, "/bounds"), "POST"); post == nil {
		t.Fatalf("POST /bounds missing; have %v", mapPathKeys(out.Paths))
	}

	zb := schemaBySuffix(out.Components.Schemas, "_ZeroBounds")
	if zb == nil {
		t.Fatalf("ZeroBounds component missing; have %v", mapSchemaKeys(out.Components.Schemas))
	}
	prop := func(name string) *spec.Schema {
		t.Helper()
		p := zb.Properties[name]
		if p == nil {
			t.Fatalf("ZeroBounds has no %q property", name)
		}
		return p
	}

	// min=0,max=0 on an int: both bounds are present with value 0.
	if qty := prop("qty"); qty.Minimum == nil || *qty.Minimum != 0 || qty.Maximum == nil || *qty.Maximum != 0 {
		t.Errorf("qty bounds = [%v, %v], want [0, 0] present", qty.Minimum, qty.Maximum)
	}
	// An unsigned kind states its lower bound, and no upper bound.
	if count := prop("count"); count.Minimum == nil || *count.Minimum != 0 || count.Maximum != nil {
		t.Errorf("count bounds = [%v, %v], want minimum 0 and no maximum", count.Minimum, count.Maximum)
	}
	// The string form of the same tag: zero lengths are present too.
	if code := prop("code"); code.MinLength == nil || *code.MinLength != 0 || code.MaxLength == nil || *code.MaxLength != 0 {
		t.Errorf("code lengths = [%v, %v], want [0, 0] present", code.MinLength, code.MaxLength)
	}
	// Negative: no bound declared, none emitted.
	for _, name := range []string{"plain", "label"} {
		p := prop(name)
		if p.Minimum != nil || p.Maximum != nil || p.MinLength != nil || p.MaxLength != nil {
			t.Errorf("%s carries a bound it never declared: %+v", name, p)
		}
	}

	// Item counts of a list or a fixed-size array: nil means not declared.
	for _, tc := range []struct {
		name     string
		min, max *int
	}{
		{"retired", nil, new(int)},
		{"exact", new(int), new(int)},
		{"each", new(int), nil},
		{"nothing", new(int), new(int)},
		{"list", nil, nil},
	} {
		p := prop(tc.name)
		got, err := json.Marshal(map[string]*int{"min": p.MinItems, "max": p.MaxItems})
		if err != nil {
			t.Fatalf("marshal %s bounds: %v", tc.name, err)
		}
		want, err := json.Marshal(map[string]*int{"min": tc.min, "max": tc.max})
		if err != nil {
			t.Fatalf("marshal wanted %s bounds: %v", tc.name, err)
		}
		if string(got) != string(want) {
			t.Errorf("%s item bounds = %s, want %s", tc.name, got, want)
		}
	}
	// Rules after `dive` limit the element, not the list.
	if items := prop("each").Items; items == nil || items.MaxLength == nil || *items.MaxLength != 0 {
		t.Errorf("each items = %+v, want maxLength 0", items)
	}
	retiredJSON, err := json.Marshal(prop("retired"))
	if err != nil {
		t.Fatalf("marshal retired: %v", err)
	}
	if !strings.Contains(string(retiredJSON), `"maxItems":0`) || strings.Contains(string(retiredJSON), "minItems") {
		t.Errorf("retired JSON %s, want maxItems 0 and no minItems", retiredJSON)
	}

	// The zero bounds reach the serialized document, and the undeclared ones
	// stay out of it.
	qtyJSON, err := json.Marshal(prop("qty"))
	if err != nil {
		t.Fatalf("marshal qty: %v", err)
	}
	for _, want := range []string{`"minimum":0`, `"maximum":0`} {
		if !strings.Contains(string(qtyJSON), want) {
			t.Errorf("qty JSON %s lacks %s", qtyJSON, want)
		}
	}
	countJSON, err := json.Marshal(prop("count"))
	if err != nil {
		t.Fatalf("marshal count: %v", err)
	}
	if !strings.Contains(string(countJSON), `"minimum":0`) {
		t.Errorf("count JSON %s lacks \"minimum\":0", countJSON)
	}
	plainJSON, err := json.Marshal(prop("plain"))
	if err != nil {
		t.Fatalf("marshal plain: %v", err)
	}
	for _, unwanted := range []string{"minimum", "maximum", "minLength", "maxLength"} {
		if strings.Contains(string(plainJSON), unwanted) {
			t.Errorf("plain JSON %s carries %q without a declared bound", plainJSON, unwanted)
		}
	}
}
