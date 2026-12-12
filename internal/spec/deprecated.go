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

import "strings"

// deprecatedPrefix opens the paragraph Go uses to mark an identifier
// deprecated: the convention gopls and staticcheck (SA1019) read.
const deprecatedPrefix = "Deprecated: "

// isDeprecatedDoc reports whether a Go doc comment marks its declaration
// deprecated (issue #358): some paragraph, blank-line separated, starts with
// "Deprecated: ".
//
// Matched exactly as the tools that enforce the convention match it — case,
// colon and paragraph position all count. The word in prose ("replaces the
// deprecated ListV1"), a lowercase "deprecated:" and a mid-line "Deprecated:"
// are not the convention, and reading them as one would mark a current
// endpoint deprecated (golden rule #7).
//
// The text is the comment as metadata records it (ast.CommentGroup.Text,
// trimmed), whose paragraphs are separated by exactly one empty line. A field's
// trailing line comment is joined to its doc block by a single newline, so it
// counts only when the field has no doc block: `Name string // Deprecated: …`.
func isDeprecatedDoc(text string) bool {
	for p := range strings.SplitSeq(text, "\n\n") {
		if strings.HasPrefix(p, deprecatedPrefix) {
			return true
		}
	}
	return false
}

// swaggoDeprecated reports whether a handler comment carries swaggo/swag's
// `@Deprecated` annotation. swag matches attribute names case-insensitively,
// as swaggoDoc does for @Summary and @Description, and the annotation takes no
// value.
func swaggoDeprecated(text string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "@") {
			continue
		}
		if strings.EqualFold(strings.Fields(trimmed)[0], "@deprecated") {
			return true
		}
	}
	return false
}

// handlerDeprecated reports whether a handler's doc comment marks the operation
// deprecated, by the Go convention or by the swaggo annotation.
func handlerDeprecated(doc string) bool {
	return isDeprecatedDoc(doc) || swaggoDeprecated(doc)
}

// withDeprecated returns a schema marked deprecated, copying rather than
// mutating for the reason withDescription records: a field's schema can be the
// very pointer registered as a shared component, and one field's deprecation
// must not mark every use of its type.
//
// On a `$ref` property the flag is a sibling of the ref, as the description
// already is; OpenAPI 3.1 reads both.
func withDeprecated(s *Schema, deprecated bool) *Schema {
	if !deprecated {
		return s
	}
	if s == nil {
		return &Schema{Deprecated: true}
	}
	if s.Deprecated {
		return s
	}
	c := *s
	c.Deprecated = true
	return &c
}
