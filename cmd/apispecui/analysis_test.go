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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/insight"
	"github.com/ehabterra/apispec/internal/spec"
)

// TestAnalysisInfo covers what the Insight view is told about the run. The one
// case that matters beyond plumbing: a project that declares no entry points
// reports none at all, rather than a block of zeros. "The gate found nothing" and
// "there was nothing for the gate to find" are different statements, and only the
// second is true of an ordinary web service.
func TestAnalysisInfo(t *testing.T) {
	t.Run("no entrypoints declared", func(t *testing.T) {
		got := analysisInfo("chi", []string{"chi"}, spec.EntrypointStats{}, spec.ExpansionStats{})
		want := insight.AnalysisInfo{Frameworks: []string{"chi"}, Primary: "chi", Engine: "lazy"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("analysisInfo = %+v, want %+v", got, want)
		}
	})

	t.Run("entrypoints declared", func(t *testing.T) {
		got := analysisInfo("mux", []string{"mux", "gin"},
			spec.EntrypointStats{Declared: 53, Rooted: 1, AlreadyReachable: 0, NoRoutes: 52}, spec.ExpansionStats{})
		if got.Entrypoints == nil {
			t.Fatal("entrypoints not reported")
		}
		want := insight.EntrypointInfo{Declared: 53, Rooted: 1, AlreadyReachable: 0, NoRoutes: 52}
		if *got.Entrypoints != want {
			t.Errorf("entrypoints = %+v, want %+v", *got.Entrypoints, want)
		}
	})

	t.Run("the tracker engine is named", func(t *testing.T) {
		// One engine since issue #425, and the report still names it: a reader
		// of an exported report should not have to know which release made it.
		if got := analysisInfo("chi", nil, spec.EntrypointStats{}, spec.ExpansionStats{}); got.Engine != "lazy" {
			t.Errorf("engine = %q, want lazy", got.Engine)
		}
	})
}

// TestBuildAPISpecConfigKeepsEverySection guards the other half of the config
// round-trip: the editor may offer a section, but the server builds the config it
// hands to the engine, and a section it forgets to copy is silently dropped —
// edits appear to save and change nothing. This failed for entrypoints, security
// patterns, handler methods and response context before it was fixed.
func TestBuildAPISpecConfigKeepsEverySection(t *testing.T) {
	req := &GenerateRequest{
		Framework:           "chi",
		Naming:              spec.Naming{OperationID: "receiver-method", SchemaNames: "short"},
		Hosts:               []string{"api.example.com"},
		ExcludeTypeComments: true,
		Schema:              spec.SchemaConfig{RequiredFromJSONTags: true, NullableWhenNil: true},
		FrameworkConfig: &spec.FrameworkConfig{
			RoutePatterns:           []spec.RoutePattern{{CallRegex: "^Get$"}},
			RequestBodyPatterns:     []spec.RequestBodyPattern{{CallRegex: "^Decode$"}},
			ResponsePatterns:        []spec.ResponsePattern{{CallRegex: "^Encode$"}},
			ParamPatterns:           []spec.ParamPattern{{CallRegex: "^Param$", ParamIn: "path"}},
			MountPatterns:           []spec.MountPattern{{CallRegex: "^Mount$"}},
			SecurityPatterns:        []spec.SecurityPattern{{CallRegex: "^Use$", Scope: spec.SecurityScopeRouter}},
			EntrypointPatterns:      []spec.EntrypointPattern{{FieldRegex: "^Action$", RecvType: "example.com/cli.Command"}},
			HandlerInterfaceMethods: []string{"ServeHTTP"},
			UpgradePatterns:         []spec.UpgradePattern{{CallRegex: "^Hijack$", PkgRegex: `^example\.com/ws$`}},
			RequestContext:          spec.RequestContextConfig{TypeRegexes: []string{`^net/http\.\*Request$`}},
			ResponseContext:         spec.ResponseContextConfig{WriterTypeRegexes: []string{`^net/http\.ResponseWriter$`}},
		},
	}

	cfg, _, err := buildAPISpecConfig(req, t.TempDir())
	if err != nil {
		t.Fatalf("buildAPISpecConfig: %v", err)
	}

	fc := cfg.Framework
	checks := []struct {
		section string
		got     int
	}{
		{"routePatterns", len(fc.RoutePatterns)},
		{"requestBodyPatterns", len(fc.RequestBodyPatterns)},
		{"responsePatterns", len(fc.ResponsePatterns)},
		{"paramPatterns", len(fc.ParamPatterns)},
		{"mountPatterns", len(fc.MountPatterns)},
		{"securityPatterns", len(fc.SecurityPatterns)},
		{"entrypointPatterns", len(fc.EntrypointPatterns)},
		{"handlerInterfaceMethods", len(fc.HandlerInterfaceMethods)},
		{"upgradePatterns", len(fc.UpgradePatterns)},
		{"requestContext.typeRegexes", len(fc.RequestContext.TypeRegexes)},
		{"responseContext.writerTypeRegexes", len(fc.ResponseContext.WriterTypeRegexes)},
	}
	for _, c := range checks {
		if c.got != 1 {
			t.Errorf("%s: %d entries survived, want the 1 that was submitted", c.section, c.got)
		}
	}

	// Top-level choices the editor offers reach the engine too. All three were
	// dropped here once, so the UI always produced full names, host-prefixed
	// paths and type comments whatever was picked.
	if cfg.Naming.OperationID != "receiver-method" || cfg.Naming.SchemaNames != "short" {
		t.Errorf("naming = %+v, want receiver-method / short", cfg.Naming)
	}
	if len(cfg.Hosts) != 1 || cfg.Hosts[0] != "api.example.com" {
		t.Errorf("hosts = %v, want [api.example.com]", cfg.Hosts)
	}
	if !cfg.ExcludeTypeComments {
		t.Error("excludeTypeComments was dropped")
	}
	if !cfg.Schema.RequiredFromJSONTags || !cfg.Schema.NullableWhenNil {
		t.Errorf("schema = %+v, want both options on", cfg.Schema)
	}

	// The submitted values reach the engine as written, not merely in the right
	// count.
	if len(fc.EntrypointPatterns) == 1 && fc.EntrypointPatterns[0].FieldRegex != "^Action$" {
		t.Errorf("entrypoint fieldRegex = %q, want ^Action$", fc.EntrypointPatterns[0].FieldRegex)
	}
	if len(fc.UpgradePatterns) == 1 && fc.UpgradePatterns[0].CallRegex != "^Hijack$" {
		t.Errorf("upgrade callRegex = %q, want ^Hijack$", fc.UpgradePatterns[0].CallRegex)
	}
}

// TestBuildAPISpecConfigUpgradePatternsNilVsEmpty pins the two meanings an
// upgrade list can carry from the editor: omitted keeps the framework's seed,
// an explicit empty list switches upgrade detection off.
func TestBuildAPISpecConfigUpgradePatternsNilVsEmpty(t *testing.T) {
	omitted, _, err := buildAPISpecConfig(&GenerateRequest{Framework: "chi", FrameworkConfig: &spec.FrameworkConfig{}}, t.TempDir())
	if err != nil {
		t.Fatalf("buildAPISpecConfig: %v", err)
	}
	if len(omitted.Framework.UpgradePatterns) == 0 {
		t.Error("omitted upgradePatterns dropped the framework's seed")
	}

	empty, _, err := buildAPISpecConfig(&GenerateRequest{Framework: "chi", FrameworkConfig: &spec.FrameworkConfig{UpgradePatterns: []spec.UpgradePattern{}}}, t.TempDir())
	if err != nil {
		t.Fatalf("buildAPISpecConfig: %v", err)
	}
	if n := len(empty.Framework.UpgradePatterns); n != 0 {
		t.Errorf("explicit empty upgradePatterns kept %d seed entries, want 0", n)
	}
}

// TestBuildAPISpecConfigIgnoredHeaders pins what the editor's list of ignored
// request headers does (issue #1056): omitted keeps the framework's list, a
// list of names is the whole list, and an empty one documents every header.
func TestBuildAPISpecConfigIgnoredHeaders(t *testing.T) {
	build := func(names []string) []string {
		t.Helper()
		cfg, _, err := buildAPISpecConfig(&GenerateRequest{Framework: "chi", FrameworkConfig: &spec.FrameworkConfig{IgnoredHeaders: names}}, t.TempDir())
		if err != nil {
			t.Fatalf("buildAPISpecConfig: %v", err)
		}
		return cfg.Framework.IgnoredHeaders
	}
	if got := build(nil); !slices.Contains(got, "X-Forwarded-Proto") {
		t.Errorf("an omitted list gave %v, want the framework's list", got)
	}
	if got := build([]string{"X-Tenant-Trace"}); !slices.Equal(got, []string{"X-Tenant-Trace"}) {
		t.Errorf("a list from the editor gave %v, want it as sent", got)
	}
	if got := build([]string{}); len(got) != 0 {
		t.Errorf("an emptied list kept %v, want none", got)
	}
}

// TestUpgradePatternsEmptySurvivesSaveAndLoad follows an emptied upgrade list
// through every hop it takes outside one request: Save config renders it to
// YAML, Load config and Parse hand it back to the editor as JSON, and the
// editor posts it to the next Generate. Each hop must keep an explicit empty
// list apart from an omitted one, or upgrade detection the user switched off
// comes back with the framework's seed after one save and reload.
func TestUpgradePatternsEmptySurvivesSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	s := &UIServer{inputDir: dir}
	savePath := filepath.Join(dir, "apispec.yaml")

	// The editor's request, as the browser sends it.
	body := `{"framework":"chi","frameworkConfig":{"upgradePatterns":[]},"savePath":` + strconv.Quote(savePath) + `}`
	rec := httptest.NewRecorder()
	s.handleSaveConfig(rec, httptest.NewRequest(http.MethodPost, "/api/save-config", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("save-config: %d %s", rec.Code, rec.Body.String())
	}
	saved, err := os.ReadFile(savePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), "upgradePatterns: []") {
		t.Fatalf("saved config lost the empty upgrade list:\n%s", saved)
	}
	loaded, err := spec.LoadAPISpecConfigOnto(savePath, spec.DefaultConfigForFramework("chi"))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(loaded.Framework.UpgradePatterns); n != 0 {
		t.Errorf("CLI load of the saved config has %d upgrade patterns, want 0", n)
	}

	// Load config and Parse answer with JSON the editor keeps as its state
	// and sends back as frameworkConfig.
	editorState := func(t *testing.T, yamlDoc string) *spec.FrameworkConfig {
		t.Helper()
		path := filepath.Join(t.TempDir(), "c.yaml")
		if err := os.WriteFile(path, []byte(yamlDoc), 0o644); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		s.handleLoadConfig(rec, httptest.NewRequest(http.MethodGet, "/api/load-config?path="+url.QueryEscape(path), nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("load-config: %d %s", rec.Code, rec.Body.String())
		}
		var loaded struct {
			Config struct {
				Framework json.RawMessage `json:"framework"`
			} `json:"config"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &loaded); err != nil {
			t.Fatal(err)
		}

		parseBody, _ := json.Marshal(map[string]string{"yaml": yamlDoc})
		rec = httptest.NewRecorder()
		s.handleParseConfig(rec, httptest.NewRequest(http.MethodPost, "/api/parse-config", bytes.NewReader(parseBody)))
		if rec.Code != http.StatusOK {
			t.Fatalf("parse-config: %d %s", rec.Code, rec.Body.String())
		}
		var parsed struct {
			Framework json.RawMessage `json:"framework"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
			t.Fatal(err)
		}
		if string(parsed.Framework) != string(loaded.Config.Framework) {
			t.Errorf("parse-config framework %s differs from load-config %s", parsed.Framework, loaded.Config.Framework)
		}
		fc := &spec.FrameworkConfig{}
		if err := json.Unmarshal(loaded.Config.Framework, fc); err != nil {
			t.Fatal(err)
		}
		return fc
	}
	generated := func(t *testing.T, fc *spec.FrameworkConfig) int {
		t.Helper()
		cfg, _, err := buildAPISpecConfig(&GenerateRequest{Framework: "chi", FrameworkConfig: fc}, dir)
		if err != nil {
			t.Fatal(err)
		}
		return len(cfg.Framework.UpgradePatterns)
	}

	if n := generated(t, editorState(t, string(saved))); n != 0 {
		t.Errorf("reloading the saved config brought back %d upgrade patterns, want 0", n)
	}
	if n := generated(t, editorState(t, "framework:\n  upgradePatterns: []\n")); n != 0 {
		t.Errorf("a hand-written empty upgrade list reached Generate with %d patterns, want 0", n)
	}
	if n := generated(t, editorState(t, "framework:\n  validateTags: [binding]\n")); n == 0 {
		t.Error("a config that never names upgradePatterns lost the framework's seed")
	}
}

// TestTrackerLimitsResolved pins the rule that lets a client say nothing about
// limits and still get the engine's behaviour: a zero means "default", and a
// value is passed through. Without this the UI could only ever run at the
// defaults, which is not enough for a large project (issue #233).
func TestTrackerLimitsResolved(t *testing.T) {
	defaults := defaultTrackerLimits()

	if got := (TrackerLimits{}).resolved(); got != defaults {
		t.Errorf("an empty request resolved to %+v, want the defaults %+v", got, defaults)
	}

	// Every field is independent: raising one must not silently reset the rest.
	raised := TrackerLimits{MaxNodesPerTree: 2_000_000}.resolved()
	if raised.MaxNodesPerTree != 2_000_000 {
		t.Errorf("max nodes = %d, want the requested 2000000", raised.MaxNodesPerTree)
	}
	if raised.MaxNodesPerRoute != defaults.MaxNodesPerRoute ||
		raised.MaxChildrenPerNode != defaults.MaxChildrenPerNode ||
		raised.MaxRecursionDepth != defaults.MaxRecursionDepth ||
		raised.MaxArgsPerFunction != defaults.MaxArgsPerFunction ||
		raised.MaxNestedArgsDepth != defaults.MaxNestedArgsDepth ||
		raised.MaxInstancesPerKey != defaults.MaxInstancesPerKey {
		t.Errorf("raising one limit changed the others: %+v", raised)
	}

	// A negative is not a limit; it means the same as unset rather than "no
	// bound", which would turn a typo into an unbounded walk.
	if got := (TrackerLimits{MaxNodesPerTree: -5}).resolved(); got.MaxNodesPerTree != defaults.MaxNodesPerTree {
		t.Errorf("negative max nodes = %d, want the default", got.MaxNodesPerTree)
	}

	// The two node budgets are independent: raising a route's DETAIL allowance
	// must not touch the budget that FINDS routes, or the UI would reproduce the
	// coupling #264 removed.
	perRoute := TrackerLimits{MaxNodesPerRoute: 5_000_000}.resolved()
	if perRoute.MaxNodesPerRoute != 5_000_000 {
		t.Errorf("max nodes per route = %d, want the requested 5000000", perRoute.MaxNodesPerRoute)
	}
	if perRoute.MaxNodesPerTree != defaults.MaxNodesPerTree {
		t.Errorf("raising the per-route budget changed the discovery budget to %d", perRoute.MaxNodesPerTree)
	}

	// The instance caps are independent too: a project bounding call diamonds
	// harder must not also cut the calls its response bodies are resolved from
	// (issue #224).
	perResponse := TrackerLimits{MaxInstancesPerKey: 25}.resolved()
	if perResponse.MaxInstancesPerKey != 25 {
		t.Errorf("max instances per key = %d, want the requested 25", perResponse.MaxInstancesPerKey)
	}
	if perResponse.MaxResponseInstancesPerKey != defaults.MaxResponseInstancesPerKey {
		t.Errorf("lowering the general instance cap changed the response cap to %d",
			perResponse.MaxResponseInstancesPerKey)
	}

	all := TrackerLimits{
		MaxNodesPerTree:            1,
		MaxNodesPerRoute:           7,
		MaxChildrenPerNode:         2,
		MaxArgsPerFunction:         3,
		MaxNestedArgsDepth:         4,
		MaxRecursionDepth:          5,
		MaxInstancesPerKey:         6,
		MaxResponseInstancesPerKey: 8,
	}
	if got := all.resolved(); got != all {
		t.Errorf("fully specified limits were altered: %+v, want %+v", got, all)
	}
}

// TestAnalysisInfoReportsTruncation covers what the Insight view is told when
// expansion stopped early — and that it says nothing when the walk finished,
// since an absent block is what "complete" means.
func TestAnalysisInfoReportsTruncation(t *testing.T) {
	finished := analysisInfo("chi", []string{"chi"}, spec.EntrypointStats{}, spec.ExpansionStats{NodesBuilt: 120, Limit: 50000})
	if finished.Expansion != nil {
		t.Errorf("a completed walk reported expansion %+v, want nothing", finished.Expansion)
	}

	cut := analysisInfo("chi", []string{"chi"}, spec.EntrypointStats{},
		spec.ExpansionStats{NodesBuilt: 50000, Limit: 50000, Truncated: true})
	if cut.Expansion == nil {
		t.Fatal("a truncated walk reported nothing")
	}
	if !cut.Expansion.Truncated || cut.Expansion.Limit != 50000 || cut.Expansion.NodesBuilt != 50000 {
		t.Errorf("expansion = %+v, want the truncation and its budget", *cut.Expansion)
	}
}
