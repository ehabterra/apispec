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
	"maps"
	"slices"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// This file owns the *policy* for mapping external (third-party) named types to
// OpenAPI schemas. The metadata layer reports only facts (is-external,
// marshaler kind, underlying type — see metadata.ExternalTypeFact); the
// decision of what schema to emit is made here so it can consult user config
// and a built-in registry that the metadata layer must not know about.
//
// Resolution order (resolveExternalType): user config is applied earlier in
// mapGoTypeToOpenAPISchema (so it always wins); then this registry of
// well-known types; then a structural rule driven by the metadata facts.

// wellKnownExternalSchemas seeds the common ecosystem types whose JSON form is
// well established, so they render with a precise OpenAPI format instead of a
// featureless string. This is *data*: adding a library is a one-line change,
// identical in shape to a user typeMapping entry. Keyed by the full import path
// and nothing shorter, since any module may have a package uuid with a type UUID
// (#983). So every path a library is imported by needs its own entry, major
// versions (/v5) included.
var wellKnownExternalSchemas = map[string]*Schema{
	// UUID libraries — RFC-4122 canonical strings, validated by `format: uuid`.
	// (ULIDs are intentionally NOT here: they are Crockford Base32, not UUIDs,
	// so `format: uuid` would reject them. With no registry entry they resolve
	// to a plain string via their TextMarshaler, which is correct.)
	"github.com/google/uuid.UUID":    {Type: "string", Format: "uuid"},
	"github.com/gofrs/uuid.UUID":     {Type: "string", Format: "uuid"},
	"github.com/gofrs/uuid/v3.UUID":  {Type: "string", Format: "uuid"},
	"github.com/gofrs/uuid/v5.UUID":  {Type: "string", Format: "uuid"},
	"github.com/satori/go.uuid.UUID": {Type: "string", Format: "uuid"},
	"github.com/pborman/uuid.UUID":   {Type: "string", Format: "uuid"},
	"github.com/twinj/uuid.UUID":     {Type: "string", Format: "uuid"},
	"github.com/myesui/uuid.UUID":    {Type: "string", Format: "uuid"},
	"uuid.UUID":                      {Type: "string", Format: "uuid"}, // the standard library's, since Go 1.27

	// Decimal libraries serialize as a precision-preserving string. `decimal`
	// is a non-standard (annotative) format, so validators ignore it.
	"github.com/shopspring/decimal.Decimal": {Type: "string", Format: "decimal"},
	"github.com/govalues/decimal.Decimal":   {Type: "string", Format: "decimal"},
	"github.com/greatcloak/decimal.Decimal": {Type: "string", Format: "decimal"},

	// json.RawMessage is bytes copied verbatim into the document, so it is any
	// JSON value — object, array, number, string or null. The structural rule
	// below would call it a string, which is the one answer that is almost
	// never right: a validator would reject every real payload, and a
	// TypeScript client types the field as `string` and casts. Exact rather
	// than a guess, so it carries no low-confidence note (issue #518).
	// echo's default HTTPErrorHandler serializes the *HTTPError a handler
	// returns — `{"message": …}`, Code and Internal being `json:"-"`. Message
	// is whatever the handler passed (a string, or any value), so it is left
	// unconstrained (issue #556). Every published major version, since the
	// type path carries it.
	"github.com/labstack/echo.HTTPError":    echoHTTPErrorSchema(),
	"github.com/labstack/echo/v4.HTTPError": echoHTTPErrorSchema(),
	"github.com/labstack/echo/v5.HTTPError": echoV5HTTPErrorSchema(),
	"encoding/json.RawMessage":              {Description: rawJSONNote},
	// An alias of encoding/json's, which a field typed by it is named for.
	"github.com/segmentio/encoding/json.RawMessage": {Description: rawJSONNote},

	// NOTE: database/sql.Null* deliberately omitted. They have no custom JSON
	// marshaler, so encoding/json emits the struct ({"String":"…","Valid":…}).
	// Without a registry entry they resolve to that struct component, which is
	// the truthful shape; users wanting bare-scalar/nullable semantics add a
	// typeMapping for their wrapper type.
}

// shortTypeName reduces a full import-path-qualified name
// ("github.com/google/uuid.UUID") to its short pkg-qualified form
// ("uuid.UUID"). Names without a slash are returned unchanged. The type
// arguments of a generic are left as they are: cutting inside them would drop
// the generic's own name.
func shortTypeName(s string) string {
	base, _, _ := strings.Cut(s, "[")
	if i := strings.LastIndex(base, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// isBareTypeName reports whether s is a bare named type rather than a wrapped
// form ([]T, *T, map[K]V). Short-name matching must not be applied to wrapped
// types: shortTypeName("[]pkg/x.T") would yield "x.T", wrongly matching a
// scalar mapping for the element type instead of letting the slice branch build
// array<T>.
func isBareTypeName(s string) bool {
	return !strings.HasPrefix(s, "[") && !strings.HasPrefix(s, "*") && !strings.HasPrefix(s, "map[")
}

// shortNameMatchesBare reports whether entryName matches goType by short
// pkg-qualified name, allowed only when BOTH are bare named types (so
// "uuid.UUID" matches "github.com/google/uuid.UUID", but a scalar "uuid.UUID"
// entry never matches "[]github.com/google/uuid.UUID"). Exact matches are
// handled by the caller's first pass.
func shortNameMatchesBare(entryName, goType string) bool {
	if !isBareTypeName(entryName) || !isBareTypeName(goType) {
		return false
	}
	// An entry whose path carries its version names one package: matching it by
	// the short name "v2.T" would apply it to every other module's /v2 type.
	if withoutMajorVersion(entryName) != entryName {
		return false
	}
	entry := shortTypeName(entryName)
	return entry == shortTypeName(goType) || entry == shortTypeName(withoutMajorVersion(goType))
}

// withoutMajorVersion drops the /vN major-version segment of a type's package
// path ("github.com/gofrs/uuid/v5.UUID" -> "github.com/gofrs/uuid.UUID"). Only
// a real one, v2 or above after a path element: "a/v1.Items" is a package
// named v1, and a name with no slash has no path to strip. The type arguments
// of a generic keep their paths: another version there is another type.
func withoutMajorVersion(name string) string {
	if i := strings.Index(name, "["); i > 0 && isBareTypeName(name) {
		return withoutMajorVersion(name[:i]) + name[i:]
	}
	slash, dot := strings.LastIndex(name, "/"), strings.LastIndex(name, ".")
	if slash < 0 || dot < slash {
		return name
	}
	path, typ := name[:dot], name[dot:]
	i := strings.LastIndex(path, "/")
	if i <= 0 || !isMajorVersionSegment(path[i+1:]) {
		return name
	}
	return path[:i] + typ
}

// isMajorVersionSegment reports whether s is "v2", "v3", ...: the suffix Go
// modules of major version 2 and up carry in their path.
func isMajorVersionSegment(s string) bool {
	if len(s) < 2 || s[0] != 'v' || s[1] == '0' || s[1] == '1' && len(s) == 2 {
		return false
	}
	for _, r := range s[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// lookupExternalType returns the user's externalTypes entry for a type: the
// exact name first, then the name without its /vN segment, so an entry written
// for "example.org/lib.T" still applies to "example.org/lib/v2.T". It never
// matches by short name: that is typeMapping's, and across modules it is a
// guess. Every use of externalTypes goes through here, or one of them sees an
// entry the others do not and the type ends as a placeholder.
func lookupExternalType(cfg *APISpecConfig, name string) *ExternalType {
	if cfg == nil {
		return nil
	}
	for _, spelling := range configSpellings(name) {
		for i := range cfg.ExternalTypes {
			if cfg.ExternalTypes[i].Name == spelling {
				return &cfg.ExternalTypes[i]
			}
		}
		if bare := withoutMajorVersion(spelling); bare != spelling {
			for i := range cfg.ExternalTypes {
				if cfg.ExternalTypes[i].Name == bare {
					return &cfg.ExternalTypes[i]
				}
			}
		}
	}
	return nil
}

// configSpellings lists the names a config entry may give goType: the name
// itself, then, for a generic instantiation, the one with simple type
// arguments, which names every instantiation that shares them.
func configSpellings(goType string) []string {
	if !strings.Contains(goType, "[") {
		return []string{goType}
	}
	short := typemodel.Parse(goType).ShortArgs()
	if !strings.Contains(goType, TypeSep) {
		short = strings.ReplaceAll(short, TypeSep, ".")
	}
	if short == goType {
		return []string{goType}
	}
	return []string{goType, short}
}

// lookupConfigSchema returns the user-configured typeMapping schema for goType.
// An exact match anywhere in the list wins over a short-name match, so
// declaration order can't let an earlier short match shadow a later exact one
// (e.g. two entries sharing a short name from different packages). Returns nil
// when nothing matches. (externalTypes is handled separately — it produces a
// named component + $ref rather than an inline schema — see configHasExternalType.)
func lookupConfigSchema(cfg *APISpecConfig, goType string) *Schema {
	if cfg == nil {
		return nil
	}
	spellings := configSpellings(goType)
	for _, spelling := range spellings { // exact first
		for _, m := range cfg.TypeMapping {
			if m.GoType == spelling {
				return m.OpenAPIType
			}
		}
	}
	for _, spelling := range spellings { // then short-name fallback
		for _, m := range cfg.TypeMapping {
			if shortNameMatchesBare(m.GoType, spelling) {
				return m.OpenAPIType
			}
		}
	}
	return nil
}

// configHasExternalType reports whether goType matches a user externalTypes
// entry (exact preferred over short-name, as in lookupConfigSchema). Such types
// are emitted as named components by the existing externalTypes path, so the
// built-in registry must not pre-empt them.
func configHasExternalType(cfg *APISpecConfig, goType string) bool {
	if cfg == nil {
		return false
	}
	if lookupExternalType(cfg, goType) != nil {
		return true
	}
	// The short-name fallback keeps its original width, which is all the
	// lookups above and in the mapper can honour: a wider test here defers the
	// registry for a type no entry then supplies, leaving a placeholder.
	for _, spelling := range configSpellings(goType) {
		for _, e := range cfg.ExternalTypes {
			if isBareTypeName(e.Name) && isBareTypeName(spelling) && shortTypeName(e.Name) == shortTypeName(spelling) {
				return true
			}
		}
	}
	return false
}

// lowConfidenceExternalNote is attached as a schema Description when an
// external type's JSON shape had to be guessed, so the guess is visible in the
// emitted spec (the same self-documenting approach as
// unresolvedExternalPlaceholder) and users know they can refine it.
const lowConfidenceExternalNote = "External type with a custom JSON marshaler; " +
	"assumed string — add a typeMapping entry to set a precise schema."

// echoHTTPErrorSchema is the body echo's default error handler writes.
func echoHTTPErrorSchema() *Schema {
	return &Schema{
		Type:        "object",
		Description: "The error echo's default HTTPErrorHandler renders.",
		Properties:  map[string]*Schema{"message": {}},
	}
}

// echoV5HTTPErrorSchema is the same body with v5's typed message: HTTPError.Message
// is a string there, where v4 holds any value (`Message interface{}`).
func echoV5HTTPErrorSchema() *Schema {
	s := echoHTTPErrorSchema()
	s.Properties = map[string]*Schema{"message": {Type: "string"}}
	return s
}

// rawJSONNote documents a schema that is deliberately unconstrained. Unlike
// lowConfidenceExternalNote it records a FACT rather than a guess: the value is
// whatever JSON the producer put there.
const rawJSONNote = "Arbitrary JSON, copied verbatim (encoding/json.RawMessage)."

// resolveExternalType decides the schema for an external named type using the
// registry and the metadata facts (user config is handled by the caller before
// this point). Returns handled=false when goType is not a recognised external
// type, so the caller continues with its normal logic. extra carries any
// component schemas produced while resolving an underlying type.
func resolveExternalType(goType string, cfg *APISpecConfig, meta *metadata.Metadata,
	usedTypes map[string]*Schema, visitedTypes map[string]bool) (schema *Schema, extra map[string]*Schema, handled bool) {

	// Only bare named types are resolved here. Wrapped forms ([]T, *T,
	// map[K]V) must fall through to the dedicated wrapper branches in
	// mapGoTypeToOpenAPISchema, which recurse into the element type and
	// re-enter this function on the unwrapped name. (shortTypeName would
	// otherwise strip a leading "[]" together with the package path and
	// mistake "[]pkg.UUID" for "pkg.UUID".)
	if strings.HasPrefix(goType, "[") || strings.HasPrefix(goType, "*") ||
		strings.HasPrefix(goType, "map[") {
		return nil, nil, false
	}

	// A user externalTypes entry owns this type — it is emitted as a named
	// component elsewhere, so the registry must not pre-empt it.
	if configHasExternalType(cfg, goType) {
		return nil, nil, false
	}

	// 1. Built-in registry (data). Exact name only: a short name may belong to
	// another package.
	if s, ok := wellKnownExternalSchemas[goType]; ok {
		return copyConfiguredSchema(s), nil, true // echo's HTTPError has properties
	}

	// 2. Structural rule driven by metadata facts.
	if meta != nil {
		// Exact name only: a short name may belong to another package.
		if fact, ok := meta.ExternalTypes[goType]; ok {
			switch fact.Marshaler {
			case metadata.MarshalerText:
				// encoding/json always emits a string for TextMarshaler: exact.
				return &Schema{Type: "string"}, nil, true
			case metadata.MarshalerJSON:
				// JSON kind is not statically knowable; string is the modal
				// guess. Record the guess in the schema so it is visible.
				return &Schema{Type: "string", Description: lowConfidenceExternalNote}, nil, true
			default:
				// No custom marshaler. Derive from the underlying type only
				// when it is primitive (e.g. an external `type ID string`).
				// Non-primitive underlyings (maps like gin.H, opaque framework
				// structs like gin.Context) are left for the existing
				// component/$ref machinery, matching prior behaviour and
				// avoiding huge or meaningless inlined objects.
				u := fact.Underlying
				if u != "" && u != goType && u != shortTypeName(goType) && metadata.IsPrimitiveType(u) {
					s, newSchemas := mapGoTypeToOpenAPISchema(usedTypes, u, meta, cfg, visitedTypes)
					return s, newSchemas, true
				}
			}
		}
	}

	return nil, nil, false
}

// isInlineExternalType reports whether goType is an external type that resolves
// to an inlined, primitive-shaped schema (uuid → {string,uuid}, decimal,
// sql.Null*, an external alias of a primitive, …). Such types have no component
// and must never be referenced via $ref. Used by the mapper's field/element
// fast-paths, which otherwise treat any non-primitive *name* as referenceable —
// a hazard now that external types keep their name instead of being flattened.
func isInlineExternalType(goType string, cfg *APISpecConfig, meta *metadata.Metadata) bool {
	s, _, ok := resolveExternalType(goType, cfg, meta, map[string]*Schema{}, map[string]bool{})
	return ok && isInlineShapedSchema(s)
}

// cloneSchema returns a shallow copy so callers that decorate a registry schema
// (e.g. applying validation constraints to a field) never mutate the shared
// registry entry. Registry schemas are primitive-shaped (no nested maps), so a
// shallow copy is sufficient.
func cloneSchema(s *Schema) *Schema {
	if s == nil {
		return nil
	}
	c := *s
	return &c
}

// copyConfiguredSchema gives a generated document its own schema nodes. The
// naming pass rewrites nested references and discriminator mappings in place,
// and the configuration may be reused to generate another document, also at the
// same time. The registry always is.
func copyConfiguredSchema(root *Schema) *Schema {
	seen := make(map[*Schema]*Schema)
	var copyNode func(*Schema) *Schema
	copyNode = func(s *Schema) *Schema {
		if s == nil {
			return nil
		}
		if previous := seen[s]; previous != nil {
			return previous
		}
		out := cloneSchema(s)
		seen[s] = out
		out.Items = copyNode(s.Items)
		out.AdditionalProperties = copyNode(s.AdditionalProperties)
		out.Not = copyNode(s.Not)
		out.Properties = maps.Clone(s.Properties)
		for name, field := range s.Properties {
			out.Properties[name] = copyNode(field)
		}
		copyMembers := func(list []*Schema) []*Schema {
			copyList := slices.Clone(list)
			for i, member := range list {
				copyList[i] = copyNode(member)
			}
			return copyList
		}
		out.AllOf = copyMembers(s.AllOf)
		out.OneOf = copyMembers(s.OneOf)
		out.AnyOf = copyMembers(s.AnyOf)
		if s.Discriminator != nil {
			out.Discriminator = &Discriminator{
				PropertyName: s.Discriminator.PropertyName,
				Mapping:      maps.Clone(s.Discriminator.Mapping),
			}
		}
		return out
	}
	return copyNode(root)
}
