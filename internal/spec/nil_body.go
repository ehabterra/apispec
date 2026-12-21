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
	"github.com/ehabterra/apispec/internal/metadata"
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
	if arg == nil || arg.GetKind() != metadata.KindIdent || !arg.Local {
		return schema
	}
	// The variable's declared type, not the body type resolved from it: that
	// one is dereferenced for an encoder that writes through a pointer and
	// narrowed from an interface to what is assigned, and a nil `*Item` or a
	// nil `any` is written as null all the same.
	if !refEncodesAsNullWhenUnset(arg.TypeRef()) {
		return schema
	}
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok {
		return schema
	}
	name := arg.GetName()
	assigns, unset := declWritesOf(impl, node.GetEdge(), name)
	if !mayHoldNil(assigns, unset, name) {
		return schema
	}
	return admitNull(schema)
}

// declWritesOf returns what the declaration whose body holds a call site
// writes to the local `name`: its assignments, in source order, and its
// value-less declarations of the name.
//
// The scopes are callerAssignmentMap's — the calling function, the calling
// method, then for a closure the function or method it is declared in — and
// the first that writes the name in either way answers. callerAssignmentMap
// itself cannot be used: it keys on an assignment, and `var items []Item`
// followed by nothing but the encode assigns nothing.
func declWritesOf(impl *ContextProviderImpl, edge *metadata.CallGraphEdge, name string) ([]metadata.Assignment, []metadata.UnsetDecl) {
	if edge == nil || name == "" {
		return nil, nil
	}
	meta := impl.meta
	pick := func(fn *metadata.Function, m *metadata.Method) ([]metadata.Assignment, []metadata.UnsetDecl, bool) {
		var assigns map[string][]metadata.Assignment
		var unset map[string][]metadata.UnsetDecl
		switch {
		case fn != nil:
			assigns, unset = fn.AssignmentMap, fn.UnsetDecls
		case m != nil:
			assigns, unset = m.AssignmentMap, m.UnsetDecls
		default:
			return nil, nil, false
		}
		if len(assigns[name]) == 0 && len(unset[name]) == 0 {
			return nil, nil, false
		}
		return assigns[name], unset[name], true
	}
	for _, site := range []*metadata.Call{&edge.Caller, edge.ParentFunction} {
		if site == nil {
			continue
		}
		pkg, fname := impl.GetString(site.Pkg), impl.GetString(site.Name)
		if a, u, ok := pick(findFunctionByName(meta, pkg, fname), nil); ok {
			return a, u
		}
		if recv := impl.GetString(site.RecvType); recv != "" {
			if a, u, ok := pick(nil, findMethodByName(meta, pkg, recv, fname)); ok {
				return a, u
			}
		}
	}
	return nil, nil
}

// mayHoldNil reports whether a local can still hold nil after the writes a
// declaration makes to it, read in source order: a value-less declaration or
// an assignment of nil leaves it nil, an append to itself keeps whatever it
// held (a loop that runs no times appends nothing, and appending nothing to a
// nil slice returns nil), and any other value — a literal, make, new, a call
// result — settles it as not known to be nil.
//
// Reading the last write and not every path through the body is the honest
// limit of a name-keyed record: `if q { items = nil }` is the last write and
// widens, `var items []Item; if q { items = fetch() }` ends on a call and does
// not, though it could be nil. The miss keeps today's schema; nothing here
// claims null for a value it cannot see. Writes are not cut at the response
// call either: `items = make(…); Encode(items); items = nil` widens, since
// the record holds no position to cut them at — looser, never another shape.
//
// Two declarations of one name are two variables the record cannot tell
// apart, so any second declaration answers nothing: two value-less `var
// items` (route closures in one setup function, whose writes all land in
// that function's record), or one beside a declaring assignment (`items :=
// …` elsewhere in the body). Neither does a declaration whose address the
// body takes: what is written through `&items` is no assignment.
func mayHoldNil(assigns []metadata.Assignment, unset []metadata.UnsetDecl, name string) bool {
	for _, u := range unset {
		if u.Addressed {
			return false
		}
	}
	decls := len(unset)
	for i := range assigns {
		if assigns[i].Decl {
			decls++
		}
	}
	if decls > 1 {
		return false
	}
	nilNow := len(unset) > 0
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
