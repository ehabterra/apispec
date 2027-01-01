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
		// a name written again
		"/v/re1/x", "/v/re2/y", "/v/se1/x", "/v/se2/y",
		// a variable the returned value is built from
		"/v/vc/W/vcx", "/v/vg/S/vgx", "/v/vp/P/vpx", "/v/viab", "/v/vl/vl-x", "/v/vl-b", "/v/as/as-x", "/v/as-b",
		// a flow into an error does not hold the group back
		"/v/ea/ea-d", "/v/ea/ea-x", "/v/eb/eb-d", "/v/eb/eb-x",
		// neither does a nil the return shares with a call, or a literal's return
		"/v/nr/x", "/v/lr/x",
		// returning the router does not return its group
		"/na/x", "/nb/x", "/nc/x",
		// Both immediate literals and the stored reg run with r rooted at /v.
		"/v/cvar/cvar-x", "/v/cshort/cshort-x", "/v/cvar2/cvar2-x",
		// the first of two results
		"/v/tv/vx", "/v/tv/sx",
		// a name that another variable shares
		"/v/inner/x", "/v/outer/y", "/v/prm/x", "/v/ret/x", "/v/rets/x", "/v/y", "/v/b", "/v/rsb",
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
		"/v/re1/x", "/v/re2/y", "/v/se1/x", "/v/se2/y",
		// a variable the returned value is built from
		"/v/vc/W/vcx", "/v/vg/S/vgx", "/v/vp/P/vpx", "/v/viab", "/v/vl/vl-x", "/v/vl-b", "/v/as/as-x", "/v/as-b",
		// a flow into an error does not hold the group back
		"/v/ea/ea-d", "/v/ea/ea-x", "/v/eb/eb-d", "/v/eb/eb-x",
		// neither does a nil the return shares with a call, or a literal's return
		"/v/nr/x", "/v/lr/x",
		// returning the router does not return its group
		"/na/x", "/nb/x", "/nc/x",
		// Both immediate literals create subrouters of /v.
		"/v/cvar/cvar-x", "/v/cshort/cshort-x",
		// the first of two results
		"/v/tv/vx", "/v/tv/sx",
		// a group only the router model finds the prefix of
		"/v/sb/x",
		// a name that another variable shares
		"/v/inner/x", "/v/outer/y", "/v/prm/x", "/v/ret/x", "/v/rets/sx2", "/v/y", "/v/b", "/v/rsb",
		"/v/sinner/sx", "/v/souter/sy",
	}
	sort.Strings(want)
	if got := guardedPaths(out); !slices.Equal(got, want) {
		t.Errorf("paths = %v\nwant    %v", got, want)
	}
}
