// Copyright 2027 Ehab Terra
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
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ehabterra/apispec/internal/guard"
)

func text(s string) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, s)
		return err
	}
}

// holds checks the content of path and that its folder has no file left over.
func holds(t *testing.T, path, want string, files int) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("%s holds %q (%v), want %q", path, got, err, want)
	}
	if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != files {
		t.Errorf("folder of %s: %v (%v)", path, entries, err)
	}
}

func mode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestWriteDocument(t *testing.T) {
	unix := runtime.GOOS != "windows"
	// Elsewhere an existing file is written in place (see acl_other.go).
	replaces := runtime.GOOS == "linux" || runtime.GOOS == "darwin"
	dir := t.TempDir()
	path := filepath.Join(dir, "spec.yaml")

	if err := writeDocument(path, text("new")); err != nil {
		t.Fatal(err)
	}
	holds(t, path, "new", 1)
	// A new file has the mode it would have had if it were written in place.
	plain := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(plain, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if mode(t, path) != mode(t, plain) {
		t.Errorf("mode %v, want %v", mode(t, path), mode(t, plain))
	}

	// An existing file keeps its mode, also one the umask would not give.
	for _, m := range []os.FileMode{0600, 0666} {
		if err := os.Chmod(path, m); err != nil {
			t.Fatal(err)
		}
		if err := writeDocument(path, text("again")); err != nil {
			t.Fatal(err)
		}
		holds(t, path, "again", 1)
		if unix && mode(t, path) != m {
			t.Errorf("mode %v, want %v", mode(t, path), m)
		}
	}

	// A write that fails leaves no temporary file, and the old file where it is
	// replaced.
	broken := errors.New("broken")
	err := writeDocument(path, func(w io.Writer) error {
		_, _ = io.WriteString(w, "half a docu")
		return broken
	})
	if !errors.Is(err, broken) {
		t.Errorf("got %v", err)
	}
	if replaces {
		holds(t, path, "again", 1)
	} else {
		holds(t, path, "half a docu", 1)
	}

	// A file that cannot be replaced is written in place.
	renameFile = func(string, string) error { return errors.New("busy") }
	defer func() { renameFile = os.Rename }()
	if err := writeDocument(path, text("in place")); err != nil {
		t.Fatal(err)
	}
	holds(t, path, "in place", 1)
	if err := writeDocument(filepath.Join(dir, "other"), text("x")); err == nil {
		t.Error("a new file that cannot be renamed to its name is an error")
	}
	holds(t, path, "in place", 1)
}

func TestWriteDocumentThroughLink(t *testing.T) {
	dir, real := t.TempDir(), t.TempDir()
	target := filepath.Join(real, "spec.yaml")
	link := filepath.Join(dir, "link.yaml")
	relative, err := filepath.Rel(dir, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(relative, link); err != nil {
		t.Skip("no symbolic links:", err)
	}
	// First the target is not there yet, then it is.
	for _, content := range []string{"first", "second"} {
		if err := writeDocument(link, text(content)); err != nil {
			t.Fatal(err)
		}
		holds(t, target, content, 1)
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("the link was replaced: %v", err)
		}
	}

	loop := filepath.Join(dir, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	if err := writeDocument(loop, text("x")); err == nil {
		t.Error("a loop of links was written")
	}
}

// A ".." after a link leads out of the folder the link points to, not back to
// the folder the link is in.
func TestWriteDocumentLinkThroughParent(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, d := range []string{a, filepath.Join(b, "child")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(b, "child"), filepath.Join(a, "jump")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	out := filepath.Join(dir, "out.yaml")
	if err := os.Symlink("a/jump/../spec.yaml", out); err != nil {
		t.Fatal(err)
	}
	if err := writeDocument(out, text("new")); err != nil {
		t.Fatal(err)
	}
	holds(t, filepath.Join(b, "spec.yaml"), "new", 2)
	if _, err := os.Stat(filepath.Join(a, "spec.yaml")); err == nil {
		t.Error("written beside the link")
	}
}

func TestWriteInPlaceCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := writeInPlace(ctx, filepath.Join(t.TempDir(), "out"), text("x"))
	var stopped *guard.Error
	if !errors.As(err, &stopped) || stopped.Reason != guard.Cancelled {
		t.Errorf("got %v", err)
	}
}

func TestWriteDocumentWithoutPermission(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs file permissions that hold")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "spec.yaml")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	// The folder takes no new file: the file is written in place.
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0700) }()
	if err := writeDocument(path, text("new")); err != nil {
		t.Fatal(err)
	}
	holds(t, path, "new", 1)
	if err := writeDocument(filepath.Join(dir, "absent"), text("x")); err == nil {
		t.Error("created a file in a folder that takes none")
	}
	// A file that may not be written is not replaced.
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if err := writeDocument(path, text("over")); !errors.Is(err, os.ErrPermission) {
		t.Errorf("got %v", err)
	}
	holds(t, path, "new", 1)
}
