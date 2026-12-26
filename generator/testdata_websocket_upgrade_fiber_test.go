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
	"testing"
)

// TestTestdata_WebSocketUpgradeFiber covers the fiber shape of issue #371.
// gofiber's websocket.New builds the route's handler in the registration's
// argument list, so the upgrading call is an argument of the route rather than
// a call in a handler body; the seed entry for it is only alive if the route
// walk visits that argument and the barren-subtree prune keeps it.
func TestTestdata_WebSocketUpgradeFiber(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "websocket_upgrade_fiber", nil)
	noDanglingRefs(t, out)
	noUnresolvedPlaceholders(t, out)

	statuses := func(path string) []string {
		t.Helper()
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
		var got []string
		for status := range op.Responses {
			got = append(got, status)
		}
		slices.Sort(got)
		return got
	}

	// websocket.New over a named function, over a closure, and under a group;
	// then built into a variable first — local, package-level (assigned in
	// init), under the group and inside a helper. websocket.New has no body
	// in the analysed code, so a variable's route carries the call itself
	// (issue #895).
	paths := []string{"/ws", "/ws/closure", "/api/ws/{room}", "/ws/var", "/api/ws/var/{room}", "/ws/pkg", "/ws/chat"}
	for _, path := range paths {
		if got := statuses(path); !slices.Equal(got, []string{"101"}) {
			t.Errorf("GET %s statuses = %v, want [101]", path, got)
		}
		op := opFor(out.Paths[path], "GET")
		if v, ok := op.Extensions["x-websocket"]; !ok || v != true {
			t.Errorf("GET %s: x-websocket = %v (present %v), want true", path, v, ok)
		}
		if r := op.Responses["101"]; len(r.Content) != 0 {
			t.Errorf("GET %s: 101 carries content %v, want none", path, r.Content)
		}
	}

	// Negatives: a plain route, and one guarded by IsWebSocketUpgrade, which
	// only asks whether the request wants an upgrade. Both keep their JSON
	// body and say nothing about a WebSocket.
	plain := map[string][]string{
		"/items":   {"200"},
		"/guarded": {"200", "426"},
	}
	for path, want := range plain {
		if got := statuses(path); !slices.Equal(got, want) {
			t.Errorf("GET %s statuses = %v, want %v", path, got, want)
		}
		op := opFor(out.Paths[path], "GET")
		if _, ok := op.Extensions["x-websocket"]; ok {
			t.Errorf("GET %s is marked x-websocket; it never upgrades", path)
		}
		if _, ok := op.Responses["200"].Content["application/json"]; !ok {
			t.Errorf("GET %s: 200 lost its application/json body: %v", path, op.Responses["200"].Content)
		}
	}

	// Negatives: the registered variable no longer holds the websocket.New
	// result (reassigned, or a factory that drops its argument), so the route
	// must not carry the upgrade.
	for _, path := range []string{"/reassigned", "/factory"} {
		op := opFor(out.Paths[path], "GET")
		if op == nil {
			t.Fatalf("GET %s missing; have %v", path, mapPathKeys(out.Paths))
		}
		if _, ok := op.Extensions["x-websocket"]; ok {
			t.Errorf("GET %s is marked x-websocket; the registered handler never upgrades", path)
		}
		if _, ok := op.Responses["101"]; ok {
			t.Errorf("GET %s documents 101; the registered handler never upgrades", path)
		}
	}
}
