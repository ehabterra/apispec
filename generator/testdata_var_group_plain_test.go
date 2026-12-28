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
	"slices"
	"sort"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// guardedPaths lists every path with a trailing "*" when its GET is guarded, so
// one comparison covers both the path and the security. Every fixture route is a
// GET; a path without one is marked.
func guardedPaths(out *spec.OpenAPISpec) []string {
	var paths []string
	for p, item := range out.Paths {
		if item.Get == nil {
			p += " (no GET)"
		}
		if item.Get != nil && item.Get.Security != nil && len(*item.Get.Security) > 0 {
			p += "*"
		}
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

// TestTestdata_VarGroupPlainGin locks in the plain `var` of #767: `var g =
// r.Group("/a")` is the same write as `g := r.Group("/a")`, so a function and a
// method place their routes under the group, with its middleware. Each `var`
// shape has a `:=` twin (same prefix, other name) and the whole path set is
// asserted, so a route that moved fails loud.
//
// Limits asserted as they are documented today, so the test flips when they
// are fixed:
//   - a group that comes back as the first of two results loses its prefix in
//     both spellings (/vx, /sx);
//   - routes registered inside a function literal are documented at the root
//     in both spellings (/cvar-x, /cshort-x), and a literal held in a variable
//     is not followed at all (/cvar2-x);
//   - a name that another variable shares (a shadowing block, the parameter's
//     own name, a returned variable) is not read: the tracker binds router
//     names per function, not per variable, so those programs keep their
//     output from before `var` was read.
func TestTestdata_VarGroupPlainGin(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "var_group_plain_gin", spec.DefaultGinConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)
	noNullSchemas(t, out)

	want := []string{
		// functions: `var`, typed `var`, and the `:=` twin
		"/v/short/x", "/v/untyped/x", "/v/typed/x", "/v/typed/y",
		// several names
		"/v/pa/x", "/v/pb/x", "/v/sa/x", "/v/sb/x",
		// a middleware held in a variable, and a group's own middleware
		"/v/vguard/x*", "/v/sguard/x*", "/v/vgg/x*", "/v/sgg/x*", "/v/vgg-open", "/v/sgg-open",
		// methods, value and pointer receivers
		"/v/mshort/x", "/v/muntyped/x", "/v/ptyped/x",
		// both prefixes of a name written again on a branch
		"/v/re1/x", "/v/re1/y", "/v/re2/y", "/v/se1/x", "/v/se1/y", "/v/se2/y",
		// a variable the returned value is built from keeps the output from
		// before `var` was read (the caller's name, not the callee's)
		"/v/vcx", "/v/vgx", "/v/vpx", "/v/viab", "/v/vl-x", "/v/vl-b", "/v/as-x", "/v/as-b",
		// a flow into an error does not hold the group back
		"/v/ea/ea-d", "/v/ea/ea-x", "/v/eb/eb-d", "/v/eb/eb-x",
		// neither does a nil the return shares with a call, or a literal's return
		"/v/nr/x", "/v/lr/x",
		// returning the router does not return its group
		"/na/x", "/nb/x", "/nc/x",
		// limits, documented as they are (see above)
		"/vx", "/sx", "/cvar-x", "/cshort-x",
		// a shared name, not read: what was documented before
		"/v/x", "/v/y", "/x", "/y", "/v/b", "/v/rsb",
	}
	sort.Strings(want)
	if got := guardedPaths(out); !slices.Equal(got, want) {
		t.Errorf("paths = %v\nwant    %v", got, want)
	}
}

// TestTestdata_VarGroupPlainMux is the gorilla/mux form of the same shapes: a
// subrouter held in a plain `var` takes its prefix like the `:=` form. The
// second name of `a, b := …` (/sb/x) is not documented in the `:=` form on this
// framework (a gap of its own); the `var` form documents both names.
func TestTestdata_VarGroupPlainMux(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "var_group_plain_mux", spec.DefaultMuxConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"/v/short/x", "/v/untyped/x", "/v/typed/x", "/v/typed/y", "/v/sdirect/x",
		"/v/pa/x", "/v/pb/x", "/v/sa/x",
		"/v/mshort/x", "/v/muntyped/x", "/v/ptyped/x",
		"/v/re1/x", "/v/re1/y", "/v/re2/y", "/v/se1/x", "/v/se1/y", "/v/se2/y",
		// a variable the returned value is built from keeps the output from
		// before `var` was read (the caller's name, not the callee's)
		"/v/vcx", "/v/vgx", "/v/vpx", "/v/viab", "/v/vl-x", "/v/vl-b", "/v/as-x", "/v/as-b",
		// a flow into an error does not hold the group back
		"/v/ea/ea-d", "/v/ea/ea-x", "/v/eb/eb-d", "/v/eb/eb-x",
		// neither does a nil the return shares with a call, or a literal's return
		"/v/nr/x", "/v/lr/x",
		// returning the router does not return its group
		"/na/x", "/nb/x", "/nc/x",
		// limits, documented as they are (see the gin test)
		"/vx", "/sx", "/cvar-x", "/cshort-x",
		// shared names, not read: what was documented before
		"/v/x", "/v/y", "/x", "/y", "/v/b", "/v/rsb", "/v/sx2",
		"/v/sinner/sx", "/v/souter/sy",
	}
	sort.Strings(want)
	if got := guardedPaths(out); !slices.Equal(got, want) {
		t.Errorf("paths = %v\nwant    %v", got, want)
	}
}
