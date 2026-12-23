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
	"strconv"
	"strings"
)

// SchemaMapperImpl implements SchemaMapper
type SchemaMapperImpl struct {
	cfg *APISpecConfig
}

// NewSchemaMapper creates a new schema mapper
func NewSchemaMapper(cfg *APISpecConfig) *SchemaMapperImpl {
	return &SchemaMapperImpl{
		cfg: cfg,
	}
}

// basicNumberSchema returns a fresh schema for a Go numeric basic type, or nil
// when name is not one. It is the single table every mapping site consults, so
// a field, a slice element, a map value and a top-level body of the same kind
// get the identical schema.
//
// The format names the width a client generator must use (issue #915): without
// it, openapi-generator's Java and Kotlin targets pick a 32-bit int and an int64
// ID above 2^31 overflows. int and uint are 64-bit on every realistic server
// target, so int is int64. uint and uint64 reach 2^64-1, past int64, so they
// carry the registry's `uint64` rather than a signed format that would let a
// generator reject or wrap the top half of the range (golden rule #7); uint32
// does not fit in int32 but every value fits in int64, so the signed format is
// exact for it. Unsigned kinds also state their lower bound.
func basicNumberSchema(name string) *Schema {
	switch name {
	case "int", "int64":
		return &Schema{Type: "integer", Format: "int64"}
	case "int8", "int16", "int32", "rune":
		return &Schema{Type: "integer", Format: "int32"}
	case "uint", "uint64":
		return &Schema{Type: "integer", Format: "uint64", Minimum: floatBound(0)}
	case "uint32":
		return &Schema{Type: "integer", Format: "int64", Minimum: floatBound(0)}
	case "uint8", "uint16", "byte":
		return &Schema{Type: "integer", Format: "int32", Minimum: floatBound(0)}
	case "float64":
		return &Schema{Type: "number", Format: "double"}
	case "float32":
		return &Schema{Type: "number", Format: "float"}
	}
	return nil
}

// MapGoTypeToOpenAPISchema maps Go types to OpenAPI schemas
func (s *SchemaMapperImpl) MapGoTypeToOpenAPISchema(goType string) *Schema {
	// Check type mappings first
	for _, mapping := range s.cfg.TypeMapping {
		if mapping.GoType == goType {
			return mapping.OpenAPIType
		}
	}

	// Handle pointer types
	if strings.HasPrefix(goType, "*") {
		underlyingType := strings.TrimSpace(goType[1:])
		// For pointer types, we generate the same schema as the underlying type
		return s.MapGoTypeToOpenAPISchema(underlyingType)
	}

	// Handle map types
	if strings.HasPrefix(goType, "map[") {
		endIdx := strings.Index(goType, "]")
		if endIdx > 4 {
			keyType := goType[4:endIdx]
			valueType := strings.TrimSpace(goType[endIdx+1:])
			if keyType == "string" {
				// Handle specific value types for string-keyed maps
				switch valueType {
				case "string":
					return &Schema{
						Type:                 "object",
						AdditionalProperties: &Schema{Type: "string"},
					}
				case "interface{}", "any":
					// For interface{}, allow any type
					return &Schema{
						Type:                 "object",
						AdditionalProperties: &Schema{}, // Empty schema allows any type
					}
				case "bool":
					return &Schema{
						Type:                 "object",
						AdditionalProperties: &Schema{Type: "boolean"},
					}
				default:
					// Numbers and custom types alike: the recursion reaches the
					// same basic-kind table a field would.
					return &Schema{
						Type:                 "object",
						AdditionalProperties: s.MapGoTypeToOpenAPISchema(valueType),
					}
				}
			}
			// Non-string keys are not supported in OpenAPI, fallback to generic object
			return &Schema{Type: "object"}
		}
	}

	// Handle slice/array types
	if strings.HasPrefix(goType, "[]") {
		elemType := strings.TrimSpace(goType[2:])
		// For basic types, create inline array schema
		switch elemType {
		case "string":
			return &Schema{Type: "array", Items: &Schema{Type: "string"}}
		case "byte", "uint8":
			// encoding/json writes a byte slice as a base64 string, not as an
			// array of numbers.
			return &Schema{Type: "string", Format: "byte"}
		case "bool":
			return &Schema{Type: "array", Items: &Schema{Type: "boolean"}}
		default:
			if n := basicNumberSchema(elemType); n != nil {
				return &Schema{Type: "array", Items: n}
			}
			// For custom types, create a reference
			return &Schema{
				Type: "array",
				Items: &Schema{
					Ref: "#/components/schemas/" + schemaComponentNameReplacer.Replace(elemType),
				},
			}
		}
	}

	// Default mappings
	switch goType {
	case "string":
		return &Schema{Type: "string"}
	case "bool":
		return &Schema{Type: "boolean"}
	case "interface{}", "any":
		return &Schema{}
	case "struct{}", "nil", "error":
		return &Schema{Type: "object"}
	default:
		if n := basicNumberSchema(goType); n != nil {
			return n
		}
		if goType != "" {
			// For custom types, create a reference
			return addRefSchemaForType(goType)
		}

		return nil
	}
}

// Map of status code names
var HTTPStatusByName = map[string]int{
	// 1xx
	"StatusContinue":           100,
	"StatusSwitchingProtocols": 101,
	"StatusProcessing":         102,
	"StatusEarlyHints":         103,

	// 2xx
	"StatusOK":                   200,
	"StatusCreated":              201,
	"StatusAccepted":             202,
	"StatusNonAuthoritativeInfo": 203,
	"StatusNoContent":            204,
	"StatusResetContent":         205,
	"StatusPartialContent":       206,
	"StatusMultiStatus":          207,
	"StatusAlreadyReported":      208,
	"StatusIMUsed":               226,

	// 3xx
	"StatusMultipleChoices":   300,
	"StatusMovedPermanently":  301,
	"StatusFound":             302,
	"StatusSeeOther":          303,
	"StatusNotModified":       304,
	"StatusUseProxy":          305,
	"StatusTemporaryRedirect": 307,
	"StatusPermanentRedirect": 308,

	// 4xx
	"StatusBadRequest":                   400,
	"StatusUnauthorized":                 401,
	"StatusPaymentRequired":              402,
	"StatusForbidden":                    403,
	"StatusNotFound":                     404,
	"StatusMethodNotAllowed":             405,
	"StatusNotAcceptable":                406,
	"StatusProxyAuthRequired":            407,
	"StatusRequestTimeout":               408,
	"StatusConflict":                     409,
	"StatusGone":                         410,
	"StatusLengthRequired":               411,
	"StatusPreconditionFailed":           412,
	"StatusRequestEntityTooLarge":        413,
	"StatusRequestURITooLong":            414,
	"StatusUnsupportedMediaType":         415,
	"StatusRequestedRangeNotSatisfiable": 416,
	"StatusExpectationFailed":            417,
	"StatusTeapot":                       418,
	"StatusMisdirectedRequest":           421,
	"StatusUnprocessableEntity":          422,
	"StatusLocked":                       423,
	"StatusFailedDependency":             424,
	"StatusTooEarly":                     425,
	"StatusUpgradeRequired":              426,
	"StatusPreconditionRequired":         428,
	"StatusTooManyRequests":              429,
	"StatusRequestHeaderFieldsTooLarge":  431,
	"StatusUnavailableForLegalReasons":   451,

	// 5xx
	"StatusInternalServerError":           500,
	"StatusNotImplemented":                501,
	"StatusBadGateway":                    502,
	"StatusServiceUnavailable":            503,
	"StatusGatewayTimeout":                504,
	"StatusHTTPVersionNotSupported":       505,
	"StatusVariantAlsoNegotiates":         506,
	"StatusInsufficientStorage":           507,
	"StatusLoopDetected":                  508,
	"StatusNotExtended":                   510,
	"StatusNetworkAuthenticationRequired": 511,
}

// MapStatusCode maps a status code string to HTTP status code
func (s *SchemaMapperImpl) MapStatusCode(statusStr string) (int, bool) {
	// Remove quotes if present
	statusStr = strings.Trim(statusStr, "\"")

	if i := strings.LastIndex(statusStr, "."); i != -1 {
		statusStr = statusStr[i+1:]
	}

	// Check for net/http status constants
	statusInt, ok := HTTPStatusByName[statusStr]
	if ok {
		return statusInt, true
	}

	// Try to parse as integer
	status, err := strconv.Atoi(statusStr)
	if err != nil {
		return 0, false
	}

	return status, true
}
