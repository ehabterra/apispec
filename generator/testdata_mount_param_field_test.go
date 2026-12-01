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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// TestTestdata_MountParamField pins the prefix of a sub-router whose FIELD a
// helper mounts (issue #631):
//
//	func MountField(r chi.Router, e *Router) { r.Mount("/fv", e.ChiRouter) }
//
// Before the fix only the bare parameter (`r.Mount("/api", server)`, #275) was
// linked back to the caller's argument, so these routes were documented at the
// root. The whole path set is asserted: a route without its prefix, or under
// another mount's prefix, fails here where a route count would not notice.
func TestTestdata_MountParamField(t *testing.T) {
	out := loadTestdata(t, "mount_param_field", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := map[string]bool{
		"/api/p/p": true, // forwarding mount (#611), path and sub-router from params
		"/extra/x": true, // same method, fixed path, field of a parameter
		"/fv/xv":   true, // plain func, inline call argument
		"/fv/xv2":  true, // plain func, variable argument
		"/a1/y1":   true, // path and field from params, first caller
		"/a2/y2":   true, // second caller, a different sub-router
		"/q1/z1":   true, // variables from one parallel assignment ...
		"/q2/z2":   true, // ... each linked to its own producer
		"/hop/h":   true, // forwarded through a second helper
		// One parameter carrying two routers: each field mount takes only the
		// routes registered on that field (/public/adm, /admin/pub must not
		// appear), inline, through a variable, and through a method the
		// producer calls on the whole value.
		"/public/pub":  true,
		"/admin/adm":   true,
		"/public/pv":   true,
		"/admin/av":    true,
		"/public/spub": true,
		"/admin/sadm":  true,
		// Negative: the field holds a router registered through an
		// intermediate local, which does not narrow to the field. Nothing is
		// linked, so the route keeps its own path instead of a guessed prefix.
		"/ipub":   true,
		"/orphan": true, // never mounted: stays at the root
		// Negative: the helper mounts a field of its OWN local, which no caller
		// passed in, so no caller's argument may be linked to it — /l must not
		// show up under /fv, /a1, ... It belongs at /loc/l, but a field of a
		// local is not linked to the local's producer at all (the same gap
		// shows with the local in main, no helper involved), so it is pinned at
		// its current root path: this flips when that gap is fixed.
		"/l": true,
	}
	for path := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if item.Get == nil {
			t.Errorf("%s: no GET operation", path)
			continue
		}
		resp, ok := item.Get.Responses["200"]
		if !ok {
			t.Errorf("%s: no 200 response", path)
			continue
		}
		media, ok := resp.Content["application/json"]
		if !ok || media.Schema == nil || !strings.HasSuffix(media.Schema.Ref, "_Item") {
			t.Errorf("%s: 200 body is not a $ref to Item: %+v", path, media.Schema)
		}
	}

	// Negative: the un-prefixed copies (/x, /xv, ...) must be dropped, and no
	// sub-router may appear under another caller's or another field's prefix
	// (/a1/y2, /a2/y1, /q1/z2, /fv/l, /public/adm, /admin/pub, /public/ipub ...).
	for path := range out.Paths {
		if !want[path] {
			t.Errorf("unexpected path %q — a mounted route without its own prefix, or under another's?", path)
		}
	}
}

// TestTestdata_MountParamFieldFiber is the fiber form: a helper mounts the
// *fiber.App field of a service struct it was handed (golden rule 5 — the link
// is the mount pattern's router argument, whatever the framework).
func TestTestdata_MountParamFieldFiber(t *testing.T) {
	out := loadTestdata(t, "mount_param_field_fiber", spec.DefaultFiberConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := map[string]bool{
		"/fv/a": true, // inline call argument
		"/fv/b": true, // variable argument
		"/s1/c": true, // path and field from params, first caller
		"/s2/d": true, // second caller, a different service
	}
	for path := range want {
		if item, ok := out.Paths[path]; !ok || item.Get == nil {
			t.Errorf("GET %q missing; have %v", path, mapPathKeys(out.Paths))
		}
	}
	for path := range out.Paths {
		if !want[path] {
			t.Errorf("unexpected path %q — a mounted route without its own prefix, or under another's?", path)
		}
	}
}
