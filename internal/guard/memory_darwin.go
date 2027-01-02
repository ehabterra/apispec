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

package guard

import (
	"encoding/binary"
	"syscall"
)

// physicalMemory is the machine's memory in bytes, or 0 when it is not told.
func physicalMemory() uint64 {
	// syscall.Sysctl takes the value for a string and drops a trailing zero
	// byte, so the eight bytes of the number are padded back.
	value, err := syscall.Sysctl("hw.memsize")
	if err != nil {
		return 0
	}
	var b [8]byte
	copy(b[:], value)
	return binary.LittleEndian.Uint64(b[:])
}
