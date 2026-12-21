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

package generator

import (
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
)

// A body read through another package's package-level variable is the same
// component a composite literal of its type names, qualified by its package
// (issue #935).
func TestTestdata_PkgVarSelectorQualified(t *testing.T) {
	out := loadTestdata(t, "pkgvar_selector_qualified", intspec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	const want = "#/components/schemas/example_com_pv_models_Article"
	for _, path := range []string{"/via-var", "/via-literal"} {
		s := firstResponseSchemaAtStatus(t, out, path, "200")
		if s == nil || s.Ref != want {
			t.Errorf("%s: response schema %+v, want $ref %s", path, s, want)
		}
	}
	for name := range out.Components.Schemas {
		if name == "Article" {
			t.Errorf("bare component %q survives next to the qualified one", name)
		}
	}
}
