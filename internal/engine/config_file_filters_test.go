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

package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeFilterModule writes a module with a route in the main package, one in
// admin.go beside it, and one in the testapp/internal/debug package.
func writeFilterModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module testapp\n\ngo 1.21\n",
		"main.go": `package main

import (
	"net/http"

	"testapp/internal/debug"
)

func main() {
	http.HandleFunc("/api/users", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("users"))
	})
	registerAdmin()
	debug.Register()
	http.ListenAndServe(":8080", nil)
}
`,
		"admin.go": `package main

import "net/http"

func registerAdmin() {
	http.HandleFunc("/admin/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("stats"))
	})
}
`,
		"internal/debug/debug.go": `package debug

import "net/http"

func Register() {
	http.HandleFunc("/debug/vars", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("vars"))
	})
}
`,
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir for %s: %v", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

// generatedPaths returns the sorted paths of the spec cfg generates.
func generatedPaths(t *testing.T, cfg *EngineConfig) []string {
	t.Helper()
	doc, err := NewEngine(cfg).GenerateOpenAPI()
	if err != nil {
		t.Fatalf("GenerateOpenAPI: %v", err)
	}
	paths := make([]string, 0, len(doc.Paths))
	for p := range doc.Paths {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	return paths
}

// Regression for #862: include/exclude written in a config file must select
// the same packages and files as the equivalent flags. The file used to be
// loaded only after the packages were selected, so its filters did nothing.
func TestConfigFileFilters_MatchFlags(t *testing.T) {
	tests := []struct {
		name   string
		yaml   string
		flags  func(*EngineConfig)
		absent string
	}{
		{
			name:   "exclude packages",
			yaml:   "exclude:\n  packages:\n    - \"testapp/internal/debug\"\n",
			flags:  func(c *EngineConfig) { c.ExcludePackages = []string{"testapp/internal/debug"} },
			absent: "/debug/vars",
		},
		{
			name:   "exclude files",
			yaml:   "exclude:\n  files:\n    - \"admin.go\"\n",
			flags:  func(c *EngineConfig) { c.ExcludeFiles = []string{"admin.go"} },
			absent: "/admin/stats",
		},
		{
			name:   "include packages",
			yaml:   "include:\n  packages:\n    - \"testapp\"\n",
			flags:  func(c *EngineConfig) { c.IncludePackages = []string{"testapp"} },
			absent: "/debug/vars",
		},
		{
			name:   "include files",
			yaml:   "include:\n  files:\n    - \"main.go\"\n    - \"internal/debug/debug.go\"\n",
			flags:  func(c *EngineConfig) { c.IncludeFiles = []string{"main.go", "internal/debug/debug.go"} },
			absent: "/admin/stats",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFilterModule(t)

			unfiltered := generatedPaths(t, &EngineConfig{InputDir: dir})
			if !slices.Contains(unfiltered, tt.absent) {
				t.Fatalf("fixture does not document %s without filters: %v", tt.absent, unfiltered)
			}

			flagConfig := &EngineConfig{InputDir: dir}
			tt.flags(flagConfig)
			want := generatedPaths(t, flagConfig)
			if slices.Contains(want, tt.absent) {
				t.Fatalf("flags did not filter out %s: %v", tt.absent, want)
			}

			configFile := filepath.Join(t.TempDir(), "apispec.yaml")
			if err := os.WriteFile(configFile, []byte(tt.yaml), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}
			got := generatedPaths(t, &EngineConfig{InputDir: dir, ConfigFile: configFile})
			if !slices.Equal(got, want) {
				t.Errorf("config file documented %v, the same filters as flags documented %v", got, want)
			}
		})
	}
}

// Filters from the file and from flags apply together, and folding them in
// twice adds nothing.
func TestApplyConfigFilters_ConfigFileUnionsWithFlags(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "apispec.yaml")
	yaml := "exclude:\n  packages:\n    - \"example.com/app/skip\"\n  files:\n    - \"gen_*.go\"\n"
	if err := os.WriteFile(configFile, []byte(yaml), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	e := NewEngine(&EngineConfig{
		ConfigFile:      configFile,
		ExcludePackages: []string{"example.com/app/flag"},
	})

	for range 2 {
		if err := e.applyConfigFilters(); err != nil {
			t.Fatalf("applyConfigFilters: %v", err)
		}
	}

	wantPackages := []string{"example.com/app/flag", "example.com/app/skip"}
	if !slices.Equal(e.config.ExcludePackages, wantPackages) {
		t.Errorf("ExcludePackages = %v, want %v", e.config.ExcludePackages, wantPackages)
	}
	if !slices.Equal(e.config.ExcludeFiles, []string{"gen_*.go"}) {
		t.Errorf("ExcludeFiles = %v, want [gen_*.go]", e.config.ExcludeFiles)
	}
	if e.config.APISpecConfig != nil {
		t.Error("reading the file's filters must not turn it into a code-provided config")
	}
}

// A config file that cannot be read is reported when the packages are
// selected, with the message the spec generation gives for it.
func TestApplyConfigFilters_ConfigFileUnreadable(t *testing.T) {
	e := NewEngine(&EngineConfig{ConfigFile: filepath.Join(t.TempDir(), "missing.yaml")})

	err := e.applyConfigFilters()
	if err == nil {
		t.Fatal("expected an error for a missing config file")
	}
	if !strings.Contains(err.Error(), "failed to load config") {
		t.Errorf("error = %q, want it to say the config failed to load", err)
	}
}
