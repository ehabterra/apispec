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
	"path"
	"slices"
	"strconv"
	"strings"
)

// linuxMemory gives the lowest of the machine's memory and the limits on the
// control group of the process and on the groups it is in, for both versions of
// the control group files. read gives "" for a file that is not there.
func linuxMemory(read func(name string) string) uint64 {
	var total uint64
	for line := range strings.Lines(read("/proc/meminfo")) {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "MemTotal:" {
			kb, _ := strconv.ParseUint(f[1], 10, 64)
			total = kb * 1024
		}
	}
	lower := func(root, group, file string) {
		// A container may see its own group at the root, so the walk ends there.
		for group = path.Clean("/" + group); ; group = path.Dir(group) {
			text := strings.TrimSpace(read(path.Join(root, group, file)))
			if most, err := strconv.ParseUint(text, 10, 64); err == nil && (total == 0 || most < total) {
				total = most
			}
			if group == "/" {
				return
			}
		}
	}
	// Each line is "id:controllers:path"; version 2 names no controllers.
	for line := range strings.Lines(read("/proc/self/cgroup")) {
		f := strings.SplitN(strings.TrimSpace(line), ":", 3)
		switch {
		case len(f) != 3:
		case f[1] == "":
			lower("/sys/fs/cgroup", f[2], "memory.max")
		case slices.Contains(strings.Split(f[1], ","), "memory"):
			lower("/sys/fs/cgroup/memory", f[2], "memory.limit_in_bytes")
		}
	}
	return total
}
