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

package metadata

import (
	"go/ast"
	"go/types"
	"testing"
)

// The per-file facts are keyed by syntax files and hold go/types variables:
// kept past generation they pin the whole program through the spec stage.
func TestReleaseGenerationCachesDropsFileFacts(t *testing.T) {
	m := &Metadata{}
	m.funcFacts(&ast.File{Name: ast.NewIdent("p")}, &types.Info{})
	m.releaseGenerationCaches()
	m.funcFactsByFile.Range(func(k, _ any) bool {
		t.Errorf("facts of %v are still held", k)
		return false
	})
}
