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
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

// TestConfigEditorCoversEveryField guards the UI's config editor against the
// drift it had accumulated: the editor lists the fields it can edit by hand, so
// every detection capability added to the config since (write-destination
// gating, map-key parameter names, mount router typing, entrypoints, …) was
// invisible in the UI while working fine on the CLI. A user could only reach
// those fields by switching to YAML mode, with nothing saying so.
//
// The check is deliberately shallow — it asserts the field NAME appears in the
// editor source, not that it is wired correctly — because its job is to make the
// next config addition fail loudly here rather than be quietly missing.
//
// Nested structures are exempt: duplicating their defaults in JavaScript would
// be a second source of truth for values that live in Go. They round-trip
// untouched through the editor (patterns are merged field-wise) and are edited in
// YAML mode.
func TestConfigEditorCoversEveryField(t *testing.T) {
	source, err := os.ReadFile("assets/js/config.js")
	if err != nil {
		t.Fatalf("read config editor: %v", err)
	}
	editor := string(source)

	// exempt lists fields the editor deliberately does not offer, with the reason.
	exempt := map[string]string{
		// Nested objects — see the doc comment.
		"methodExtraction":  "nested MethodExtractionConfig; defaults live in Go",
		"bodyTransforms":    "nested BodyTransform list; edited in YAML mode",
		"bufferSinks":       "nested BufferSink list; edited in YAML mode, like bodyTransforms",
		"bodyReaders":       "nested BodyReader list; edited in YAML mode, like bodyTransforms",
		"contentTypeWrites": "nested ContentTypeWrite list; edited in YAML mode, like bodyTransforms",
		"structBindings":    "nested StructBinding list; edited in YAML mode, like bodyTransforms",
		"mediaTypeBindings": "nested MediaTypeBinding list; edited in YAML mode, like structBindings",
		"stripWrappers":     "nested StripWrapper list; edited in YAML mode, like bodyTransforms",
		"stripPathRegex":    "only read beside stripWrappers, which is edited in YAML mode",
		"configLayer":       "file-layering directive, set by LoadAPISpecConfigOnto; not edited in the UI",
	}

	// Every config struct whose fields the structured editor is expected to reach.
	structs := []any{
		spec.RoutePattern{},
		spec.RequestBodyPattern{},
		spec.ResponsePattern{},
		spec.ParamPattern{},
		spec.MountPattern{},
		spec.SecurityPattern{},
		spec.EntrypointPattern{},
		spec.ErrorSentinel{},
		spec.UpgradePattern{},
		spec.RequestContextConfig{},
		spec.ResponseContextConfig{},
	}

	for _, s := range structs {
		typ := reflect.TypeOf(s)
		t.Run(typ.Name(), func(t *testing.T) {
			for i := 0; i < typ.NumField(); i++ {
				name := jsonFieldName(typ.Field(i))
				if name == "" {
					continue
				}
				if reason, ok := exempt[name]; ok {
					if strings.Contains(editor, `"`+name+`"`) {
						t.Errorf("%s.%s is listed as exempt (%s) but the editor does offer it — drop the exemption", typ.Name(), name, reason)
					}
					continue
				}
				if !strings.Contains(editor, `"`+name+`"`) {
					t.Errorf("%s.%s is not editable in the UI — add it to config.js (or to the exempt list here, with a reason)", typ.Name(), name)
				}
			}
		})
	}
}

// TestConfigEditorCoversEveryFrameworkSection is the same guard one level up: a
// whole new section of the framework config (entrypointPatterns was one) is
// easier to miss than a field.
func TestConfigEditorCoversEveryFrameworkSection(t *testing.T) {
	source, err := os.ReadFile("assets/js/config.js")
	if err != nil {
		t.Fatalf("read config editor: %v", err)
	}
	editor := string(source)

	// Sections with no meaning in the editor, each with the reason.
	exempt := map[string]string{
		// Says which lists of a config FILE replace the built-ins instead of
		// being layered over them (issue #571). The editor always holds the
		// whole config, built-ins included, so there is nothing to layer.
		"replaceDefaults": "file-layering directive",
	}

	for _, typ := range []reflect.Type{
		reflect.TypeOf(spec.FrameworkConfig{}),
		reflect.TypeOf(spec.APISpecConfig{}),
	} {
		t.Run(typ.Name(), func(t *testing.T) {
			for i := 0; i < typ.NumField(); i++ {
				name := jsonFieldName(typ.Field(i))
				if name == "" {
					continue
				}
				if _, ok := exempt[name]; ok {
					continue
				}
				if !strings.Contains(editor, name) {
					t.Errorf("%s.%s has no editor section — add one to config.js", typ.Name(), name)
				}
			}
		})
	}
}

// jsonFieldName returns a field's JSON name, or "" for fields that are not
// serialised.
func jsonFieldName(f reflect.StructField) string {
	tag := f.Tag.Get("json")
	if tag == "" || tag == "-" {
		return ""
	}
	if idx := strings.IndexByte(tag, ','); idx >= 0 {
		tag = tag[:idx]
	}
	return tag
}

// TestEditorKeysReachGenerate guards the round-trip for the TOP-LEVEL config
// keys the editor writes (setConfig / setKey / addTo in config.js). A key
// the editor sets but the client never sends — or the server never accepts —
// is a dead control: it looks like a choice and changes nothing. Naming,
// Virtual hosts and "Include type comments" were all in that state.
func TestEditorKeysReachGenerate(t *testing.T) {
	editor, err := os.ReadFile("assets/js/config.js")
	if err != nil {
		t.Fatalf("read config editor: %v", err)
	}
	actions, err := os.ReadFile("assets/js/actions.js")
	if err != nil {
		t.Fatalf("read actions: %v", err)
	}
	sent := string(actions)

	keys := map[string]bool{}
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`setConfig\(\{\s*([a-zA-Z]+):`),
		regexp.MustCompile(`(?:setKey|addTo|updAt|delAt)\("([a-zA-Z]+)"`),
	} {
		for _, m := range re.FindAllStringSubmatch(string(editor), -1) {
			keys[m[1]] = true
		}
	}
	if len(keys) < 5 {
		t.Fatalf("found only %d editor keys — the extraction regexps no longer match config.js", len(keys))
	}

	accepted := map[string]bool{}
	typ := reflect.TypeOf(GenerateRequest{})
	for i := 0; i < typ.NumField(); i++ {
		if name := jsonFieldName(typ.Field(i)); name != "" {
			accepted[name] = true
		}
	}

	for key := range keys {
		if !strings.Contains(sent, key+": c."+key) {
			t.Errorf("config.js edits %q but fullGenerateRequest never sends it", key)
		}
		if !regexp.MustCompile(`\b` + key + `: [^\n]*\bo\.` + key + `\b`).MatchString(sent) {
			t.Errorf("config.js edits %q but applyConfigSections never loads it", key)
		}
		if !accepted[key] {
			t.Errorf("config.js edits %q but GenerateRequest has no field for it", key)
		}
	}
}
