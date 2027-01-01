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

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ehabterra/apispec/internal/engine"
	"github.com/ehabterra/apispec/internal/spec"
	"gopkg.in/yaml.v3"
)

// TestConfigLayerSurvivesJSONRoundTrip guards the config file's route pattern
// winning over the built-in one after it travels through the page: detect and
// load-config answer with JSON, the editor posts frameworkConfig back, and
// Generate reads the marked entries again.
func TestConfigLayerSurvivesJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "apispec.yaml")
	doc := `info:
  title: Users API
  version: 1.0.0
framework:
  routePatterns:
    - callRegex: "^Get$"
      method: PUT
      pathFromArg: true
      handlerFromArg: true
      handlerArgIndex: 1
`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &UIServer{inputDir: dir}
	rec := httptest.NewRecorder()
	s.handleLoadConfig(rec, httptest.NewRequest(http.MethodGet, "/api/load-config?path="+url.QueryEscape(path)+"&framework=chi", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("load-config: %d %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Config struct {
			Framework spec.FrameworkConfig `json:"framework"`
		} `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	req := GenerateRequest{Framework: "chi", FrameworkConfig: &spec.FrameworkConfig{}}
	if err := json.Unmarshal(mustJSON(t, payload.Config.Framework), req.FrameworkConfig); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := buildAPISpecConfig(&req, dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range cfg.Framework.RoutePatterns {
		if p.CallRegex == "^Get$" && p.Method == "PUT" {
			found = true
			if p.ConfigLayer == 0 {
				t.Error("the config file's route pattern lost its configLayer through JSON")
			}
		}
	}
	if !found {
		t.Error("the config file's route pattern did not reach the generate config")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestRemovedPresetRoutePatternStaysRemovedAfterSaveAndLoad guards point 2:
// the editor posts the whole routePatterns list with one preset entry removed;
// Save config must name routePatterns in replaceDefaults so Load does not add
// the removed preset entry back.
func TestRemovedPresetRoutePatternStaysRemovedAfterSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	preset, _, err := engine.ComposeFrameworkConfigWithPrimary(dir, "chi")
	if err != nil || preset == nil {
		t.Fatalf("compose chi preset: %v", err)
	}
	if len(preset.Framework.RoutePatterns) == 0 {
		t.Fatal("chi preset has no route patterns")
	}
	edited := preset.Framework
	edited.RoutePatterns = append([]spec.RoutePattern{}, preset.Framework.RoutePatterns[1:]...)

	cfg, _, err := buildAPISpecConfig(&GenerateRequest{Framework: "chi", FrameworkConfig: &edited}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(cfg.Framework.ReplaceDefaults, "routePatterns") {
		t.Fatalf("replaceDefaults = %v, want routePatterns when a preset entry is missing", cfg.Framework.ReplaceDefaults)
	}
	savePath := filepath.Join(dir, "saved.yaml")
	saved, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(savePath, saved, 0o600); err != nil {
		t.Fatal(err)
	}
	fresh, _, err := engine.ComposeFrameworkConfigWithPrimary(dir, "chi")
	if err != nil || fresh == nil {
		t.Fatalf("compose fresh chi preset: %v", err)
	}
	loaded, err := spec.LoadAPISpecConfigOnto(savePath, fresh)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Framework.RoutePatterns) != len(edited.RoutePatterns) {
		t.Errorf("loaded routePatterns = %d, want %d (the removed preset entry came back)", len(loaded.Framework.RoutePatterns), len(edited.RoutePatterns))
	}
}

// TestAddedRoutePatternKeepsPresetEntriesAndGetsLayer guards the other side:
// a list that keeps every preset entry must NOT be named in replaceDefaults,
// so its added entry still gets the configLayer mark on load.
func TestAddedRoutePatternKeepsPresetEntriesAndGetsLayer(t *testing.T) {
	dir := t.TempDir()
	preset, _, err := engine.ComposeFrameworkConfigWithPrimary(dir, "chi")
	if err != nil || preset == nil {
		t.Fatalf("compose chi preset: %v", err)
	}
	custom := spec.RoutePattern{CallRegex: "^HouseGet$", Method: "PATCH", PathFromArg: true, HandlerFromArg: true, HandlerArgIndex: 1}
	edited := preset.Framework
	edited.RoutePatterns = append(append([]spec.RoutePattern{}, preset.Framework.RoutePatterns...), custom)

	cfg, _, err := buildAPISpecConfig(&GenerateRequest{Framework: "chi", FrameworkConfig: &edited}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(cfg.Framework.ReplaceDefaults, "routePatterns") {
		t.Fatalf("replaceDefaults = %v, want no routePatterns when every preset entry is kept", cfg.Framework.ReplaceDefaults)
	}
	savePath := filepath.Join(dir, "saved.yaml")
	saved, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(savePath, saved, 0o600); err != nil {
		t.Fatal(err)
	}
	fresh, _, err := engine.ComposeFrameworkConfigWithPrimary(dir, "chi")
	if err != nil || fresh == nil {
		t.Fatalf("compose fresh chi preset: %v", err)
	}
	loaded, err := spec.LoadAPISpecConfigOnto(savePath, fresh)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Framework.RoutePatterns) != len(preset.Framework.RoutePatterns)+1 {
		t.Errorf("loaded routePatterns = %d, want %d", len(loaded.Framework.RoutePatterns), len(preset.Framework.RoutePatterns)+1)
	}
	found := false
	for _, p := range loaded.Framework.RoutePatterns {
		if p.CallRegex == "^HouseGet$" {
			found = true
			if p.ConfigLayer == 0 {
				t.Error("the added route pattern has no configLayer after loading the saved file")
			}
		}
	}
	if !found {
		t.Error("the added route pattern is missing after loading the saved file")
	}
}

// TestRejectedConfigFileDoesNotPartiallyApply guards the smaller point: a
// --config file that fails validation (a misspelt replaceDefaults name) must
// not leave its earlier fields in the detect response.
func TestRejectedConfigFileDoesNotPartiallyApply(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yaml")
	doc := `info:
  title: Should Not Stick
  version: 9.9.9
framework:
  replaceDefaults: [routePattern]
  routePatterns:
    - callRegex: "^Bogus$"
`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &UIServer{cfg: &ServerConfig{ConfigFile: path}, inputDir: dir}
	resp := s.buildDetectResponse(dir)
	if resp.Info.Title == "Should Not Stick" || resp.Info.Version == "9.9.9" {
		t.Errorf("a rejected --config file changed the response info: %+v", resp.Info)
	}
	for _, p := range resp.Framework.RoutePatterns {
		if p.CallRegex == "^Bogus$" {
			t.Error("a rejected --config file left its route pattern in the response")
		}
	}
}

// TestEmptiedContextListStaysEmptyAfterSaveAndLoad follows one list inside
// requestContext, emptied in the editor, through Save config, Load config and
// Generate, twice: what Load answers is what the page saves next (issue #1107).
func TestEmptiedContextListStaysEmptyAfterSaveAndLoad(t *testing.T) {
	dir, err := filepath.Abs("../../testdata/chi")
	if err != nil {
		t.Fatal(err)
	}
	preset, _, err := engine.ComposeFrameworkConfigWithPrimary(dir, "chi")
	if err != nil || preset == nil {
		t.Fatalf("compose chi preset: %v", err)
	}
	if n := requestBodies(t, dir, &preset.Framework); n == 0 {
		t.Fatal("the fixture documents no request body with the preset")
	}
	// The page posts JSON of its own, where an emptied list is [] and not left
	// out as Go's omitempty would.
	var fw map[string]any
	if err := json.Unmarshal(mustJSON(t, preset.Framework), &fw); err != nil {
		t.Fatal(err)
	}
	fw["requestContext"].(map[string]any)["bodyAccessors"] = []string{}

	s := &UIServer{cfg: &ServerConfig{}, inputDir: dir}
	path := filepath.Join(t.TempDir(), "saved.yaml")
	for round := 1; round <= 2; round++ {
		body := mustJSON(t, map[string]any{
			"framework": "chi", "frameworkConfig": fw, "savePath": path, "overwrite": true,
		})
		rec := httptest.NewRecorder()
		s.handleSaveConfig(rec, httptest.NewRequest(http.MethodPost, "/api/save-config", bytes.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("round %d: save-config: %d %s", round, rec.Code, rec.Body.String())
		}
		rec = httptest.NewRecorder()
		s.handleLoadConfig(rec, httptest.NewRequest(http.MethodGet, "/api/load-config?path="+url.QueryEscape(path)+"&framework=chi", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("round %d: load-config: %d %s", round, rec.Code, rec.Body.String())
		}
		var payload struct {
			Config struct {
				Framework map[string]any `json:"framework"`
			} `json:"config"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		fw = payload.Config.Framework
		var loaded spec.FrameworkConfig
		if err := json.Unmarshal(mustJSON(t, fw), &loaded); err != nil {
			t.Fatal(err)
		}
		if got := loaded.RequestContext.BodyAccessors; len(got) != 0 {
			t.Errorf("round %d: bodyAccessors = %v after loading, want none", round, got)
		}
		if n := requestBodies(t, dir, &loaded); n != 0 {
			t.Errorf("round %d: %d request bodies after loading, want none", round, n)
		}
	}
}

// requestBodies counts the request bodies documented for dir with fw.
func requestBodies(t *testing.T, dir string, fw *spec.FrameworkConfig) int {
	t.Helper()
	cfg, _, err := buildAPISpecConfig(&GenerateRequest{Framework: "chi", FrameworkConfig: fw}, dir)
	if err != nil {
		t.Fatal(err)
	}
	econf := engine.DefaultEngineConfig()
	econf.InputDir = dir
	econf.APISpecConfig = cfg
	out, err := engine.NewEngine(econf).GenerateOpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, item := range out.Paths {
		for _, op := range []*spec.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete} {
			if op != nil && op.RequestBody != nil {
				n++
			}
		}
	}
	return n
}
