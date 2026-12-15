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
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

// TestVarComputedValue covers the value recorded for a package var: one a
// constant expression initialises carries what go/types evaluated, escapes
// decoded, as a const does (issue #363); one a call or another var
// initialises carries none, since no value is known before the program runs.
func TestVarComputedValue(t *testing.T) {
	file, info := typeCheckWithSelections(t, `package p
func lookup(string) string { return "" }
const prefix = "X-"
var escaped = "X-\x54est"
var quoted = "W/\"1\""
var joined = prefix + "Joined"
var env = lookup("H")
var other = escaped
`)
	meta := &Metadata{StringPool: NewStringPool()}
	f := &File{Variables: map[string]*Variable{}}
	processVariables(file, info, "p", token.NewFileSet(), f, meta)

	want := map[string]string{"escaped": "X-Test", "quoted": `W/"1"`, "joined": "X-Joined"}
	for name, v := range f.Variables {
		if meta.StringPool.GetString(v.Tok) != "var" {
			continue
		}
		cv, ok := v.ComputedValue.(constant.Value)
		w, wantValue := want[name]
		switch {
		case !wantValue && v.ComputedValue != nil:
			t.Errorf("%s: computed value %v, want none", name, v.ComputedValue)
		case wantValue && (!ok || cv.Kind() != constant.String || constant.StringVal(cv) != w):
			t.Errorf("%s: computed value %v, want %q", name, v.ComputedValue, w)
		}
	}
	for _, name := range []string{"escaped", "quoted", "joined", "env", "other"} {
		if f.Variables[name] == nil {
			t.Errorf("%s not recorded", name)
		}
	}
}

// TestPackageVarAddressed covers the package variables recorded as having
// their address taken (issue #363): through `&`, a field or element of one,
// a pointer method, or a package-level initializer. A value-receiver method,
// a plain read, and an address taken of a local that shadows the name are
// not.
func TestPackageVarAddressed(t *testing.T) {
	file, info := typeCheckWithSelections(t, `package p
type counter struct{ n int }
func (c *counter) inc()    { c.n++ }
func (c counter) get() int { return c.n }
func set(*string)          {}
var flagged, viaInit, untouched, shadowed, read string
var cfg struct{ name string }
var list [2]string
var ptr counter
var val counter
var alias = &viaInit
func main() {
	set(&flagged)
	set(&cfg.name)
	set(&list[0])
	ptr.inc()
	_ = val.get()
	_ = read
	shadowed := "local"
	set(&shadowed)
	_ = untouched
}
`)
	meta := &Metadata{StringPool: NewStringPool()}
	recordAddressedVars(file, info, meta)

	want := map[string]bool{"flagged": true, "cfg": true, "list": true, "ptr": true, "viaInit": true}
	for _, name := range []string{"flagged", "cfg", "list", "ptr", "viaInit", "val", "read", "shadowed", "untouched"} {
		if got := meta.PackageVarAddressed("p", name); got != want[name] {
			t.Errorf("%s: addressed = %v, want %v", name, got, want[name])
		}
	}
	if (&Metadata{}).PackageVarAddressed("p", "flagged") {
		t.Error("metadata without the fact reports an address taken")
	}
}

// TestPackageVarAddressed_CrossPackage covers an address taken in one package
// of a variable declared in another: the fact is recorded under the declaring
// package, not the file's own, and a same-named variable of the file's package
// is left alone.
func TestPackageVarAddressed_CrossPackage(t *testing.T) {
	fset := token.NewFileSet()
	check := func(path, src string, imp types.Importer) (*ast.File, *types.Info, *types.Package) {
		t.Helper()
		file, err := parser.ParseFile(fset, path+".go", src, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		info := &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
		}
		pkg, err := (&types.Config{Importer: imp}).Check(path, fset, []*ast.File{file}, info)
		if err != nil {
			t.Fatalf("typecheck %s: %v", path, err)
		}
		return file, info, pkg
	}
	_, _, q := check("example.com/q", `package q
type Counter struct{ N int }
func (c *Counter) Inc() { c.N++ }
var Cfg struct{ Name string }
var Hits Counter
var Plain string
`, nil)
	file, info, _ := check("example.com/p", `package p
import "example.com/q"
var Cfg string
func set(*string) {}
func main() {
	set(&q.Cfg.Name)
	q.Hits.Inc()
	_ = q.Plain
	_ = Cfg
}
`, importerFunc(func(string) (*types.Package, error) { return q, nil }))

	meta := &Metadata{StringPool: NewStringPool()}
	recordAddressedVars(file, info, meta)

	for _, c := range []struct {
		pkg, name string
		want      bool
	}{
		{"example.com/q", "Cfg", true},
		{"example.com/q", "Hits", true},
		{"example.com/q", "Plain", false},
		{"example.com/p", "Cfg", false},
	} {
		if got := meta.PackageVarAddressed(c.pkg, c.name); got != c.want {
			t.Errorf("%s.%s: addressed = %v, want %v", c.pkg, c.name, got, c.want)
		}
	}
}

// TestPackageVarAssignedInInitializer covers the package variables a function
// literal in a package-level initializer assigns (issue #801): directly, nested
// in a composite initializer or in another literal, by an op-assignment, through
// parentheses, as an assignment-form range clause's key or value, by an
// increment, and in another package through its selector. A local declared in
// the literal — by `:=`, `var`, a `:=` range clause, or as the literal's
// parameter — shares only the name, and a write in a function body is
// AssignmentMap's to record, not this.
func TestPackageVarAssignedInInitializer(t *testing.T) {
	fset := token.NewFileSet()
	check := func(path, src string, imp types.Importer) (*ast.File, *types.Info, *types.Package) {
		t.Helper()
		file, err := parser.ParseFile(fset, path+".go", src, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		info := &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
		}
		pkg, err := (&types.Config{Importer: imp}).Check(path, fset, []*ast.File{file}, info)
		if err != nil {
			t.Fatalf("typecheck %s: %v", path, err)
		}
		return file, info, pkg
	}
	_, _, q := check("example.com/q", `package q
var Remote, Untouched string
`, nil)
	file, info, _ := check("example.com/p", `package p
import "example.com/q"
var direct, nested, deep, counter, paren, defined, declared, param, inFunc, never string
var rangeKey, rangeValue, rangeDefined string
var ticks int
var setup = func() { direct = "x" }
var hooks = []func(){ func() { nested = "x" } }
var registry = map[string]struct{ run func() }{
	"a": {run: func() { inner := func() { deep = "x" }; inner() }},
}
var bump = func() { counter += "x"; (paren) = "x" }
var shadows = func(param string) {
	defined := "x"
	var declared string
	declared = "x"
	param = "x"
	_, _ = defined, declared
}
var remote = func() { q.Remote = "x" }
var loops = func() {
	for rangeKey = range map[string]int{} {
	}
	for _, rangeValue = range []string{"x"} {
	}
	for _, rangeDefined := range []string{"x"} {
		_ = rangeDefined
	}
	ticks++
}
func main() { inFunc = "x" }
`, importerFunc(func(string) (*types.Package, error) { return q, nil }))

	meta := &Metadata{StringPool: NewStringPool()}
	recordInitializerWrites(file, info, meta)

	for _, c := range []struct {
		pkg, name string
		want      bool
	}{
		{"example.com/p", "direct", true},
		{"example.com/p", "nested", true},
		{"example.com/p", "deep", true},
		{"example.com/p", "counter", true},
		{"example.com/p", "paren", true},
		{"example.com/q", "Remote", true},
		{"example.com/p", "rangeKey", true},
		{"example.com/p", "rangeValue", true},
		{"example.com/p", "ticks", true},
		{"example.com/p", "rangeDefined", false},
		{"example.com/p", "defined", false},
		{"example.com/p", "declared", false},
		{"example.com/p", "param", false},
		{"example.com/p", "inFunc", false},
		{"example.com/p", "never", false},
		{"example.com/q", "Untouched", false},
		{"example.com/p", "Remote", false},
	} {
		if got := meta.PackageVarAssignedInInitializer(c.pkg, c.name); got != c.want {
			t.Errorf("%s.%s: assigned = %v, want %v", c.pkg, c.name, got, c.want)
		}
	}
	if (&Metadata{}).PackageVarAssignedInInitializer("example.com/p", "direct") {
		t.Error("metadata without the fact reports a write")
	}
}
