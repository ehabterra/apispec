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
		// A plain copy of the returned value, registered through on either
		// side of the return (`out := rs`): each field still takes only its
		// own routes.
		"/public/cppub": true,
		"/admin/cpadm":  true,
		"/public/cbpub": true,
		"/admin/cbadm":  true,
		// A copy of a struct VALUE whose field is replaced on one side after
		// the copy: the returned Admin takes only the routes registered
		// through the returned copy. /dvnew and /dvsrc sit on the other
		// Admin router, which nothing mounts, so they stay at the root
		// (/vadmin/dvnew and /vadmin/dvsrc must not appear).
		"/vadmin/dvold": true,
		"/vadmin/dvown": true,
		"/dvnew":        true,
		"/dvsrc":        true,
		// Negative: the field holds a router registered through an
		// intermediate local, which does not narrow to the field. Nothing is
		// linked, so the route keeps its own path instead of a guessed prefix.
		"/ipub":   true,
		"/orphan": true, // never mounted: stays at the root
		// Two fields at the same prefix, registered through one shared call:
		// each field mount walks that call for itself.
		"/api/apub": true,
		"/api/aadm": true,
		// A field of the caller's parameter handed to the mounting helper:
		// the chain (Rs.Public / Rs.Admin) is carried through the hop.
		"/cpub/cp": true,
		"/cadm/ca": true,
		// Project wrappers called on the whole value: one registering on both
		// fields is served under each mount; one registering on a single field
		// belongs to that field's mount only (/public/wadm must not appear).
		"/public/wb":  true,
		"/admin/wb":   true,
		"/admin/wadm": true,
		// A router bound from a multi-value call takes its own result, so
		// each mount narrows to the local returned in that slot (issue #717).
		"/ver1/v1p":   true,
		"/ver2/v2p":   true,
		"/late/latep": true,
		// The helper mounts a field of its OWN local, which no caller passed
		// in: the local's producer is linked (issue #716), and no caller's
		// argument is — /l must not show up under /fv, /a1, ..., nor at the
		// root.
		"/loc/l": true,
		// Fields of main's own locals (issue #716): the issue's shape, ...
		"/mainloc/ml": true,
		// ... one constructor called for two locals, each mount taking its
		// own call and only the registrations main makes on that local
		// (/ta/twb, /tb/twa must not appear). /twadm is registered on the
		// Admin field, which nothing mounts.
		"/ta/tw":  true,
		"/tb/tw":  true,
		"/ta/twa": true,
		"/tb/twb": true,
		"/twadm":  true,
		// ... wrappers on the whole value, the single-field one on Admin only
		// (/lpublic/wadm must not appear), ...
		"/lpublic/wb":  true,
		"/ladmin/wb":   true,
		"/ladmin/wadm": true,
		// ... the second result of a multi-value call (/lv2/v1p must not
		// appear), a plain copy of the local, and a helper main hands the
		// field to.
		"/lv2/v2p":     true,
		"/alias/ml":    true,
		"/helper/ml":   true,
		"/helper/hreg": true,
		// Negative: a local assigned twice has no single producer, so its
		// mount links nothing and both candidates keep their own paths.
		"/first":  true,
		"/second": true,
		// One constructor, two locals mounted at one prefix: the second
		// invocation's route is walked too.
		"/same/sa": true,
		"/same/sb": true,
		// Negative: main replaces the mounted field, so Build's route is not
		// linked to the mount (/replaced/repold must not appear).
		"/repold": true,
		"/repnew": true,
	}
	// The single-field wrapper registers a POST; every other route is a GET.
	posts := map[string]bool{"/admin/wadm": true, "/ladmin/wadm": true}
	for path := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		op, verb := item.Get, "GET"
		if posts[path] {
			op, verb = item.Post, "POST"
		}
		if op == nil {
			t.Errorf("%s: no %s operation", path, verb)
			continue
		}
		resp, ok := op.Responses["200"]
		if !ok {
			t.Errorf("%s: no 200 response", path)
			continue
		}
		media, ok := resp.Content["application/json"]
		if !ok || media.Schema == nil {
			t.Errorf("%s: 200 response has no JSON body", path)
			continue
		}
		// noDanglingRefs walks the component schemas only, so the operation's
		// own reference is checked against the components here.
		const prefix = "#/components/schemas/"
		name, local := strings.CutPrefix(media.Schema.Ref, prefix)
		if !local || !strings.HasSuffix(name, "_Item") {
			t.Errorf("%s: 200 body is not a $ref to Item: %+v", path, media.Schema)
			continue
		}
		if out.Components == nil || out.Components.Schemas[name] == nil {
			t.Errorf("%s: 200 body references %q, which is not a component", path, name)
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
		"/le/e": true, // a field of main's own local (issue #716)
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
