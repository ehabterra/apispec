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

import "testing"

func TestComponentNames(t *testing.T) {
	cases := []struct{ in, want string }{
		// Names that were valid stay as they were.
		{"github.com/acme/app-->Page[User]", "github_com_acme_app_Page_User"},
		{"app-->Pair[User, []Order]", "app_Pair_User-_Order"},
		{"app-->Env[map[string]int]", "app_Env_map_stringint"},
		// What OpenAPI refuses is spelled out.
		{"app-->Env[*User]", "app_Env_ptr--User"},
		{"app-->Env[[]**User]", "app_Env__ptr--ptr--User"},
		{"app-->Env[interface {}]", "app_Env_interface--07b--07d-"},
		{"app-->Env[<-chan int]", "app_Env_-03c--chan-int"},
		// A type called ptr is not read as a pointer.
		{"app-->Triple[Env[*User], ptr, X]", "app_Triple_Env_ptr--User-ptr-X"},
		{"app-->Triple[Env[ptr], User, *X]", "app_Triple_Env_ptr-User-ptr--X"},
	}
	for _, tc := range cases {
		if got := schemaComponentNameReplacer.Replace(tc.in); got != tc.want {
			t.Errorf("Replace(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
