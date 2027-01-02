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
	bin "encoding/binary"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWriteDocumentKeepsAnAccessList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.yaml")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setxattr(path, "system.posix_acl_access", oneMoreUser(), 0); err != nil {
		t.Skipf("no access lists here: %v", err)
	}
	if err := writeDocument(path, func(w io.Writer) error { _, err := io.WriteString(w, "new"); return err }); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "new" {
		t.Errorf("content %q, %v", got, err)
	}
	if !hasAccessList(path) {
		t.Error("the access list was dropped")
	}
}

// oneMoreUser is an access list that denies one more user, in the form of the
// system.posix_acl_* attributes: a version, then tag, permissions and id of
// each entry.
func oneMoreUser() []byte {
	const none = 0xFFFFFFFF
	list := bin.LittleEndian.AppendUint32(nil, 2)
	for _, e := range []struct {
		tag, perm uint16
		id        uint32
	}{{0x01, 6, none}, {0x02, 0, 12345}, {0x04, 4, none}, {0x10, 4, none}, {0x20, 4, none}} {
		list = bin.LittleEndian.AppendUint16(list, e.tag)
		list = bin.LittleEndian.AppendUint16(list, e.perm)
		list = bin.LittleEndian.AppendUint32(list, e.id)
	}
	return list
}

func TestWriteDocumentTakesNoAccessListFromTheFolder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.yaml")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setxattr(dir, "system.posix_acl_default", oneMoreUser(), 0); err != nil {
		t.Skipf("no access lists here: %v", err)
	}
	if err := writeDocument(path, func(w io.Writer) error { _, err := io.WriteString(w, "new"); return err }); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "new" {
		t.Errorf("content %q, %v", got, err)
	}
	if hasAccessList(path) {
		t.Error("the document took the folder's access list")
	}
}
