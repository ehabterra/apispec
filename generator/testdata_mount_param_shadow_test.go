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

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_MountParamShadow pins which router a helper mounts when it
// declares a local named like its router parameter (issue #877). A local that
// holds another router was taken for the parameter, by the derived mount
// pattern of a method and by the link from a mount to its caller's argument, so
// the caller's routes were documented under a prefix they are not served at. A
// local made from the parameter still stands for it.
func TestTestdata_MountParamShadow(t *testing.T) {
	out := loadTestdata(t, "mount_param_shadow_chi", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := map[string]bool{
		"/method/local": true, // the local, mounted by a method
		"/func/local":   true, // the local, mounted by a function
		"/nested/local": true, // the local, handed to a helper that mounts it
		// The routers those callers passed: nothing mounts them, so they stay
		// at the root.
		"/m": true,
		"/f": true,
		"/n": true,
		// A local made from the parameter is the caller's router.
		"/copy/c":   true, // sub := sub
		"/assert/a": true, // sub, ok := sub.(chi.Router)
		"/again/g":  true, // c := sub; sub := c
		"/chain/d":  true, // c := sub; d := c; sub := d
		"/made/w":   true, // c := sub.With(); sub := c
		"/var/v":    true, // var c = sub; sub := c
		"/with/t":   true, // c := sub; sub := c.With()
		"/type/x":   true, // c := sub; sub, ok := c.(*chi.Mux)
		// What the local holds is not known, so the prefix stays.
		"/literal/i": true, // what a function literal returned
		"/pointer/o": true, // q := &sub; *q = c
		"/stored/s":  true, // read back from a package variable
		// The caller stored its router, and a call hands it back.
		"/kept/k":     true, // a method returns it
		"/deferred/j": true, // a deferred function sets it as the result
		// The caller's router is mounted inside the local.
		"/inside/u": true, // c := chi.NewRouter(); c.Mount("/", sub); sub := c
		"/within/q": true, // c := sub; sub := chi.NewRouter(); mount(sub, "/", c)
		// Another router is mounted here, which is not certain enough to say: a
		// struct can be changed, and the var write is not read (#1207).
		"/field/fields": true,
		"/cycle/y":      true,
		// One that may be the caller's router keeps its prefix too.
		"/either/e":     true,
		"/either/local": true,
		"/default/z":    true,
		"/spare":        true, // the default is not followed to its mount
	}
	for path := range want {
		if _, ok := out.Paths[path]; !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
		}
	}
	for path := range out.Paths {
		if !want[path] {
			t.Errorf("unexpected path %q: a router is documented where nothing mounts it", path)
		}
	}
}
