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
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestTestdata_WebSocketUpgrade covers issue #371: a handler that upgrades its
// connection answers 101 Switching Protocols, not the no-response placeholder
// with an invented JSON object, and the operation says it is a WebSocket. The
// fixture mixes gorilla/mux (primary) and gin, with gorilla/websocket and
// coder/websocket, so the shared seed is exercised from both configs.
func TestTestdata_WebSocketUpgrade(t *testing.T) {
	out := loadTestdataWithFixtureConfig(t, "websocket_upgrade", nil)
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

	upgrades := map[string][]string{
		"/mux/ws": {"101"},
		// The 400 written before the upgrade is a real response and stays.
		"/mux/ws/guarded": {"101", "400"},
		// The upgrade one call deeper, in a helper the handler calls.
		"/mux/ws/helper": {"101"},
		// coder/websocket's Accept is a package function.
		"/coder/ws": {"101"},
		// A gin closure upgrading through a package-level Upgrader.
		"/api/v1/ws": {"101"},
	}
	for path, want := range upgrades {
		if got := statuses(path); !slices.Equal(got, want) {
			t.Errorf("GET %s statuses = %v, want %v", path, got, want)
		}
		op := opFor(out.Paths[path], "GET")
		if v, ok := op.Extensions["x-websocket"]; !ok || v != true {
			t.Errorf("GET %s: x-websocket = %v (present %v), want true", path, v, ok)
		}
		if r := op.Responses["101"]; len(r.Content) != 0 {
			t.Errorf("GET %s: 101 carries content %v, want none", path, r.Content)
		}
	}

	// Negatives: an Upgrader held but never used, an unrelated method named
	// Upgrade, and a handler beside an upgrading function it never calls. Each
	// documents its JSON body and nothing about a WebSocket. The REST route of
	// the gin side likewise.
	for _, path := range []string{"/mux/mentions", "/mux/house", "/mux/plain", "/api/v1/items"} {
		if got := statuses(path); !slices.Equal(got, []string{"200"}) {
			t.Errorf("GET %s statuses = %v, want [200]", path, got)
		}
		op := opFor(out.Paths[path], "GET")
		if _, ok := op.Extensions["x-websocket"]; ok {
			t.Errorf("GET %s is marked x-websocket; it never upgrades", path)
		}
		if _, ok := op.Responses["200"].Content["application/json"]; !ok {
			t.Errorf("GET %s: 200 lost its application/json body: %v", path, op.Responses["200"].Content)
		}
	}

	// A verb-less upgrading handler is GET: the handshake is always GET (RFC
	// 6455), and the upgrade outranks the POST default and a name-inferred
	// verb. Explicit verbs, and verb-less handlers that never upgrade, are
	// untouched.
	for _, path := range []string{"/mux/ws/noverb", "/std/ws", "/api/v1/any/ws"} {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("%s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		if opFor(item, "POST") != nil {
			t.Errorf("%s documents a POST; a WebSocket handshake is GET", path)
		}
		op := opFor(item, "GET")
		if op == nil {
			t.Errorf("%s: GET missing", path)
			continue
		}
		if v := op.Extensions["x-websocket"]; v != true {
			t.Errorf("GET %s: x-websocket = %v, want true", path, v)
		}
		if _, ok := op.Responses["101"]; !ok {
			t.Errorf("GET %s: 101 missing", path)
		}
	}
	for _, path := range []string{"/mux/ws/both", "/mux/ws/both/rev"} {
		item := out.Paths[path]
		if opFor(item, "GET") == nil || opFor(item, "POST") == nil {
			t.Errorf("%s: want both GET (guessed upgrade) and POST (explicit), got GET=%v POST=%v", path, opFor(item, "GET") != nil, opFor(item, "POST") != nil)
		}
	}
	for path, want := range map[string]string{"/mux/ws/post": "POST", "/mux/plain/noverb": "POST", "/api/v1/any/item": "POST"} {
		item, ok := out.Paths[path]
		if !ok {
			t.Errorf("%s missing; have %v", path, mapPathKeys(out.Paths))
			continue
		}
		op := opFor(item, want)
		if op == nil {
			t.Errorf("%s: %s missing", path, want)
			continue
		}
		if opFor(item, "GET") != nil {
			t.Errorf("%s gained a GET", path)
		}
		if want == "POST" && path != "/mux/ws/post" {
			if _, ok := op.Extensions["x-websocket"]; ok {
				t.Errorf("%s %s marked x-websocket; it never upgrades", want, path)
			}
		}
	}

	// A handler that dispatches on r.Method upgrades in one arm only: the
	// upgrade is that verb's, like its request and responses, and another
	// verb's operation keeps its own responses and no x-websocket. The
	// default arm is not POST's, since the arm above it takes POST. An
	// upgrade ahead of the switch is every verb's, even when the GET arm
	// makes another of its own.
	dispatch := []struct {
		path       string
		wantGetWS  bool
		wantGetOps bool
		wantPostWS bool
	}{
		{"/mux/ws/dispatch", true, true, false},
		{"/mux/ws/dispatch/helper", true, true, false},
		{"/mux/ws/dispatch/default", false, false, false},
		{"/mux/ws/dispatch/early", true, true, true},
		{"/mux/ws/explicit", true, true, false},
		{"/mux/ws/explicit/else", true, true, false},
	}
	for _, d := range dispatch {
		item, ok := out.Paths[d.path]
		if !ok {
			t.Errorf("%s missing; have %v", d.path, mapPathKeys(out.Paths))
			continue
		}
		post := opFor(item, "POST")
		if post == nil {
			t.Errorf("%s: POST missing", d.path)
		} else {
			if v := post.Extensions["x-websocket"]; (v == true) != d.wantPostWS {
				t.Errorf("POST %s: x-websocket = %v, want %v", d.path, v, d.wantPostWS)
			}
			if _, ok := post.Responses["101"]; ok != d.wantPostWS {
				t.Errorf("POST %s: 101 present = %v, want %v", d.path, ok, d.wantPostWS)
			}
			if _, ok := post.Responses["201"]; !ok {
				t.Errorf("POST %s lost its 201: %v", d.path, slices.Sorted(maps.Keys(post.Responses)))
			}
		}
		get := opFor(item, "GET")
		if (get != nil) != d.wantGetOps {
			t.Errorf("%s: GET present = %v, want %v", d.path, get != nil, d.wantGetOps)
			continue
		}
		if get == nil {
			continue
		}
		if v := get.Extensions["x-websocket"]; (v == true) != d.wantGetWS {
			t.Errorf("GET %s: x-websocket = %v, want %v", d.path, v, d.wantGetWS)
		}
		if _, ok := get.Responses["101"]; ok != d.wantGetWS {
			t.Errorf("GET %s: 101 present = %v, want %v", d.path, ok, d.wantGetWS)
		}
	}

	// The extension is an operation key in both encodings, never a nested
	// "Extensions" object (the JSON encoder has no `,inline`).
	jsonDoc, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(jsonDoc), `"Extensions"`) {
		t.Error(`JSON output carries an "Extensions" key`)
	}
	var doc struct {
		Paths map[string]map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(jsonDoc, &doc); err != nil {
		t.Fatal(err)
	}
	if v := doc.Paths["/mux/ws"]["get"]["x-websocket"]; v != true {
		t.Errorf("JSON GET /mux/ws x-websocket = %v, want true", v)
	}
	yamlDoc, err := yaml.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var ydoc struct {
		Paths map[string]map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(yamlDoc, &ydoc); err != nil {
		t.Fatal(err)
	}
	if v := ydoc.Paths["/mux/ws"]["get"]["x-websocket"]; v != true {
		t.Errorf("YAML GET /mux/ws x-websocket = %v, want true", v)
	}
}
