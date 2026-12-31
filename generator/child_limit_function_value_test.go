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

package generator

import (
	"fmt"
	"strings"
	"testing"
)

func TestChildLimitFunctionValues(t *testing.T) {
	const limit = 5
	// The harmless callback contains a response match so it can reach the cap
	// without registering a route.
	const helpers = `
func call(f func(*http.ServeMux), m *http.ServeMux) { f(m) }
func forward(f func(*http.ServeMux), m *http.ServeMux) { g := f; call(g, m) }
func noop(m *http.ServeMux) {
 if w, ok := any(m).(http.ResponseWriter); ok { w.WriteHeader(200) }
}
`
	// Each invoke format receives the registrar index.
	// The capped path counts record the existing expansion for each call form.
	for _, tc := range []struct {
		name, invoke, extra, tail string
		cutPaths                  int
	}{
		{name: "parameter", invoke: "call(reg%[1]d, m)", cutPaths: limit},
		{name: "forwarded alias", invoke: "forward(reg%[1]d, m)", cutPaths: limit},
		{name: "direct control", invoke: "reg%[1]d(m)", cutPaths: limit},
		{name: "local variable control", invoke: "f%[1]d := reg%[1]d; f%[1]d(m)", cutPaths: limit + 1},
		{name: "local wrapper", invoke: "wrap%[1]d(m)", cutPaths: 0},
		{name: "local wrapper through variable", invoke: "f%[1]d := wrap%[1]d; f%[1]d(m)", cutPaths: limit + 1},
		{name: "harmless callbacks", invoke: "call(reg%[1]d, m)", cutPaths: limit, tail: "call(noop, m)"},
		{
			name: "parameter shadows registrar", invoke: "call(reg%[1]d, m)", cutPaths: limit, tail: "call(noop, m)",
			extra: "func f(m *http.ServeMux) { m.HandleFunc(\"GET /shadowed\", h) }\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var src strings.Builder
			src.WriteString(helpers + tc.extra)
			wantRaised := limit + 1
			if tc.tail != "" {
				wantRaised = limit
			}
			for i := range wantRaised {
				fmt.Fprintf(&src, "func reg%d(m *http.ServeMux) { m.HandleFunc(\"GET /r%d\", h) }\n", i, i)
				fmt.Fprintf(&src, "func wrap%d(m *http.ServeMux) { g := reg%d; g(m) }\n", i, i)
			}
			src.WriteString("func sub() *http.ServeMux {\n m := http.NewServeMux()\n")
			for i := range wantRaised {
				fmt.Fprintf(&src, tc.invoke+"\n", i)
			}
			if tc.tail != "" {
				src.WriteString(tc.tail + "\n")
			}
			src.WriteString(`return m
}
func main() {
	root := http.NewServeMux()
	root.Handle("/v/", http.StripPrefix("/v", sub()))
	_ = http.ListenAndServe(":8080", root)
}
`)
			dir := childLimitProgram(t, src.String())
			cut := runChildLimit(t, dir, limit)
			raised := runChildLimit(t, dir, 3*limit)
			wantCount := wantRaised - limit
			if f := hasTruncationFinding(cut.findings); cut.count != wantCount || (f != nil) != (wantCount > 0) {
				t.Errorf("limit %d: reports=%d, finding=%v; want %d reports", limit, cut.count, f, wantCount)
			}
			if cut.paths != tc.cutPaths || raised.paths != wantRaised || raised.count != 0 || hasTruncationFinding(raised.findings) != nil {
				t.Errorf("want %d capped paths and %d raised paths with no report; capped=%+v raised=%+v", tc.cutPaths, wantRaised, cut, raised)
			}
			for i := range wantRaised {
				path := fmt.Sprintf("/v/r%d", i)
				if !raised.pathSet[path] || cut.pathSet[path] != (i < tc.cutPaths) {
					t.Errorf("%s: capped=%t raised=%t", path, cut.pathSet[path], raised.pathSet[path])
				}
			}
		})
	}
}

func TestChildLimitFunctionValueAcrossInvocations(t *testing.T) {
	// Both mounts drop the same call site in sub, with different bindings.
	const src = `
func noop(m *http.ServeMux) {
 if w, ok := any(m).(http.ResponseWriter); ok { w.WriteHeader(200) }
}
func reg(m *http.ServeMux) { m.HandleFunc("GET /r", h) }
func call(f func(*http.ServeMux), m *http.ServeMux) { f(m) }
func sub(f func(*http.ServeMux)) *http.ServeMux {
 m := http.NewServeMux()
 call(noop, m)
 call(noop, m)
 call(noop, m)
 call(noop, m)
 call(noop, m)
 call(f, m)
 return m
}
func main() {
 root := http.NewServeMux()
 root.Handle("/a/", http.StripPrefix("/a", sub(noop)))
 root.Handle("/b/", http.StripPrefix("/b", sub(%s)))
 _ = http.ListenAndServe(":8080", root)
}
`
	for _, tc := range []struct {
		callback string
		count    int
	}{
		{callback: "noop"},
		{callback: "reg", count: 1},
	} {
		t.Run(tc.callback, func(t *testing.T) {
			dir := childLimitProgram(t, fmt.Sprintf(src, tc.callback))
			cut := runChildLimit(t, dir, 5)
			if cut.count != tc.count || (hasTruncationFinding(cut.findings) != nil) != (tc.count > 0) {
				t.Errorf("want %d child-limit reports, got %+v", tc.count, cut)
			}
			if cut.paths != tc.count || cut.pathSet["/b/r"] != (tc.callback == "reg") {
				t.Errorf("unexpected paths for callback %s: %v", tc.callback, cut.pathSet)
			}
		})
	}
}

func TestChildLimitDroppedCallback(t *testing.T) {
	const limit = 5
	const helpers = `
type Routes struct{}
func (Routes) Register(m *http.ServeMux) { m.HandleFunc("GET /last", h) }
func (Routes) Noop(m *http.ServeMux) { noop(m) }
func noop(m *http.ServeMux) {
 if w, ok := any(m).(http.ResponseWriter); ok { w.WriteHeader(200) }
}
func call(f func(*http.ServeMux), m *http.ServeMux) { f(m) }
func callShadowed(reg func(*http.ServeMux), m *http.ServeMux) { reg(m) }
type registrar func(*http.ServeMux)
`
	for _, tc := range []struct {
		name, extra, dropped string
		registers            bool
		shadowed, direct     bool
	}{
		{name: "method value", dropped: "call(Routes{}.Register, m)", registers: true},
		{name: "method value shadows registrar", shadowed: true, dropped: "callShadowed(Routes{}.Register, m)", registers: true},
		{name: "harmless method value shadows registrar", shadowed: true, dropped: "callShadowed(Routes{}.Noop, m)"},
		{
			name:      "local method value called directly",
			extra:     "func last(m *http.ServeMux) { r := Routes{}; f := r.Register; f(m) }\n",
			dropped:   "last(m)",
			registers: true,
			direct:    true,
		},
		{
			name:      "function type conversion",
			extra:     "func last(m *http.ServeMux) { m.HandleFunc(\"GET /last\", h) }\n",
			dropped:   "call(registrar(last), m)",
			registers: true,
		},
		{
			name: "unrelated inner calls",
			extra: "func register(m *http.ServeMux) { m.HandleFunc(\"GET /last\", h) }\n" +
				"func last(f func(*http.ServeMux), m *http.ServeMux) {\n" + strings.Repeat("noop(m)\n", 1100) + "f(m)\n}\n",
			dropped:   "last(register, m)",
			registers: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var src strings.Builder
			src.WriteString(helpers + tc.extra)
			invoke := "call(reg%d, m)\n"
			if tc.shadowed {
				src.WriteString("func reg(m *http.ServeMux) { m.HandleFunc(\"GET /shadowed\", h) }\n")
				invoke = "callShadowed(reg%d, m)\n"
			}
			if tc.direct {
				invoke = "reg%d(m)\n"
			}
			for i := range limit {
				fmt.Fprintf(&src, "func reg%d(m *http.ServeMux) { m.HandleFunc(\"GET /r%d\", h) }\n", i, i)
			}
			src.WriteString("func sub() *http.ServeMux {\n m := http.NewServeMux()\n")
			for i := range limit {
				fmt.Fprintf(&src, invoke, i)
			}
			src.WriteString(tc.dropped + "\nreturn m\n}\n" + `
func main() {
 root := http.NewServeMux()
 root.Handle("/v/", http.StripPrefix("/v", sub()))
 _ = http.ListenAndServe(":8080", root)
}
`)
			dir := childLimitProgram(t, src.String())
			cut := runChildLimit(t, dir, limit)
			raised := runChildLimit(t, dir, 1500)
			wantCount := 0
			if tc.registers {
				wantCount = 1
			}
			if cut.count != wantCount || (hasTruncationFinding(cut.findings) != nil) != tc.registers {
				t.Errorf("want %d child-limit reports, got %+v", wantCount, cut)
			}
			if cut.paths != limit || cut.pathSet["/v/last"] ||
				raised.paths != limit+wantCount || raised.pathSet["/v/last"] != tc.registers ||
				raised.count != 0 || hasTruncationFinding(raised.findings) != nil {
				t.Errorf("want %d capped paths and %d raised paths with no report; capped=%+v raised=%+v",
					limit, limit+wantCount, cut, raised)
			}
		})
	}
}
