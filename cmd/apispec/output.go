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
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/rand/v2"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ehabterra/apispec/internal/guard"
)

// renameFile is os.Rename; a test replaces it with one that fails.
var renameFile = os.Rename

// writeDocument writes the document to path so that a run which is stopped
// while writing leaves the file that was there, or the complete new one: never
// a part of a document, which can read as a whole one (#1298). The document is
// written next to the file and renamed over it.
//
// What writing in place keeps is kept: a symbolic link stays and its target is
// written, an existing file keeps its mode and owner, a file that may not be
// written is not replaced, and what is no regular file (a pipe, a device) is
// written to directly. So is a file that cannot be replaced by another one: in
// a folder that takes no new file, or mounted on its own.
//
// An existing file is replaced as a whole only on Linux and macOS: elsewhere
// its access list cannot be read, so it is written in place.
func writeDocument(path string, encode func(io.Writer) error) error {
	target, replace := replaceable(path)
	if !replace {
		return writeInPlace(context.Background(), path, encode)
	}
	old, err := os.Stat(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return writeInPlace(context.Background(), path, encode)
	}
	if old != nil {
		// A rename needs no permission on the file it replaces; writing does.
		f, err := os.OpenFile(target, os.O_WRONLY, 0)
		if err != nil {
			return fmt.Errorf("failed to create output file: %w", err)
		}
		_ = f.Close()
		// An access list is not carried to a new file, so a file that has one
		// keeps its place.
		// A rename would also part a file from its other names.
		if hasAccessList(target) || hasOtherNames(old) {
			return writeInPlace(context.Background(), path, encode)
		}
	}

	// From here a signal only cancels, so the temporary file is removed on the
	// way out. A second one is not caught and ends the process.
	ctx, release := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer release()
	context.AfterFunc(ctx, release)

	// Not os.CreateTemp: a new document takes the mode the umask allows, as it
	// would if it were created under its own name.
	name := filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+".tmp-"+fmt.Sprint(rand.Uint64()))
	tmp, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return writeInPlace(ctx, path, encode)
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(name) // not there once it was renamed
	}()
	// A folder's default access list gives the new file entries the old one,
	// which has none, did not have: the rename would open the document to them.
	if old != nil && (!keepOwner(tmp, old) || tmp.Chmod(old.Mode().Perm()) != nil || hasAccessList(name)) {
		return writeInPlace(ctx, path, encode)
	}

	err = encode(cancellable{ctx, tmp})
	if ctx.Err() != nil {
		return errWriteCancelled()
	}
	if err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to write output file: %w", err)
	}
	if err := renameFile(name, target); err != nil {
		if old == nil {
			return fmt.Errorf("failed to create output file: %w", err)
		}
		// A file that is a mount point, or one another program holds open on
		// Windows, cannot be replaced; its content still can.
		log.Printf("Could not replace %s, writing it in place: %v", target, err)
		return writeInPlace(ctx, path, func(w io.Writer) error {
			complete, err := os.Open(name)
			if err != nil {
				return err
			}
			defer func() { _ = complete.Close() }()
			_, err = io.Copy(w, complete)
			return err
		})
	}
	return nil
}

// replaceable follows the symbolic links of path to the file to replace. It is
// false for what must be written to as it is.
func replaceable(path string) (string, bool) {
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return "", false
	}
	for range 40 { // the number of links a system follows
		// /dev/stdout and its like name an open file, not a place in a folder.
		if slashed := filepath.ToSlash(path); strings.HasPrefix(slashed, "/dev/") || strings.HasPrefix(slashed, "/proc/") {
			return "", false
		}
		// The folders first: a ".." after a link leads out of where the link
		// points, so it cannot be taken away as text.
		dir, name := filepath.Split(path)
		real, err := filepath.EvalSymlinks(cmp.Or(dir, "."))
		if err != nil {
			return "", false // opening it says what is wrong
		}
		next, err := os.Readlink(filepath.Join(real, name))
		if err != nil {
			return filepath.Join(real, name), true // not a link
		}
		if !filepath.IsAbs(next) {
			next = real + string(filepath.Separator) + next
		}
		path = next
	}
	return "", false // a loop: opening it says so
}

func errWriteCancelled() error {
	return &guard.Error{Reason: guard.Cancelled, Stage: "writing the document"}
}

// writeInPlace writes into the file itself. A cancel stops it before the file
// is opened, not after.
func writeInPlace(ctx context.Context, path string, encode func(io.Writer) error) error {
	// Opening empties the file, so a cancel is looked for before it. What is
	// begun is finished: stopping then would leave half a document.
	if ctx.Err() != nil {
		return errWriteCancelled()
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}
	err = encode(file)
	if err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close output file: %w", err)
	}
	return nil
}

// cancellable stops a long write once the context is cancelled.
type cancellable struct {
	ctx context.Context
	w   io.Writer
}

func (c cancellable) Write(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.w.Write(p)
}
