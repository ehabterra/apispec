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
	unset := []metadata.UnsetDecl{{}}

	for _, c := range []struct {
		name    string
		assigns []metadata.Assignment
		unset   []metadata.UnsetDecl
		want    bool
	}{
		{"value-less declaration alone", nil, unset, true},
		{"appended to in a loop", []metadata.Assignment{call("append", items, other)}, unset, true},
		{"then overwritten by a call", []metadata.Assignment{call("fetch")}, unset, false},
		{"then overwritten by a literal", []metadata.Assignment{write(lit)}, unset, false},
		{"address taken", nil, []metadata.UnsetDecl{{Addressed: true}}, false},
		{"literal then nil in a branch", []metadata.Assignment{decl(write(lit)), write(nilIdent)}, nil, true},
		{"nil then a call", []metadata.Assignment{decl(write(lit)), write(nilIdent), call("fetch")}, nil, false},
		{"literal only", []metadata.Assignment{decl(write(lit))}, nil, false},
		{"make then append", []metadata.Assignment{decl(call("make")), call("append", items, other)}, nil, false},
		{"append to another slice", []metadata.Assignment{call("append", other, items)}, unset, false},
		{"a variable named nil", []metadata.Assignment{decl(write(lit)), write(shadowNil)}, nil, false},
		// Two variables share the name: which one is read cannot be told.
		{"value-less beside a declaring write", []metadata.Assignment{decl(write(nilIdent))}, unset, false},
		{"declaring write after an overwrite", []metadata.Assignment{call("fetch"), decl(write(lit)), write(nilIdent)}, unset, false},
		{"two value-less declarations", []metadata.Assignment{call("fetch"), write(nilIdent)}, []metadata.UnsetDecl{{}, {}}, false},
		{"two value-less declarations, no writes", nil, []metadata.UnsetDecl{{}, {}}, false},
		{"two declaring writes", []metadata.Assignment{decl(call("fetch")), decl(write(lit)), write(nilIdent)}, nil, false},
		{"nothing recorded", nil, nil, false},
	} {
		if got := mayHoldNil(c.assigns, c.unset, "items"); got != c.want {
			t.Errorf("%s: mayHoldNil = %v, want %v", c.name, got, c.want)
		}
	}
}
