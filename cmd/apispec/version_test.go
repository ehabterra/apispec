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
	"io"
	"os"
	"strings"
	"testing"
)

// main() already prints the copyright notice before dispatching --version,
// so printVersion must not print it again.
func TestPrintVersionDoesNotRepeatCopyright(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	orig := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = orig })
	printVersion()
	os.Stdout = orig
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	// Match the label rather than the exact notice, so a reprinted line with
	// a different year or wording is still caught.
	if n := strings.Count(string(out), "Copyright"); n != 0 {
		t.Errorf("printVersion printed a copyright line %d time(s); want 0 (main prints it once)", n)
	}
}
