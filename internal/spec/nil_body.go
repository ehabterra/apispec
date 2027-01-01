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
	"slices"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

// nullableBody widens a response body's schema to admit null when the value
// written can be nil, under the same option that widens fields
// (Schema.NullableWhenNil, issue #914).
//
// A field's rule reads the type alone, because a struct is zero-valued field by
// field and a nilable field the constructor never sets is null on the wire. A
// body is one value, and whether it can be nil is where that value came from:
// `var items []Item` encodes as null, `items := []Item{}` as `[]`, and both are
// `[]Item`. So the type only admits the question (refEncodesAsNullWhenUnset) and
// the variable's writes answer it; a value of unknown origin — a call result, a
// parameter, a package variable — keeps the plain schema (golden rule #7).
func (r *ResponsePatternMatcherImpl) nullableBody(schema *Schema, arg *metadata.CallArgument, node TrackerNodeInterface) *Schema {
	if r.cfg == nil || !r.cfg.Schema.NullableWhenNil || schema == nil || node == nil {
		return schema
	}
	// `Encode((items))` writes the same variable as `Encode(items)`.
	for arg != nil && arg.GetKind() == metadata.KindParen && arg.X != nil {
		arg = arg.X
	}
	if arg == nil || arg.GetKind() != metadata.KindIdent || !arg.Local {
		return schema
	}
	// The variable's declared type, not the body type resolved from it: that
	// one is dereferenced for an encoder that writes through a pointer and
	// narrowed from an interface to what is assigned, and a nil `*Item` or a
	// nil `any` is written as null all the same. A named type is resolved
	// against its declaration (issue #948).
	edge := node.GetEdge()
	var pkgName string
	if edge != nil {
		pkgName = getStringFromPool(arg.Meta, edge.Caller.Pkg)
	}
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok {
		return schema
	}
	name := arg.GetName()
	assigns, decl, typeParams, nilAt := declWritesOf(impl, edge, name)
	ref := arg.TypeRef()
	// A bare type parameter belongs to the declaration, not to an
	// unrelated package type of the same name.
	if ref != nil && ref.Kind == typemodel.KindNamed && ref.Pkg == "" && slices.Contains(typeParams, ref.Name) {
		return schema
	}
	callPos := ""
	if edge != nil && edge.Position >= 0 {
		callPos = impl.GetString(edge.Position)
	}
	if !refEncodesAsNullWhenUnset(arg.Meta, ref, pkgName, 0) || !mayHoldNil(assigns, decl, name, callPos, nilAt) {
		return schema
	}
	return admitNull(schema)
}

// writesNilAsNull reports whether the call's encoder writes a nil slice, map or
// pointer as JSON null: encoding/json does, and so does every renderer that
// goes through it, JSONP's callback argument included. encoding/xml writes
// nothing for one, and a YAML nil slice is `[]` (issue #947).
//
// Read off the pattern, which names the encoder, and not off the response's
// media type, which a header write can set to anything.
func (p *ResponsePattern) writesNilAsNull() bool {
	ct := p.DefaultContentType
	return ct == "" || isJSONMediaType(ct) || sameMediaType(ct, contentTypeJSONP) || sameMediaType(ct, contentTypeJSONPText)
}

// declWritesOf returns what the declaration whose body holds a call site
// writes to the local `name`: its assignments, in source order, and what its
// declarations of the name say (Function.LocalDecls). It also returns that
// declaration's type parameter names, which can shadow package types, and its
// NilAtCalls, which says which calls run while the local may hold nil.
//
// The scopes are callerAssignmentMap's — the calling function, the calling
// method, then for a closure the function or method it is declared in — and
// the first that writes the name in either way answers. A site with a
// receiver is a method, so a same-named function never answers for it.
// callerAssignmentMap itself cannot be used: it keys on an assignment, and
// `var items []Item` followed by nothing but the encode assigns nothing.
func declWritesOf(impl *ContextProviderImpl, edge *metadata.CallGraphEdge, name string) ([]metadata.Assignment, metadata.LocalDecl, []string, map[string][]string) {
	if edge == nil || name == "" {
		return nil, metadata.LocalDecl{}, nil, nil
	}
	meta := impl.meta
	pick := func(assigns map[string][]metadata.Assignment, decls map[string]metadata.LocalDecl, nilAt map[string][]string) ([]metadata.Assignment, metadata.LocalDecl, map[string][]string, bool) {
		d, declared := decls[name]
		if len(assigns[name]) == 0 && !declared {
			return nil, metadata.LocalDecl{}, nil, false
		}
		return assigns[name], d, nilAt, true
	}
	for _, site := range []*metadata.Call{&edge.Caller, edge.ParentFunction} {
		if site == nil {
			continue
		}
		pkg, fname := impl.GetString(site.Pkg), impl.GetString(site.Name)
		if recv := impl.GetString(site.RecvType); recv != "" {
			if m := findMethodByName(meta, pkg, recv, fname); m != nil {
				if a, d, n, ok := pick(m.AssignmentMap, m.LocalDecls, m.NilAtCalls); ok {
					return a, d, m.TypeParams, n
				}
			}
			continue
		}
		if fn := findFunctionByName(meta, pkg, fname); fn != nil {
			if a, d, n, ok := pick(fn.AssignmentMap, fn.LocalDecls, fn.NilAtCalls); ok {
				return a, d, fn.TypeParams, n
			}
		}
	}
	return nil, metadata.LocalDecl{}, nil, nil
}

// mayHoldNil reports whether the local can hold nil when the call at callPos
// runs: nilAt is the function's NilAtCalls (issue #949), whose entry for the
// call is the names that may hold nil there. A call the flow did not record —
// one inside a function literal, whose run time is not its position, or a
// body the flow does not model — falls back to the position-free rule below.
//
// Two declarations of one name are two variables the record cannot tell
// apart, so a second declaration of any form answers nothing: two route
// closures in one setup function, whose writes all land in that function's
// record, or a range variable shadowing the outer one. Neither does a
// variable whose address the body takes: what is written through `&items`
// is no assignment.
func mayHoldNil(assigns []metadata.Assignment, decl metadata.LocalDecl, name string, callPos string, nilAt map[string][]string) bool {
	if decl.Decls > 1 || decl.Addressed {
		return false
	}
	if nilAt != nil && callPos != "" {
		if names, ok := nilAt[callPos]; ok {
			return slices.Contains(names, name)
		}
	}
	// Position-free fallback: the last write in source order, a declaration
	// that gives the local no value (or nil) or an assignment of nil leaves
	// it nil, an append to itself keeps whatever it held, and any other value
	// — a literal, make, new, a call result — settles it as not known to be
	// nil. Reading the last write and not every path is the honest limit of a
	// name-keyed record: `if q { items = nil }` is the last write and widens,
	// `var items []Item; if q { items = fetch() }` ends on a call and does
	// not, though it could be nil. The miss keeps today's schema; nothing
	// here claims null for a value it cannot see.
	nilNow := decl.Unset
	for i := range assigns {
		a := &assigns[i]
		switch {
		case isNilIdent(&a.Value):
			nilNow = true
		case appendsToItself(&a.Value, name):
		default:
			nilNow = false
		}
	}
	return nilNow
}

// isNilIdent reports whether a value is the predeclared nil, which belongs to
// no package: a variable that took the name does, and is told apart.
func isNilIdent(v *metadata.CallArgument) bool {
	return v.GetKind() == metadata.KindIdent && v.GetName() == "nil" && v.GetPkg() == "" && !v.Local && !v.Param
}

// appendsToItself reports whether a value is `append(name, …)`, which grows
// the variable it is assigned back to.
func appendsToItself(v *metadata.CallArgument, name string) bool {
	if !isBuiltinAppend(v) || len(v.Args) == 0 {
		return false
	}
	first := v.Args[0]
	return first != nil && first.GetKind() == metadata.KindIdent && first.GetName() == name
}
