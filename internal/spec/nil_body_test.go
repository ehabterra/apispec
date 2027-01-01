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

// TestMayHoldNil covers the decision of whether a local body variable can
// still be nil after the writes its declaration records (#914).
func TestMayHoldNil(t *testing.T) {
	meta := newTestMeta()
	call := func(fun string, args ...*metadata.CallArgument) metadata.Assignment {
		c := metadata.NewCallArgument(meta)
		c.SetKind(metadata.KindCall)
		c.Fun = mkIdent(meta, fun, "")
		c.Args = args
		return metadata.Assignment{Value: *c}
	}
	write := func(v *metadata.CallArgument) metadata.Assignment { return metadata.Assignment{Value: *v} }
	decl := func(a metadata.Assignment) metadata.Assignment { a.Decl = true; return a }
	lit := metadata.NewCallArgument(meta)
	lit.SetKind(metadata.KindCompositeLit)
	nilIdent := mkIdent(meta, "nil", "nil")
	shadowNil := mkIdent(meta, "nil", "")
	shadowNil.Local = true
	items := mkIdent(meta, "items", "")
	other := mkIdent(meta, "other", "")
	unset := metadata.LocalDecl{Decls: 1, Unset: true}
	one := metadata.LocalDecl{Decls: 1}
	none := metadata.LocalDecl{}

	for _, c := range []struct {
		name    string
		assigns []metadata.Assignment
		decl    metadata.LocalDecl
		want    bool
	}{
		{"value-less declaration alone", nil, unset, true},
		{"appended to in a loop", []metadata.Assignment{call("append", items, other)}, unset, true},
		{"then overwritten by a call", []metadata.Assignment{call("fetch")}, unset, false},
		{"then overwritten by a literal", []metadata.Assignment{write(lit)}, unset, false},
		{"address taken", nil, metadata.LocalDecl{Decls: 1, Unset: true, Addressed: true}, false},
		{"initialised, then nil, address taken", []metadata.Assignment{decl(write(lit)), write(nilIdent)}, metadata.LocalDecl{Decls: 1, Addressed: true}, false},
		{"literal then nil in a branch", []metadata.Assignment{decl(write(lit)), write(nilIdent)}, one, true},
		{"literal then nil, declaration unlisted", []metadata.Assignment{decl(write(lit)), write(nilIdent)}, none, true},
		{"nil then a call", []metadata.Assignment{decl(write(lit)), write(nilIdent), call("fetch")}, one, false},
		{"literal only", []metadata.Assignment{decl(write(lit))}, none, false},
		{"make then append", []metadata.Assignment{decl(call("make")), call("append", items, other)}, none, false},
		{"append to another slice", []metadata.Assignment{call("append", other, items)}, unset, false},
		{"a variable named nil", []metadata.Assignment{decl(write(lit)), write(shadowNil)}, none, false},
		// Two variables share the name: which one is read cannot be told.
		{"two declarations, one unset", []metadata.Assignment{decl(write(nilIdent))}, metadata.LocalDecl{Decls: 2, Unset: true}, false},
		{"two declarations, no writes", nil, metadata.LocalDecl{Decls: 2, Unset: true}, false},
		{"two declarations, nil last", []metadata.Assignment{decl(call("fetch")), decl(write(lit)), write(nilIdent)}, metadata.LocalDecl{Decls: 2}, false},
		{"nothing recorded", nil, none, false},
	} {
		if got := mayHoldNil(c.assigns, c.decl, "items", "", nil); got != c.want {
			t.Errorf("%s: mayHoldNil = %v, want %v", c.name, got, c.want)
		}
	}
}
