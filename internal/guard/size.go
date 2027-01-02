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
	"fmt"
	"math"
	"strconv"
	"strings"
)

var units = []struct {
	name string
	size uint64
}{{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"B", 1}}

// ParseBytes reads a size such as 8GB, 512MiB or 1.5G. All units are powers of
// 1024; a bare number is bytes.
func ParseBytes(s string) (uint64, error) {
	text := strings.ToUpper(strings.TrimSpace(s))
	size := uint64(1)
	for _, u := range units {
		letter := strings.TrimSuffix(u.name, "B")
		suffixes := []string{u.name}
		if letter != "" {
			suffixes = []string{letter + "IB", u.name, letter}
		}
		found := false
		for _, suffix := range suffixes {
			if rest, ok := strings.CutSuffix(text, suffix); ok {
				text, size, found = strings.TrimSpace(rest), u.size, true
				break
			}
		}
		if found {
			break
		}
	}
	n, err := strconv.ParseFloat(text, 64)
	// Less than a byte would read as zero, which means the default.
	if err != nil || !(n*float64(size) >= 1) || n*float64(size) >= math.MaxUint64 {
		return 0, fmt.Errorf("invalid size %q: give a positive number with a unit, such as 8GB or 512MB", s)
	}
	return uint64(n * float64(size)), nil
}

// FormatBytes writes a size in the largest unit it fills.
func FormatBytes(n uint64) string {
	for _, u := range units {
		if n >= u.size && u.size > 1 {
			return strconv.FormatFloat(math.Round(float64(n)/float64(u.size)*10)/10, 'f', -1, 64) + u.name
		}
	}
	return strconv.FormatUint(n, 10) + "B"
}
