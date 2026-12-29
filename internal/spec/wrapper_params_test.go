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
	"fmt"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// TestAllOtherReadsEachLocalOnce guards the cost of allOther: with each local
// written twice from the one before it, reading a local again for every copy
// doubles the work at each step. It counts reads, so it does not depend on time.
func TestAllOtherReadsEachLocalOnce(t *testing.T) {
	const locals = 16
	meta := newTestMeta()
	for _, tc := range []struct {
		name  string
		first *metadata.CallArgument
		want  bool
	}{
		{"known", metadata.NewCallArgument(meta), true},
		{"unknown", metadata.NewCallArgument(meta), false},
	} {
		if tc.want {
			tc.first.SetKind(metadata.KindLiteral)
		} else {
			tc.first.SetKind(metadata.KindFuncLit)
		}
		writes := map[string][]metadata.Assignment{"v0": {{Value: *tc.first, Decl: true}}}
		for i := 1; i <= locals; i++ {
			from := metadata.NewCallArgument(meta)
			from.SetKind(metadata.KindIdent)
			from.SetName(fmt.Sprintf("v%d", i-1))
			from.Local = true
			writes[fmt.Sprintf("v%d", i)] = []metadata.Assignment{{Value: *from, Decl: true}, {Value: *from}}
		}
		reads := 0
		l := localWrites{
			writes: func(name string) []metadata.Assignment { reads++; return writes[name] },
			decl:   func(string) metadata.LocalDecl { return metadata.LocalDecl{} },
		}
		if got := l.allOther(fmt.Sprintf("v%d", locals), map[string]bool{}); got != tc.want {
			t.Errorf("%s: allOther = %v, want %v", tc.name, got, tc.want)
		}
		if reads > locals+1 {
			t.Errorf("%s: %d reads for %d locals, want each read once", tc.name, reads, locals+1)
		}
	}
}
