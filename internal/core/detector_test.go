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

package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewFrameworkDetector(t *testing.T) {
	detector := NewFrameworkDetector()
	if detector == nil {
		t.Error("NewFrameworkDetector returned nil")
	}
}

func TestDetect_NoGoFiles(t *testing.T) {
	// Create a temporary directory without Go files
	tempDir, err := os.MkdirTemp("", "apispec_test_no_go")
	if err != nil {
		t.Fatalf("Failed to create temp directory: %v", err)
	}
	defer func() {
		if err := os.RemoveAll(tempDir); err != nil {
			t.Errorf("Failed to remove temp directory: %v", err)
		}
	}()

	detector := NewFrameworkDetector()
	framework, err := detector.Detect(tempDir)
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}

	// Should return "net/http" as default when no Go files are found
	if framework != "net/http" {
		t.Errorf("Expected net/http framework, got %s", framework)
	}
}

func TestDetect_WithGoFiles(t *testing.T) {
	// Create a temporary directory with Go files
	tempDir, err := os.MkdirTemp("", "apispec_test_with_go")
	if err != nil {
		t.Fatalf("Failed to create temp directory: %v", err)
	}
	defer func() {
		if err := os.RemoveAll(tempDir); err != nil {
			t.Errorf("Failed to remove temp directory: %v", err)
		}
	}()

	// Create a Go file
	goFile := filepath.Join(tempDir, "main.go")
	goContent := `package main

import "net/http"

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("Hello"))
	})
}`

	err = os.WriteFile(goFile, []byte(goContent), 0644)
	if err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	detector := NewFrameworkDetector()
	framework, err := detector.Detect(tempDir)
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}

	// Should detect net/http framework
	if framework != "net/http" {
		t.Errorf("Expected net/http framework, got %s", framework)
	}
}

func TestCollectGoFiles(t *testing.T) {
	// Create a temporary directory with mixed file types
	tempDir, err := os.MkdirTemp("", "apispec_test_collect")
	if err != nil {
		t.Fatalf("Failed to create temp directory: %v", err)
	}
	defer func() {
		if err := os.RemoveAll(tempDir); err != nil {
			t.Errorf("Failed to remove temp directory: %v", err)
		}
	}()

	// Create Go files
	goFiles := []string{"main.go", "handler.go", "utils.go"}
	for _, filename := range goFiles {
		goFile := filepath.Join(tempDir, filename)
		goContent := `package main

func main() {}`

		err = os.WriteFile(goFile, []byte(goContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write test file %s: %v", filename, err)
		}
	}

	// Create non-Go files
	nonGoFiles := []string{"readme.txt", "config.yaml", "data.json"}
	for _, filename := range nonGoFiles {
		nonGoFile := filepath.Join(tempDir, filename)
		err = os.WriteFile(nonGoFile, []byte("content"), 0644)
		if err != nil {
			t.Fatalf("Failed to write test file %s: %v", filename, err)
		}
	}

	goFilesFound, err := CollectGoFiles(tempDir)
	if err != nil {
		t.Fatalf("CollectGoFiles failed: %v", err)
	}

	// Should find exactly 3 Go files
	if len(goFilesFound) != 3 {
		t.Errorf("Expected 3 Go files, found %d", len(goFilesFound))
	}

	// Check that all expected Go files are found
	for _, expectedFile := range goFiles {
		found := false
		for _, foundFile := range goFilesFound {
			if filepath.Base(foundFile) == expectedFile {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected Go file %s not found", expectedFile)
		}
	}
}

func TestDetect_InvalidDirectory(t *testing.T) {
	detector := NewFrameworkDetector()

	// Test with non-existent directory
	_, err := detector.Detect("/non/existent/directory")
	if err == nil {
		t.Error("Expected error for non-existent directory")
	}
}

// TestDetect_HttprouterOverStdlib covers issue #378: an httprouter handler
// imports net/http as well, and net/http is never detected, only fallen back
// to — so the module is classified httprouter, and its config leads.
func TestDetect_HttprouterOverStdlib(t *testing.T) {
	dir := t.TempDir()
	src := `package main

import (
	"net/http"

	"github.com/julienschmidt/httprouter"
)

func main() {
	router := httprouter.New()
	_ = http.ListenAndServe(":8080", router)
}`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	got, err := NewFrameworkDetector().DetectAll(dir)
	if err != nil {
		t.Fatalf("DetectAll: %v", err)
	}
	if len(got) != 1 || got[0] != "httprouter" {
		t.Errorf("DetectAll = %v, want [httprouter]", got)
	}

	// The dependency analyser's order: ahead of the stdlib bucket.
	var httprouterRank, stdlibRank int
	for i, fw := range FrameworksByDetectionRank() {
		switch fw.Name {
		case "httprouter":
			httprouterRank = i
		case StdlibFramework:
			stdlibRank = i
		}
	}
	if httprouterRank >= stdlibRank {
		t.Errorf("httprouter ranks %d, net/http %d: httprouter must be classified first", httprouterRank, stdlibRank)
	}
}
