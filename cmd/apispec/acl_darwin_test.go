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
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// addEntry gives path one more entry in its access list.
func addEntry(t *testing.T, path, entry string) {
	t.Helper()
	if out, err := exec.Command("chmod", "+a", entry, path).CombinedOutput(); err != nil {
		t.Skipf("no access lists here: %v: %s", err, out)
	}
}

// rewrite writes a new document over path, which holds an old one.
func rewrite(t *testing.T, path string) {
	t.Helper()
	if err := writeDocument(path, func(w io.Writer) error { _, err := io.WriteString(w, "new"); return err }); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "new" {
		t.Errorf("content %q, %v", got, err)
	}
}

func oldDocument(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out.yaml")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if hasAccessList(path) {
		t.Skip("new files have an access list here")
	}
	return path
}

func TestWriteDocumentKeepsAnAccessList(t *testing.T) {
	path := oldDocument(t)
	addEntry(t, path, "everyone deny execute")
	rewrite(t, path)
	if !hasAccessList(path) {
		t.Error("the access list was dropped")
	}
}

func TestWriteDocumentTakesNoAccessListFromTheFolder(t *testing.T) {
	path := oldDocument(t)
	addEntry(t, filepath.Dir(path), "everyone allow read,file_inherit")
	rewrite(t, path)
	if hasAccessList(path) {
		t.Error("the document took the folder's access list")
	}
}
