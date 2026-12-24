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
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// A map or an array of middleware changed in place after it is written, and a
// parameter reassigned, each both ways: a guard replaced by a logger (GL, the
// route is open) and a logger replaced by a guard (LG, the route is guarded)
// (#996). What is held in a map or an array that something may have changed is
// never read as first written: a guard would be documented that is not there,
// or missed where it is. So the value is reported, and the route stays open,
// except where nothing but a plain replacement of the whole variable follows.
func TestTestdata_AuthStoredMiddleware(t *testing.T) {
	// quiet are the cases that are open and not reported: a variable assigned
	// again as a whole with a logger holds a logger, whatever it held.
	quiet := []string{"map-reassign-GL", "arr-reassign-GL"}
	var tags []string
	for _, id := range []string{"map-index", "map-redo", "map-alias", "map-copy", "map-helper", "map-reassign",
		"arr-index", "arr-reassign", "arr-alias", "arr-copy", "arr-helper", "arr-part", "arr-filled", "arr-filled-range",
		"nmap-index", "nmap-method", "narr-index", "narr-method", "alias-index", "alias-method"} {
		tags = append(tags, id+"-GL", id+"-LG")
	}
	tags = append(tags, "param-GL", "param-LG")

	for _, tc := range []struct {
		name string
		cfg  func() *spec.APISpecConfig
		path func(tag string) string
	}{
		{"auth_stored_mw_gin", spec.DefaultGinConfig, func(tag string) string { return "/" + tag + "/x" }},
		{"auth_stored_mw_chi", spec.DefaultChiConfig, func(tag string) string { return "/" + tag }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := copiedFixture{name: tc.name, cfg: tc.cfg}.run(t)
			reported := slices.Concat(run.reported, run.unread, run.covered)
			for _, tag := range tags {
				got := run.security(t, tc.path(tag))
				at := slices.ContainsFunc(reported, func(r string) bool { return strings.HasSuffix(r, "@@"+tag) })
				if got != "" {
					t.Errorf("%s: documents %q, want open (a changed value is never applied as a guard)", tag, got)
				}
				if want := !slices.Contains(quiet, tag); at != want {
					t.Errorf("%s: reported %v, want %v", tag, at, want)
				}
				if sib := run.security(t, "/"+tag+"-sib"); sib != "" {
					t.Errorf("%s: its open sibling documents %q", tag, sib)
				}
			}
			for _, r := range reported {
				if tag := r[strings.LastIndex(r, "@@")+2:]; !slices.Contains(tags, tag) {
					t.Errorf("%s is reported but is not a case of the fixture", r)
				}
			}
		})
	}
}
