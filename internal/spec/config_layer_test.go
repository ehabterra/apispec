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
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestLayerPutsUserEntriesFirst pins the order a layered list takes: the user's
// entries ahead of every built-in, so the first-match response, request and
// param matchers try the user's pattern first, and the built-ins intact behind
// it for the calls it does not claim (issue #571).
func TestLayerPutsUserEntriesFirst(t *testing.T) {
	builtins := DefaultChiConfig().Framework.ResponsePatterns
	cfg, err := LoadAPISpecConfigOnto(writeConfig(t, `
framework:
  responsePatterns:
    - callRegex: ^Respond$
      calleePkgPatterns: ["^example\\.com/app$"]
      typeFromArg: true
      typeArgIndex: 2
`), DefaultChiConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	got := cfg.Framework.ResponsePatterns
	if len(got) != len(builtins)+1 {
		t.Fatalf("responsePatterns = %d, want %d built-ins + 1", len(got), len(builtins))
	}
	if got[0].CallRegex != "^Respond$" {
		t.Errorf("first pattern = %q, want the user's ^Respond$", got[0].CallRegex)
	}
	if !reflect.DeepEqual(got[1:], builtins) {
		t.Error("the built-ins behind the user's entry were reordered or altered")
	}
}

// TestLayerExportRoundTripsToDefaults pins that a config exported with
// --output-config, loaded back over the same release's defaults, yields exactly
// those defaults: copies of built-ins are dropped rather than doubled or moved.
// Without that, the documented way of starting a config would reshuffle
// first-match order on every run.
func TestLayerExportRoundTripsToDefaults(t *testing.T) {
	data, err := yaml.Marshal(DefaultChiConfig())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	path := filepath.Join(t.TempDir(), "exported.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadAPISpecConfigOnto(path, DefaultChiConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if want := DefaultChiConfig(); !reflect.DeepEqual(cfg.Framework, want.Framework) {
		t.Error("an export of the defaults, loaded over the defaults, did not reproduce them")
	}
}

// TestLayerReachesNestedLists pins that the lists inside requestContext and
// responseContext are layered too. An empty responseContext.writerTypeRegexes
// silently disables streamed-body detection, so replacing it with one custom
// writer type was as costly as replacing a pattern list.
func TestLayerReachesNestedLists(t *testing.T) {
	builtins := DefaultChiConfig().Framework.ResponseContext.WriterTypeRegexes
	if len(builtins) == 0 {
		t.Fatal("chi ships no writer types; the test proves nothing")
	}
	cfg, err := LoadAPISpecConfigOnto(writeConfig(t, `
framework:
  responseContext:
    writerTypeRegexes: ['^example\.com/app\.Writer$']
`), DefaultChiConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	got := cfg.Framework.ResponseContext.WriterTypeRegexes
	if len(got) != len(builtins)+1 || got[0] != `^example\.com/app\.Writer$` {
		t.Errorf("writerTypeRegexes = %v, want the user's entry ahead of %v", got, builtins)
	}

	cfg, err = LoadAPISpecConfigOnto(writeConfig(t, `
framework:
  replaceDefaults: [responseContext.writerTypeRegexes]
  responseContext:
    writerTypeRegexes: ['^example\.com/app\.Writer$']
`), DefaultChiConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := cfg.Framework.ResponseContext.WriterTypeRegexes; len(got) != 1 {
		t.Errorf("writerTypeRegexes = %v, want only the user's entry under replaceDefaults", got)
	}
}

// A list named in replaceDefaults but not given is none, for a nested list and
// a top-level one. Its siblings keep the built-in entries (issue #1107).
func TestLayerNamedListWithoutEntriesIsNone(t *testing.T) {
	preset := DefaultChiConfig().Framework
	if len(preset.RequestContext.BodyAccessors) == 0 || len(preset.ParamPatterns) == 0 {
		t.Fatal("the chi preset has no entries to drop")
	}
	cfg, err := LoadAPISpecConfigOnto(writeConfig(t, `
framework:
  replaceDefaults: [requestContext.bodyAccessors, paramPatterns]
`), DefaultChiConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := cfg.Framework.RequestContext.BodyAccessors; len(got) != 0 {
		t.Errorf("bodyAccessors = %v, want none", got)
	}
	if got := cfg.Framework.ParamPatterns; len(got) != 0 {
		t.Errorf("paramPatterns has %d entries, want none", len(got))
	}
	if got := cfg.Framework.RequestContext.TypeRegexes; !reflect.DeepEqual(got, preset.RequestContext.TypeRegexes) {
		t.Errorf("typeRegexes = %v, want the preset's %v", got, preset.RequestContext.TypeRegexes)
	}
}

// TestLayerRejectsUnknownReplaceName pins that a misspelt replaceDefaults entry
// fails the load. Warning would leave the list merged while its author believes
// it replaced — the same silent divergence the layering exists to end.
func TestLayerRejectsUnknownReplaceName(t *testing.T) {
	_, err := LoadAPISpecConfigOnto(writeConfig(t, `
framework:
  replaceDefaults: [responsePattern]
`), DefaultChiConfig())
	if err == nil {
		t.Fatal("an unknown replaceDefaults name loaded without error")
	}
	for _, want := range []string{"responsePattern", "responsePatterns", "responseContext.writerTypeRegexes"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

// TestLayerReportsShadowedBuiltin pins the one diagnostic a frozen export gets:
// an entry that differs from the built-in for the same call — the old variant
// of a pattern this release has since improved — keeps winning, and says so.
// An exact copy of a built-in says nothing, since it changes nothing.
func TestLayerReportsShadowedBuiltin(t *testing.T) {
	builtin := DefaultChiConfig().Framework.ResponsePatterns[0]

	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	stale := builtin
	stale.CalleePkgPatterns = append([]string{`^example\.com/stale$`}, builtin.CalleePkgPatterns...)
	data, err := yaml.Marshal(&APISpecConfig{Framework: FrameworkConfig{
		ResponsePatterns: []ResponsePattern{builtin, stale},
	}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "stale.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAPISpecConfigOnto(path, DefaultChiConfig()); err != nil {
		t.Fatalf("load: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "framework.responsePatterns[1]") {
		t.Errorf("the differing entry was not reported; log:\n%s", out)
	}
	if strings.Contains(out, "framework.responsePatterns[0]") {
		t.Errorf("an exact copy of a built-in was reported; log:\n%s", out)
	}
}

// TestLayerExternalTypesByName pins that externalTypes, which the gin and fiber
// presets populate, are layered by type name: adding one type keeps gin.H, and
// restating gin.H replaces the preset's entry rather than sitting behind it.
func TestLayerExternalTypesByName(t *testing.T) {
	cfg, err := LoadAPISpecConfigOnto(writeConfig(t, `
externalTypes:
  - name: example.com/app.ID
    openapiType: {type: string}
  - name: github.com/gin-gonic/gin.H
    openapiType: {type: object, description: mine}
`), DefaultGinConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var names []string
	for _, e := range cfg.ExternalTypes {
		names = append(names, e.Name)
	}
	if len(cfg.ExternalTypes) != 2 {
		t.Fatalf("externalTypes = %v, want the user's two with gin.H not doubled", names)
	}
	if h := cfg.ExternalTypes[1]; h.OpenAPIType == nil || h.OpenAPIType.Description != "mine" {
		t.Errorf("gin.H = %+v, want the user's restatement", h.OpenAPIType)
	}

	cfg, err = LoadAPISpecConfigOnto(writeConfig(t, `
externalTypes:
  - name: example.com/app.ID
    openapiType: {type: string}
`), DefaultGinConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cfg.ExternalTypes) != 2 || cfg.ExternalTypes[1].Name != "github.com/gin-gonic/gin.H" {
		t.Errorf("adding one external type lost the preset's gin.H: %+v", cfg.ExternalTypes)
	}
}

// TestLayerFlagsSpecificityChosenLists pins that the entries a file adds to the
// route, mount and security lists outrank every built-in. Those matchers pick
// the most specific pattern rather than the first, so position alone would let
// a scoped built-in beat an unscoped user pattern on the same call. Copies of
// built-ins stay unflagged, since they change nothing.
func TestLayerFlagsSpecificityChosenLists(t *testing.T) {
	base := DefaultChiConfig()
	builtinRoute, builtinMount := base.Framework.RoutePatterns[0], base.Framework.MountPatterns[0]
	data, err := yaml.Marshal(&APISpecConfig{Framework: FrameworkConfig{
		RoutePatterns:    []RoutePattern{{CallRegex: "^Get$"}, builtinRoute},
		MountPatterns:    []MountPattern{{CallRegex: "^Mount$"}, builtinMount},
		SecurityPatterns: []SecurityPattern{{CallRegex: "^Use$", Scope: "router"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "apispec.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadAPISpecConfigOnto(path, DefaultChiConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	fw := cfg.Framework

	flagged := func(name string, n int, flag func(int) bool) {
		t.Helper()
		for i := 0; i < n; i++ {
			if flag(i) != (i == 0) {
				t.Errorf("%s[%d].ConfigLayer != 0 = %v, want only the added entry flagged", name, i, flag(i))
			}
		}
	}
	flagged("routePatterns", len(fw.RoutePatterns), func(i int) bool { return fw.RoutePatterns[i].ConfigLayer != 0 })
	flagged("mountPatterns", len(fw.MountPatterns), func(i int) bool { return fw.MountPatterns[i].ConfigLayer != 0 })
	flagged("securityPatterns", len(fw.SecurityPatterns), func(i int) bool { return fw.SecurityPatterns[i].ConfigLayer != 0 })

	// The flagged entry is the LEAST specific of its list, and still ranks first.
	userRoute := NewRoutePatternMatcher(fw.RoutePatterns[0], cfg, nil)
	userMount := NewMountPatternMatcher(fw.MountPatterns[0], cfg, nil)
	userSec := NewSecurityPatternMatcher(fw.SecurityPatterns[0], cfg, nil)
	for i := 1; i < len(fw.RoutePatterns); i++ {
		if p := NewRoutePatternMatcher(fw.RoutePatterns[i], cfg, nil).GetPriority(); p >= userRoute.GetPriority() {
			t.Errorf("built-in route pattern %d priority %d >= the config's %d", i, p, userRoute.GetPriority())
		}
	}
	for i := 1; i < len(fw.MountPatterns); i++ {
		if p := NewMountPatternMatcher(fw.MountPatterns[i], cfg, nil).GetPriority(); p >= userMount.GetPriority() {
			t.Errorf("built-in mount pattern %d priority %d >= the config's %d", i, p, userMount.GetPriority())
		}
	}
	for i := 1; i < len(fw.SecurityPatterns); i++ {
		if p := NewSecurityPatternMatcher(fw.SecurityPatterns[i], cfg, nil).GetPriority(); p >= userSec.GetPriority() {
			t.Errorf("built-in security pattern %d priority %d >= the config's %d", i, p, userSec.GetPriority())
		}
	}
}

// TestLayerHelpersEdgeShapes covers the element and field shapes the shipped
// config happens not to contain today, so a field added later is still named
// the way yaml.v3 reads it and a list without callRegex never reports.
func TestLayerHelpersEdgeShapes(t *testing.T) {
	type probe struct {
		Tagged   string `yaml:"tagged,omitempty"`
		Untagged string
		Skipped  string `yaml:"-"`
		hidden   string //nolint:unused // exercises the unexported-field branch
	}
	typ := reflect.TypeOf(probe{})
	want := []string{"tagged", "untagged", "", ""}
	for i, w := range want {
		if got := yamlName(typ.Field(i)); got != w {
			t.Errorf("yamlName(%s) = %q, want %q", typ.Field(i).Name, got, w)
		}
	}

	if got := callRegexOf(reflect.ValueOf(ErrorSentinel{})); got != "" {
		t.Errorf("callRegexOf(ErrorSentinel) = %q, want none", got)
	}
	if got := callRegexOf(reflect.ValueOf("^Get$")); got != "" {
		t.Errorf("callRegexOf(string) = %q, want none", got)
	}
}

// TestLayerLaterFileOutranksEarlier pins precedence across chained loads, which
// the exported LoadAPISpecConfigOnto allows: a file loaded over the result of an
// earlier load outranks that load's entries, however specific they are, and the
// earlier file's entries still outrank the built-ins (review of #571).
func TestLayerLaterFileOutranksEarlier(t *testing.T) {
	first, err := LoadAPISpecConfigOnto(writeConfig(t, `
framework:
  routePatterns:
    - callRegex: ^Get$
      functionNameRegex: ^main$
      recvTypeRegex: ^example\.com/app\.Router$
`), DefaultChiConfig())
	if err != nil {
		t.Fatalf("first load: %v", err)
	}
	cfg, err := LoadAPISpecConfigOnto(writeConfig(t, `
framework:
  routePatterns:
    - callRegex: ^Get$
`), first)
	if err != nil {
		t.Fatalf("second load: %v", err)
	}

	routes := cfg.Framework.RoutePatterns
	priority := func(i int) int { return NewRoutePatternMatcher(routes[i], cfg, nil).GetPriority() }
	if routes[0].FunctionNameRegex != "" || routes[1].FunctionNameRegex != "^main$" {
		t.Fatalf("order = %q, %q; want the second file's entry ahead of the first's", routes[0].CallRegex, routes[1].FunctionNameRegex)
	}
	if priority(0) <= priority(1) {
		t.Errorf("the second file's unscoped pattern (%d) does not outrank the first file's scoped one (%d)", priority(0), priority(1))
	}
	for i := 2; i < len(routes); i++ {
		if priority(i) >= priority(1) {
			t.Errorf("built-in route pattern %d (%d) outranks the first file's (%d)", i, priority(i), priority(1))
		}
	}
}

// TestEmptyValidatorAndSentinelListsSurviveSerialization guards the
// omitted-versus-empty rule for validator tag keys and returned error
// sentinels. An omitted list keeps the framework preset; an explicitly empty
// one turns it off and must be written as [] by both YAML and JSON, so Save
// config and Load config do not bring the preset back.
func TestEmptyValidatorAndSentinelListsSurviveSerialization(t *testing.T) {
	empty := APISpecConfig{Framework: FrameworkConfig{
		ValidateTags:   ValidateTagList{},
		ErrorSentinels: ErrorSentinelList{},
	}}
	y, err := yaml.Marshal(empty)
	if err != nil {
		t.Fatalf("yaml marshal: %v", err)
	}
	for _, want := range []string{"validateTags: []", "errorSentinels: []"} {
		if !strings.Contains(string(y), want) {
			t.Errorf("YAML of explicit empty lists lacks %q:\n%s", want, y)
		}
	}
	j, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("json marshal: %v", err)
	}
	for _, want := range []string{`"validateTags":[]`, `"errorSentinels":[]`} {
		if !strings.Contains(string(j), want) {
			t.Errorf("JSON of explicit empty lists lacks %q: %s", want, j)
		}
	}

	var omitted APISpecConfig
	yOmitted, _ := yaml.Marshal(omitted)
	jOmitted, _ := json.Marshal(omitted)
	for _, text := range []string{string(yOmitted), string(jOmitted)} {
		if strings.Contains(text, "validateTags") || strings.Contains(text, "errorSentinels") {
			t.Errorf("omitted lists were written instead of left absent: %s", text)
		}
	}

	// Explicit empty lists decode over the framework presets as empty, while an
	// omitted field leaves the preset in place.
	gin := DefaultGinConfig().Framework
	if err := yaml.Unmarshal([]byte("validateTags: []\n"), &gin); err != nil {
		t.Fatalf("yaml decode: %v", err)
	}
	if len(gin.ValidateTags) != 0 {
		t.Errorf("explicit empty validateTags decoded onto gin gave %v, want none", gin.ValidateTags)
	}
	echo := DefaultEchoConfig().Framework
	if err := yaml.Unmarshal([]byte("errorSentinels: []\n"), &echo); err != nil {
		t.Fatalf("yaml decode: %v", err)
	}
	if len(echo.ErrorSentinels) != 0 {
		t.Errorf("explicit empty errorSentinels decoded onto echo gave %d, want none", len(echo.ErrorSentinels))
	}
	ginJSON := *DefaultGinConfig()
	if err := json.Unmarshal([]byte(`{"framework":{"validateTags":[]}}`), &ginJSON); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if len(ginJSON.Framework.ValidateTags) != 0 {
		t.Errorf("explicit empty validateTags decoded from JSON gave %v, want none", ginJSON.Framework.ValidateTags)
	}
	if got := DefaultGinConfig().Framework.ValidateTags; len(got) == 0 {
		t.Error("gin preset lost its binding tag key")
	}

	// The CLI loader over a framework preset must also keep the saved empty
	// lists empty rather than restoring the preset.
	path := writeConfig(t, string(y))
	loaded, err := LoadAPISpecConfigOnto(path, DefaultGinConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.Framework.ValidateTags) != 0 {
		t.Errorf("loaded empty validateTags gave %v, want none", loaded.Framework.ValidateTags)
	}
	loadedEcho, err := LoadAPISpecConfigOnto(path, DefaultEchoConfig())
	if err != nil {
		t.Fatalf("load echo: %v", err)
	}
	if len(loadedEcho.Framework.ErrorSentinels) != 0 {
		t.Errorf("loaded empty errorSentinels gave %d, want none", len(loadedEcho.Framework.ErrorSentinels))
	}
}

// TestEmptyCredentialReadListsSurviveSerialization guards the same
// omitted-versus-empty rule for all four credential-read lists. An omitted
// block keeps the framework preset; explicitly cleared lists are written as []
// by YAML and JSON, survive LoadAPISpecConfigOnto, and do not bring the preset
// lists back.
func TestEmptyCredentialReadListsSurviveSerialization(t *testing.T) {
	empty := APISpecConfig{Framework: FrameworkConfig{
		CredentialReads: CredentialReadConfig{
			Accessors:       CredentialAccessorList{},
			NameRegexes:     CredentialNameRegexList{},
			NamedReads:      CredentialAccessorList{},
			RefusalStatuses: CredentialRefusalStatusList{},
		},
	}}
	y, err := yaml.Marshal(empty)
	if err != nil {
		t.Fatalf("yaml marshal: %v", err)
	}
	for _, want := range []string{"accessors: []", "nameRegexes: []", "namedReads: []", "refusalStatuses: []"} {
		if !strings.Contains(string(y), want) {
			t.Errorf("YAML of explicit empty credential lists lacks %q:\n%s", want, y)
		}
	}
	j, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("json marshal: %v", err)
	}
	for _, want := range []string{`"accessors":[]`, `"nameRegexes":[]`, `"namedReads":[]`, `"refusalStatuses":[]`} {
		if !strings.Contains(string(j), want) {
			t.Errorf("JSON of explicit empty credential lists lacks %q: %s", want, j)
		}
	}

	var omitted APISpecConfig
	yOmitted, _ := yaml.Marshal(omitted)
	jOmitted, _ := json.Marshal(omitted)
	for _, text := range []string{string(yOmitted), string(jOmitted)} {
		if strings.Contains(text, "credentialReads") {
			t.Errorf("an omitted credentialReads block was written instead of left absent: %s", text)
		}
	}

	// An explicitly empty field inside a credentialReads block decodes onto the
	// preset as empty while omitted sibling lists keep their preset values.
	gin := DefaultGinConfig().Framework
	if err := yaml.Unmarshal([]byte("credentialReads:\n  nameRegexes: []\n"), &gin); err != nil {
		t.Fatalf("yaml decode: %v", err)
	}
	if len(gin.CredentialReads.NameRegexes) != 0 {
		t.Errorf("explicit empty nameRegexes decoded onto gin gave %v, want none", gin.CredentialReads.NameRegexes)
	}
	if len(gin.CredentialReads.Accessors) == 0 {
		t.Error("an omitted accessors list lost gin's preset")
	}

	// The saved block replaces the whole preset with one custom accessor and
	// explicit empty sibling lists.
	path := writeConfig(t, `framework:
  replaceDefaults:
    - credentialReads.accessors
    - credentialReads.nameRegexes
    - credentialReads.namedReads
    - credentialReads.refusalStatuses
  credentialReads:
    accessors:
      - callRegex: ^HouseAuth$
    nameRegexes: []
    namedReads: []
    refusalStatuses: []
`)
	loaded, err := LoadAPISpecConfigOnto(path, DefaultGinConfig())
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	got := loaded.Framework.CredentialReads
	if len(got.Accessors) != 1 || got.Accessors[0].CallRegex != "^HouseAuth$" {
		t.Errorf("loaded accessors = %+v, want only the custom one", got.Accessors)
	}
	if len(got.NameRegexes) != 0 || len(got.NamedReads) != 0 || len(got.RefusalStatuses) != 0 {
		t.Errorf("loaded credentialReads = %+v, want explicit empty sibling lists", got)
	}
}

// A saved config names a list in replaceDefaults only when it drops an entry of
// the preset: a list that is absent, complete or only longer adds to it.
func TestMissingPresetLists(t *testing.T) {
	preset := DefaultChiConfig().Framework

	if got := MissingPresetLists(preset, preset); len(got) != 0 {
		t.Errorf("the preset itself lacks %v", got)
	}
	if got := MissingPresetLists(preset, FrameworkConfig{}); len(got) != 0 {
		t.Errorf("lists that were not given are named: %v", got)
	}

	longer := FrameworkConfig{RoutePatterns: append([]RoutePattern{{CallRegex: "^Mine$"}}, preset.RoutePatterns...)}
	if got := MissingPresetLists(preset, longer); len(got) != 0 {
		t.Errorf("a list with an added entry is named: %v", got)
	}

	shorter := FrameworkConfig{RoutePatterns: preset.RoutePatterns[1:]}
	shorter.RequestContext.BodyAccessors = []string{}
	want := []string{"requestContext.bodyAccessors", "routePatterns"}
	if got := MissingPresetLists(preset, shorter); !reflect.DeepEqual(got, want) {
		t.Errorf("lists missing an entry = %v, want %v", got, want)
	}

	// Loaded from a file that emptied it: named, and left out of the JSON.
	loaded := FrameworkConfig{ReplaceDefaults: []string{"requestContext.bodyAccessors"}}
	want = []string{"requestContext.bodyAccessors"}
	if got := MissingPresetLists(preset, loaded); !reflect.DeepEqual(got, want) {
		t.Errorf("lists named but not given = %v, want %v", got, want)
	}
}
