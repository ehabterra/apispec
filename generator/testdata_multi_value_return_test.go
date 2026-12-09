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

// TestTestdata_MultiValueReturn locks in issue #717: a router taken from a
// call returning several values keeps its mount prefix, whichever result it
// is, and owns only that result's routes.
//
//	d, _ := Direct()     // Direct() (*chi.Mux, error)
//	r.Mount("/direct", d)
//
// documented /d. The name's assignment was typed as the whole result tuple, so
// no lookup by the router's own type found its producer.
func TestTestdata_MultiValueReturn(t *testing.T) {
	out := loadTestdata(t, "multi_value_return", spec.DefaultChiConfig())
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	want := []string{
		"/direct/d", "/direct/dx", // slot 0, from the producer and the caller
		"/second/s",       // slot 1
		"/kept/k",         // the error kept and checked
		"/declared/v",     // `var v, verr = Declared()`
		"/varsingle/sv",   // `var sv = SingleVar()`
		"/single/one",     // single result (control)
		"/a/ta", "/a/tax", // the mounted one of two routers
		"/tb", "/tbx", // the unmounted one stays at the root
		"/pb/pb",           // the second of two, mounted one function deeper
		"/pa",              // its sibling stays at the root
		"/built/ba", "/bb", // a slot holding a call owns that call's routes only
		"/mixed/mc", "/mx", // ... next to a local in the other slot
		// A naked return names no slot: its routes stay unprefixed (a
		// change detector for the missing prefix; never the sibling's), and
		// only the caller's own registration on the variable is linked.
		"/na", "/nb", "/naked/nax",
		// A producer whose body makes no call leaves only the caller's own
		// registration on the variable to link.
		"/unwrap/ux",
	}
	for _, path := range want {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("path %q missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if opFor(item, "GET") == nil {
			t.Errorf("GET %s: operation missing", path)
		}
	}

	// Without the prefix, or under the sibling result's prefix (golden rule 7).
	for _, p := range []string{
		"/d", "/dx", "/s", "/k", "/v", "/sv", "/one",
		"/ta", "/tax", "/a/tb", "/a/tbx",
		"/pb", "/pb/pa",
		"/ba", "/built/bb", "/mc", "/mixed/mx", "/naked/nb", "/nax", "/ux",
	} {
		if _, ok := out.Paths[p]; ok {
			t.Errorf("path %q present: a route is under the wrong prefix", p)
		}
	}
	if len(out.Paths) != len(want) {
		t.Errorf("got %d paths, want %d: %v", len(out.Paths), len(want), mapPathKeys(out.Paths))
	}
}
