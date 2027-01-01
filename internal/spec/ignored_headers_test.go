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
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestIgnoredHeadersConfig pins how framework.ignoredHeaders behaves in the
// config (#1056), the same way framework.validateTags does: a framework-level
// list, so a file's entries are added to the preset's, replaceDefaults replaces
// it, an unknown name there is refused with the valid ones listed, and an
// explicitly empty list stays empty. Every preset carries the proxy headers.
func TestIgnoredHeadersConfig(t *testing.T) {
	for name, cfg := range map[string]*APISpecConfig{
		"gin": DefaultGinConfig(), "echo": DefaultEchoConfig(), "fiber": DefaultFiberConfig(),
		"chi": DefaultChiConfig(), "mux": DefaultMuxConfig(), "http": DefaultHTTPConfig(),
		"httprouter": DefaultHttprouterConfig(),
	} {
		if !slices.Equal(cfg.Framework.IgnoredHeaders, proxyHeaders()) {
			t.Errorf("%s preset ignoredHeaders = %v, want the proxy headers", name, cfg.Framework.IgnoredHeaders)
		}
	}

	added, err := LoadAPISpecConfigOnto(writeConfig(t, "framework:\n  ignoredHeaders: [X-Mine]\n"), DefaultGinConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got := added.Framework.IgnoredHeaders; len(got) != len(proxyHeaders())+1 || got[0] != "X-Mine" {
		t.Errorf("added = %v, want X-Mine ahead of the proxy headers", got)
	}

	replaced, err := LoadAPISpecConfigOnto(writeConfig(t, "framework:\n  replaceDefaults: [ignoredHeaders]\n  ignoredHeaders: [X-Mine]\n"), DefaultGinConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got := replaced.Framework.IgnoredHeaders; !slices.Equal(got, []string{"X-Mine"}) {
		t.Errorf("replaced = %v, want X-Mine alone", got)
	}

	emptied, err := LoadAPISpecConfigOnto(writeConfig(t, "framework:\n  ignoredHeaders: []\n"), DefaultGinConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got := emptied.Framework.IgnoredHeaders; len(got) != 0 {
		t.Errorf("emptied = %v, want none", got)
	}
	// --output-config writes the empty list, so loading the export back does not
	// bring the defaults back.
	out, err := yaml.Marshal(emptied)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "ignoredHeaders: []") {
		t.Errorf("export of an emptied list lacks `ignoredHeaders: []`")
	}
	again, err := LoadAPISpecConfigOnto(writeConfig(t, string(out)), DefaultGinConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Framework.IgnoredHeaders) != 0 {
		t.Errorf("reloaded export = %v, want the empty list kept", again.Framework.IgnoredHeaders)
	}
	// And the default export names every header.
	def, _ := yaml.Marshal(DefaultGinConfig())
	if !strings.Contains(string(def), "X-Forwarded-For") {
		t.Error("the default export does not show the list")
	}

	if _, err := LoadAPISpecConfigOnto(writeConfig(t, "framework:\n  replaceDefaults: [ignoredHeader]\n"), DefaultGinConfig()); err == nil ||
		!strings.Contains(err.Error(), "ignoredHeaders") {
		t.Errorf("a misspelt replaceDefaults name must fail and list ignoredHeaders, got %v", err)
	}
}

// TestDropIgnoredHeaderParams: case-blind, request headers only.
func TestDropIgnoredHeaderParams(t *testing.T) {
	route := &RouteInfo{Params: []Parameter{
		{Name: "x-forwarded-for", In: "header"},
		{Name: "X-Forwarded-For", In: "query"},
		{Name: "X-Keep", In: "header"},
	}}
	dropIgnoredHeaderParams([]*RouteInfo{route}, []string{"X-FORWARDED-FOR"})
	if len(route.Params) != 2 || route.Params[0].In != "query" || route.Params[1].Name != "X-Keep" {
		t.Errorf("params = %+v, want the query parameter and X-Keep", route.Params)
	}
}
