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

package routermodel

import "testing"

func TestCoversPath(t *testing.T) {
	for _, tc := range []struct {
		prefix, path string
		want         int
	}{
		{"/", "/a", 1},
		{"*", "/a", 1},
		{"/a/*", "/a/b/c", 1},
		{"/a", "/a/b", 1},
		{"/a", "/ab", -1},
		{"/a/b", "/a", -1},
		{"/:id", "/a", 1},
		{"/a/:id", "/b/1", -1},
		{"/a", "/" + hole("Getenv") + "/b", 0},
		{"/" + hole("Getenv"), "/a", 0},
		{"/" + hole("Getenv") + "/x", "/" + hole("Getenv") + "/x/y", 1},
	} {
		if got := coversPath(tc.prefix, tc.path); got != tc.want {
			t.Errorf("coversPath(%q, %q) = %d, want %d", tc.prefix, tc.path, got, tc.want)
		}
	}
}

func TestSprintf(t *testing.T) {
	for _, tc := range []struct {
		parts []string
		want  string
	}{
		{[]string{"/a"}, "/a"},
		{[]string{"/%s/%d", "a", "1"}, "/a/1"},
		{[]string{"/100%%/%v", "x"}, "/100%/x"},
		{[]string{"/a%", "x"}, "/a%"},
		{[]string{"/%s/%s", "a"}, hole("Sprintf")},
		{[]string{"/%05d", "3"}, hole("Sprintf")},
	} {
		if got := sprintf(tc.parts); got != tc.want {
			t.Errorf("sprintf(%q) = %q, want %q", tc.parts, got, tc.want)
		}
	}
}
