// Copyright 2027 Ehab Terra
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

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_OwnRouterWrapped locks in issue #1342: a router of the program's
// own that keeps its routes in a list and wraps each handler in its middleware
// is read to an end. The routes in the list are not documented yet: only what
// is given to the mux.
func TestTestdata_OwnRouterWrapped(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "own_router_wrapped", spec.DefaultHTTPConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	noNullSchemas(t, out)

	if _, ok := out.Paths["/"]; !ok || len(out.Paths) != 1 {
		t.Errorf(`paths %v, want "/" alone`, mapPathKeys(out.Paths))
	}
	// The one operation: a Handle without a verb is documented as POST.
	if out.Paths["/"].Post == nil {
		t.Errorf("the POST operation of / is missing: %+v", out.Paths["/"])
	}
}
