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
	"sort"
	"strings"
)

// UnresolvedRef is a $ref the finished document could not satisfy, after it has
// been repaired.
type UnresolvedRef struct {
	// Component is the name the $ref pointed at, e.g.
	// "github_com_golang-jwt_jwt_v5_RegisteredClaims".
	Component string
	// GoType is the type that name was derived from, when it can be recovered
	// — "github.com/golang-jwt/jwt/v5.RegisteredClaims". This is the actionable
	// half: it names the dependency to register under `externalTypes`, which
	// the mangled component name does not. Empty when the type is unknown.
	GoType string
	// Sites is how many references pointed at the missing component.
	Sites int
}

// repairDanglingRefs makes the assembled document internally consistent: every
// $ref it contains resolves to a component that exists.
//
// This is a last line of defence, not a substitute for resolving types
// properly. Four separate causes of dangling references have been fixed
// (#325, #326, #329, #333) and each was found the same way — by loading the
// output into a viewer, which is not a check anyone runs on their own project.
// The generator tests assert this per fixture (noDanglingRefs); nothing
// asserted it for a user's actual code, which is where the unregistered
// dependency types live.
//
// A missing target is REPAIRED rather than dropped: the reference is left in
// place and the honest placeholder registered under it, so the document stays
// loadable while the report says what was substituted. Removing the reference
// instead would silently change an operation's shape.
func repairDanglingRefs(spec *OpenAPISpec, usedTypes map[string]*Schema) []UnresolvedRef {
	if spec == nil {
		return nil
	}

	counts := map[string]int{}
	forEachSchemaRef(spec, func(name string) { counts[name]++ })
	if len(counts) == 0 {
		return nil
	}

	defined := map[string]bool{}
	if spec.Components != nil {
		for name := range spec.Components.Schemas {
			defined[name] = true
		}
	}

	missing := make([]string, 0, len(counts))
	for name := range counts {
		if !defined[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	// Sorted: the repair adds components, and map order would decide their
	// insertion order and the report's order (golden rule #1).
	sort.Strings(missing)

	goTypes := goTypeByComponentName(usedTypes)

	if spec.Components == nil {
		spec.Components = &Components{}
	}
	if spec.Components.Schemas == nil {
		spec.Components.Schemas = map[string]*Schema{}
	}

	out := make([]UnresolvedRef, 0, len(missing))
	for _, name := range missing {
		goType := goTypes[name]
		described := goType
		if described == "" {
			described = name
		}
		spec.Components.Schemas[name] = unresolvedExternalPlaceholder(described)
		out = append(out, UnresolvedRef{Component: name, GoType: goType, Sites: counts[name]})
	}
	return out
}

// goTypeByComponentName inverts the component naming, so a report can name the
// Go type rather than the mangled key. The mangling is lossy — "/" and "." and
// the type separator all become "_" — so it cannot be reversed by rewriting the
// string; it is recovered by mangling the names we know and keeping the map.
func goTypeByComponentName(usedTypes map[string]*Schema) map[string]string {
	if len(usedTypes) == 0 {
		return nil
	}
	out := make(map[string]string, len(usedTypes))
	ambiguous := map[string]bool{}

	for goType := range usedTypes {
		// The same mangling the naming itself uses, so the two cannot disagree.
		// Pointer spellings are stripped first: `*pkg.T` and `pkg.T` are one
		// type, not a collision.
		bare := strings.TrimPrefix(goType, "*")
		name := schemaComponentNameReplacer.Replace(bare)

		if prev, ok := out[name]; ok && prev != bare {
			// Two DIFFERENT types mangling to one component name. Which one the
			// reference meant is not knowable here, and naming the wrong
			// dependency is worse than naming none (golden rule #7), so the
			// report falls back to the component name.
			ambiguous[name] = true
			continue
		}
		out[name] = bare
	}

	for name := range ambiguous {
		delete(out, name)
	}
	return out
}

// forEachSchemaRef visits every component-schema reference in the document.
//
// Every location matters: a reference missed here is one the repair leaves
// dangling, which is the whole failure this function exists to prevent. Hence
// walking the typed document rather than the schemas map alone — request
// bodies, responses, headers, parameters and the components section each carry
// their own.
// forEachSchemaRef visits the component name behind every $ref in the spec.
//
// Implemented on top of mapSchemaRefs so the enumeration the dangling-ref
// check trusts and the rewrite the naming pass performs cannot drift apart:
// one traversal, two uses. A ref site added to the walk is therefore both
// counted and rewritable, which is what keeps a rename from dangling.
func forEachSchemaRef(spec *OpenAPISpec, visit func(name string)) {
	mapSchemaRefs(spec, func(ref string) string {
		if name, ok := componentSchemaName(ref); ok {
			visit(name)
		}
		return ref
	})
}

// mapSchemaRefs replaces every $ref in the spec with rewrite(ref), in place.
//
// rewrite is called with the whole ref string and returns its replacement, so
// returning the argument unchanged makes this a pure traversal. Value-typed
// containers (a Parameter in a slice, a MediaType or Response in a map) are
// written back explicitly; a pointer-typed Schema is updated through the
// pointer.
func mapSchemaRefs(spec *OpenAPISpec, rewrite func(ref string) string) {
	if spec == nil {
		return
	}
	// A RECURSION STACK, not a global visited set: the same *Schema can be
	// mounted in two operations, and both are references that need a target.
	// Deduplicating globally would visit it once and undercount Sites, which
	// is the number telling a user how much of their spec is affected. Only a
	// schema currently being walked is skipped, which is what makes a
	// self-referential type terminate. Rewriting is idempotent, so a schema
	// reached twice is rewritten twice to the same value.
	onPath := map[*Schema]bool{}

	var walk func(s *Schema)
	walk = func(s *Schema) {
		if s == nil || onPath[s] {
			return
		}
		onPath[s] = true
		defer delete(onPath, s)

		s.Ref = rewrite(s.Ref)
		for _, p := range s.Properties {
			walk(p)
		}
		walk(s.Items)
		walk(s.AdditionalProperties)
		walk(s.Not)
		for _, list := range [][]*Schema{s.AllOf, s.OneOf, s.AnyOf} {
			for _, member := range list {
				walk(member)
			}
		}
		if s.Discriminator != nil {
			for k, v := range s.Discriminator.Mapping {
				s.Discriminator.Mapping[k] = rewrite(v)
			}
		}
	}

	mapSchemaRoots(spec, func(s *Schema) *Schema {
		walk(s)
		return s
	}, rewrite)
}

// mapSchemaRoots replaces every top-level schema of the document — a
// parameter's, a header's, a media type's or a component's — with replace(s),
// and every parameter $ref with rewrite(ref). What is nested inside a schema is
// left to replace.
func mapSchemaRoots(spec *OpenAPISpec, replace func(s *Schema) *Schema, rewrite func(ref string) string) {
	if spec == nil {
		return
	}
	walkParams := func(params []Parameter) {
		for i := range params {
			params[i].Ref = rewrite(params[i].Ref)
			params[i].Schema = replace(params[i].Schema)
		}
	}
	walkContent := func(content map[string]MediaType) {
		for ct, mt := range content {
			mt.Schema = replace(mt.Schema)
			// A multipart part's own headers carry schemas too, and a $ref
			// there needs a target like any other. Example/Examples hold
			// values rather than schemas, so they have nothing to visit.
			for name, enc := range mt.Encoding {
				for hn, h := range enc.Headers {
					h.Schema = replace(h.Schema)
					enc.Headers[hn] = h
				}
				mt.Encoding[name] = enc
			}
			content[ct] = mt
		}
	}
	walkResponses := func(responses map[string]Response) {
		for status, r := range responses {
			walkContent(r.Content)
			for name, h := range r.Headers {
				h.Schema = replace(h.Schema)
				r.Headers[name] = h
			}
			responses[status] = r
		}
	}

	for path, item := range spec.Paths {
		walkParams(item.Parameters)
		for _, op := range []*Operation{item.Get, item.Post, item.Put, item.Delete, item.Patch, item.Head, item.Options} {
			if op == nil {
				continue
			}
			walkParams(op.Parameters)
			if op.RequestBody != nil {
				walkContent(op.RequestBody.Content)
			}
			walkResponses(op.Responses)
		}
		spec.Paths[path] = item
	}

	if spec.Components == nil {
		return
	}
	for name, s := range spec.Components.Schemas {
		spec.Components.Schemas[name] = replace(s)
	}
	for _, p := range spec.Components.Parameters {
		if p == nil {
			continue
		}
		p.Ref = rewrite(p.Ref)
		p.Schema = replace(p.Schema)
	}
	for _, rb := range spec.Components.RequestBodies {
		if rb == nil {
			continue
		}
		walkContent(rb.Content)
	}
	for _, r := range spec.Components.Responses {
		if r == nil {
			continue
		}
		walkContent(r.Content)
		for name, h := range r.Headers {
			h.Schema = replace(h.Schema)
			r.Headers[name] = h
		}
	}
	for _, h := range spec.Components.Headers {
		if h == nil {
			continue
		}
		h.Schema = replace(h.Schema)
	}
}

// componentSchemaName returns the component name a $ref points at, and whether
// it is a local components/schemas reference at all. A remote or non-schema
// reference is not ours to satisfy.
func componentSchemaName(ref string) (string, bool) {
	if ref == "" || !strings.HasPrefix(ref, refComponentsSchemasPrefix) {
		return "", false
	}
	name := strings.TrimPrefix(ref, refComponentsSchemasPrefix)
	if name == "" {
		return "", false
	}
	return name, true
}
