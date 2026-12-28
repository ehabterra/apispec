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

func TestTestdata_PromotedMarshaler(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "promoted_marshaler", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	holder := out.Paths["/holder"].Get
	if holder == nil {
		t.Fatal("GET /holder missing")
	}
	body := holder.Responses["200"].Content["application/json"].Schema
	if body == nil || !strings.HasSuffix(body.Ref, "_Holder") {
		t.Errorf("GET /holder 200 = %+v, want a reference to Holder", body)
	}

	resolve := func(s *spec.Schema) *spec.Schema {
		for s != nil && s.Ref != "" {
			s = componentEndingWith(t, out, s.Ref[len("#/components/schemas/"):])
		}
		return s
	}
	for name, want := range map[string]string{
		"_Price":        "string",
		"_Stamp":        "string",
		"_StampPointer": "string",
		"_Nested":       "string",
		"_Coded":        "string",
		"_Opaque":       "",
		"_Own":          "object",
		"_Both":         "object",
		"_Event":        "object",
		"_PtrJSON":      "object",
		"_PtrText":      "object",
	} {
		got := resolve(componentEndingWith(t, out, name))
		if got.Type != want || (want != "object" && len(got.Properties) != 0) {
			t.Errorf("%s = %+v, want type %q", name, got, want)
		}
	}

	if got := componentEndingWith(t, out, "_Create"); got.Properties["name"] == nil || got.Properties["id"] == nil {
		t.Errorf("_Create = %+v, want the fields the request body is read from", got)
	}

	want := "Envelope carries an event body.\n\nArbitrary JSON, copied verbatim (encoding/json.RawMessage)."
	if got := componentEndingWith(t, out, "_Envelope"); got.Description != want {
		t.Errorf("_Envelope description = %q, want %q", got.Description, want)
	}
}
