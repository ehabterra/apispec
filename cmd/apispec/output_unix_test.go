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

//go:build unix

package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/ehabterra/apispec/internal/guard"
)

// Ctrl+C while the document is written leaves the old file, and no other.
func TestInterruptedWriteKeepsTheOldFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spec.yaml")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	err := writeDocument(path, func(w io.Writer) error {
		if _, err := io.WriteString(w, "half"); err != nil {
			return err
		}
		if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
			return err
		}
		for range 5000 {
			if _, err := io.WriteString(w, "."); err != nil {
				return err
			}
			time.Sleep(time.Millisecond)
		}
		return nil
	})
	var stopped *guard.Error
	if !errors.As(err, &stopped) || stopped.Reason != guard.Cancelled {
		t.Fatalf("got %v", err)
	}
	holds(t, path, "old", 1)
}

func TestWriteDocumentToWhatIsNoFile(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	read := make(chan string, 1)
	go func() {
		data, _ := os.ReadFile(pipe)
		read <- string(data)
	}()
	if err := writeDocument(pipe, text("through")); err != nil {
		t.Fatal(err)
	}
	if got := <-read; got != "through" {
		t.Errorf("read %q", got)
	}
	if info, err := os.Lstat(pipe); err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Errorf("the pipe was replaced: %v", err)
	}
	if err := writeDocument(os.DevNull, text("gone")); err != nil {
		t.Fatal(err)
	}
	// /dev/stdout names an open file, whatever it is open on.
	if _, replace := replaceable("/dev/stdout"); replace {
		t.Error("/dev/stdout would be replaced")
	}
}

func TestKeepOwner(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "f"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	own, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if !keepOwner(f, own) {
		t.Error("its own owner")
	}
	root, err := os.Stat("/etc")
	if err == nil && os.Geteuid() != 0 && keepOwner(f, root) {
		t.Error("cannot have given the file to root")
	}
}

// A file with a second name is written in place, so both show the document.
func TestWriteDocumentKeepsHardLinks(t *testing.T) {
	dir := t.TempDir()
	path, other := filepath.Join(dir, "spec.yaml"), filepath.Join(dir, "other.yaml")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, other); err != nil {
		t.Skip("no hard links here:", err)
	}
	if err := writeDocument(path, text("new")); err != nil {
		t.Fatal(err)
	}
	holds(t, other, "new", 2)
}
