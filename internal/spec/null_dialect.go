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
	"reflect"
	"slices"
	"strings"
)

// isOpenAPI30 reports whether a target version is OpenAPI 3.0.x.
func isOpenAPI30(version string) bool {
	return version == "3.0" || strings.HasPrefix(version, "3.0.")
}

// lowerNullTypes rewrites a finished document's `type: "null"`, which is JSON
// Schema 2020-12 and so OpenAPI 3.1, as OpenAPI 3.0 says it (issue #947).
//
// A pass over the document rather than a version threaded to each place that
// builds a null: the passes in between compare and merge schemas, and would
// each have to know both forms.
//
// The schemas are copied, not changed in place: a component can be the very
// schema the configuration holds (externalTypes), and the configuration may be
// reused for a 3.1 document.
func lowerNullTypes(spec *OpenAPISpec) {
	mapSchemaRoots(spec, func(s *Schema) *Schema {
		out := copyConfiguredSchema(s)
		lowerNull(out, map[*Schema]bool{})
		return out
	}, func(ref string) string { return ref })
}

// lowerNull rewrites one schema and everything below it in place. seen stops it
// on a schema that contains itself.
func lowerNull(s *Schema, seen map[*Schema]bool) {
	if s == nil || seen[s] {
		return
	}
	seen[s] = true

	if s.Type == "null" {
		// Null alone. 3.0 has no type for it, and `nullable` only adds null to
		// a type that is stated, so the enum is what leaves nothing else.
		s.Type, s.Nullable, s.Enum = "object", true, []interface{}{nil}
	} else if inner := soleNullableMember(s); inner != nil {
		lowered := *inner
		if inner.Ref != "" {
			// A $ref's siblings are ignored in 3.0.
			lowered = Schema{AllOf: []*Schema{inner}}
		}
		if len(lowered.Enum) > 0 && !slices.Contains(lowered.Enum, nil) {
			// An enum is a list of ALL values allowed, null too.
			lowered.Enum = append(slices.Clone(lowered.Enum), nil)
		}
		lowered.Nullable = true
		if s.Description != "" {
			lowered.Description = s.Description
		}
		lowered.Deprecated = lowered.Deprecated || s.Deprecated
		*s = lowered
	}

	for _, p := range s.Properties {
		lowerNull(p, seen)
	}
	lowerNull(s.Items, seen)
	lowerNull(s.AdditionalProperties, seen)
	lowerNull(s.Not, seen)
	for _, list := range [][]*Schema{s.AllOf, s.OneOf, s.AnyOf} {
		for _, member := range list {
			lowerNull(member, seen)
		}
	}
}

// soleNullableMember returns X when s is `anyOf: [X, {type: "null"}]` as
// admitNull builds it, and nil otherwise. A union of several bodies, or one
// with keywords of its own beside it, stays a union, and its null member is
// lowered as null alone.
func soleNullableMember(s *Schema) *Schema {
	if len(s.AnyOf) != 2 || s.AnyOf[0] == nil || s.AnyOf[1] == nil ||
		s.AnyOf[0].Type == "null" || s.AnyOf[1].Type != "null" {
		return nil
	}
	if !reflect.DeepEqual(*s, Schema{AnyOf: s.AnyOf, Description: s.Description, Deprecated: s.Deprecated}) {
		return nil
	}
	return s.AnyOf[0]
}
