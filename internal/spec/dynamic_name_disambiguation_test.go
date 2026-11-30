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
	"reflect"
	"testing"
)

func TestDisambiguateDynamicNames(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		dyn      []string
		taken    []string
		wantPath string
		wantDyn  []string
	}{
		{"no clash is untouched", "/{path}", []string{"path"}, []string{"id"}, "/{path}", []string{"path"}},
		{"clash gets the first free suffix", "/{path}", []string{"path"}, []string{"path"}, "/{path2}", []string{"path2"}},
		{"suffix already taken moves on", "/{path}", []string{"path"}, []string{"path", "path2"}, "/{path3}", []string{"path3"}},
		{"suffix already in the prefix is skipped", "/{path}/{path2}", []string{"path", "path2"}, []string{"path"}, "/{path3}/{path2}", []string{"path3", "path2"}},
		{"only the clashing name moves", "/{a}/{path}", []string{"a", "path"}, []string{"path"}, "/{a}/{path2}", []string{"a", "path2"}},
		{"name absent from the template is left alone", "/x", []string{"path"}, []string{"path"}, "/x", []string{"path"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			taken := map[string]struct{}{}
			for _, n := range tc.taken {
				taken[n] = struct{}{}
			}
			orig := append([]string(nil), tc.dyn...)
			gotPath, gotDyn := disambiguateDynamicNames(tc.path, tc.dyn, taken)
			if gotPath != tc.wantPath || !reflect.DeepEqual(gotDyn, tc.wantDyn) {
				t.Errorf("got (%q, %v), want (%q, %v)", gotPath, gotDyn, tc.wantPath, tc.wantDyn)
			}
			if !reflect.DeepEqual(tc.dyn, orig) {
				t.Errorf("input slice mutated: %v -> %v", orig, tc.dyn)
			}
		})
	}
}

func TestTemplateParamNames(t *testing.T) {
	got := templateParamNames("/a/:id/{name:[a-z]+}/*rest/{x}", []string{"extra"})
	for _, n := range []string{"id", "name", "rest", "x", "extra"} {
		if _, ok := got[n]; !ok {
			t.Errorf("missing %q in %v", n, got)
		}
	}
	if _, ok := templateParamNames("/files/*", nil)["wildcard"]; !ok {
		t.Error("a bare * is the wildcard param")
	}
}

func TestRealParamNames(t *testing.T) {
	got := realParamNames("/{path}/e/:path2/{id}", []string{"path"})
	if _, ok := got["path"]; ok {
		t.Error("a synthesized name is not a real one")
	}
	for _, n := range []string{"path2", "id"} {
		if _, ok := got[n]; !ok {
			t.Errorf("missing real name %q in %v", n, got)
		}
	}
}

func TestRenameClashing(t *testing.T) {
	taken := map[string]struct{}{"path": {}}
	got := renameClashing([]string{"path"}, taken, "/a", "/{path}")
	if !reflect.DeepEqual(got, map[string]string{"path": "path2"}) {
		t.Errorf("renames = %v", got)
	}
	if renameClashing([]string{"id"}, map[string]struct{}{"path": {}}, "/{id}") != nil {
		t.Error("no clash must yield no renames")
	}
}

func TestDisambiguateLateResolvedPath(t *testing.T) {
	t.Run("prefix rename avoids a name the route declares", func(t *testing.T) {
		r := &RouteInfo{MountPath: "/{path}", Path: "/{path}/{path2}", DynamicParams: []string{"path", "path2"}}
		disambiguateLateResolvedPath(r, []string{"path"})
		if r.MountPath != "/{path3}" || r.Path != "/{path}/{path2}" {
			t.Errorf("got mount %q path %q", r.MountPath, r.Path)
		}
		if !reflect.DeepEqual(r.DynamicParams, []string{"path3", "path2"}) {
			t.Errorf("dyn = %v", r.DynamicParams)
		}
	})
	t.Run("route synthesized name yields to a real mount name", func(t *testing.T) {
		r := &RouteInfo{MountPath: "/{id}/x", Path: "/{id}", DynamicParams: []string{"p", "id"}}
		disambiguateLateResolvedPath(r, []string{"p"})
		if r.MountPath != "/{id}/x" || r.Path != "/{id2}" {
			t.Errorf("got mount %q path %q", r.MountPath, r.Path)
		}
		if !reflect.DeepEqual(r.DynamicParams, []string{"p", "id2"}) {
			t.Errorf("dyn = %v", r.DynamicParams)
		}
	})
	t.Run("real mount name with no prior synthesized names", func(t *testing.T) {
		r := &RouteInfo{MountPath: "/{path}", Path: "/{path}", DynamicParams: []string{"path"}}
		disambiguateLateResolvedPath(r, nil)
		if r.MountPath != "/{path}" || r.Path != "/{path2}" {
			t.Errorf("got mount %q path %q", r.MountPath, r.Path)
		}
		if !reflect.DeepEqual(r.DynamicParams, []string{"path2"}) {
			t.Errorf("dyn = %v", r.DynamicParams)
		}
	})
}
