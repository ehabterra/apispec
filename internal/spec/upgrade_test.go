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

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
	"gopkg.in/yaml.v3"
)

// upgradeCall builds a callee fact the way metadata records one.
func upgradeCall(t *testing.T, name, pkg, recv string) (ContextProvider, *metadata.Call) {
	t.Helper()
	meta, call := recvFormsFixture(t, pkg, recv, "")
	call.Name = meta.StringPool.Get(name)
	return NewContextProvider(meta), call
}

// TestMatchUpgradeSeed pins which calls the shipped seed reads as an upgrade
// (issue #371), and which it must leave alone.
func TestMatchUpgradeSeed(t *testing.T) {
	seed := frameworkUpgradePatterns()
	cases := []struct {
		name, callee, pkg, recv string
		want                    bool
	}{
		{"gorilla Upgrader.Upgrade", "Upgrade", "github.com/gorilla/websocket", "Upgrader", true},
		{"gorilla pointer receiver", "Upgrade", "github.com/gorilla/websocket", "*Upgrader", true},
		{"coder Accept", "Accept", "github.com/coder/websocket", "", true},
		{"nhooyr Accept", "Accept", "nhooyr.io/websocket", "", true},
		{"fiber contrib New", "New", "github.com/gofiber/contrib/websocket", "", true},
		{"fiber websocket/v2 New", "New", "github.com/gofiber/websocket/v2", "", true},
		{"an unrelated Upgrade method", "Upgrade", "example.com/app", "*protocolSwitch", false},
		{"another gorilla method", "Subprotocols", "github.com/gorilla/websocket", "", false},
		{"a gorilla Conn method named like a write", "WriteMessage", "github.com/gorilla/websocket", "*Conn", false},
		{"net.Listener Accept", "Accept", "net", "Listener", false},
		{"fiber's own New", "New", "github.com/gofiber/fiber/v2", "", false},
		{"fiber IsWebSocketUpgrade only asks", "IsWebSocketUpgrade", "github.com/gofiber/contrib/websocket", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cp, call := upgradeCall(t, tc.callee, tc.pkg, tc.recv)
			if got := matchUpgrade(cp, call, seed) >= 0; got != tc.want {
				t.Errorf("matchUpgrade(%s.%s on %q) = %v, want %v", tc.pkg, tc.callee, tc.recv, got, tc.want)
			}
		})
	}
}

// TestMatchUpgradeRefusesUnscopedAndUnknown covers the entries a config file can
// get wrong: an entry with no scope would claim every same-named call in the
// module, and a kind the mapper cannot describe would be documented as
// something it is not, so both claim nothing.
func TestMatchUpgradeRefusesUnscopedAndUnknown(t *testing.T) {
	cp, call := upgradeCall(t, "Upgrade", "github.com/gorilla/websocket", "*Upgrader")
	for name, p := range map[string]UpgradePattern{
		"no scope":     {CallRegex: `^Upgrade$`},
		"no call":      {PkgRegex: `^github\.com/gorilla/websocket$`},
		"unknown kind": {CallRegex: `^Upgrade$`, PkgRegex: `^github\.com/gorilla/websocket$`, Kind: "h2c"},
		"bad regex":    {CallRegex: `^(Upgrade$`, PkgRegex: `^github\.com/gorilla/websocket$`},
	} {
		if idx := matchUpgrade(cp, call, []UpgradePattern{p}); idx != -1 {
			t.Errorf("%s: matched (index %d), want no match", name, idx)
		}
	}
	explicit := UpgradePattern{CallRegex: `^Upgrade$`, PkgRegex: `^github\.com/gorilla/websocket$`, Kind: ConnectionWebSocket}
	if idx := matchUpgrade(cp, call, []UpgradePattern{explicit}); idx != 0 {
		t.Errorf("an explicit websocket kind did not match (index %d)", idx)
	}
	if got := matchUpgrade(nil, call, []UpgradePattern{explicit}); got != -1 {
		t.Errorf("nil provider matched (index %d)", got)
	}
}

// TestUpgradeResponsesReplacePlaceholder: an upgrade route documents the 101
// the upgrade sends, keeps what the handler writes on its other paths, and
// never the no-response placeholder's invented JSON object.
func TestUpgradeResponsesReplacePlaceholder(t *testing.T) {
	only := upgradeResponses(nil)
	if !reflect.DeepEqual(only, map[string]Response{"101": {Description: "Switching Protocols"}}) {
		t.Errorf("upgradeResponses(nil) = %+v, want the 101 alone", only)
	}

	refused := upgradeResponses(map[string]*ResponseInfo{
		"400": {StatusCode: 400, ContentType: "text/plain; charset=utf-8", BodyType: "string", Schema: &Schema{Type: "string"}},
	})
	if _, ok := refused["400"]; !ok {
		t.Errorf("the handler's own 400 was dropped: %+v", refused)
	}
	if r, ok := refused["101"]; !ok || len(r.Content) != 0 {
		t.Errorf("101 = %+v (present %v), want a bodyless 101", r, ok)
	}
	if _, ok := refused["default"]; ok {
		t.Errorf("a placeholder default came back: %+v", refused)
	}
}

func TestConnectionExtensions(t *testing.T) {
	if got := connectionExtensions(ConnectionWebSocket); !reflect.DeepEqual(got, map[string]interface{}{"x-websocket": true}) {
		t.Errorf("websocket extensions = %v", got)
	}
	if got := connectionExtensions(""); got != nil {
		t.Errorf("an ordinary route carries extensions %v", got)
	}
}

// TestOperationExtensionsSerialiseAsSiblings: JSON has no `,inline`, so without
// Operation.MarshalJSON the extension would be written as an "Extensions"
// object the Operation Object forbids (the #589 failure, on operations).
func TestOperationExtensionsSerialiseAsSiblings(t *testing.T) {
	op := Operation{
		OperationID: "ws",
		Responses:   map[string]Response{"101": {Description: "Switching Protocols"}},
		Extensions:  map[string]interface{}{"x-websocket": true},
	}
	raw, err := json.Marshal(op)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["x-websocket"] != true || got["operationId"] != "ws" || strings.Contains(string(raw), "Extensions") {
		t.Errorf("JSON = %s, want x-websocket beside operationId", raw)
	}

	y, err := yaml.Marshal(op)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(y), "x-websocket: true") || strings.Contains(string(y), "Extensions") {
		t.Errorf("YAML = %s, want x-websocket inline", y)
	}

	plain, err := json.Marshal(Operation{OperationID: "rest", Responses: map[string]Response{}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "x-") {
		t.Errorf("an operation with no extensions wrote some: %s", plain)
	}
}

// TestUpgradePatternsSurviveSecondaryMerge: the seed is scoped, so a secondary
// framework keeps it, and the merge dedupes the copy every config carries while
// keeping an entry only the secondary has.
func TestUpgradePatternsSurviveSecondaryMerge(t *testing.T) {
	own := UpgradePattern{CallRegex: `^Hijack$`, RecvTypeRegex: `^example\.com/ws\.\*Server$`}
	secondary := DefaultGinConfig()
	secondary.Framework.UpgradePatterns = append(secondary.Framework.UpgradePatterns,
		own, UpgradePattern{CallRegex: `^Upgrade$`})

	view := SecondaryView(secondary)
	if n := len(view.Framework.UpgradePatterns); n != len(frameworkUpgradePatterns())+1 {
		t.Errorf("SecondaryView kept %d upgrade patterns, want the seed plus the scoped extra (%d)",
			n, len(frameworkUpgradePatterns())+1)
	}

	merged := MergeFrameworkConfigs(DefaultMuxConfig(), view)
	want := append(frameworkUpgradePatterns(), own)
	if !reflect.DeepEqual(merged.Framework.UpgradePatterns, want) {
		t.Errorf("merged upgrade patterns = %+v, want %+v", merged.Framework.UpgradePatterns, want)
	}
}

// TestUpgradePatternsLayerOverBuiltins: a config file adding a house upgrader
// keeps the shipped seed behind it (the issue #571 rule, which every
// framework list follows).
func TestUpgradePatternsLayerOverBuiltins(t *testing.T) {
	cfg, err := LoadAPISpecConfigOnto(writeConfig(t, `
framework:
  upgradePatterns:
    - callRegex: ^Hijack$
      recvTypeRegex: ^example\.com/ws\.\*Server$
`), DefaultChiConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	got := cfg.Framework.UpgradePatterns
	if len(got) != len(frameworkUpgradePatterns())+1 || got[0].CallRegex != "^Hijack$" {
		t.Fatalf("upgradePatterns = %+v, want the user's entry ahead of the seed", got)
	}
	if !reflect.DeepEqual(got[1:], frameworkUpgradePatterns()) {
		t.Error("the seed behind the user's entry was reordered or altered")
	}
}
