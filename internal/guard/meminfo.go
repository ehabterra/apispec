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
	"strconv"
	"strings"
)

// linuxMemory reads the total of /proc/meminfo and the limit of a cgroup v2
// memory.max, and gives the lower of those that are numbers.
func linuxMemory(meminfo, groupMax string) uint64 {
	var total uint64
	for line := range strings.Lines(meminfo) {
		if f := strings.Fields(line); len(f) > 1 && f[0] == "MemTotal:" {
			kb, _ := strconv.ParseUint(f[1], 10, 64)
			total = kb * 1024
		}
	}
	if max, err := strconv.ParseUint(strings.TrimSpace(groupMax), 10, 64); err == nil && (total == 0 || max < total) {
		total = max
	}
	return total
}
