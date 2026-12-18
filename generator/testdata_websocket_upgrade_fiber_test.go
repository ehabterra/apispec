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

	// websocket.New over a named function, over a closure, and under a group.
	for _, path := range []string{"/ws", "/ws/closure", "/api/ws/{room}"} {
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

	// Change-detector: the handler built into a variable first. websocket.New
	// has no body in the analysed code, so the variable has nothing to expand
	// into and the route's tree never holds the call; the route keeps the
	// no-response placeholder. When a body-less producer call is linked to the
	// variable it binds, this flips to 101 + x-websocket.
	if got := statuses("/ws/var"); !slices.Equal(got, []string{"default"}) {
		t.Errorf("GET /ws/var statuses = %v, want [default] (fixed? update this detector)", got)
	}
	if _, ok := opFor(out.Paths["/ws/var"], "GET").Extensions["x-websocket"]; ok {
		t.Error("GET /ws/var is now marked x-websocket (fixed? update this detector)")
	}
}
