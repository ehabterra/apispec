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

package insight

import "testing"

func TestParsePos(t *testing.T) {
	for pos, want := range map[string]struct {
		file string
		line int
	}{
		"main.go:12":             {"main.go", 12},
		" /srv/api/main.go:12:5": {"/srv/api/main.go", 12},
		"":                       {"", 0},
	} {
		if file, line := ParsePos(pos); file != want.file || line != want.line {
			t.Errorf("ParsePos(%q) = %q, %d, want %q, %d", pos, file, line, want.file, want.line)
		}
	}
}
