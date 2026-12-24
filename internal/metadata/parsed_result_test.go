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

package metadata

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

// TestParsedResultsOf checks whether `read()`, or the "id" key of the map from
// `vars()`, is known to be parsed by a call whose failure refuses the request.
func TestParsedResultsOf(t *testing.T) {
	const decls = `package p

type resp struct{ Status int }

func (r *resp) send(int) *resp { return r }

type myErr struct{}

func (myErr) Error() string { return "" }

type logger struct{}

func (logger) info(...any) {}

var (
	errBad error = myErr{}
	std    logger
)

func read() string              { return "" }
func vars() map[string]string   { return nil }
func atoi(string) (int, error)  { return 0, nil }
func two(string, int) (int, error) { return 0, nil }
func plain(string) int          { return 0 }
func mine(string) (int, myErr)  { return 0, myErr{} }
func raw([]byte) (int, error)   { return 0, nil }
func fail(*resp, int)           {}
func Errorf(string) error       { return errBad }
func maybe() error              { return nil }

`
	const (
		handler   = "func h(w *resp, ok bool, ch chan int) {\n"
		returning = "func h(w *resp, ok bool) error {\n"
		check     = "n, err := atoi(read()); if err != nil "
	)
	for _, tc := range []struct {
		name   string
		source string
		want   bool
	}{
		{"answered", handler + check + `{ fail(w, 400); return }; _ = n }`, true},
		{"in the if itself", handler + `if _, err := atoi(read()); err != nil { fail(w, 400); return } }`, true},
		{"nil first, or another reason", handler + `if n, err := atoi(read()); n < 0 || nil != err { fail(w, 400); return } }`, true},
		{"in a case", handler + `switch { case ok: ` + check + `{ fail(w, 400); return }; _ = n } }`, true},
		{"in a select", handler + `select { case <-ch: ` + check + `{ fail(w, 400); return }; _ = n } }`, true},
		{"in a package variable", `var h = func(w *resp) { ` + check + `{ fail(w, 400); return }; _ = n }`, true},
		{"on the parameter itself", handler + check + `{ w.send(422); return }; _ = n }`, true},
		{"on a chain", handler + check + `{ _ = w.send(500).send(1); return }; _ = n }`, true},
		{"compared with empty and measured", handler + `s := read(); if s == "" || "" != s || len(s) > 9 { return }; n, err := atoi(s); if err != nil { fail(w, 400); return }; _ = n }`, true},
		{"returned as is", returning + check + `{ return err }; _ = n; return nil }`, true},
		{"returned as a sentinel", returning + check + `{ return errBad }; _ = n; return nil }`, true},
		{"returned as a value", returning + check + `{ return myErr{} }; _ = n; return nil }`, true},
		{"returned as a pointer", returning + check + `{ return &myErr{} }; _ = n; return nil }`, true},
		{"returned as a new error", returning + check + `{ return Errorf("bad") }; _ = n; return nil }`, true},

		{"left before the answer", handler + check + `{ if ok { return }; fail(w, 400); return }; _ = n }`, false},
		{"skipped before the answer", handler + `for ok { ` + check + `{ if ok { continue }; fail(w, 400); return }; _ = n } }`, false},
		{"only logged", handler + check + `{ std.info(400, err); return }; _ = n }`, false},
		{"no error status", handler + check + `{ fail(w, 200); return }; _ = n }`, false},
		{"answered in a nested block", handler + check + `{ if ok { fail(w, 400) }; return }; _ = n }`, false},
		{"answered in a function literal", handler + check + `{ _ = w.send(func() int { return 400 }()); return }; _ = n }`, false},
		{"status kept in a variable", handler + check + `{ code := 400; _ = code; return }; _ = n }`, false},
		{"carries on", handler + check + `{ fail(w, 400) }; _ = n }`, false},
		{"empty block", handler + check + `{ }; _ = n }`, false},
		{"returned nil", returning + check + `{ return nil }; _ = n; return nil }`, false},
		{"returned a variable that may be nil", returning + `other := maybe(); ` + check + `{ return other }; _ = n; return nil }`, false},
		{"returned a call that may give nil", returning + check + `{ return maybe() }; _ = n; return nil }`, false},
		{"not every failure", handler + `n, err := atoi(read()); if err != nil && ok { fail(w, 400); return }; _ = n }`, false},
		{"another test", handler + `n, err := atoi(read()); if ok { fail(w, 400); return }; _, _ = n, err }`, false},
		{"tested after another statement", handler + `n, err := atoi(read()); if ok := ok; err != nil && ok { fail(w, 400); return }; _ = n }`, false},
		{"error dropped", handler + `n, _ := atoi(read()); if ok { fail(w, 400); return }; _ = n }`, false},
		{"one result", handler + `n := plain(read()); if n == 0 { fail(w, 400); return } }`, false},
		{"another error type", handler + `n, err := mine(read()); if err != (myErr{}) { fail(w, 400); return }; _ = n }`, false},
		{"bytes", handler + `n, err := raw([]byte(read())); if err != nil { fail(w, 400); return }; _ = n }`, false},
		{"a function value", handler + `f := atoi; n, err := f(read()); if err != nil { fail(w, 400); return }; _ = n }`, false},
		{"a literal called", handler + `n, err := func(string) (int, error) { return 0, nil }(read()); if err != nil { fail(w, 400); return }; _ = n }`, false},
		{"read elsewhere", handler + `s := read(); n, err := atoi(s); if err != nil { fail(w, 400); return }; _, _ = n, s }`, false},
		{"compared with a word", handler + `s := read(); if s == "all" { return }; n, err := atoi(s); if err != nil { fail(w, 400); return }; _ = n }`, false},
		{"ordered", handler + `s := read(); if s < "5" { return }; n, err := atoi(s); if err != nil { fail(w, 400); return }; _ = n }`, false},
		{"passed to a literal", handler + `s := read(); func(string) {}(s); n, err := atoi(s); if err != nil { fail(w, 400); return }; _ = n }`, false},
		{"given twice", handler + `s := read(); s = "1"; n, err := atoi(s); if err != nil { fail(w, 400); return }; _ = n }`, false},
		{"counted up", handler + `s := read(); s += "1"; n, err := atoi(s); if err != nil { fail(w, 400); return }; _ = n }`, false},
		{"a constant", handler + `_ = read(); n, err := atoi("1"); if err != nil { fail(w, 400); return }; _ = n }`, false},

		{"key", handler + `n, err := atoi(vars()["id"]); if err != nil { fail(w, 400); return }; _ = n }`, true},
		{"key of a variable, parsed twice", handler + `v := vars(); n, err := atoi(v["id"]); if err != nil { fail(w, 400); return }; m, err := atoi(v["id"]); if err != nil { fail(w, 400); return }; _, _ = n, m }`, true},
		{"key parsed two ways", handler + `v := vars(); n, err := atoi(v["id"]); if err != nil { fail(w, 400); return }; m, err := two(v["id"], 10); if err != nil { fail(w, 400); return }; _, _ = n, m }`, false},
		{"key also read as text", handler + `v := vars(); n, err := atoi(v["id"]); if err != nil { fail(w, 400); return }; _, _ = n, v["id"] }`, false},
		{"map handed on", handler + `v := vars(); n, err := atoi(v["id"]); if err != nil { fail(w, 400); return }; _, _ = n, v }`, false},
		{"map ranged over", handler + `v := vars(); n, err := atoi(v["id"]); if err != nil { fail(w, 400); return }; for range v { }; _ = n }`, false},
		{"map of its own", handler + `_ = vars(); v := map[string]string{}; n, err := atoi(v["id"]); if err != nil { fail(w, 400); return }; _ = n }`, false},
		{"key not constant", handler + `v, k := vars(), "id"; n, err := atoi(v[k]); if err != nil { fail(w, 400); return }; _ = n }`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "p.go", decls+tc.source+"\n", 0)
			if err != nil {
				t.Fatal(err)
			}
			info := &types.Info{
				Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
				Uses: map[*ast.Ident]types.Object{},
			}
			if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
				t.Fatal(err)
			}

			found := parsedResultsOf(file, info)
			got := false
			for call, parse := range found.calls {
				got = got || calledFunc(call, info).Name() == "read" && parse != nil
			}
			for _, keys := range found.keys {
				got = got || keys["id"] != nil
			}
			if got != tc.want {
				t.Errorf("parsed = %v, want %v", got, tc.want)
			}
		})
	}
	if found := parsedResultsOf(nil, nil); found.calls != nil || found.keys != nil {
		t.Error("no file has no parses")
	}
}
