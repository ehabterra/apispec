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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// encoding/json's ",string" quotes a field by its kind. For a type of another
// module the kind and the marshaler come from the facts metadata records.
func TestStringOptionOnExternalTypes(t *testing.T) {
	meta := &metadata.Metadata{ExternalTypes: map[string]metadata.ExternalTypeFact{
		"example.com/lib.Count": {Underlying: "int64"},
		"example.com/lib.Point": {Underlying: "struct{X int}"},
		"example.com/lib.Money": {Underlying: "int64", Marshaler: metadata.MarshalerJSON},
	}}
	for typ, want := range map[string]bool{
		"example.com/lib.Count":   true,
		"*example.com/lib.Count":  true,
		"**example.com/lib.Count": false, // only one pointer is followed
		"example.com/lib.Point":   false,
		"example.com/lib.Money":   false, // it marshals itself
		"example.com/lib.Unknown": false,
	} {
		if got := jsonStringOptionQuotes(typ, "example.com/app", meta); got != want {
			t.Errorf("jsonStringOptionQuotes(%s) = %v, want %v", typ, got, want)
		}
	}
}

// Two parses of one parameter agree when they give the same kind; one whose base
// isn't 10 documents no type and agrees with nothing.
func TestSameParsedType(t *testing.T) {
	atoi := &metadata.ParsedResult{Func: "strconv.Atoi"}
	parseInt := &metadata.ParsedResult{Func: "strconv.ParseInt", Args: []string{"10", "64"}}
	hex := &metadata.ParsedResult{Func: "strconv.ParseInt", Args: []string{"16", "64"}}
	parseBool := &metadata.ParsedResult{Func: "strconv.ParseBool"}
	for _, tc := range []struct {
		name string
		a, b *metadata.ParsedResult
		want bool
	}{
		{"ParseInt twice", parseInt, parseInt, true},
		{"Atoi and ParseInt", atoi, parseInt, false},
		{"Atoi and ParseBool", atoi, parseBool, false},
		{"base 10 and base 16", parseInt, hex, false},
		{"base 16 twice", hex, hex, false},
		{"nothing parsed", atoi, nil, false},
	} {
		if got := sameParsedType(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
