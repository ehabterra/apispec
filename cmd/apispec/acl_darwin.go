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
	"syscall"
	"unsafe"
)

// hasAccessList reports that a file grants or denies access beyond its mode.
// macOS shows a list as no extended attribute, and its own functions for one
// need cgo, so the file system is asked with getattrlist(2).
func hasAccessList(path string) bool {
	name, err := syscall.BytePtrFromString(path)
	if err != nil {
		return false
	}
	// struct attrlist: the number of groups, then what is wanted of each.
	want := struct {
		groups, reserved                uint16
		common, volume, dir, file, fork uint32
	}{groups: 5, common: 0x00400000} // ATTR_CMN_EXTENDED_SECURITY
	// The answer: its size, then where the list is and how long it is.
	var got struct {
		size   uint32
		offset int32
		length uint32
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_GETATTRLIST,
		uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&want)),
		uintptr(unsafe.Pointer(&got)), unsafe.Sizeof(got), 0, 0)
	return errno == 0 && got.length > 0
}
