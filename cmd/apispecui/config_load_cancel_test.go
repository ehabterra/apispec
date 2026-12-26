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
	"os"
	"regexp"
	"strings"
	"testing"
)

// jsFunctionBody returns the text of the named top-level function in a JS
// source, up to the closing brace at column 0.
func jsFunctionBody(t *testing.T, src, name string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^(?:export )?(?:async )?function ` + name + `\(`)
	loc := re.FindStringIndex(src)
	if loc == nil {
		t.Fatalf("function %s not found in actions.js", name)
	}
	end := strings.Index(src[loc[0]:], "\n}\n")
	if end < 0 {
		t.Fatalf("function %s has no closing brace at column 0", name)
	}
	return src[loc[0] : loc[0]+end]
}

// TestProjectSwitchDiscardsPendingConfigLoad guards the load sequence in
// actions.js. A config load that is still in flight when the user picks
// another project must not commit afterwards, or Generate and Save config use
// the previous project's settings. loadConfigFile commits only while its
// sequence number is current, so pickProject has to advance it, and it has to
// clear configLoading itself because the stale load's cleanup is skipped.
func TestProjectSwitchDiscardsPendingConfigLoad(t *testing.T) {
	raw, err := os.ReadFile("assets/js/actions.js")
	if err != nil {
		t.Fatalf("read actions: %v", err)
	}
	src := string(raw)

	cancel := jsFunctionBody(t, src, "cancelConfigLoad")
	if !strings.Contains(cancel, "configLoadSeq++") {
		t.Error("cancelConfigLoad does not advance configLoadSeq, so a pending load still commits")
	}
	if !strings.Contains(cancel, "configLoading: false") {
		t.Error("cancelConfigLoad does not clear configLoading, so the editors stay locked")
	}

	pick := jsFunctionBody(t, src, "pickProject")
	call := strings.Index(pick, "cancelConfigLoad()")
	apply := strings.Index(pick, "applyDetect(")
	if call < 0 {
		t.Fatal("pickProject does not cancel a pending config load")
	}
	if apply < 0 || call > apply {
		t.Error("pickProject must cancel the pending config load before it applies the new project")
	}
}

// TestConfigEditorIsInertWhileLoading guards keyboard input during a config
// load. pointer-events:none stops the mouse only; Tab can still focus a field
// and an edit made there is overwritten when the load commits. The editor
// subtree has to be inert while configLoading is set.
func TestConfigEditorIsInertWhileLoading(t *testing.T) {
	raw, err := os.ReadFile("assets/js/config.js")
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	re := regexp.MustCompile(`<div class="mode-split"[^>]*\binert=\$\{s\.configLoading\}`)
	if !re.Match(raw) {
		t.Error("the mode-split editor is not inert while configLoading, so keyboard input still reaches the fields")
	}
}

// TestFrameworkSelectorRefreshesDetectionBlock guards the framework selector:
// changing the framework must drop the previous framework's frameworkConfig
// before Generate can send it, then load the selected framework's preset.
func TestFrameworkSelectorRefreshesDetectionBlock(t *testing.T) {
	raw, err := os.ReadFile("assets/js/actions.js")
	if err != nil {
		t.Fatalf("read actions: %v", err)
	}
	sel := jsFunctionBody(t, string(raw), "selectFramework")
	if !strings.Contains(sel, "frameworkConfig: null") {
		t.Error("selectFramework must drop the previous framework block at once")
	}
	if !strings.Contains(sel, `!== fw`) {
		t.Error("selectFramework must ignore a preset that arrives after another selector change")
	}
	if !strings.Contains(sel, "const loadSeq = configLoadSeq") || !strings.Contains(sel, "configLoadSeq !== loadSeq") {
		t.Error("selectFramework must ignore a preset reply that arrives after a config file load")
	}
	spec, err := os.ReadFile("assets/js/spec.js")
	if err != nil {
		t.Fatalf("read spec: %v", err)
	}
	if strings.Contains(string(spec), `setState({ framework: e.target.value })`) {
		t.Error("the framework selector must call selectFramework, not set framework alone")
	}
	if !strings.Contains(string(spec), "selectFramework(e.target.value)") {
		t.Error("the framework selector does not refresh the framework block")
	}
}

// TestConfigLoadBindsProjectAndWaitsForPreset guards the load races: the load
// commits only for its initiating project, a framework change during the load
// asks the server again for the new selection, and Generate waits for a pending
// load. The server layers the file over the framework preset, so the page does
// not fetch a preset separately.
func TestConfigLoadBindsProjectAndWaitsForPreset(t *testing.T) {
	raw, err := os.ReadFile("assets/js/actions.js")
	if err != nil {
		t.Fatalf("read actions: %v", err)
	}
	src := string(raw)
	load := jsFunctionBody(t, src, "loadConfigNow")
	if !strings.Contains(load, "getState().project !== project") {
		t.Error("loadConfigNow must drop a load whose project changed")
	}
	if strings.Contains(load, "if (seq !== configLoadSeq) return false;") {
		t.Error("loadConfigNow has a sequence guard without the project guard")
	}
	if strings.Contains(load, "/api/default-framework") {
		t.Error("loadConfigNow must not fetch the framework preset separately; the server layers it")
	}
	if !strings.Contains(load, "&framework=") {
		t.Error("loadConfigNow must tell the server which framework is selected")
	}
	use := jsFunctionBody(t, src, "useSuggestedConfig")
	if !strings.Contains(use, "getState().suggestedConfigPath === path") {
		t.Error("useSuggestedConfig must clear only the suggestion it loaded")
	}
	gen := jsFunctionBody(t, src, "generate")
	if !strings.Contains(gen, "if (pendingConfigLoad) await pendingConfigLoad") {
		t.Error("generate must wait for a pending config load")
	}
}
