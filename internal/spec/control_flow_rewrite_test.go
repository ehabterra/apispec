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

package spec

import (
	"regexp"
	"strings"
	"testing"
)

// TestRewrittenBefore pins when a conditional leaves no path on which the first
// write of a variable reaches the read below it (`g = 0`, the other writes and
// `read(g)` in each body), and that any path that keeps it answers false.
func TestRewrittenBefore(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want bool
	}{
		{"if without else", `g = 0; if ok() { g = 1 }; read(g)`, false},
		{"if and else", `g = 0; if ok() { g = 1 } else { g = 2 }; read(g)`, true},
		{"an arm that keeps it", `g = 0; if ok() { g = 1 } else { ok() }; read(g)`, false},
		{"else if without else", `g = 0; if ok() { g = 1 } else if ok() { g = 2 }; read(g)`, false},
		{"else if and else", `g = 0; if ok() { g = 1 } else if ok() { g = 2 } else { g = 3 }; read(g)`, true},
		{"an arm that returns", `g = 0; if ok() { g = 1 } else { return }; read(g)`, true},
		{"an arm that panics", `g = 0; if ok() { panic(1) } else { g = 1 }; read(g)`, true},
		{"switch without default", "g = 0\nswitch {\ncase ok():\n g = 1\n}\nread(g)", false},
		{"switch with default", "g = 0\nswitch {\ndefault:\n g = 2\ncase ok():\n g = 1\n}\nread(g)", true},
		{"fallthrough to a write", "g = 0\nswitch {\ncase ok():\n fallthrough\ndefault:\n g = 1\n}\nread(g)", true},
		{"fallthrough to none", "g = 0\nswitch {\ncase ok():\n fallthrough\ncase ok():\n ok()\ndefault:\n g = 1\n}\nread(g)", false},
		{"break ahead of the write", "g = 0\nswitch {\ncase ok():\n if ok() { break }\n g = 1\ndefault:\n g = 2\n}\nread(g)", false},
		{"break ahead of a fallthrough", "g = 0\nswitch {\ncase ok():\n if ok() { break }\n fallthrough\ndefault:\n g = 1\n}\nread(g)", false},
		{"break ahead of a return", "g = 0\nswitch {\ncase ok():\n if ok() { break }\n return\ndefault:\n g = 1\n}\nread(g)", false},
		{"break of a loop ahead of a return", "g = 0\nswitch {\ncase ok():\n for ok() { if ok() { break } }\n return\ndefault:\n g = 1\n}\nread(g)", true},
		{"return ahead of the write", "g = 0\nif ok() {\n if ok() { return }\n g = 1\n} else {\n g = 2\n}\nread(g)", true},
		{"a write under an if in an arm", `g = 0; if ok() { if ok() { g = 1 } } else { g = 2 }; read(g)`, false},
		{"a nested if and else", `g = 0; if ok() { if ok() { g = 1 } else { g = 2 } } else { g = 3 }; read(g)`, true},
		{"a write in a loop in an arm", `g = 0; if ok() { for ok() { g = 1 } } else { g = 2 }; read(g)`, false},
		{"a write in a literal in an arm", `g = 0; if ok() { _ = func() { g = 1 } } else { g = 2 }; read(g)`, false},
		{"the conditional under an if", `g = 0; if ok() { if ok() { g = 1 } else { g = 2 } }; read(g)`, false},
		{"the conditional and the read under an if", `g = 0; if ok() { if ok() { g = 1 } else { g = 2 }; read(g) }`, true},
		{"the conditional in a loop", `g = 0; for ok() { if ok() { g = 1 } else { g = 2 } }; read(g)`, false},
		{"the conditional and the read in a loop", `g = 0; for ok() { if ok() { g = 1 } else { continue }; read(g) }`, true},
		{"a break over the conditional", `for { g = 0; if ok() { break }; if ok() { g = 1 } else { g = 2 } }; read(g)`, false},
		{"the conditional in a literal", `g = 0; _ = func() { if ok() { g = 1 } else { g = 2 } }; read(g)`, false},
		{"the read in a literal", `g = 0; if ok() { g = 1 } else { g = 2 }; func() { read(g) }()`, true},
		{"the read above the conditional", `g = 0; read(g); if ok() { g = 1 } else { g = 2 }`, false},
		{"the read in an arm", `g = 0; if ok() { read(g); g = 1 } else { g = 2 }`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "package main\n\nfunc ok() bool { return true }\n\nfunc read(int) {}\n\nfunc run() {\n\tvar g int\n" + tc.body + "\n}\n\nfunc main() { run() }\n"
			md := typedMeta(t, src)
			idx := newBlockIndex(md)
			var file string
			for f := range idx.byFile {
				file = f
			}
			posOf := func(offset int) codePos {
				before := src[:offset]
				return codePos{file: file, line: strings.Count(before, "\n") + 1, col: offset - strings.LastIndex(before, "\n")}
			}
			var writes []codePos
			for _, m := range regexp.MustCompile(`g = \d`).FindAllStringIndex(src, -1) {
				writes = append(writes, posOf(m[0]))
			}
			read := posOf(strings.Index(src, "read(g)"))
			if got := idx.rewrittenBefore(writes[0], writes, read); got != tc.want {
				t.Errorf("rewrittenBefore = %v, want %v for\n%s", got, tc.want, tc.body)
			}
		})
	}
	if (*blockIndex)(nil).rewrittenBefore(at(1, 1), nil, at(9, 1)) {
		t.Error("missing facts must keep the write")
	}

	t.Run("return without a write", func(t *testing.T) {
		idx := blockIndexOf(t, map[string]string{"h.go": `package main
func write() {}
func run(ok bool) {
	write()
	if ok {
		write()
		return
	} else {
		write()
	}
	read()
}
func read() {}`})
		from, writes := at(4, 2), []codePos{at(6, 3), at(9, 3)}
		if !idx.rewrittenBefore(from, writes[1:], at(11, 2)) || idx.statusReplaced(from, writes[1:]) {
			t.Error("the return skips the read but sends the recorded status")
		}
		if !idx.statusReplaced(from, writes) {
			t.Error("a write before the return replaces the recorded status")
		}
	})
}
