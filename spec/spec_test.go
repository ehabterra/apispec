// Copyright 2025 Ehab Terra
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
	"testing"
)

func TestDefaultConfigs(t *testing.T) {
	// Test that all default configs can be created without errors
	ginConfig := DefaultGinConfig()
	if ginConfig == nil {
		t.Error("DefaultGinConfig returned nil")
	}

	chiConfig := DefaultChiConfig()
	if chiConfig == nil {
		t.Error("DefaultChiConfig returned nil")
	}

	echoConfig := DefaultEchoConfig()
	if echoConfig == nil {
		t.Error("DefaultEchoConfig returned nil")
	}

	fiberConfig := DefaultFiberConfig()
	if fiberConfig == nil {
		t.Error("DefaultFiberConfig returned nil")
	}

	httpConfig := DefaultHTTPConfig()
	if httpConfig == nil {
		t.Error("DefaultHTTPConfig returned nil")
	}
}

func TestLoadAPISpecConfig(t *testing.T) {
	// Test loading config from non-existent file
	_, err := LoadAPISpecConfig("/non/existent/config.yaml")
	if err == nil {
		t.Error("Expected error when loading non-existent config file")
	}
}

// YAML in memory is layered over a preset by the rules a file is: a list in it
// adds to the preset's, and a name replaceDefaults doesn't know is refused.
func TestApplyAPISpecConfigYAML(t *testing.T) {
	preset := len(DefaultChiConfig().Framework.RoutePatterns)
	cfg, err := ApplyAPISpecConfigYAML([]byte("framework:\n  routePatterns:\n    - callRegex: ^Mine$\n"), DefaultChiConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Framework.RoutePatterns; len(got) != preset+1 || got[0].CallRegex != "^Mine$" {
		t.Errorf("routePatterns: %d entries, want %d with ^Mine$ first", len(got), preset+1)
	}
	if _, err := ApplyAPISpecConfigYAML([]byte("framework:\n  replaceDefaults: [routePatern]\n"), DefaultChiConfig()); err == nil {
		t.Error("a misspelt name in replaceDefaults was accepted")
	}
}
