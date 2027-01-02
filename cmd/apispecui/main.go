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
	"bufio"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/build"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ehabterra/apispec/internal/core"
	"github.com/ehabterra/apispec/internal/diagserver"
	"github.com/ehabterra/apispec/internal/engine"
	"github.com/ehabterra/apispec/internal/guard"
	"github.com/ehabterra/apispec/internal/insight"
	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/spec"
	pubspec "github.com/ehabterra/apispec/spec"
	"gopkg.in/yaml.v3"
)

//go:embed assets
var assets embed.FS

var (
	Version   = "0.0.1"
	Commit    = "unknown"
	GoVersion = "unknown"
	// BuildTime is the modification time of the running executable — the most
	// reliable signal for "is this the binary I just rebuilt?". A dev Version
	// is always "dev", so it can't reveal a stale binary; this can.
	BuildTime = "unknown"
)

func detectVersionInfo() {
	// Binary mtime: changes on every rebuild, so it exposes a stale binary
	// that "dev" never would (e.g. an IDE run-config launching an old path).
	if exe, err := os.Executable(); err == nil {
		if st, serr := os.Stat(exe); serr == nil {
			BuildTime = st.ModTime().Format(time.RFC3339)
		}
	}

	if Version != "0.0.1" {
		return
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.GoVersion != "" {
			GoVersion = info.GoVersion
		}
		if info.Main.Version != "" && info.Main.Version != "(devel)" {
			Version = info.Main.Version
		}
		hasVCS := false
		dirty := false
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				hasVCS = true
				if len(s.Value) >= 7 {
					Commit = s.Value[:7]
				} else {
					Commit = s.Value
				}
			case "vcs.modified":
				dirty = s.Value == "true"
			}
		}
		if dirty && !strings.Contains(Version, "+dirty") {
			Version += "+dirty"
		}
		if hasVCS && (Version == "0.0.1" || Version == "(devel)") {
			Version = "dev"
		}
	}
	if Version == "0.0.1" || Version == "(devel)" {
		Version = "dev"
	}
}

// supportedFrameworks lists frameworks the UI can pick from: every framework in
// the core registry that ships a default pattern config.
var supportedFrameworks = core.ConfigurableFrameworkNames()

// ServerConfig is the runtime config of the apispecui server.
type ServerConfig struct {
	Host        string
	Port        int
	InputDir    string
	ConfigFile  string
	Verbose     bool
	ShowVersion bool
	// Timeout bounds one generation or diagram analysis. Zero is the default
	// limit; negative is no limit.
	Timeout time.Duration
}

// DetectResponse is what GET /api/detect returns: information the UI needs
// to pre-fill the configuration form.
type DetectResponse struct {
	InputDir          string `json:"inputDir"`
	ModuleRoot        string `json:"moduleRoot"`
	ModulePath        string `json:"modulePath"`
	DetectedFramework string `json:"detectedFramework"`
	// DetectedFrameworks is every framework found, in first-seen order. The
	// first is the primary; the rest are merged as receiver-scoped views. The
	// UI shows the whole set because a project's primary is decided by
	// file-walk order (issue #212), so naming only the primary is misleading —
	// photoprism reports `mux` while serving gin.
	DetectedFrameworks  []string                       `json:"detectedFrameworks,omitempty"`
	SupportedFrameworks []string                       `json:"supportedFrameworks"`
	OpenAPIVersion      string                         `json:"openapiVersion"`
	Info                spec.Info                      `json:"info"`
	Servers             []spec.Server                  `json:"servers"`
	Security            []spec.SecurityRequirement     `json:"security"`
	SecuritySchemes     map[string]spec.SecurityScheme `json:"securitySchemes"`
	SecurityMappings    []spec.SecurityMapping         `json:"securityMappings"`
	Tags                []spec.Tag                     `json:"tags"`
	ExternalDocs        *spec.ExternalDocumentation    `json:"externalDocs"`
	Defaults            spec.Defaults                  `json:"defaults"`
	TypeMapping         []spec.TypeMapping             `json:"typeMapping"`
	ExternalTypes       []spec.ExternalType            `json:"externalTypes"`
	Naming              spec.Naming                    `json:"naming"`
	Hosts               []string                       `json:"hosts"`
	ExcludeTypeComments bool                           `json:"excludeTypeComments"`
	Schema              spec.SchemaConfig              `json:"schema"`

	// StrictCategories lists the quality gates a run can be held to, so the
	// UI offers exactly the engine's set rather than a copy that drifts.
	StrictCategories []string `json:"strictCategories"`

	// TrackerDefaults reports the engine's expansion limits so the UI can show
	// what a blank field means, rather than hardcoding numbers that would drift
	// from Go (issue #233).
	TrackerDefaults TrackerLimits       `json:"trackerDefaults"`
	Overrides       []spec.Override     `json:"overrides"`
	Include         spec.IncludeExclude `json:"include"`
	Exclude         spec.IncludeExclude `json:"exclude"`
	// Framework is the full default FrameworkConfig (route/requestBody/response/
	// param/mount patterns) for the detected framework — pre-filled so the UI
	// can render every pattern editor.
	Framework spec.FrameworkConfig `json:"frameworkConfig"`

	// SuggestedConfigPath is the path to an apispec.yaml-style config file found
	// in the project that parses as a real config. Empty when none is found or a
	// --config was already supplied. The UI suggests (but does not auto-apply) it.
	SuggestedConfigPath string `json:"suggestedConfigPath,omitempty"`
}

// ProjectRequest is what POST /api/project accepts.
type ProjectRequest struct {
	Dir string `json:"dir"`
}

// GenerateRequest is what the UI POSTs to /api/generate.
//
// Two modes:
//  1. Structured: framework defaults + form fields are merged into APISpecConfig.
//  2. Raw: when UseRawConfig is true, RawConfig (YAML text) is parsed directly
//     into APISpecConfig and used as-is. Use this to edit any field — including
//     framework patterns, method extraction rules, etc. — that the form doesn't
//     surface.
type GenerateRequest struct {
	Dir              string                         `json:"dir"`
	Framework        string                         `json:"framework"`
	OpenAPIVersion   string                         `json:"openapiVersion"`
	Info             spec.Info                      `json:"info"`
	Servers          []spec.Server                  `json:"servers"`
	Security         []spec.SecurityRequirement     `json:"security"`
	SecuritySchemes  map[string]spec.SecurityScheme `json:"securitySchemes"`
	SecurityMappings []spec.SecurityMapping         `json:"securityMappings"`
	Tags             []spec.Tag                     `json:"tags"`
	ExternalDocs     *spec.ExternalDocumentation    `json:"externalDocs"`
	Defaults         spec.Defaults                  `json:"defaults"`
	TypeMapping      []spec.TypeMapping             `json:"typeMapping"`
	ExternalTypes    []spec.ExternalType            `json:"externalTypes"`
	Overrides        []spec.Override                `json:"overrides"`
	Include          spec.IncludeExclude            `json:"include"`
	Exclude          spec.IncludeExclude            `json:"exclude"`
	Naming           spec.Naming                    `json:"naming"`
	Hosts            []string                       `json:"hosts"`
	// ExcludeTypeComments is the editor's "Include type comments" switch,
	// inverted: false (the zero value) keeps comments, as the CLI does.
	ExcludeTypeComments bool `json:"excludeTypeComments"`
	// Schema carries the schema-shaping options (requiredFromJSONTags,
	// nullableWhenNil) the config file accepts under `schema:`.
	Schema spec.SchemaConfig `json:"schema"`

	// Strict is the CLI's --strict, as the UI can express it: the categories a
	// run is held to. Empty means no gate. A run in the UI has no exit code, so
	// a failed gate is reported on the result (StrictFailed) rather than
	// refusing the document — the same "a gate decides a verdict, never a
	// document" rule the CLI follows.
	Strict []string `json:"strict"`

	// Analysis carries the CLI's package-selection switches. Every field is
	// optional and an unset one keeps the value the UI has always used.
	Analysis AnalysisOptions `json:"analysis"`

	// FrameworkConfig replaces the named framework's default extraction
	// patterns when set. Used by the per-pattern editors in the UI (Routes /
	// Request Body / Responses / Parameters / Groups). Empty slices fall back
	// to the framework defaults.
	FrameworkConfig *spec.FrameworkConfig `json:"frameworkConfig"`

	// Raw-YAML escape hatch for fields the structured form does not expose
	// or for users that just want to author the full APISpecConfig directly.
	UseRawConfig bool   `json:"useRawConfig"`
	RawConfig    string `json:"rawConfig"`

	// Limits bound tree expansion. Every field is optional: a zero keeps the
	// engine default. They are here because a project can be large enough that
	// the default budget stops expansion part-way through its routes, and the UI
	// had no way to raise it — gitea documents 5 paths at the default node limit
	// and 862 with it raised (issue #233).
	Limits TrackerLimits `json:"limits"`
}

// TrackerLimits mirrors the engine's traversal bounds, as the UI sends them.
// Zero means "use the engine default", so a client that knows nothing about
// limits sends nothing and gets today's behaviour.
type TrackerLimits struct {
	MaxNodesPerTree            int `json:"maxNodesPerTree,omitempty"`
	MaxNodesPerRoute           int `json:"maxNodesPerRoute,omitempty"`
	MaxChildrenPerNode         int `json:"maxChildrenPerNode,omitempty"`
	MaxArgsPerFunction         int `json:"maxArgsPerFunction,omitempty"`
	MaxNestedArgsDepth         int `json:"maxNestedArgsDepth,omitempty"`
	MaxRecursionDepth          int `json:"maxRecursionDepth,omitempty"`
	MaxInstancesPerKey         int `json:"maxInstancesPerKey,omitempty"`
	MaxResponseInstancesPerKey int `json:"maxResponseInstancesPerKey,omitempty"`
}

// AnalysisOptions mirrors the CLI's package-selection switches (--skip-cgo,
// --analyze-framework-dependencies, --auto-include-framework-packages,
// --auto-exclude-tests, --auto-exclude-mocks). Pointers, because the UI has
// always run with every one of them on: an omitted field must keep that, and
// only an explicit false may turn one off.
type AnalysisOptions struct {
	SkipCGOPackages              *bool `json:"skipCGOPackages,omitempty"`
	AnalyzeFrameworkDependencies *bool `json:"analyzeFrameworkDependencies,omitempty"`
	AutoIncludeFrameworkPackages *bool `json:"autoIncludeFrameworkPackages,omitempty"`
	AutoExcludeTests             *bool `json:"autoExcludeTests,omitempty"`
	AutoExcludeMocks             *bool `json:"autoExcludeMocks,omitempty"`
}

// on reports a switch's value, with an unset switch on.
func on(b *bool) bool { return b == nil || *b }

// defaultTrackerLimits is what the engine uses when the request says nothing. The
// UI shows these so a user can see what they are changing.
func defaultTrackerLimits() TrackerLimits {
	return TrackerLimits{
		MaxNodesPerTree:            engine.DefaultMaxNodesPerTree,
		MaxNodesPerRoute:           engine.DefaultMaxNodesPerRoute,
		MaxChildrenPerNode:         engine.DefaultMaxChildrenPerNode,
		MaxArgsPerFunction:         engine.DefaultMaxArgsPerFunction,
		MaxNestedArgsDepth:         engine.DefaultMaxNestedArgsDepth,
		MaxRecursionDepth:          engine.DefaultMaxRecursionDepth,
		MaxInstancesPerKey:         engine.DefaultMaxInstancesPerKey,
		MaxResponseInstancesPerKey: engine.DefaultMaxResponseInstancesPerKey,
	}
}

// resolved returns the limits with every unset field filled from the defaults.
func (l TrackerLimits) resolved() TrackerLimits {
	d := defaultTrackerLimits()
	if l.MaxNodesPerTree <= 0 {
		l.MaxNodesPerTree = d.MaxNodesPerTree
	}
	if l.MaxNodesPerRoute <= 0 {
		l.MaxNodesPerRoute = d.MaxNodesPerRoute
	}
	if l.MaxChildrenPerNode <= 0 {
		l.MaxChildrenPerNode = d.MaxChildrenPerNode
	}
	if l.MaxArgsPerFunction <= 0 {
		l.MaxArgsPerFunction = d.MaxArgsPerFunction
	}
	if l.MaxNestedArgsDepth <= 0 {
		l.MaxNestedArgsDepth = d.MaxNestedArgsDepth
	}
	if l.MaxRecursionDepth <= 0 {
		l.MaxRecursionDepth = d.MaxRecursionDepth
	}
	if l.MaxInstancesPerKey <= 0 {
		l.MaxInstancesPerKey = d.MaxInstancesPerKey
	}
	if l.MaxResponseInstancesPerKey <= 0 {
		l.MaxResponseInstancesPerKey = d.MaxResponseInstancesPerKey
	}
	return l
}

// GenerateResponse is the result of a successful generation.
type GenerateResponse struct {
	OK          bool      `json:"ok"`
	Framework   string    `json:"framework"`
	PathCount   int       `json:"pathCount"`
	GeneratedAt time.Time `json:"generatedAt"`
	DurationMs  int64     `json:"durationMs"`
	Message     string    `json:"message,omitempty"`
	// SkippedPackages lists in-module packages dropped because they failed to
	// type-check (usually the project doesn't build). When non-empty the spec
	// is likely incomplete — the UI surfaces this as a warning.
	SkippedPackages []engine.SkippedPackage `json:"skippedPackages,omitempty"`

	// UnresolvedSecurity lists auth middleware detected but not mapped to a
	// security scheme. The UI offers a picker to map each to a scheme, which is
	// persisted into securityMappings for the next generation.
	UnresolvedSecurity []spec.MiddlewareRef `json:"unresolvedSecurity,omitempty"`

	// Truncated reports that expansion stopped at the node budget rather than
	// because it was finished, so the spec is incomplete by an unknown amount.
	// NodeLimit is the budget it stopped AT, so it is set only alongside
	// Truncated: a completed run never stopped at one, and a number there would
	// read as a bound that was hit (CodeRabbit, PR #234).
	Truncated bool `json:"truncated,omitempty"`
	NodeLimit int  `json:"nodeLimit,omitempty"`

	// NothingMatched reports that the analysis walked a non-empty call graph and
	// matched no route registration in it — an unsupported router, an unmatched
	// wiring style, or filters that excluded the routing package. Without it,
	// "generated 0 paths" reads the same as a project that serves no HTTP
	// (issue #379).
	NothingMatched bool `json:"nothingMatched,omitempty"`

	// StrictFindings is every quality shortfall of the run, in every category,
	// whether or not a gate was asked for: they are read from state the engine
	// already recorded, so reporting them costs nothing. StrictFailed is set
	// when a finding falls in a category the request gated on.
	StrictFindings []StrictFindingJSON `json:"strictFindings,omitempty"`
	StrictGated    []string            `json:"strictGated,omitempty"`
	StrictFailed   bool                `json:"strictFailed,omitempty"`
}

// StrictFindingJSON is engine.StrictFinding with wire names.
type StrictFindingJSON struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
	Detail   string `json:"detail"`
}

// strictReport computes the findings for the response: all of them, plus
// whether any falls in a gated category.
func strictReport(gen *engine.Engine, gated []engine.StrictCategory) ([]StrictFindingJSON, bool) {
	want := make(map[engine.StrictCategory]bool, len(gated))
	for _, c := range gated {
		want[c] = true
	}
	var out []StrictFindingJSON
	failed := false
	for _, f := range gen.StrictFindings(engine.StrictCategories()) {
		out = append(out, StrictFindingJSON{Category: string(f.Category), Count: f.Count, Detail: f.Detail})
		if want[f.Category] {
			failed = true
		}
	}
	return out, failed
}

// UIServer holds shared state across requests.
type UIServer struct {
	cfg *ServerConfig

	mu          sync.RWMutex
	inputDir    string // current project directory; mutable from the UI
	currentSpec *pubspec.OpenAPISpec
	currentCfg  *spec.APISpecConfig
	currentMeta *metadata.Metadata // retained for the insight view (call-graph stats)
	// currentAnalysis describes HOW the last spec was produced — detected
	// frameworks, the tracker engine, what the entrypoint gate did. None of it is
	// recoverable from the spec, so the Insight view is served it from here.
	currentAnalysis insight.AnalysisInfo
	// currentFindings, currentNotDocumented and currentUnresolvedSecurity are what
	// the run that produced currentSpec left out: every strict finding, how many
	// registrations matched but have no operation, and the auth middleware that is
	// not mapped to a scheme. The Insight view is served them with the
	// report, so a page never shows one run's report beside another's findings.
	currentFindings           []StrictFindingJSON
	currentNotDocumented      int
	currentUnresolvedSecurity []spec.MiddlewareRef
	// currentRoot is the module root of that run, which a redacted export makes
	// source paths relative to.
	currentRoot string
	lastGen     time.Time
	lastErr     string

	// metaCache is keyed by absolute input dir. Cleared on project switch.
	metaCache map[string]*MetadataSummary

	// lastResult is the response of the most recent successful generation,
	// retained so a page refresh can restore the result (path count, unresolved
	// security, skipped packages) via /api/status without re-running anything.
	lastResult *GenerateResponse

	// diag serves the embedded call-graph / tracker-tree visualization.
	// Routes are mounted under /diagram (UI) and /api/diagram/* (API).
	diag *diagserver.Server

	// genRunning marks that an engine run is in flight (or still winding down
	// after a Stop). genEpoch tags each run so a stale/abandoned run can't
	// clobber a newer one's results or state — this is what lets a Force start
	// a fresh run even when the previous one is stuck in a phase that doesn't
	// honour cancellation promptly. genStopping/genStopAt record a Stop the
	// engine hasn't acted on yet so the UI can show "stopping… Ns" and offer a
	// Force. All guarded by mu.
	genRunning  bool
	genEpoch    uint64
	genStopping bool
	genStopAt   time.Time

	// genCancel cancels the in-flight generation, if any. Guarded by mu.
	genCancel context.CancelFunc

	// genPhase / genPhaseAt expose the most recent engine phase to the UI
	// via /api/generate/progress. Updated from the engine's OnPhase
	// callback so a long-running generate doesn't look frozen.
	genPhase   string
	genPhaseAt time.Time
}

func (s *UIServer) currentDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.inputDir
}

func (s *UIServer) setDir(d string) {
	s.mu.Lock()
	changed := s.inputDir != d
	s.inputDir = d
	s.metaCache = nil // invalidate metadata cache
	if changed {
		// Switching projects: the previous spec/result no longer applies, so a
		// refresh shouldn't restore another project's output.
		s.currentSpec = nil
		s.currentMeta = nil
		s.currentCfg = nil
		s.lastResult = nil
		s.lastGen = time.Time{}
		s.lastErr = ""
	}
	diag := s.diag
	s.mu.Unlock()

	// Propagate to the diagram server so its next request reloads metadata
	// against the new project directory.
	if diag != nil {
		diag.SetInputDir(d)
	}
}

func main() {
	detectVersionInfo()
	cfg := parseFlags()

	// Before anything binds a port or walks a directory: --version must work
	// in a sandbox with no project to analyse, which is exactly where the
	// Homebrew formula's test runs it.
	if cfg.ShowVersion {
		printVersion()
		return
	}

	diag := diagserver.New(&diagserver.Config{
		Host:                         cfg.Host,
		Port:                         cfg.Port,
		InputDir:                     cfg.InputDir,
		PageSize:                     100,
		MaxDepth:                     3,
		EnableCORS:                   true,
		CacheTimeout:                 5 * time.Minute,
		Verbose:                      cfg.Verbose,
		Timeout:                      cfg.Timeout,
		AnalyzeFrameworkDependencies: false,
		AutoIncludeFrameworkPackages: false,
		AutoExcludeTests:             true,
		AutoExcludeMocks:             true,
		DiagramType:                  "call-graph",
	})

	srv := &UIServer{cfg: cfg, inputDir: cfg.InputDir, diag: diag}

	mux := http.NewServeMux()
	mux.HandleFunc("/", srv.handleIndex)
	mux.Handle("/assets/", noCacheAssets(http.FileServer(http.FS(assets))))
	mux.HandleFunc("/swagger", srv.handleSwagger)
	mux.HandleFunc("/redoc", srv.handleRedoc)
	mux.HandleFunc("/scalar", srv.handleScalar)

	mux.HandleFunc("/api/detect", srv.handleDetect)
	mux.HandleFunc("/api/project", srv.handleProject)
	mux.HandleFunc("/api/default-framework", srv.handleDefaultFramework)
	mux.HandleFunc("/api/generate", srv.handleGenerate)
	mux.HandleFunc("/api/generate/progress", srv.handleGenerateProgress)
	mux.HandleFunc("/api/generate/cancel", srv.handleGenerateCancel)
	mux.HandleFunc("/api/status", srv.handleStatus)
	mux.HandleFunc("/api/spec.json", srv.handleSpecJSON)
	mux.HandleFunc("/api/spec.yaml", srv.handleSpecYAML)
	mux.HandleFunc("/api/config.yaml", srv.handleConfigYAML)
	mux.HandleFunc("/api/default-config.yaml", srv.handleDefaultConfigYAML)
	mux.HandleFunc("/api/render-config", srv.handleRenderConfig)
	mux.HandleFunc("/api/parse-config", srv.handleParseConfig)
	mux.HandleFunc("/api/load-config", srv.handleLoadConfig)
	mux.HandleFunc("/api/save-config", srv.handleSaveConfig)
	mux.HandleFunc("/api/browse", srv.handleBrowse)
	mux.HandleFunc("/api/insight/overview", srv.handleInsightOverview)
	mux.HandleFunc("/api/insight/endpoint", srv.handleInsightEndpoint)
	mux.HandleFunc("/api/insight/export", srv.handleInsightExport)
	mux.HandleFunc("/api/insight/source", srv.handleInsightSource)
	mux.HandleFunc("/api/metadata-summary", srv.handleMetadataSummary)
	mux.HandleFunc("/api/health", srv.handleHealth)

	// Mount the diagram server under /diagram (UI) and /api/diagram/* (API).
	// Use a namespaced health path to avoid colliding with anything else.
	diag.RegisterRoutes(mux, diagserver.RouteOptions{
		UIPath:     "/diagram",
		APIPrefix:  "/api/diagram",
		HealthPath: "/api/diagram/health",
	})

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	log.Printf("🛠  apispec-ui starting on http://%s", addr)
	log.Printf("🔖 version=%s commit=%s built=%s (go=%s)", Version, Commit, BuildTime, GoVersion)
	log.Printf("📁 Project: %s", cfg.InputDir)
	log.Printf("    Open http://%s in your browser to configure & preview", addr)
	log.Printf("    Call graph: http://%s/diagram", addr)

	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}

// printVersion mirrors apispec's --version output, so the two binaries report
// themselves the same way and the Homebrew formula can assert on it.
func printVersion() {
	detectVersionInfo()

	fmt.Printf("apispecui version: %s\n", Version)
	fmt.Printf("Commit: %s\n", Commit)
	fmt.Printf("Build time: %s\n", BuildTime)
	fmt.Printf("Go version: %s\n", GoVersion)
	fmt.Println(engine.CopyrightNotice)
	fmt.Println(engine.LicenseNotice)
}

func parseFlags() *ServerConfig {
	cfg := &ServerConfig{}
	flag.StringVar(&cfg.Host, "host", "localhost", "HTTP host to bind")
	flag.IntVar(&cfg.Port, "port", 8088, "HTTP port to listen on")
	flag.StringVar(&cfg.InputDir, "dir", ".", "Go project directory to analyze")
	flag.StringVar(&cfg.InputDir, "d", ".", "Shorthand for --dir")
	flag.StringVar(&cfg.ConfigFile, "config", "", "Optional initial APISpec config YAML to seed the UI")
	flag.StringVar(&cfg.ConfigFile, "c", "", "Shorthand for --config")
	flag.BoolVar(&cfg.Verbose, "verbose", false, "Verbose logging")
	flag.DurationVar(&cfg.Timeout, "timeout", guard.DefaultTimeout,
		"Stop an analysis that takes longer (negative: no limit)")
	flag.BoolVar(&cfg.ShowVersion, "version", false, "Show version information")
	flag.BoolVar(&cfg.ShowVersion, "V", false, "Shorthand for --version")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "apispec-ui: interactive web UI to configure and preview an OpenAPI spec\n\n")
		fmt.Fprintf(os.Stderr, "Usage: %s [flags]\n\nFlags:\n", os.Args[0])
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  %s -d ./examples/api -port 8088\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s -d . -c apispec.yaml\n", os.Args[0])
	}
	flag.Parse()
	// Neither tool takes a positional argument (the directory is --dir), and
	// the flag package stops at the first one, so it and everything after it
	// was dropped without a word. Launching with one has always worked, so
	// warn instead of refusing.
	if flag.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "%s: ignoring argument %q and everything after it; the project directory is --dir\n", "apispecui", flag.Arg(0))
	}

	abs, err := filepath.Abs(cfg.InputDir)
	if err == nil {
		cfg.InputDir = abs
	}
	return cfg
}

// --- helpers --------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("failed to encode JSON: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readAsset(name string) ([]byte, error) {
	return assets.ReadFile("assets/" + name)
}

// assetETag tags every embedded asset with the running build. embed.FS reports
// a zero ModTime, so http.FileServer ships JS/CSS with no Last-Modified, no
// ETag and no Cache-Control — leaving the browser to cache them heuristically
// and serve stale code after a rebuild. A build-derived ETag fixes both ends:
// the browser gets a fast 304 within a build, and the tag changes the instant
// a rebuild moves BuildTime, so a hard refresh is no longer needed.
func assetETag() string {
	return fmt.Sprintf("%q", Version+"-"+BuildTime)
}

// noCacheAssets wraps the asset file server to attach the build ETag and force
// revalidation. With the ETag set, ServeContent answers conditional requests
// (If-None-Match) with 304 automatically.
func noCacheAssets(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", assetETag())
		h.ServeHTTP(w, r)
	})
}

// defaultConfigForFramework returns the default APISpecConfig for the named
// framework, falling back to net/http.
func defaultConfigForFramework(name string) *spec.APISpecConfig {
	return spec.DefaultConfigForFramework(name)
}

// findModuleRoot walks up from start looking for a go.mod file.
func findModuleRoot(start string) (string, string) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return start, ""
	}
	for {
		gomod := filepath.Join(dir, "go.mod")
		if _, err := os.Stat(gomod); err == nil {
			return dir, readModulePath(gomod)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return start, ""
		}
		dir = parent
	}
}

func readModulePath(gomod string) string {
	f, err := os.Open(gomod)
	if err != nil {
		return ""
	}
	defer func() {
		err = f.Close()
		if err != nil {
			log.Printf("failed to close %s: %v", gomod, err)
		}
	}()
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module"))
		}
	}
	return ""
}

// --- handlers -------------------------------------------------------------

func (s *UIServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	body, err := readAsset("index.html")
	if err != nil {
		http.Error(w, "UI template missing", http.StatusInternalServerError)
		return
	}
	// The shell HTML is tiny and pins static asset URLs; always revalidate it
	// so a rebuilt UI is never masked by a cached entry point.
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(body)
}

func (s *UIServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"hasSpec":    s.currentSpec != nil,
		"lastGenAt":  s.lastGen,
		"lastError":  s.lastErr,
		"projectDir": s.inputDir,
		"version":    Version,
		"commit":     Commit,
		"buildTime":  BuildTime,
	})
}

// validateProjectDir resolves dir to an absolute path and confirms it exists
// and is a directory. Returns the abs path or an error message.
func validateProjectDir(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", fmt.Errorf("dir is empty")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("cannot resolve path: %w", err)
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("cannot stat path: %w", err)
	}
	if !st.IsDir() {
		return "", fmt.Errorf("not a directory: %s", abs)
	}
	return abs, nil
}

// buildDetectResponse runs framework detection on dir and builds the full
// pre-fill response (info, servers, security, full FrameworkConfig, etc.)
// using either an explicitly-loaded config file or the framework defaults.
func (s *UIServer) buildDetectResponse(dir string) DetectResponse {
	root, modPath := findModuleRoot(dir)

	// Compose exactly what the engine composes: the primary's config plus every
	// other detected framework as a receiver-scoped view plus the net/http
	// surface. Using the primary alone is what made a real project document zero
	// routes here while the CLI documented all of them — photoprism's primary is
	// `mux` (one dummy file imports gorilla/mux and sorts first, issue #212) but
	// every route it serves is gin.
	composed, frameworks, cerr := engine.ComposeFrameworkConfig(root)
	framework := "net/http"
	if cerr == nil && len(frameworks) > 0 {
		framework = frameworks[0]
	}

	base := composed
	if base == nil {
		base = defaultConfigForFramework(framework)
	}
	// Layer the file over the composed preset, as the CLI does, so the file's
	// framework block adds to the framework's lists unless it names them in
	// replaceDefaults (issue #1063).
	if s.cfg.ConfigFile != "" {
		if loaded, lerr := spec.LoadAPISpecConfigOnto(s.cfg.ConfigFile, base); lerr == nil {
			base = loaded
		} else {
			if s.cfg.Verbose {
				log.Printf("could not load --config %s: %v", s.cfg.ConfigFile, lerr)
			}
			// Loading modifies base in place before validation can fail, so a
			// rejected file would still seed part of its config. Re-compose an
			// untouched preset for the response.
			if fresh, _, ferr := engine.ComposeFrameworkConfig(root); ferr == nil && fresh != nil {
				base = fresh
			} else {
				base = defaultConfigForFramework(framework)
			}
		}
	}

	if base.Info.Title == "" {
		title := filepath.Base(modPath)
		if title == "" || title == "." {
			title = filepath.Base(root)
		}
		base.Info.Title = title + " API"
	}
	if base.Info.Version == "" {
		base.Info.Version = "1.0.0"
	}
	if len(base.Servers) == 0 {
		base.Servers = []spec.Server{
			{URL: "http://localhost:8080", Description: "Local development"},
		}
	}

	// Suggest an apispec.yaml-style config found in the project — but only when
	// the operator didn't already pass one via --config.
	suggested := ""
	if s.cfg.ConfigFile == "" {
		suggested = findSuggestedConfig(dir, root)
	}

	return DetectResponse{
		TrackerDefaults:     defaultTrackerLimits(),
		InputDir:            dir,
		ModuleRoot:          root,
		ModulePath:          modPath,
		DetectedFramework:   framework,
		DetectedFrameworks:  frameworks,
		SupportedFrameworks: supportedFrameworks,
		OpenAPIVersion:      "3.1.0",
		Info:                base.Info,
		Servers:             base.Servers,
		Security:            base.Security,
		SecuritySchemes:     base.SecuritySchemes,
		SecurityMappings:    base.SecurityMappings,
		Tags:                base.Tags,
		ExternalDocs:        base.ExternalDocs,
		Defaults:            base.Defaults,
		TypeMapping:         base.TypeMapping,
		ExternalTypes:       base.ExternalTypes,
		Naming:              base.Naming,
		Hosts:               base.Hosts,
		ExcludeTypeComments: base.ExcludeTypeComments,
		Schema:              base.Schema,
		StrictCategories:    engine.StrictCategoryNames(),
		Overrides:           base.Overrides,
		Include:             base.Include,
		Exclude:             base.Exclude,
		Framework:           base.Framework,
		SuggestedConfigPath: suggested,
	}
}

// suggestedConfigNames are the conventional apispec config filenames, in
// priority order, looked up in the project dir and the module root.
var suggestedConfigNames = []string{"apispec.yaml", "apispec.yml", ".apispec.yaml", ".apispec.yml"}

// findSuggestedConfig returns the first conventional config file under dir or
// the module root that parses as a real apispec config, or "" if none.
func findSuggestedConfig(dir, root string) string {
	seen := map[string]bool{}
	for _, base := range []string{dir, root} {
		if base == "" || seen[base] {
			continue
		}
		seen[base] = true
		for _, name := range suggestedConfigNames {
			path := filepath.Join(base, name)
			if st, err := os.Stat(path); err != nil || st.IsDir() {
				continue
			}
			if looksLikeAPISpecConfig(path) {
				return path
			}
		}
	}
	return ""
}

// looksLikeAPISpecConfig reports whether path loads as an apispec config and
// carries at least one meaningful section — so a stray empty/unrelated YAML
// isn't suggested.
func looksLikeAPISpecConfig(path string) bool {
	cfg, err := spec.LoadAPISpecConfig(path)
	if err != nil || cfg == nil {
		return false
	}
	fw := cfg.Framework
	ie := func(x spec.IncludeExclude) bool {
		return len(x.Files) > 0 || len(x.Packages) > 0 || len(x.Functions) > 0 || len(x.Types) > 0
	}
	return cfg.Info.Title != "" ||
		len(fw.RoutePatterns) > 0 ||
		len(fw.RequestBodyPatterns) > 0 ||
		len(fw.ResponsePatterns) > 0 ||
		len(fw.ParamPatterns) > 0 ||
		len(fw.MountPatterns) > 0 ||
		len(fw.SecurityPatterns) > 0 ||
		len(cfg.SecurityMappings) > 0 ||
		len(cfg.TypeMapping) > 0 ||
		len(cfg.ExternalTypes) > 0 ||
		len(cfg.Overrides) > 0 ||
		// Sections the UI also surfaces in DetectResponse — a config that only
		// sets these is still meaningful and worth suggesting.
		len(cfg.Servers) > 0 ||
		len(cfg.Security) > 0 ||
		len(cfg.SecuritySchemes) > 0 ||
		len(cfg.Tags) > 0 ||
		cfg.ExternalDocs != nil ||
		cfg.Defaults != (spec.Defaults{}) ||
		ie(cfg.Include) ||
		ie(cfg.Exclude)
}

func (s *UIServer) handleDetect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	writeJSON(w, http.StatusOK, s.buildDetectResponse(s.currentDir()))
}

// handleProject switches the active project directory (validating it exists)
// and returns a fresh DetectResponse so the UI can rebuild the form from
// the new project's go.mod and detected framework.
func (s *UIServer) handleProject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req ProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	abs, err := validateProjectDir(req.Dir)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.setDir(abs)
	log.Printf("📁 Project switched to: %s", abs)
	writeJSON(w, http.StatusOK, s.buildDetectResponse(abs))
}

// handleDefaultFramework returns just the FrameworkConfig (route/request/
// response/param/mount patterns) for a named framework. Used by the UI to
// reload the pattern editors when the user changes the framework selector.
// The named framework leads, but every framework detected in the project still
// merges in as a scoped view, so picking one does not drop the routes of the
// others (issue #1063).
func (s *UIServer) handleDefaultFramework(w http.ResponseWriter, r *http.Request) {
	fw := r.URL.Query().Get("framework")
	if fw == "" {
		fw = "net/http"
	}
	cfg := defaultConfigForFramework(fw)
	if composed, _, err := engine.ComposeFrameworkConfigWithPrimary(s.currentDir(), fw); err == nil && composed != nil {
		cfg = composed
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"framework":       fw,
		"frameworkConfig": cfg.Framework,
	})
}

func (s *UIServer) handleGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}

	// force=1 supersedes an in-flight (or stuck-stopping) run — see the gate
	// below. Read it before parsing the body so a malformed body still reports
	// a body error rather than silently blocking.
	force := r.URL.Query().Get("force") == "1" || r.URL.Query().Get("force") == "true"

	var req GenerateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}

	// An unspecified framework means "detect it", not net/http: defaulting to
	// the stdlib made a gin or chi project analysed with net/http patterns and
	// documented as empty. buildAPISpecConfig fills it in from detection.
	if req.OpenAPIVersion == "" {
		req.OpenAPIVersion = "3.1.0"
	}

	// Resolve and validate the project dir before touching anything else.
	// Falls back to the currently-selected dir when the request omits it
	// (older clients, programmatic callers).
	dir := strings.TrimSpace(req.Dir)
	if dir == "" {
		dir = s.currentDir()
	}
	abs, err := validateProjectDir(dir)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project dir: "+err.Error())
		return
	}
	s.setDir(abs)

	apiCfg, detectedFrameworks, err := buildAPISpecConfig(&req, s.currentDir())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Refused up front, as the CLI refuses a misspelt --strict: a gate that
	// silently ignored an unknown category would pass runs it should fail.
	var strictGated []engine.StrictCategory
	if len(req.Strict) > 0 {
		strictGated, err = engine.ParseStrictCategories(strings.Join(req.Strict, ","))
		if err != nil {
			writeError(w, http.StatusBadRequest, "strict: "+err.Error())
			return
		}
	}

	// Serialize generates. A second request that arrives while one is in
	// flight (or while a stopped run is still winding down) gets a clear 409
	// instead of stacking another full engine run — UNLESS it passes ?force=1,
	// which cancels and abandons the in-flight run (its results are discarded
	// via the epoch check) and starts fresh. Force is the escape hatch when the
	// engine is wedged in a phase that doesn't honour cancellation promptly.
	// The gate sits after request parsing/validation so a bad request never
	// claims the run slot.
	start := time.Now()
	genCtx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.genRunning {
		if !force {
			stopping := s.genStopping
			var sinceMs int64
			if stopping && !s.genStopAt.IsZero() {
				sinceMs = time.Since(s.genStopAt).Milliseconds()
			}
			s.mu.Unlock()
			cancel()
			writeJSON(w, http.StatusConflict, map[string]interface{}{
				"error":    "a generation is in progress (or stopping) — try again in a moment",
				"stopping": stopping,
				"sinceMs":  sinceMs,
				"canForce": true,
			})
			return
		}
		// Force: cancel and abandon the in-flight run. We do NOT wait for it —
		// the epoch bump below makes its eventual result a no-op.
		if s.genCancel != nil {
			s.genCancel()
		}
	}
	s.genEpoch++
	epoch := s.genEpoch
	s.lastErr = "" // an earlier run's failure says nothing about this one
	s.genRunning = true
	s.genStopping = false
	s.genStopAt = time.Time{}
	// Reset progress so stale phase strings from a previous run don't leak in.
	s.genPhase = "loading packages…"
	s.genPhaseAt = time.Now()
	s.genCancel = cancel
	s.mu.Unlock()

	limits := req.Limits.resolved()
	engCfg := &engine.EngineConfig{
		Context:                      genCtx,
		Timeout:                      s.cfg.Timeout,
		InputDir:                     s.currentDir(),
		Title:                        req.Info.Title,
		APIVersion:                   req.Info.Version,
		Description:                  req.Info.Description,
		OpenAPIVersion:               req.OpenAPIVersion,
		APISpecConfig:                apiCfg,
		MaxNodesPerTree:              limits.MaxNodesPerTree,
		MaxNodesPerRoute:             limits.MaxNodesPerRoute,
		MaxChildrenPerNode:           limits.MaxChildrenPerNode,
		MaxArgsPerFunction:           limits.MaxArgsPerFunction,
		MaxNestedArgsDepth:           limits.MaxNestedArgsDepth,
		MaxRecursionDepth:            limits.MaxRecursionDepth,
		MaxInstancesPerKey:           limits.MaxInstancesPerKey,
		MaxResponseInstancesPerKey:   limits.MaxResponseInstancesPerKey,
		SkipCGOPackages:              on(req.Analysis.SkipCGOPackages),
		AnalyzeFrameworkDependencies: on(req.Analysis.AnalyzeFrameworkDependencies),
		AutoIncludeFrameworkPackages: on(req.Analysis.AutoIncludeFrameworkPackages),
		AutoExcludeTests:             on(req.Analysis.AutoExcludeTests),
		AutoExcludeMocks:             on(req.Analysis.AutoExcludeMocks),
		Verbose:                      s.cfg.Verbose,
		OnPhase: func(phase string, elapsed time.Duration) {
			// Pushed by the engine at each major phase boundary. The UI
			// polls /api/generate/progress to surface this as the live
			// "what is it doing right now?" hint.
			s.mu.Lock()
			s.genPhase = phase
			s.genPhaseAt = time.Now()
			s.mu.Unlock()
		},
	}
	if req.Info.Contact != nil {
		engCfg.ContactName = req.Info.Contact.Name
		engCfg.ContactURL = req.Info.Contact.URL
		engCfg.ContactEmail = req.Info.Contact.Email
	}
	if req.Info.License != nil {
		engCfg.LicenseName = req.Info.License.Name
		engCfg.LicenseURL = req.Info.License.URL
	}

	gen := engine.NewEngine(engCfg)

	// Run the engine in a goroutine so a Stop can unblock the request
	// immediately. The engine still honours genCtx and exits at its next
	// checkpoint. finishRun clears the run slot only if this run is still the
	// current epoch — a Force may have superseded it, in which case the stale
	// run must touch nothing.
	type genResult struct {
		out  *pubspec.OpenAPISpec
		meta *metadata.Metadata
		err  error
	}
	finishRun := func() {
		s.mu.Lock()
		if s.genEpoch == epoch {
			s.genRunning = false
			s.genStopping = false
			s.genStopAt = time.Time{}
			s.genCancel = nil
			s.genPhase = ""
		}
		s.mu.Unlock()
	}
	// superseded reports whether a Force has started a newer run, making this
	// one's results stale.
	superseded := func() bool {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.genEpoch != epoch
	}
	done := make(chan genResult, 1)
	go func() {
		out, err := gen.GenerateOpenAPI()
		var m *metadata.Metadata
		if err == nil {
			m = gen.GetMetadata()
		}
		done <- genResult{out, m, err}
	}()

	select {
	case <-genCtx.Done():
		// Stop requested (or this run was superseded by a Force). Respond now;
		// drain the engine goroutine in the background and clear the run slot
		// when it actually exits.
		s.mu.Lock()
		if s.genEpoch == epoch {
			s.genStopping = true
			s.genStopAt = time.Now()
			s.genPhase = "stopping…"
		}
		s.mu.Unlock()
		go func() {
			<-done
			cancel()
			finishRun()
		}()
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "cancelled": true, "message": "generation stopped"})
		return

	case res := <-done:
		// Asked before cancel, which would make every failed run look stopped.
		cancelled := genCtx.Err() != nil
		cancel()
		// If a Force superseded this run, discard its results untouched — the
		// newer run owns the shared state and the client reply.
		if superseded() {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "cancelled": true, "message": "superseded by a newer generation"})
			return
		}
		defer finishRun()

		if res.err != nil {
			s.mu.Lock()
			s.genPhase = ""
			failure := res.err.Error()
			var stopped *guard.Error
			if errors.As(res.err, &stopped) && stopped.Reason == guard.TimeLimit {
				failure += ". --timeout raises the limit"
			}
			if !cancelled {
				s.lastErr = failure
			}
			s.mu.Unlock()
			if cancelled {
				writeJSON(w, http.StatusOK, map[string]any{"ok": false, "cancelled": true, "message": "generation stopped"})
				return
			}
			writeError(w, http.StatusInternalServerError, "generation failed: "+failure)
			return
		}

		out := res.out
		genMeta := res.meta
		var summary *MetadataSummary
		if genMeta != nil {
			summary = summarizeMetadata(genMeta, gen.ModuleRoot())
		}

		expansion := gen.GetExpansionStats()
		findings, strictFailed := strictReport(gen, strictGated)
		now := time.Now()
		s.mu.Lock()
		s.currentSpec = out
		s.currentCfg = apiCfg
		s.currentMeta = genMeta
		s.currentAnalysis = analysisInfo(req.Framework, detectedFrameworks, gen.GetEntrypointStats(), expansion)
		s.currentFindings = findings
		s.currentRoot = gen.ModuleRoot()
		s.currentNotDocumented = len(gen.GetUnresolvedPaths())
		s.currentUnresolvedSecurity = gen.GetUnresolvedSecurity()
		s.lastGen = now
		s.lastErr = ""
		s.genPhase = ""
		if summary != nil {
			if s.metaCache == nil {
				s.metaCache = make(map[string]*MetadataSummary)
			}
			s.metaCache[s.inputDir] = summary
		}
		s.mu.Unlock()

		skipped := gen.SkippedPackages()
		msg := ""
		if len(skipped) > 0 {
			// Naming the first package and what went wrong with it is the whole
			// value of the message: a count alone leaves the user to guess
			// whether the project has a syntax error or a missing dependency
			// (issue #237).
			msg = fmt.Sprintf("%d package(s) skipped — the spec is incomplete. %s %s: %s. Ensure the project builds (go build ./...).",
				len(skipped), skipped[0].Package, skipped[0].Kind, skipped[0].Reason)
		}
		if expansion.Truncated {
			// The failure mode this guards against is a run that LOOKS fine: the
			// routes simply stop, with no error anywhere (issue #233).
			trunc := fmt.Sprintf("Expansion stopped at the %d-node limit, so routes beyond that point are missing. Raise 'Max nodes' under Analysis limits and generate again.", expansion.Limit)
			if msg != "" {
				msg += " "
			}
			msg += trunc
		}
		if unresolved := gen.GetUnresolvedPaths(); len(unresolved) > 0 {
			// Same class of silent shortfall: the registration matched and the
			// handler is known, but its path is built at runtime, so there is no
			// operation to show and nothing in the document to say so (#428).
			where := unresolved[0].Position
			if where == "" {
				where = unresolved[0].Handler
			}
			line := fmt.Sprintf("%d registration(s) build their path at runtime, or take their verbs from a variable that may change, and are not documented (first at %s). Register those paths and verbs statically to include them.",
				len(unresolved), where)
			if msg != "" {
				msg += " "
			}
			msg += line
		}
		resp := GenerateResponse{
			OK:                 true,
			Framework:          req.Framework,
			PathCount:          len(out.Paths),
			GeneratedAt:        now,
			DurationMs:         time.Since(start).Milliseconds(),
			Message:            msg,
			SkippedPackages:    skipped,
			UnresolvedSecurity: gen.GetUnresolvedSecurity(),
			Truncated:          expansion.Truncated,
			NothingMatched:     gen.GetRouteDiscovery().NothingMatched(),
		}
		if expansion.Truncated {
			resp.NodeLimit = expansion.Limit
		}
		resp.StrictFindings, resp.StrictFailed = findings, strictFailed
		for _, c := range strictGated {
			resp.StrictGated = append(resp.StrictGated, string(c))
		}
		// Retain for /api/status so a page refresh can restore this result.
		s.mu.Lock()
		s.lastResult = &resp
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, resp)
		return
	}
}

// handleGenerateProgress returns the most-recent engine phase label and how
// long it has been running. The UI polls this once a second during a
// generate so users can see *which* stage is slow instead of staring at a
// frozen-looking spinner.
func (s *UIServer) handleGenerateProgress(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	phase := s.genPhase
	at := s.genPhaseAt
	inFlight := s.genRunning
	stopping := s.genStopping
	stopAt := s.genStopAt
	s.mu.RUnlock()

	var sinceMs int64
	if !at.IsZero() {
		sinceMs = time.Since(at).Milliseconds()
	}
	// How long a Stop has been pending without the engine honouring it — the UI
	// uses this to escalate from "stopping…" to offering a Force.
	var stoppingMs int64
	if stopping && !stopAt.IsZero() {
		stoppingMs = time.Since(stopAt).Milliseconds()
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"phase":      phase,
		"sinceMs":    sinceMs,
		"inFlight":   inFlight,
		"stopping":   stopping,
		"stoppingMs": stoppingMs,
	})
}

// handleStatus returns the full server-side generation state so a freshly
// loaded (or refreshed) page can reattach to a run still in flight and restore
// the last result without re-running anything. The engine runs detached from
// the originating request, so a refresh never interrupts it.
func (s *UIServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	phase := s.genPhase
	at := s.genPhaseAt
	running := s.genRunning
	stopping := s.genStopping
	stopAt := s.genStopAt
	hasSpec := s.currentSpec != nil
	lastGen := s.lastGen
	lastErr := s.lastErr
	dir := s.inputDir
	result := s.lastResult
	s.mu.RUnlock()

	var sinceMs, stoppingMs int64
	if !at.IsZero() {
		sinceMs = time.Since(at).Milliseconds()
	}
	if stopping && !stopAt.IsZero() {
		stoppingMs = time.Since(stopAt).Milliseconds()
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"running":         running,
		"stopping":        stopping,
		"phase":           phase,
		"sinceMs":         sinceMs,
		"stoppingMs":      stoppingMs,
		"hasSpec":         hasSpec,
		"lastGenAt":       lastGen,
		"lastError":       lastErr,
		"projectDir":      dir,
		"trackerDefaults": defaultTrackerLimits(),
		"result":          result, // nil until the first successful generation
	})
}

// handleGenerateCancel stops the in-flight generation, if any. The
// engine aborts at its next phase boundary (or immediately during the
// cancellable package-load phase), the generate handler returns a
// "stopped" result, and a new generation can then be started.
func (s *UIServer) handleGenerateCancel(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	cancel := s.genCancel
	s.mu.Unlock()
	if cancel == nil {
		writeError(w, http.StatusConflict, "no generation in progress")
		return
	}
	cancel()
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "cancelling": true})
}

func (s *UIServer) handleSpecJSON(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cur := s.currentSpec
	s.mu.RUnlock()
	if cur == nil {
		writeError(w, http.StatusNotFound, "no spec generated yet — POST /api/generate first")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cur); err != nil {
		log.Printf("failed to encode spec JSON: %v", err)
	}
}

func (s *UIServer) handleSpecYAML(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cur := s.currentSpec
	s.mu.RUnlock()
	if cur == nil {
		writeError(w, http.StatusNotFound, "no spec generated yet")
		return
	}
	w.Header().Set("Content-Type", "application/x-yaml; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(cur); err != nil {
		log.Printf("failed to encode spec YAML: %v", err)
	}
	_ = enc.Close()
}

func (s *UIServer) handleConfigYAML(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	cur := s.currentCfg
	s.mu.RUnlock()
	if cur == nil {
		writeError(w, http.StatusNotFound, "no config — generate a spec first")
		return
	}
	w.Header().Set("Content-Type", "application/x-yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=apispec.yaml")
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(cur); err != nil {
		log.Printf("failed to encode config YAML: %v", err)
	}
	_ = enc.Close()
}

// --- browse + metadata helpers --------------------------------------------

// BrowseEntry is a single subdirectory in a browse listing.
type BrowseEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	HasGoMod bool   `json:"hasGoMod"`
	Dir      bool   `json:"dir"` // false for files (only listed when files filter is set)
}

// BrowseResponse is the result of GET /api/browse.
type BrowseResponse struct {
	Path     string        `json:"path"`     // resolved absolute path
	Parent   string        `json:"parent"`   // parent dir, empty at filesystem root
	HasGoMod bool          `json:"hasGoMod"` // true if Path itself has a go.mod
	Entries  []BrowseEntry `json:"entries"`
}

// handleBrowse lists subdirectories of `?path=...` so the UI can offer a
// folder picker. Hidden directories (.git, .vscode, …) are skipped.
func (s *UIServer) handleBrowse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	p := r.URL.Query().Get("path")
	if strings.TrimSpace(p) == "" {
		if home, err := os.UserHomeDir(); err == nil {
			p = home
		} else {
			p = "/"
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad path: "+err.Error())
		return
	}
	st, err := os.Stat(abs)
	if err != nil {
		writeError(w, http.StatusBadRequest, "cannot stat: "+err.Error())
		return
	}
	if !st.IsDir() {
		writeError(w, http.StatusBadRequest, "not a directory: "+abs)
		return
	}

	dirEntries, err := os.ReadDir(abs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "read failed: "+err.Error())
		return
	}

	// Optional file listing: ?files=yaml also returns *.yaml/*.yml files
	// (selectable in the config open/save dialogs). Default is dirs-only.
	wantYAML := r.URL.Query().Get("files") == "yaml"

	var out []BrowseEntry
	for _, e := range dirEntries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(abs, name)
		if e.IsDir() {
			_, gerr := os.Stat(filepath.Join(full, "go.mod"))
			out = append(out, BrowseEntry{
				Name:     name,
				Path:     full,
				HasGoMod: gerr == nil,
				Dir:      true,
			})
			continue
		}
		if wantYAML {
			ln := strings.ToLower(name)
			if strings.HasSuffix(ln, ".yaml") || strings.HasSuffix(ln, ".yml") {
				out = append(out, BrowseEntry{Name: name, Path: full})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		// directories before files; projects (with go.mod) float to the
		// top of the directories; then alpha within each group.
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		if out[i].Dir && out[i].HasGoMod != out[j].HasGoMod {
			return out[i].HasGoMod
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})

	parent := filepath.Dir(abs)
	if parent == abs {
		parent = ""
	}
	_, gerr := os.Stat(filepath.Join(abs, "go.mod"))

	writeJSON(w, http.StatusOK, BrowseResponse{
		Path:     abs,
		Parent:   parent,
		HasGoMod: gerr == nil,
		Entries:  out,
	})
}

// MetadataSummary surfaces just enough of the analyzed project to drive
// autocomplete/suggestion UI. It is intentionally lightweight — we don't
// ship the full call graph or string pool to the browser.
type MetadataSummary struct {
	ModuleRoot   string   `json:"moduleRoot"`
	ModulePath   string   `json:"modulePath"`
	Packages     []string `json:"packages"`     // analyzed packages (incl. third-party in scope)
	UserPackages []string `json:"userPackages"` // subset prefixed by ModulePath
	Functions    []string `json:"functions"`    // qualified `pkg.Func` (top-level)
	Methods      []string `json:"methods"`      // qualified `pkg.(Receiver).Method`
	Types        []string `json:"types"`        // qualified `pkg.Type`
	Imports      []string `json:"imports"`      // import paths NOT in user module (third-party)
}

// handleMetadataSummary returns the metadata summary that was extracted as a
// side-effect of the most recent successful /api/generate. We deliberately do
// NOT run a separate analysis pass here — running the engine twice (once for
// the OpenAPI spec, once for the suggestions) doubles the wall-clock cost on
// every project change. Generate writes the cache; this endpoint just reads.
func (s *UIServer) handleMetadataSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	dir := s.currentDir()

	s.mu.RLock()
	cached, ok := s.metaCache[dir]
	s.mu.RUnlock()
	if !ok {
		writeError(w, http.StatusNotFound,
			"no metadata yet — click Generate to analyze the project (suggestions populate after the first run)")
		return
	}
	writeJSON(w, http.StatusOK, cached)
}

// summarizeMetadata flattens *metadata.Metadata into the summary the UI
// needs. Map keys (function names, type names, package paths) are already
// strings; only Method.Name/Receiver need StringPool resolution.
func summarizeMetadata(meta *metadata.Metadata, moduleRoot string) *MetadataSummary {
	out := &MetadataSummary{
		ModuleRoot: moduleRoot,
		ModulePath: meta.CurrentModulePath,
	}
	if out.ModulePath == "" {
		out.ModulePath = readModulePath(filepath.Join(moduleRoot, "go.mod"))
	}

	pkgSet := map[string]struct{}{}
	fnSet := map[string]struct{}{}
	mSet := map[string]struct{}{}
	tSet := map[string]struct{}{}
	importSet := map[string]struct{}{}

	for pkgPath, pkg := range meta.Packages {
		pkgSet[pkgPath] = struct{}{}
		if pkg == nil {
			continue
		}
		for _, file := range pkg.Files {
			if file == nil {
				continue
			}
			for fnName := range file.Functions {
				fnSet[pkgPath+"."+fnName] = struct{}{}
			}
			for typeName, typ := range file.Types {
				tSet[pkgPath+"."+typeName] = struct{}{}
				if typ == nil {
					continue
				}
				for _, m := range typ.Methods {
					name := meta.StringPool.GetString(m.Name)
					recv := meta.StringPool.GetString(m.Receiver)
					if name == "" {
						continue
					}
					if recv == "" {
						recv = typeName
					}
					mSet[fmt.Sprintf("%s.(%s).%s", pkgPath, recv, name)] = struct{}{}
				}
			}
			// also walk package-level Types map (the merged view)
			for _, alias := range file.Imports {
				path := meta.StringPool.GetString(alias)
				if path != "" {
					importSet[path] = struct{}{}
				}
			}
		}
		for typeName, typ := range pkg.Types {
			tSet[pkgPath+"."+typeName] = struct{}{}
			if typ == nil {
				continue
			}
			for _, m := range typ.Methods {
				name := meta.StringPool.GetString(m.Name)
				recv := meta.StringPool.GetString(m.Receiver)
				if name == "" {
					continue
				}
				if recv == "" {
					recv = typeName
				}
				mSet[fmt.Sprintf("%s.(%s).%s", pkgPath, recv, name)] = struct{}{}
			}
		}
	}

	out.Packages = sortedKeys(pkgSet)
	out.Functions = sortedKeys(fnSet)
	out.Methods = sortedKeys(mSet)
	out.Types = sortedKeys(tSet)

	// Imports = paths that are not in our analyzed packages
	for imp := range importSet {
		if _, isLocal := pkgSet[imp]; isLocal {
			continue
		}
		out.Imports = append(out.Imports, imp)
	}
	sort.Strings(out.Imports)

	// User packages = those prefixed by ModulePath
	if out.ModulePath != "" {
		for _, p := range out.Packages {
			if p == out.ModulePath || strings.HasPrefix(p, out.ModulePath+"/") {
				out.UserPackages = append(out.UserPackages, p)
			}
		}
	}
	return out
}

func sortedKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// buildAPISpecConfig merges a GenerateRequest into a full *APISpecConfig
// using the same rules as handleGenerate. Used by /api/generate (to drive
// the engine) and /api/render-config (to render the YAML preview).
// buildAPISpecConfig turns a generate request into the config the engine runs
// with. dir is the project being analysed: the framework patterns are composed
// for it (detected set, scoped views, net/http underneath), not for the selected
// framework alone. Selecting one framework and dropping the rest is what made a
// gin project whose primary detects as `mux` document zero routes here while the
// CLI documented 107 (issue #212's failure mode, reaching the UI).
func buildAPISpecConfig(req *GenerateRequest, dir string) (*spec.APISpecConfig, []string, error) {

	if req.UseRawConfig && strings.TrimSpace(req.RawConfig) != "" {
		cfg := &spec.APISpecConfig{}
		if err := yaml.Unmarshal([]byte(req.RawConfig), cfg); err != nil {
			return nil, nil, fmt.Errorf("invalid YAML in rawConfig: %w", err)
		}
		if err := cfg.ValidateSecurity(); err != nil {
			return nil, nil, err
		}
		// A hand-authored config states its own patterns, so detection has no say
		// in what was used — reporting a detected list here would misdescribe it.
		return cfg, nil, nil
	}

	cfg, frameworks, err := engine.ComposeFrameworkConfigWithPrimary(dir, req.Framework)
	if err != nil || cfg == nil {
		// Detection failed (unreadable dir): fall back to the selection alone
		// rather than failing the run.
		cfg = defaultConfigForFramework(req.Framework)
	}
	if req.Framework == "" && len(frameworks) > 0 {
		req.Framework = frameworks[0]
	}
	cfg.Info = req.Info
	cfg.Servers = req.Servers
	cfg.Security = req.Security
	if req.SecuritySchemes != nil {
		cfg.SecuritySchemes = req.SecuritySchemes
	}
	// User-supplied middleware->scheme mappings come first so they take
	// precedence over the library presets the engine merges by import.
	if len(req.SecurityMappings) > 0 {
		cfg.SecurityMappings = append(req.SecurityMappings, cfg.SecurityMappings...)
	}
	if len(req.Tags) > 0 {
		cfg.Tags = req.Tags
	}
	if req.ExternalDocs != nil && (req.ExternalDocs.URL != "" || req.ExternalDocs.Description != "") {
		cfg.ExternalDocs = req.ExternalDocs
	}
	if req.Defaults.RequestContentType != "" || req.Defaults.ResponseContentType != "" || req.Defaults.ResponseStatus != 0 {
		cfg.Defaults = req.Defaults
	}
	if len(req.TypeMapping) > 0 {
		cfg.TypeMapping = append(cfg.TypeMapping, req.TypeMapping...)
	}
	if len(req.ExternalTypes) > 0 {
		cfg.ExternalTypes = append(cfg.ExternalTypes, req.ExternalTypes...)
	}
	if len(req.Overrides) > 0 {
		cfg.Overrides = append(cfg.Overrides, req.Overrides...)
	}
	cfg.Include = req.Include
	cfg.Exclude = req.Exclude
	// The editor offered Naming, Virtual hosts and "Include type comments"
	// long before the server accepted them: the choices were dropped here, so
	// a UI run always produced "full" names, host-prefixed paths and type
	// comments whatever was picked. Schema options were not offered at all.
	// Zero values keep the engine defaults.
	cfg.Naming = req.Naming
	if len(req.Hosts) > 0 {
		cfg.Hosts = req.Hosts
	}
	cfg.ExcludeTypeComments = req.ExcludeTypeComments
	cfg.Schema = req.Schema

	presetFramework := cfg.Framework
	if req.FrameworkConfig != nil {
		fc := req.FrameworkConfig
		if fc.RoutePatterns != nil {
			cfg.Framework.RoutePatterns = fc.RoutePatterns
		}
		if fc.RequestBodyPatterns != nil {
			cfg.Framework.RequestBodyPatterns = fc.RequestBodyPatterns
		}
		if fc.ResponsePatterns != nil {
			cfg.Framework.ResponsePatterns = fc.ResponsePatterns
		}
		if fc.ParamPatterns != nil {
			cfg.Framework.ParamPatterns = fc.ParamPatterns
		}
		if fc.MountPatterns != nil {
			cfg.Framework.MountPatterns = fc.MountPatterns
		}
		if fc.SecurityPatterns != nil {
			cfg.Framework.SecurityPatterns = fc.SecurityPatterns
		}
		if fc.EntrypointPatterns != nil {
			cfg.Framework.EntrypointPatterns = fc.EntrypointPatterns
		}
		if fc.HandlerInterfaceMethods != nil {
			cfg.Framework.HandlerInterfaceMethods = fc.HandlerInterfaceMethods
		}
		// A nil list means the editor sent nothing and the framework's seed
		// stays; an empty one is a deliberate "no upgrades" and replaces it.
		if fc.UpgradePatterns != nil {
			cfg.Framework.UpgradePatterns = fc.UpgradePatterns
		}
		// The same goes for the ignored headers: an emptied list documents every
		// request header (issue #1056).
		if fc.IgnoredHeaders != nil {
			cfg.Framework.IgnoredHeaders = fc.IgnoredHeaders
		}
		// The validator tag keys follow the same rule: an emptied list switches
		// the extra keys off, an omitted one keeps the framework's (issue #1063).
		if fc.ValidateTags != nil {
			cfg.Framework.ValidateTags = fc.ValidateTags
			if !slices.Contains(cfg.Framework.ReplaceDefaults, "validateTags") {
				cfg.Framework.ReplaceDefaults = append(cfg.Framework.ReplaceDefaults, "validateTags")
			}
		}
		if fc.ErrorSentinels != nil {
			cfg.Framework.ErrorSentinels = fc.ErrorSentinels
			if !slices.Contains(cfg.Framework.ReplaceDefaults, "errorSentinels") {
				cfg.Framework.ReplaceDefaults = append(cfg.Framework.ReplaceDefaults, "errorSentinels")
			}
		}
		// Credential reads is a block of lists. Like the request and response
		// context below, it replaces the framework's block only when the UI
		// submitted something. A non-nil empty list counts as submitted: it is a
		// deliberate "none". Missing siblings in a submitted block become
		// explicit empty lists too, so the whole block is self-contained.
		if cr := fc.CredentialReads; cr.Accessors != nil || cr.NameRegexes != nil ||
			cr.NamedReads != nil || cr.RefusalStatuses != nil {
			if cr.Accessors == nil {
				cr.Accessors = spec.CredentialAccessorList{}
			}
			if cr.NameRegexes == nil {
				cr.NameRegexes = spec.CredentialNameRegexList{}
			}
			if cr.NamedReads == nil {
				cr.NamedReads = spec.CredentialAccessorList{}
			}
			if cr.RefusalStatuses == nil {
				cr.RefusalStatuses = spec.CredentialRefusalStatusList{}
			}
			cfg.Framework.CredentialReads = cr
			for _, name := range []string{
				"credentialReads.accessors",
				"credentialReads.nameRegexes",
				"credentialReads.namedReads",
				"credentialReads.refusalStatuses",
			} {
				if !slices.Contains(cfg.Framework.ReplaceDefaults, name) {
					cfg.Framework.ReplaceDefaults = append(cfg.Framework.ReplaceDefaults, name)
				}
			}
		}
		// Request-context describes how to detect the request body source
		// for generic decoders (json.Decode / Unmarshal / render.DecodeJSON).
		// Only override defaults when the UI submitted something.
		if len(fc.RequestContext.TypeRegexes) > 0 || len(fc.RequestContext.BodyAccessors) > 0 {
			cfg.Framework.RequestContext = fc.RequestContext
		}
		// Response-context is its mirror: which types are the response writer,
		// for patterns gated on write destination.
		if len(fc.ResponseContext.WriterTypeRegexes) > 0 || len(fc.ResponseContext.WriterCompatibleTypeRegexes) > 0 {
			cfg.Framework.ResponseContext = fc.ResponseContext
		}
		// A list the editor sent without one of the preset's entries is a
		// deliberate replacement: name it in replaceDefaults so Save and Load
		// does not bring the removed entries back. Lists that keep every preset
		// entry are not named, so their added entries keep the configLayer mark.
		for _, name := range spec.MissingPresetLists(presetFramework, *fc) {
			if !slices.Contains(cfg.Framework.ReplaceDefaults, name) {
				cfg.Framework.ReplaceDefaults = append(cfg.Framework.ReplaceDefaults, name)
			}
		}
	}
	// Enforce the same security-config checks LoadAPISpecConfig applies, so
	// structured securityMappings from the UI can't bypass validation.
	if err := cfg.ValidateSecurity(); err != nil {
		return nil, nil, err
	}
	return cfg, frameworks, nil
}

// analysisInfo assembles what the Insight view reports about the run itself.
// primary is the framework whose patterns led (the request's choice, or the first
// detected one, which buildAPISpecConfig has already filled in).
func analysisInfo(primary string, detected []string, ep spec.EntrypointStats, expansion spec.ExpansionStats) insight.AnalysisInfo {
	info := insight.AnalysisInfo{Frameworks: detected, Primary: primary}
	// Either shortfall is worth reporting, and they are independent: the
	// instance cap can starve response bodies on a run whose node budget was
	// never reached (issue #224).
	if expansion.Truncated || expansion.InstanceTruncations > 0 || expansion.RouteTruncations > 0 || expansion.ChildLimitCount > 0 || expansion.ArgLimitCount > 0 {
		info.Expansion = &insight.ExpansionInfo{
			NodesBuilt:          expansion.NodesBuilt,
			NodesMaterialized:   expansion.NodesMaterialized,
			Limit:               expansion.Limit,
			Truncated:           expansion.Truncated,
			InstanceTruncations: expansion.InstanceTruncations,
			InstanceLimit:       expansion.InstanceLimit,
			InstanceFirstScope:  expansion.InstanceFirstScope,
			InstanceFirstKey:    expansion.InstanceFirstKey,
			ChildLimit:          expansion.ChildLimit,
			ChildLimitCount:     expansion.ChildLimitCount,
			ChildLimitNames:     expansion.ChildLimitNames,
			ArgLimit:            expansion.ArgLimit,
			ArgLimitCount:       expansion.ArgLimitCount,
			ArgLimitNames:       expansion.ArgLimitNames,
			RouteTruncations:    expansion.RouteTruncations,
			RouteLimit:          expansion.RouteLimit,
			RouteFirstTruncated: expansion.RouteFirstTruncated,
			RoutesScoped:        expansion.RoutesScoped,
		}
	}
	// One engine since issue #425, and the report still names it: a reader of
	// an exported report should not have to know which release produced it.
	info.Engine = "lazy"
	// Only when the project actually declares entrypoints: a zeroed block would
	// read as "the gate ran and found nothing", which is a different claim from
	// "this project has no dispatcher-called functions at all".
	if ep.Declared > 0 {
		info.Entrypoints = &insight.EntrypointInfo{
			Declared:         ep.Declared,
			Rooted:           ep.Rooted,
			AlreadyReachable: ep.AlreadyReachable,
			NoRoutes:         ep.NoRoutes,
		}
	}
	return info
}

// handleRenderConfig accepts the same body as /api/generate and returns the
// merged APISpecConfig as YAML — without running the engine. The UI uses
// this to keep its Full-YAML editor in sync with the structured form.
func (s *UIServer) handleRenderConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req GenerateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	cfg, _, err := buildAPISpecConfig(&req, s.currentDir())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/x-yaml; charset=utf-8")
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(cfg); err != nil {
		log.Printf("encode render config YAML: %v", err)
	}
	_ = enc.Close()
}

// handleParseConfig accepts {"yaml": "..."} and returns the parsed
// APISpecConfig as JSON. The UI's "Apply YAML to form" button uses this to
// turn raw YAML edits back into structured form state.
func (s *UIServer) handleParseConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var body struct {
		YAML string `json:"yaml"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	// Layer the YAML over the project's composed preset, exactly as
	// /api/load-config does, so "Apply YAML to form" keeps the framework's
	// lists when the document is short (issue #1063).
	fw := strings.TrimSpace(r.URL.Query().Get("framework"))
	base, _, cerr := engine.ComposeFrameworkConfigWithPrimary(s.currentDir(), fw)
	if cerr != nil || base == nil {
		if fw == "" {
			fw = "net/http"
		}
		base = defaultConfigForFramework(fw)
	}
	cfg, err := spec.ApplyAPISpecConfigYAML([]byte(body.YAML), base)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid config: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// overviewResponse is the overview report with what its run left out of the
// spec, which the report cannot see: it is built from the spec.
type overviewResponse struct {
	*insight.OverviewReport
	StrictFindings []StrictFindingJSON `json:"strictFindings"`
	// NotDocumented counts the registrations that matched and have no operation.
	// A run where nothing matched has the same "paths" finding and a zero here.
	NotDocumented int `json:"notDocumented"`
	// UnresolvedSecurity lists the auth middleware not mapped to a scheme.
	UnresolvedSecurity []spec.MiddlewareRef `json:"unresolvedSecurity"`
}

// leftOut is the response of the current run, still without its report. The
// overview and the export both start from it, so they cannot disagree. The caller
// holds s.mu and reads the spec under the same lock.
func (s *UIServer) leftOut() overviewResponse {
	return overviewResponse{
		StrictFindings:     s.currentFindings,
		NotDocumented:      s.currentNotDocumented,
		UnresolvedSecurity: s.currentUnresolvedSecurity,
	}
}

// handleInsightOverview returns the whole-API insight report derived
// from the last-generated spec and metadata.
func (s *UIServer) handleInsightOverview(w http.ResponseWriter, r *http.Request) {
	// One snapshot: a generation finishing in between must not mix two runs.
	s.mu.RLock()
	sp := s.currentSpec
	mt := s.currentMeta
	analysis := s.currentAnalysis
	resp := s.leftOut()
	s.mu.RUnlock()
	if sp == nil {
		writeError(w, http.StatusConflict, "no spec yet — generate first")
		return
	}
	resp.OverviewReport = insight.BuildOverview(sp, mt)
	// Supplied rather than derived: the spec does not record which frameworks
	// were detected or what the entrypoint gate did.
	resp.Analysis = analysis
	writeJSON(w, http.StatusOK, resp)
}

// handleInsightEndpoint returns the per-route insight report for
// ?method=&path=.
func (s *UIServer) handleInsightEndpoint(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	sp := s.currentSpec
	mt := s.currentMeta
	cfg := s.currentCfg
	s.mu.RUnlock()
	if sp == nil {
		writeError(w, http.StatusConflict, "no spec yet — generate first")
		return
	}
	method := r.URL.Query().Get("method")
	path := r.URL.Query().Get("path")
	if method == "" || path == "" {
		writeError(w, http.StatusBadRequest, "method and path are required")
		return
	}
	writeJSON(w, http.StatusOK, insight.BuildEndpointWithSource(sp, mt, cfg, method, path, traceSourceFromQuery(r)))
}

// traceSourceFromQuery reads the ?trace= selector (tracker | callgraph),
// defaulting to the interface-resolved tracker tree.
func traceSourceFromQuery(r *http.Request) string {
	if r.URL.Query().Get("trace") == insight.TraceSourceCallGraph {
		return insight.TraceSourceCallGraph
	}
	return insight.TraceSourceTracker
}

// handleInsightSource returns a window of Go source around a "file:line"
// position (taken from a resolution-trace node) so the UI can show the
// caller/callee code inline. The file must live under the analyzed module,
// GOROOT, or the module cache — never an arbitrary path — so this can't be
// used to read unrelated files off disk.
func (s *UIServer) handleInsightSource(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	pos := r.URL.Query().Get("pos")
	file, line := insight.ParsePos(pos)
	if file == "" || line <= 0 {
		writeError(w, http.StatusBadRequest, "pos is required (file:line)")
		return
	}
	// Resolve and authorize BEFORE reading, and read exactly what was
	// authorized: `resolved`, never `file` or `pos` again (#424).
	resolved, err := s.servableSourcePath(file)
	if err != nil {
		if errors.Is(err, errSourceMissing) {
			writeError(w, http.StatusNotFound, "source not available for this position")
			return
		}
		writeError(w, http.StatusForbidden, "source is outside the analyzed module / module cache")
		return
	}
	before := queryInt(r, "before", 3)
	after := queryInt(r, "after", 26)
	code, start, target := insight.SourceSnippetAt(resolved, line, before, after)
	if code == "" {
		writeError(w, http.StatusNotFound, "source not available for this position")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"file":      resolved,
		"code":      code,
		"startLine": start,
		"line":      target,
	})
}

// errSourceMissing and errSourceForbidden separate "there is nothing there" from
// "you may not read that", so a developer whose file was deleted is not told it
// lives outside the module.
var (
	errSourceMissing   = errors.New("source file does not exist")
	errSourceForbidden = errors.New("source is outside the analyzed module / module cache")
)

// servableSourcePath returns the path that may be read for file: the analyzed
// module root, GOROOT (stdlib), or the module cache (third-party deps).
// Everything else is refused.
//
// Containment is decided on paths with their symlinks resolved, on BOTH sides.
// A lexical comparison accepted `<module>/leak.go` for a link pointing at
// ~/.ssh/id_rsa, because as a *string* that path never leaves the module —
// filepath.Rel reported "leak.go", no leading "..", allowed — and the endpoint
// then served the key (#424).
//
// The roots are resolved too, or the guard would reject a module's own files
// whenever the module sits under a symlinked path (on macOS /tmp is
// /private/tmp, so this is the common case, not an exotic one).
//
// A path that cannot be resolved fails closed: EvalSymlinks needs the file to
// exist, and falling back to a lexical comparison when it does not is precisely
// the hole being closed. The caller MUST read the returned path — validating
// one string and opening another was the second half of the same bug.
func (s *UIServer) servableSourcePath(file string) (string, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", errSourceMissing
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", errSourceMissing
	}
	root, _ := findModuleRoot(s.currentDir())
	for _, base := range []string{root, build.Default.GOROOT, goModCache()} {
		if base == "" {
			continue
		}
		baseAbs, err := filepath.Abs(base)
		if err != nil {
			continue
		}
		if r, err := filepath.EvalSymlinks(baseAbs); err == nil {
			baseAbs = r
		}
		rel, err := filepath.Rel(baseAbs, resolved)
		if err != nil {
			continue
		}
		if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return resolved, nil
		}
	}
	return "", errSourceForbidden
}

// goModCache returns the Go module cache directory (where third-party source
// lives), honoring GOMODCACHE then falling back to $GOPATH/pkg/mod.
func goModCache() string {
	if mc := os.Getenv("GOMODCACHE"); mc != "" {
		return mc
	}
	gp := os.Getenv("GOPATH")
	if gp == "" {
		gp = build.Default.GOPATH
	}
	if gp == "" {
		return ""
	}
	return filepath.Join(gp, "pkg", "mod")
}

// queryInt reads an int query param, returning def when absent/invalid, and
// clamps to a sane [0, 200] window so a request can't ask for a huge slice.
func queryInt(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	if n > 200 {
		n = 200
	}
	return n
}

// handleInsightExport returns the "Export to AI" bundle. scope=all
// (default) bundles every issue; scope=endpoint&method=&path= bundles one
// route with its trace and handler source. format=md (default) | json;
// redact=1 replaces the module path and makes paths inside the project relative.
func (s *UIServer) handleInsightExport(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	sp := s.currentSpec
	mt := s.currentMeta
	cfg := s.currentCfg
	// The export is what gets handed to an AI or pasted into an issue, so it
	// carries the same analysis context the view shows, and the same account of
	// what the run left out. Read with the spec, so they are of one run.
	analysis := s.currentAnalysis
	resp := s.leftOut()
	root := s.currentRoot
	s.mu.RUnlock()
	if sp == nil {
		writeError(w, http.StatusConflict, "no spec yet — generate first")
		return
	}

	cfgYAML := ""
	if cfg != nil {
		if b, err := yaml.Marshal(cfg); err == nil {
			cfgYAML = string(b)
		}
	}
	modulePath := ""
	if mt != nil {
		modulePath = mt.CurrentModulePath
	}
	opts := insight.ExportOptions{
		ConfigYAML: cfgYAML,
		ModulePath: modulePath,
		ProjectDir: root,
		Redact:     r.URL.Query().Get("redact") == "1",
	}
	jsonFmt := r.URL.Query().Get("format") == "json"

	if r.URL.Query().Get("scope") == "endpoint" {
		ep := insight.BuildEndpointWithSource(sp, mt, cfg, r.URL.Query().Get("method"), r.URL.Query().Get("path"), traceSourceFromQuery(r))
		if jsonFmt {
			writeJSON(w, http.StatusOK, ep)
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write([]byte(insight.BuildEndpointExportMarkdown(ep, opts)))
		return
	}

	resp.OverviewReport = insight.BuildOverview(sp, mt)
	resp.Analysis = analysis
	if jsonFmt {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	opts.NotDocumented = resp.NotDocumented
	for _, f := range resp.StrictFindings {
		opts.Shortfalls = append(opts.Shortfalls, insight.Shortfall(f))
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write([]byte(insight.BuildExportMarkdown(resp.OverviewReport, opts)))
}

// handleLoadConfig reads an APISpec config YAML file from an absolute
// path and returns the parsed config as JSON so the form can populate
// itself — the file-picker counterpart of handleParseConfig.
func (s *UIServer) handleLoadConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET only")
		return
	}
	p := strings.TrimSpace(r.URL.Query().Get("path"))
	if p == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad path: "+err.Error())
		return
	}
	st, err := os.Stat(abs)
	if err != nil {
		writeError(w, http.StatusBadRequest, "cannot stat: "+err.Error())
		return
	}
	if st.IsDir() {
		writeError(w, http.StatusBadRequest, "not a file: "+abs)
		return
	}
	fw := strings.TrimSpace(r.URL.Query().Get("framework"))
	// Layer the file's framework block over the project's composed preset, as
	// the CLI does, so the page gets complete lists and a list written in the
	// file adds to the framework's unless replaceDefaults names it (issue #1063).
	base, _, cerr := engine.ComposeFrameworkConfigWithPrimary(s.currentDir(), fw)
	if cerr != nil || base == nil {
		if fw == "" {
			fw = "net/http"
		}
		base = defaultConfigForFramework(fw)
	}
	cfg, err := spec.LoadAPISpecConfigOnto(abs, base)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid config: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"path": abs, "config": cfg})
}

// saveConfigRequest is a GenerateRequest plus the destination path. The
// current form state is rendered to a config YAML and written to disk.
type saveConfigRequest struct {
	GenerateRequest
	SavePath  string `json:"savePath"`
	Overwrite bool   `json:"overwrite"`
}

// handleSaveConfig renders the posted form state to config YAML and
// writes it to SavePath. Refuses to clobber an existing file unless
// Overwrite is set (409 so the UI can confirm), and requires the target
// directory to already exist.
func (s *UIServer) handleSaveConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST only")
		return
	}
	var req saveConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if strings.TrimSpace(req.SavePath) == "" {
		writeError(w, http.StatusBadRequest, "savePath is required")
		return
	}
	abs, err := filepath.Abs(req.SavePath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad path: "+err.Error())
		return
	}
	parent := filepath.Dir(abs)
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		writeError(w, http.StatusBadRequest, "target directory does not exist: "+parent)
		return
	}
	if !req.Overwrite {
		if _, err := os.Stat(abs); err == nil {
			writeError(w, http.StatusConflict, "file already exists: "+abs)
			return
		}
	}
	cfg, _, err := buildAPISpecConfig(&req.GenerateRequest, s.currentDir())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(cfg); err != nil {
		writeError(w, http.StatusInternalServerError, "encode failed: "+err.Error())
		return
	}
	_ = enc.Close()
	if err := os.WriteFile(abs, buf.Bytes(), 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, "write failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "path": abs, "bytes": buf.Len()})
}

// handleDefaultConfigYAML returns the YAML for the named framework's default
// APISpecConfig — the UI uses this to seed the Full-YAML editor with a
// complete, syntactically-correct starting point.
func (s *UIServer) handleDefaultConfigYAML(w http.ResponseWriter, r *http.Request) {
	fw := r.URL.Query().Get("framework")
	if fw == "" {
		fw = "net/http"
	}
	cfg := defaultConfigForFramework(fw)
	w.Header().Set("Content-Type", "application/x-yaml; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(cfg); err != nil {
		log.Printf("encode default config YAML: %v", err)
	}
	_ = enc.Close()
}

func (s *UIServer) handleSwagger(w http.ResponseWriter, r *http.Request) {
	body, err := readAsset("swagger.html")
	if err != nil {
		http.Error(w, "swagger UI template missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(body)
}

func (s *UIServer) handleRedoc(w http.ResponseWriter, r *http.Request) {
	body, err := readAsset("redoc.html")
	if err != nil {
		http.Error(w, "redoc template missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(body)
}

func (s *UIServer) handleScalar(w http.ResponseWriter, r *http.Request) {
	body, err := readAsset("scalar.html")
	if err != nil {
		http.Error(w, "scalar template missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(body)
}
