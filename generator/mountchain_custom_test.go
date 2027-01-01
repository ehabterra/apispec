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
	"maps"
	"slices"
	"testing"

	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// TestMountchainCustom keeps the outer mount prefix when a chain of
// differently named mounts is passed as an argument,
// register(app.Step("/a").Sub("/b")) (CodeRabbit review on PR #1159).
func TestMountchainCustom(t *testing.T) {
	cfg := spec.DefaultHTTPConfig()
	cfg.Framework.RoutePatterns = append([]intspec.RoutePattern{{
		CallRegex: "^Get$", Method: "GET", PathFromArg: true, HandlerFromArg: true, HandlerArgIndex: 1,
	}}, cfg.Framework.RoutePatterns...)
	cfg.Framework.MountPatterns = append([]intspec.MountPattern{{
		CallRegex: "^(Step|Sub)$", PathFromArg: true, IsMount: true,
	}}, cfg.Framework.MountPatterns...)
	out := loadTestdata(t, "mountchain_custom", cfg)

	if !hasPath(out, "/a/b/x") {
		t.Errorf("paths = %v, want /a/b/x from register(app.Step(\"/a\").Sub(\"/b\"))", slices.Sorted(maps.Keys(out.Paths)))
	}
}
