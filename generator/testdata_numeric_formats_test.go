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

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_NumericFormats guards issue #915: every Go numeric kind names
// its width as an OpenAPI format, wherever the type appears — a field, a
// pointer, a slice element, a map value, a named type, a top-level body — while
// []byte, strings, tag formats and a user typeMapping keep their own schema.
func TestTestdata_NumericFormats(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "numeric_formats", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)

	var big *spec.Schema
	if out.Components != nil {
		for name, s := range out.Components.Schemas {
			if strings.HasSuffix(name, "_Big") {
				big = s
			}
		}
	}
	if big == nil {
		t.Fatal("component Big missing")
	}

	type want struct{ typ, format string }
	for prop, w := range map[string]want{
		"int":     {"integer", "int64"},
		"int8":    {"integer", "int32"},
		"int16":   {"integer", "int32"},
		"int32":   {"integer", "int32"},
		"int64":   {"integer", "int64"},
		"rune":    {"integer", "int32"},
		"uint":    {"integer", "uint64"}, // past int64's range
		"uint8":   {"integer", "int32"},
		"uint16":  {"integer", "int32"},
		"uint32":  {"integer", "int64"}, // does not fit in int32
		"uint64":  {"integer", "uint64"},
		"byte":    {"integer", "int32"},
		"float32": {"number", "float"},
		"float64": {"number", "double"},
		"ptr":     {"integer", "int64"},
		"named":   {"integer", "int64"}, // type ID int64
		"price":   {"integer", "int64"}, // type Cents int64
		// Negative cases: none of these is a plain number.
		"raw":   {"string", "byte"},  // []byte is base64, not an array of int32
		"name":  {"string", ""},      // no numeric format leaks onto a string
		"email": {"string", "email"}, // a tag format is untouched
	} {
		p := big.Properties[prop]
		if p == nil {
			t.Errorf("Big.%s missing", prop)
			continue
		}
		if p.Type != w.typ || p.Format != w.format {
			t.Errorf("Big.%s = {type:%q format:%q}, want {type:%q format:%q}",
				prop, p.Type, p.Format, w.typ, w.format)
		}
	}

	if ids := big.Properties["ids"]; ids == nil || ids.Type != "array" || ids.Items == nil ||
		ids.Items.Type != "integer" || ids.Items.Format != "int64" {
		t.Errorf("Big.ids = %+v, want an array of int64 integers", ids)
	}
	if w := big.Properties["weights"]; w == nil || w.Type != "object" || w.AdditionalProperties == nil ||
		w.AdditionalProperties.Type != "number" || w.AdditionalProperties.Format != "float" {
		t.Errorf("Big.weights = %+v, want an object of float numbers", w)
	}

	t.Run("top-level bodies carry the format", func(t *testing.T) {
		count := jsonResponseSchema(t, opFor(pathItem(t, out, "/count"), "GET"))
		if count.Type != "integer" || count.Format != "int64" {
			t.Errorf("/count body = {type:%q format:%q}, want integer/int64", count.Type, count.Format)
		}
		ratios := jsonResponseSchema(t, opFor(pathItem(t, out, "/ratios"), "GET"))
		if ratios.Type != "array" || ratios.Items == nil ||
			ratios.Items.Type != "number" || ratios.Items.Format != "double" {
			t.Errorf("/ratios body = %+v, want an array of double numbers", ratios)
		}
	})

	// A user typeMapping for a basic kind beats the built-in table everywhere
	// that kind appears: config wins over defaults.
	t.Run("typeMapping overrides the numeric default", func(t *testing.T) {
		cfg := spec.DefaultHTTPConfig()
		cfg.TypeMapping = append(cfg.TypeMapping, intspec.TypeMapping{
			GoType:      "int64",
			OpenAPIType: &spec.Schema{Type: "string", Format: "int64-string"},
		})
		out := loadTestdataWithFixtureConfig(t, "numeric_formats", cfg)
		noDanglingRefs(t, out)
		var big *spec.Schema
		for name, s := range out.Components.Schemas {
			if strings.HasSuffix(name, "_Big") {
				big = s
			}
		}
		if big == nil {
			t.Fatal("component Big missing")
		}
		overridden := func(s *spec.Schema) bool {
			return s != nil && s.Type == "string" && s.Format == "int64-string"
		}
		if p := big.Properties["int64"]; !overridden(p) {
			t.Errorf("Big.int64 = %+v, want the typeMapping schema", p)
		}
		if p := big.Properties["ids"]; p == nil || !overridden(p.Items) {
			t.Errorf("Big.ids = %+v, want items from the typeMapping schema", p)
		}
		if p := big.Properties["int32"]; p == nil || p.Format != "int32" {
			t.Errorf("Big.int32 = %+v, want the built-in int32 schema (mapping is int64-only)", p)
		}
		count := jsonResponseSchema(t, opFor(pathItem(t, out, "/count"), "GET"))
		if !overridden(count) {
			t.Errorf("/count body = %+v, want the typeMapping schema", count)
		}
	})
}
