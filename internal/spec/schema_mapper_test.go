// Copyright 2025 Ehab Terra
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
	"net/http"
	"testing"
)

func TestNewSchemaMapper(t *testing.T) {
	cfg := &APISpecConfig{}
	mapper := NewSchemaMapper(cfg)

	if mapper == nil {
		t.Fatal("NewSchemaMapper returned nil")
		return
	}

	if mapper.cfg != cfg {
		t.Error("SchemaMapper config not set correctly")
	}
}

func TestSchemaMapper_TypeMappings(t *testing.T) {
	cfg := &APISpecConfig{
		TypeMapping: []TypeMapping{
			{
				GoType: "custom.Time",
				OpenAPIType: &Schema{
					Type:   "string",
					Format: "date-time",
				},
			},
			{
				GoType: "uuid.UUID",
				OpenAPIType: &Schema{
					Type:   "string",
					Format: "uuid",
				},
			},
		},
	}

	mapper := NewSchemaMapper(cfg)

	tests := []struct {
		name     string
		goType   string
		expected *Schema
	}{
		{
			name:   "custom time type",
			goType: "custom.Time",
			expected: &Schema{
				Type:   "string",
				Format: "date-time",
			},
		},
		{
			name:   "uuid type",
			goType: "uuid.UUID",
			expected: &Schema{
				Type:   "string",
				Format: "uuid",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapper.MapGoTypeToOpenAPISchema(tt.goType)
			if !schemasEqual(result, tt.expected) {
				t.Errorf("expected %+v, got %+v", tt.expected, result)
			}
		})
	}
}

func TestSchemaMapper_PointerTypes(t *testing.T) {
	cfg := &APISpecConfig{}
	mapper := NewSchemaMapper(cfg)

	tests := []struct {
		name     string
		goType   string
		expected *Schema
	}{
		{
			name:     "pointer to string",
			goType:   "*string",
			expected: &Schema{Type: "string"},
		},
		{
			name:     "pointer to int",
			goType:   "*int",
			expected: &Schema{Type: "integer", Format: "int64"},
		},
		{
			name:     "pointer to bool",
			goType:   "*bool",
			expected: &Schema{Type: "boolean"},
		},
		{
			name:     "pointer to custom type",
			goType:   "*User",
			expected: &Schema{Ref: "#/components/schemas/User"},
		},
		{
			name:     "pointer with spaces",
			goType:   "* User",
			expected: &Schema{Ref: "#/components/schemas/User"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapper.MapGoTypeToOpenAPISchema(tt.goType)
			if !schemasEqual(result, tt.expected) {
				t.Errorf("expected %+v, got %+v", tt.expected, result)
			}
		})
	}
}

func TestSchemaMapper_MapTypes(t *testing.T) {
	cfg := &APISpecConfig{}
	mapper := NewSchemaMapper(cfg)

	tests := []struct {
		name     string
		goType   string
		expected *Schema
	}{
		{
			name:   "map[string]string",
			goType: "map[string]string",
			expected: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{Type: "string"},
			},
		},
		{
			name:   "map[string]int",
			goType: "map[string]int",
			expected: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{Type: "integer", Format: "int64"},
			},
		},
		{
			name:   "map[string]uint",
			goType: "map[string]uint",
			expected: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{Type: "integer", Format: "uint64", Minimum: floatBound(0)},
			},
		},
		{
			name:   "map[string]float64",
			goType: "map[string]float64",
			expected: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{Type: "number", Format: "double"},
			},
		},
		{
			name:   "map[string]bool",
			goType: "map[string]bool",
			expected: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{Type: "boolean"},
			},
		},
		{
			name:   "map[string]interface{}",
			goType: "map[string]interface{}",
			expected: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{},
			},
		},
		{
			name:   "map[string]any",
			goType: "map[string]any",
			expected: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{},
			},
		},
		{
			name:   "map[string]User",
			goType: "map[string]User",
			expected: &Schema{
				Type:                 "object",
				AdditionalProperties: &Schema{Ref: "#/components/schemas/User"},
			},
		},
		{
			name:     "map[int]string - non-string key",
			goType:   "map[int]string",
			expected: &Schema{Type: "object"},
		},
		{
			name:     "map[float64]string - non-string key",
			goType:   "map[float64]string",
			expected: &Schema{Type: "object"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapper.MapGoTypeToOpenAPISchema(tt.goType)
			if !schemasEqual(result, tt.expected) {
				t.Errorf("expected %+v, got %+v", tt.expected, result)
			}
		})
	}
}

func TestSchemaMapper_SliceTypes(t *testing.T) {
	cfg := &APISpecConfig{}
	mapper := NewSchemaMapper(cfg)

	tests := []struct {
		name     string
		goType   string
		expected *Schema
	}{
		{
			name:   "[]string",
			goType: "[]string",
			expected: &Schema{
				Type:  "array",
				Items: &Schema{Type: "string"},
			},
		},
		{
			name:   "[]int",
			goType: "[]int",
			expected: &Schema{
				Type:  "array",
				Items: &Schema{Type: "integer", Format: "int64"},
			},
		},
		{
			name:   "[]uint",
			goType: "[]uint",
			expected: &Schema{
				Type:  "array",
				Items: &Schema{Type: "integer", Format: "uint64", Minimum: floatBound(0)},
			},
		},
		{
			name:   "[]float64",
			goType: "[]float64",
			expected: &Schema{
				Type:  "array",
				Items: &Schema{Type: "number", Format: "double"},
			},
		},
		{
			name:   "[]bool",
			goType: "[]bool",
			expected: &Schema{
				Type:  "array",
				Items: &Schema{Type: "boolean"},
			},
		},
		{
			name:   "[]User",
			goType: "[]User",
			expected: &Schema{
				Type: "array",
				Items: &Schema{
					Ref: "#/components/schemas/User",
				},
			},
		},
		{
			name:   "[] with spaces",
			goType: "[] User",
			expected: &Schema{
				Type: "array",
				Items: &Schema{
					Ref: "#/components/schemas/User",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapper.MapGoTypeToOpenAPISchema(tt.goType)
			if !schemasEqual(result, tt.expected) {
				t.Errorf("expected %+v, got %+v", tt.expected, result)
			}
		})
	}
}

func TestSchemaMapper_BasicTypes(t *testing.T) {
	cfg := &APISpecConfig{}
	mapper := NewSchemaMapper(cfg)

	tests := []struct {
		name     string
		goType   string
		expected *Schema
	}{
		{
			name:     "string",
			goType:   "string",
			expected: &Schema{Type: "string"},
		},
		{
			name:     "int",
			goType:   "int",
			expected: &Schema{Type: "integer", Format: "int64"},
		},
		{
			name:     "int8",
			goType:   "int8",
			expected: &Schema{Type: "integer", Format: "int32"},
		},
		{
			name:     "int16",
			goType:   "int16",
			expected: &Schema{Type: "integer", Format: "int32"},
		},
		{
			name:     "int32",
			goType:   "int32",
			expected: &Schema{Type: "integer", Format: "int32"},
		},
		{
			name:     "int64",
			goType:   "int64",
			expected: &Schema{Type: "integer", Format: "int64"},
		},
		{
			name:     "uint",
			goType:   "uint",
			expected: &Schema{Type: "integer", Format: "uint64", Minimum: floatBound(0)},
		},
		{
			name:     "uint8",
			goType:   "uint8",
			expected: &Schema{Type: "integer", Format: "int32", Minimum: floatBound(0)},
		},
		{
			name:     "uint16",
			goType:   "uint16",
			expected: &Schema{Type: "integer", Format: "int32", Minimum: floatBound(0)},
		},
		{
			name:     "uint32",
			goType:   "uint32",
			expected: &Schema{Type: "integer", Format: "int64", Minimum: floatBound(0)},
		},
		{
			name:     "uint64",
			goType:   "uint64",
			expected: &Schema{Type: "integer", Format: "uint64", Minimum: floatBound(0)},
		},
		{
			name:     "byte",
			goType:   "byte",
			expected: &Schema{Type: "integer", Format: "int32", Minimum: floatBound(0)},
		},
		{
			name:     "float32",
			goType:   "float32",
			expected: &Schema{Type: "number", Format: "float"},
		},
		{
			name:     "float64",
			goType:   "float64",
			expected: &Schema{Type: "number", Format: "double"},
		},
		{
			name:     "bool",
			goType:   "bool",
			expected: &Schema{Type: "boolean"},
		},
		{
			name:     "[]byte",
			goType:   "[]byte",
			expected: &Schema{Type: "string", Format: "byte"},
		},
		{
			name:     "[]string",
			goType:   "[]string",
			expected: &Schema{Type: "array", Items: &Schema{Type: "string"}},
		},
		{
			name:     "[]int",
			goType:   "[]int",
			expected: &Schema{Type: "array", Items: &Schema{Type: "integer", Format: "int64"}},
		},
		{
			name:     "interface{}",
			goType:   "interface{}",
			expected: &Schema{},
		},
		{
			name:     "any",
			goType:   "any",
			expected: &Schema{},
		},
		{
			name:     "struct{}",
			goType:   "struct{}",
			expected: &Schema{Type: "object"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapper.MapGoTypeToOpenAPISchema(tt.goType)
			if !schemasEqual(result, tt.expected) {
				t.Errorf("expected %+v, got %+v", tt.expected, result)
			}
		})
	}
}

func TestSchemaMapper_CustomTypes(t *testing.T) {
	cfg := &APISpecConfig{}
	mapper := NewSchemaMapper(cfg)

	tests := []struct {
		name     string
		goType   string
		expected *Schema
	}{
		{
			name:     "User",
			goType:   "User",
			expected: &Schema{Ref: "#/components/schemas/User"},
		},
		{
			name:     "models.Product",
			goType:   "models.Product",
			expected: &Schema{Ref: "#/components/schemas/models_Product"},
		},
		{
			name:     "github.com/user/project/types.Response",
			goType:   "github.com/user/project/types.Response",
			expected: &Schema{Ref: "#/components/schemas/github_com_user_project_types_Response"},
		},
		{
			name:     "empty string",
			goType:   "",
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := mapper.MapGoTypeToOpenAPISchema(tt.goType)
			if !schemasEqual(result, tt.expected) {
				t.Errorf("expected %+v, got %+v", tt.expected, result)
			}
		})
	}
}

func TestMapStatusCode(t *testing.T) {
	cfg := &APISpecConfig{}
	mapper := NewSchemaMapper(cfg)

	tests := []struct {
		name        string
		statusStr   string
		expected    int
		shouldMatch bool
	}{
		// net/http constants
		{
			name:        "StatusOK",
			statusStr:   "StatusOK",
			expected:    http.StatusOK,
			shouldMatch: true,
		},
		{
			name:        "StatusCreated",
			statusStr:   "StatusCreated",
			expected:    http.StatusCreated,
			shouldMatch: true,
		},
		{
			name:        "StatusAccepted",
			statusStr:   "StatusAccepted",
			expected:    http.StatusAccepted,
			shouldMatch: true,
		},
		{
			name:        "StatusNoContent",
			statusStr:   "StatusNoContent",
			expected:    http.StatusNoContent,
			shouldMatch: true,
		},
		{
			name:        "StatusBadRequest",
			statusStr:   "StatusBadRequest",
			expected:    http.StatusBadRequest,
			shouldMatch: true,
		},
		{
			name:        "StatusUnauthorized",
			statusStr:   "StatusUnauthorized",
			expected:    http.StatusUnauthorized,
			shouldMatch: true,
		},
		{
			name:        "StatusForbidden",
			statusStr:   "StatusForbidden",
			expected:    http.StatusForbidden,
			shouldMatch: true,
		},
		{
			name:        "StatusNotFound",
			statusStr:   "StatusNotFound",
			expected:    http.StatusNotFound,
			shouldMatch: true,
		},
		{
			name:        "StatusConflict",
			statusStr:   "StatusConflict",
			expected:    http.StatusConflict,
			shouldMatch: true,
		},
		{
			name:        "StatusInternalServerError",
			statusStr:   "StatusInternalServerError",
			expected:    http.StatusInternalServerError,
			shouldMatch: true,
		},
		{
			name:        "StatusNotImplemented",
			statusStr:   "StatusNotImplemented",
			expected:    http.StatusNotImplemented,
			shouldMatch: true,
		},
		{
			name:        "StatusBadGateway",
			statusStr:   "StatusBadGateway",
			expected:    http.StatusBadGateway,
			shouldMatch: true,
		},
		{
			name:        "StatusServiceUnavailable",
			statusStr:   "StatusServiceUnavailable",
			expected:    http.StatusServiceUnavailable,
			shouldMatch: true,
		},
		// net/http prefixed constants
		{
			name:        "net/http.StatusOK",
			statusStr:   "net/http.StatusOK",
			expected:    http.StatusOK,
			shouldMatch: true,
		},
		// quoted strings
		{
			name:        "quoted StatusOK",
			statusStr:   "\"StatusOK\"",
			expected:    http.StatusOK,
			shouldMatch: true,
		},
		{
			name:        "quoted net/http.StatusOK",
			statusStr:   "\"net/http.StatusOK\"",
			expected:    http.StatusOK,
			shouldMatch: true,
		},
		// numeric strings
		{
			name:        "numeric 200",
			statusStr:   "200",
			expected:    200,
			shouldMatch: true,
		},
		{
			name:        "numeric 404",
			statusStr:   "404",
			expected:    404,
			shouldMatch: true,
		},
		{
			name:        "numeric 500",
			statusStr:   "500",
			expected:    500,
			shouldMatch: true,
		},
		// invalid cases
		{
			name:        "invalid string",
			statusStr:   "InvalidStatus",
			expected:    0,
			shouldMatch: false,
		},
		{
			name:        "empty string",
			statusStr:   "",
			expected:    0,
			shouldMatch: false,
		},
		{
			name:        "non-numeric string",
			statusStr:   "abc",
			expected:    0,
			shouldMatch: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, matched := mapper.MapStatusCode(tt.statusStr)
			if matched != tt.shouldMatch {
				t.Errorf("expected match %v, got %v", tt.shouldMatch, matched)
			}
			if matched && result != tt.expected {
				t.Errorf("expected status %d, got %d", tt.expected, result)
			}
		})
	}
}

// Helper function to compare schemas
func schemasEqual(a, b *Schema) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}

	if a.Type != b.Type {
		return false
	}
	if a.Format != b.Format {
		return false
	}
	if a.Ref != b.Ref {
		return false
	}
	if !sameBoundFloat(a.Minimum, b.Minimum) {
		return false
	}
	if !sameBoundFloat(a.Maximum, b.Maximum) {
		return false
	}
	if a.Items != nil && b.Items != nil {
		return schemasEqual(a.Items, b.Items)
	}
	if a.Items != nil || b.Items != nil {
		return false
	}
	if a.AdditionalProperties != nil && b.AdditionalProperties != nil {
		return schemasEqual(a.AdditionalProperties, b.AdditionalProperties)
	}
	if a.AdditionalProperties != nil || b.AdditionalProperties != nil {
		return false
	}

	return true
}

// boundInt and boundFloat read an optional schema bound as its number, with a
// nil bound read as 0 (unset), for tests that only compare values. A test that
// cares whether a bound is PRESENT checks the pointer itself.
func boundInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func boundFloat(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// sameBoundInt and sameBoundFloat compare two optional bounds: unset equals
// only unset, set equals set with the same value.
func sameBoundInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameBoundFloat(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// TestBasicNumberSchema pins the one table every mapping site shares (issue
// #915): each kind's type, width format and unsigned lower bound, a fresh value
// per call, and nil for anything that is not a numeric basic type.
func TestBasicNumberSchema(t *testing.T) {
	cases := []struct {
		name, typ, format string
	}{
		{"int", "integer", "int64"},
		{"int8", "integer", "int32"},
		{"int16", "integer", "int32"},
		{"int32", "integer", "int32"},
		{"rune", "integer", "int32"},
		{"int64", "integer", "int64"},
		{"uint", "integer", "uint64"},
		{"uint8", "integer", "int32"},
		{"byte", "integer", "int32"},
		{"uint16", "integer", "int32"},
		{"uint32", "integer", "int64"},
		{"uint64", "integer", "uint64"},
		{"float32", "number", "float"},
		{"float64", "number", "double"},
	}
	unsigned := map[string]bool{
		"uint": true, "uint8": true, "byte": true, "uint16": true,
		"uint32": true, "uint64": true,
	}
	for _, c := range cases {
		s := basicNumberSchema(c.name)
		if s == nil {
			t.Errorf("%s: nil schema", c.name)
			continue
		}
		if s.Type != c.typ || s.Format != c.format {
			t.Errorf("%s = {type:%q format:%q}, want {type:%q format:%q}", c.name, s.Type, s.Format, c.typ, c.format)
		}
		// Only the unsigned kinds carry the lower bound 0; every other kind
		// leaves minimum unset (nil), which is what keeps it out of the
		// document.
		if unsigned[c.name] {
			if s.Minimum == nil || *s.Minimum != 0 {
				t.Errorf("%s: minimum = %v, want a set 0", c.name, s.Minimum)
			}
		} else if s.Minimum != nil {
			t.Errorf("%s: minimum = %v, want unset", c.name, *s.Minimum)
		}
	}
	if first, second := basicNumberSchema("int64"), basicNumberSchema("int64"); first == second {
		t.Error("basicNumberSchema returned a shared schema; callers mutate what they get")
	}
	for _, name := range []string{"", "string", "bool", "[]byte", "[]int", "*int", "complex128", "uintptr", "main.ID", "time.Duration"} {
		if s := basicNumberSchema(name); s != nil {
			t.Errorf("%q: got %+v, want nil", name, s)
		}
	}
}

// TestApplyPathConstraintDropsStaleFormat guards that a constraint retyping a
// parameter does not keep the format of the type it replaced (issue #915),
// while one that keeps the type keeps the format.
func TestApplyPathConstraintDropsStaleFormat(t *testing.T) {
	retyped := &Parameter{Name: "id", Schema: &Schema{Type: "integer", Format: "int64"}}
	applyPathConstraint(retyped, "/items/:id<alpha>")
	if retyped.Schema.Type != "string" || retyped.Schema.Format != "" {
		t.Errorf("retyped = {type:%q format:%q}, want a plain string", retyped.Schema.Type, retyped.Schema.Format)
	}

	kept := &Parameter{Name: "id", Schema: &Schema{Type: "integer", Format: "int64"}}
	applyPathConstraint(kept, "/items/:id<int>")
	if kept.Schema.Type != "integer" || kept.Schema.Format != "int64" {
		t.Errorf("kept = {type:%q format:%q}, want integer/int64", kept.Schema.Type, kept.Schema.Format)
	}

	fromString := &Parameter{Name: "id", Schema: &Schema{Type: "string"}}
	applyPathConstraint(fromString, "/items/:id<int>")
	if fromString.Schema.Type != "integer" || fromString.Schema.Format != "" {
		t.Errorf("fromString = {type:%q format:%q}, want an unformatted integer", fromString.Schema.Type, fromString.Schema.Format)
	}
}

// TestApplyPathConstraintLeavesSharedSchema guards that a constraint refines the
// parameter's own schema, not the one it was mapped from: a typeMapping entry
// hands the same *Schema to every use of the type, so retyping it in place
// rewrote that type for every other route and field.
func TestApplyPathConstraintLeavesSharedSchema(t *testing.T) {
	cfg := &APISpecConfig{TypeMapping: []TypeMapping{{
		GoType:      "int64",
		OpenAPIType: &Schema{Type: "integer", Format: "int64"},
	}}}
	shared := lookupConfigSchema(cfg, "int64")
	if shared == nil {
		t.Fatal("typeMapping lookup returned nil")
	}

	param := &Parameter{Name: "id", Schema: shared}
	applyPathConstraint(param, "/items/:id<alpha>")
	if param.Schema.Type != "string" || param.Schema.Format != "" || param.Schema.Pattern == "" {
		t.Errorf("param = %+v, want the alpha string schema", param.Schema)
	}
	if again := lookupConfigSchema(cfg, "int64"); again.Type != "integer" || again.Format != "int64" || again.Pattern != "" {
		t.Errorf("typeMapping schema mutated to %+v, want integer/int64 untouched", again)
	}

	// A constraint with nothing to state leaves the shared pointer in place.
	plain := &Parameter{Name: "id", Schema: shared}
	applyPathConstraint(plain, "/items/:id")
	if plain.Schema != shared {
		t.Error("an unconstrained parameter lost its mapped schema")
	}
}
