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
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

// These tests run the real binary as a process. The argument handling under
// test lives in parseFlags, but #1012 was a bug in what the process did with
// the arguments a user typed — `apispec . -o out.yaml` exited 0 and wrote
// nothing — and an in-process parseFlags test passes whenever the parser is
// right even if main drops the result.

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
)

// binary builds apispec once per test run, outside the repository.
func binary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "apispec-bin-")
		if err != nil {
			buildErr = err
			return
		}
		name := "apispec"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		builtBin = filepath.Join(dir, name)
		if out, err := exec.Command("go", "build", "-o", builtBin, ".").CombinedOutput(); err != nil {
			buildErr = errors.New(string(out))
		}
	})
	if buildErr != nil {
		t.Fatalf("building apispec: %v", buildErr)
	}
	return builtBin
}

func TestMain(m *testing.M) {
	code := m.Run()
	if builtBin != "" {
		_ = os.RemoveAll(filepath.Dir(builtBin))
	}
	os.Exit(code)
}

// copyFixture copies testdata/<name> into a fresh temp dir so a run can write
// its output without touching the repository.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", name)
	dst := t.TempDir()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		// Only sources: a checkout can hold gitignored openapi*.yaml left by
		// earlier runs, and a stale one would satisfy an output check.
		n := e.Name()
		if e.IsDir() || (!strings.HasSuffix(n, ".go") && n != "go.mod" && n != "go.sum") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, n), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

// run executes the binary in dir and returns its exit code and combined output.
func run(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(binary(t), args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err == nil {
		return 0, string(out)
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), string(out)
	}
	t.Fatalf("running apispec: %v", err)
	return -1, ""
}

func nonEmptyFile(t *testing.T, path string) bool {
	t.Helper()
	st, err := os.Stat(path)
	return err == nil && st.Size() > 0
}

// TestOptionsAroundTheDirectory covers the invocations the README and
// docs/TOOLS.md show, plus the same ones with the directory first.
func TestOptionsAroundTheDirectory(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		out  string
	}{
		{"readme: options only", []string{"-o", "openapi.yaml"}, "openapi.yaml"},
		{"readme: json", []string{"-o", "openapi.json"}, "openapi.json"},
		{"readme: long form", []string{"--output", "openapi.yaml"}, "openapi.yaml"},
		{"tools: metadata", []string{"--output", "openapi.yaml", "--write-metadata"}, "openapi.yaml"},
		{"directory first", []string{".", "-o", "after.yaml"}, "after.yaml"},
		{"directory in the middle", []string{"-o", "mid.yaml", ".", "--title", "T"}, "mid.yaml"},
		{"directory last", []string{"-o", "before.yaml", "."}, "before.yaml"},
		{"after a bare switch", []string{".", "--verbose", "-o", "v.yaml"}, "v.yaml"},
		{"end of options", []string{"-o", "dd.yaml", "--", "."}, "dd.yaml"},
		{"dash-led value", []string{".", "--title", "-weird", "-o", "dash.yaml"}, "dash.yaml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := copyFixture(t, "gin")
			code, out := run(t, dir, tc.args...)
			if code != 0 {
				t.Fatalf("exit %d\n%s", code, out)
			}
			if !nonEmptyFile(t, filepath.Join(dir, tc.out)) {
				t.Errorf("%s was not written\n%s", tc.out, out)
			}
			if slices.Contains(tc.args, "--write-metadata") && !nonEmptyFile(t, filepath.Join(dir, "metadata.yaml")) {
				t.Errorf("metadata.yaml was not written\n%s", out)
			}
		})
	}
}

func TestDashLedValueIsTheValue(t *testing.T) {
	dir := copyFixture(t, "gin")
	if code, out := run(t, dir, ".", "--title", "-weird", "-o", "t.yaml"); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "t.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "title: -weird") {
		t.Errorf("--title -weird was not taken as the title:\n%.300s", data)
	}
}

// TestSubdirectoryFromTheREADME is the README's layout ("inside your Go
// module"): go.mod at the root, main.go in cmd/api. A relative -o lands at the
// module root, not in the directory that was named.
func TestSubdirectoryFromTheREADME(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "cmd", "api")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	for f, to := range map[string]string{"go.mod": root, "go.sum": root, "main.go": sub} {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "gin", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(to, f), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i, args := range [][]string{
		{"./cmd/api", "-o", "a.yaml"},
		{"-o", "b.yaml", "./cmd/api"},
	} {
		if code, out := run(t, root, args...); code != 0 {
			t.Fatalf("%v: exit %d\n%s", args, code, out)
		}
		f := []string{"a.yaml", "b.yaml"}[i]
		if !nonEmptyFile(t, filepath.Join(root, f)) {
			t.Errorf("%s was not written at the module root", f)
		}
		if nonEmptyFile(t, filepath.Join(sub, f)) {
			t.Errorf("%s was written in cmd/api, not at the module root", f)
		}
	}
}

// A nested module: its own go.mod, so the output lands beside it.
func TestNestedModuleSubdirectory(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "cmd", "api")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"main.go", "go.mod", "go.sum"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "gin", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, f), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"./cmd/api", "-o", "a.yaml"},
		{"-o", "b.yaml", "./cmd/api"},
	} {
		if code, out := run(t, root, args...); code != 0 {
			t.Fatalf("%v: exit %d\n%s", args, code, out)
		}
	}
	// A relative -o lands in the analysed module, not the working directory.
	for _, f := range []string{"a.yaml", "b.yaml"} {
		if !nonEmptyFile(t, filepath.Join(sub, f)) {
			t.Errorf("%s was not written", f)
		}
	}
}

// TestStrictInEitherOrder: a CI gate written `apispec . --strict` used to be
// ignored, so it passed on a spec that `apispec --strict .` fails.
func TestStrictInEitherOrder(t *testing.T) {
	for _, args := range [][]string{
		{"--strict", "."},
		{".", "--strict"},
		{".", "--strict", "-o", "s.yaml"},
		{"--strict=paths,security", "."},
		{".", "--strict=paths,security"},
	} {
		dir := copyFixture(t, "route_table_runtime")
		code, out := run(t, dir, args...)
		if code != strictExitCode {
			t.Errorf("%v: exit %d, want %d\n%s", args, code, strictExitCode, out)
		}
		// The spec is still written when the gate fails.
		if slices.Contains(args, "-o") && !nonEmptyFile(t, filepath.Join(dir, "s.yaml")) {
			t.Errorf("%v: s.yaml was not written\n%s", args, out)
		}
	}
	// --strict must not swallow what follows it, and a clean run still passes.
	dir := copyFixture(t, "gin")
	if code, out := run(t, dir, ".", "--strict=false", "-o", "ok.yaml"); code != 0 {
		t.Fatalf("--strict=false: exit %d\n%s", code, out)
	}
}

func TestLeftoverArgumentIsAnError(t *testing.T) {
	dir := copyFixture(t, "gin")
	code, out := run(t, dir, ".", "-o", "x.yaml", "./second")
	if code == 0 {
		t.Fatalf("a second directory exited 0\n%s", out)
	}
	if !strings.Contains(out, "./second") {
		t.Errorf("the error does not name the argument:\n%s", out)
	}
	if nonEmptyFile(t, filepath.Join(dir, "x.yaml")) {
		t.Error("a run that was refused still wrote its output")
	}
	// After `--`, everything is positional, so a dash-led word is a leftover too.
	if code, out := run(t, dir, "--", ".", "-extra"); code == 0 || !strings.Contains(out, "-extra") {
		t.Errorf("leftover after --: exit %d\n%s", code, out)
	}
}

// TestPositionalDirectoryBeatsDirFlag pins today's precedence.
func TestPositionalDirectoryBeatsDirFlag(t *testing.T) {
	for _, args := range [][]string{
		{"--dir", "nope", ".", "-o", "p.yaml"},
		{".", "--dir", "nope", "-o", "p.yaml"},
	} {
		dir := copyFixture(t, "gin")
		if code, out := run(t, dir, args...); code != 0 {
			t.Fatalf("%v: exit %d\n%s", args, code, out)
		}
		if !nonEmptyFile(t, filepath.Join(dir, "p.yaml")) {
			t.Errorf("%v: no output; the positional directory did not win", args)
		}
	}
}

// TestHelpAndUnknownFlagAfterTheDirectory: options after the directory reach
// the parser, so --help still exits 0 and a bad one still fails.
func TestHelpAndUnknownFlagAfterTheDirectory(t *testing.T) {
	dir := copyFixture(t, "gin")
	if code, out := run(t, dir, ".", "--help"); code != 0 || !strings.Contains(out, "[directory]") {
		t.Errorf(". --help: exit %d, want 0 and a usage line with [directory]\n%s", code, out)
	}
	code, out := run(t, dir, ".", "--bogus")
	if code == 0 || !strings.Contains(out, "bogus") {
		t.Errorf(". --bogus: exit %d, want non-zero naming the flag\n%s", code, out)
	}
}

// TestStdoutHoldsOnlyTheSpec: without -o the spec goes to stdout, so
// `apispec . > openapi.json` has to leave a file a JSON parser accepts. The
// copyright line, the timing and the verbose log go to stderr (#1013).
func TestStdoutHoldsOnlyTheSpec(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"default", nil},
		{"directory", []string{"."}},
		{"verbose", []string{"--verbose"}},
		{"profiling", []string{"--cpu-profile", "--custom-metrics", "--verbose"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			cmd := exec.Command(binary(t), tc.args...)
			cmd.Dir = copyFixture(t, "gin")
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("%v\n%s", err, stderr.String())
			}
			var doc struct {
				OpenAPI string                     `json:"openapi"`
				Paths   map[string]json.RawMessage `json:"paths"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("stdout is not JSON: %v\n%.300s", err, stdout.String())
			}
			if doc.OpenAPI == "" || len(doc.Paths) == 0 {
				t.Errorf("stdout has no spec: openapi %q, %d paths", doc.OpenAPI, len(doc.Paths))
			}
			for _, want := range []string{"Copyright", "Time elapsed:"} {
				if !strings.Contains(stderr.String(), want) {
					t.Errorf("stderr lacks %q\n%s", want, stderr.String())
				}
			}
		})
	}
}

func TestCLIZeroPathsNamesChangedVerbList(t *testing.T) {
	dir := copyFixture(t, "mux_package_verb_slice")
	src := `package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

var verbs = []string{"GET"}

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	copy(verbs, []string{"PUT"})
	r := mux.NewRouter()
	r.HandleFunc("/x", h).Methods(verbs...)
	_ = http.ListenAndServe(":8080", r)
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(binary(t), "--dir", dir, "-o", filepath.Join(dir, "out.json")).Output()
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(string(out), "takes its verbs from a variable that may change") {
		t.Errorf("zero-path line does not name the verb list: %s", out)
	}
}
