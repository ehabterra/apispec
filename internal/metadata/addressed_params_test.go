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
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
	"testing"
)

// typeCheckWithSelections type-checks src with the method selections recorded,
// which the implicit address of a pointer-method call is read from.
func typeCheckWithSelections(t *testing.T, src string) (*ast.File, *types.Info) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	return file, info
}

// TestAddressedParams covers the parameters whose address a body takes: an
// explicit `&`, through a field or an index too, inside a closure, and the
// implicit one of a pointer method called on a value. A value method, a
// pointer-typed parameter's method, a shadowing local and a plain read take
// none.
func TestAddressedParams(t *testing.T) {
	src := `package p
type Seg string
func (s *Seg) Clean() { *s = "/x" }
func (s Seg) Len() int { return len(s) }
type S struct{ f string }
func set(p *string) { *p = "/x" }
func Explicit(res string) string { set(&res); return res }
func Paren(res string) string { set(&(res)); return res }
func Field(v S, w [2]string) string { set(&v.f); set(&w[0]); return v.f }
func Closure(res string) string { func() { set(&res) }(); return res }
func PtrMethod(res Seg) Seg { res.Clean(); return res }
func MethodValue(res Seg) Seg { f := res.Clean; f(); return res }
func ValueMethod(res Seg) int { return res.Len() }
func PtrParam(res *Seg) *Seg { res.Clean(); return res }
func Shadow(res string) string { { res := "/y"; set(&res) }; return res }
func Read(res string) string { return res }
func (s Seg) Recv(res string) string { set(&res); return res }
`
	file, info := typeCheckWithSelections(t, src)
	want := map[string][]string{
		"Explicit":    {"res"},
		"Paren":       {"res"},
		"Field":       {"v", "w"},
		"Closure":     {"res"},
		"PtrMethod":   {"res"},
		"MethodValue": {"res"},
		"Recv":        {"res"},
	}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if got := addressedParams(fn, info); !slices.Equal(got, want[fn.Name.Name]) {
			t.Errorf("addressedParams(%s) = %v, want %v", fn.Name.Name, got, want[fn.Name.Name])
		}
	}
}

// TestShadowedParams covers every declaration form that can shadow a
// parameter inside the body, and the forms that reuse or only read it: a
// top-level `:=` that redeclares res alongside a new variable is a write to
// the parameter, not a shadow.
func TestShadowedParams(t *testing.T) {
	src := `package p
func f() (string, error) { return "", nil }
func Var(res string) string { if res == "" { var res = "/x"; return res }; return res }
func Define(res string) string { { res := "/x"; _ = res }; return res }
func Range(res string, xs []string) string { for _, res := range xs { return res }; return res }
func Switch(res any) any { switch res := res.(type) { case string: return res }; return res }
func Closure(res, other string) string { g := func(other string) string { return other }; return g(res) }
func Redeclare(res string) string { res, err := f(); _ = err; return res }
func Read(res string) string { return res }
func (s S) Method(res string) string { if s.ok { var res string; return res }; return res }
type S struct{ ok bool }
`
	file, info := typeCheckWithSelections(t, src)
	want := map[string][]string{
		"Var":     {"res"},
		"Define":  {"res"},
		"Range":   {"res"},
		"Switch":  {"res"},
		"Closure": {"other"},
		"Method":  {"res"},
	}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if got := shadowedParams(fn, info); !slices.Equal(got, want[fn.Name.Name]) {
			t.Errorf("shadowedParams(%s) = %v, want %v", fn.Name.Name, got, want[fn.Name.Name])
		}
	}
}

// TestShadowDecls covers the writes to a local named like a parameter that are
// no assignment statement: `var`, with a value and without, and both variables
// of a range. A declaration that writes another name is none; a range clause
// that assigns the parameter itself is recorded, and is not marked Shadow.
func TestShadowDecls(t *testing.T) {
	src := `package p
func f() (string, error) { return "", nil }
func Fn(res string, xs []string, ok bool) {
	if ok { var res = "a"; _ = res }
	{ var res string; _ = res }
	{ var res, err = f(); _, _ = res, err }
	for _, res := range xs { _ = res }
	for res := range xs { _ = res }
	for _, res = range xs { _ = res }
	{ res := ""; for _, res = range xs { _ = res } }
	for other := 0; other < len(xs); other++ { var n = other; _ = n }
}
type S struct{}
func (S) M(res string) { { var res = "b"; _ = res } }
func (S) None(string) { var res = "c"; _ = res }
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)

	check := func(scope string, decls map[string][]Assignment, want ...string) {
		t.Helper()
		var got []string
		for _, w := range decls["res"] {
			value := CallArgToString(&w.Value)
			if !w.Shadow {
				value = "param " + value
			}
			if w.Decl {
				value = "new " + value
			}
			got = append(got, value)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: ShadowDecls = %q, want %q", scope, got, want)
		}
		if len(want) == 0 && decls != nil || len(want) > 0 && len(decls) != 1 {
			t.Errorf("%s: ShadowDecls names %d variables, want res alone", scope, len(decls))
		}
	}
	check("Fn", md.FunctionInPackage("p", "Fn").ShadowDecls,
		"new a", "new ", "new func() (string, error)()", "new xs", "new xs", "param xs", "xs")
	check("f", md.FunctionInPackage("p", "f").ShadowDecls)
	methods := md.TypeInPackage("p", "S").Methods
	for i := range methods {
		switch name := md.StringPool.GetString(methods[i].Name); name {
		case "M":
			check(name, methods[i].ShadowDecls, "new b")
		case "None":
			check(name, methods[i].ShadowDecls)
		}
	}
}

// TestReadParams covers which parameters a body mentions: a local that took a
// parameter's name is another variable, and a closure's reads count.
func TestReadParams(t *testing.T) {
	src := `package p
func Fn(a, b, c, d string, _ int) {
	{ a := ""; _ = a }
	{ b := b; _ = b }
	func() { _ = c }()
	func(d string) { _ = d }("")
}
type S struct{ d string }
func (s S) M(a, d string) { _ = s.d; a = "" }
func (S) None(a string) { var a2 = "c"; _ = a2 }
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)
	got := map[string][]string{"Fn": md.FunctionInPackage("p", "Fn").ReadParams}
	methods := md.TypeInPackage("p", "S").Methods
	for i := range methods {
		got[md.StringPool.GetString(methods[i].Name)] = methods[i].ReadParams
	}
	want := map[string][]string{"Fn": {"b", "c"}, "M": {"a"}, "None": nil}
	for name := range want {
		if !slices.Equal(got[name], want[name]) {
			t.Errorf("%s: ReadParams = %q, want %q", name, got[name], want[name])
		}
	}
}

// TestSliceWrites covers what is recorded of a slice variable beside its
// assignments, whatever its name: `var` declarations and range clauses, the
// variable ranging over a parameter, and the changes made without assigning it.
func TestSliceWrites(t *testing.T) {
	src := `package p
type list []string
func Fn(in ...string) {
	var a []string
	var b list = in
	for _, c := range [][]string{in} { _ = c }
	for i, d := range in { _, _ = i, d }
	for _, in = range [][]string{a} { }
	for _, e := range a { var n int; _, _ = e, n }
	a[0] = "x"
	copy(b, a)
	f := []string{}
	set(&f)
	g := in[1:]
	h := in[:1]
	var k [2]string
	l, m := k[:], (&k)[1:]
	_, _, _, _ = g, h, l, m
}
func set(p *[]string) {}
func copy(a, b []string) {}
type S struct{}
func (S) M() { c, d, e := []string{}, []string{}, [2]string{}; (c)[0], e[0] = "", ""; _ = &d[0] }
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)
	fn := md.FunctionInPackage("p", "Fn")

	got := map[string]string{}
	for name, writes := range fn.ShadowDecls {
		for _, w := range writes {
			if w.Shadow {
				t.Errorf("%s: marked Shadow, and no parameter has its variable's name", name)
			}
			form := CallArgToString(&w.Value)
			if w.Range {
				form = "range " + form
			}
			got[name] += form + ";"
		}
	}
	for name, want := range map[string]string{"a": ";", "b": "in;", "i": "range in;", "d": "range in;"} {
		if got[name] != want {
			t.Errorf("writes to %s = %q, want %q", name, got[name], want)
		}
	}
	for _, name := range []string{"c", "in"} {
		if w := fn.ShadowDecls[name]; len(w) != 1 || !w[0].Range {
			t.Errorf("writes to %s = %+v, want one range clause", name, w)
		}
	}
	for _, name := range []string{"e", "n"} {
		if w, ok := fn.ShadowDecls[name]; ok {
			t.Errorf("%s is no slice and ranges over no parameter, recorded %+v", name, w)
		}
	}

	// The package's own copy is no builtin, so it changes nothing here.
	checkStores(t, "Fn", fn.SliceStores, map[string]string{"a": "x;to copy[1];", "b": "to copy[0];", "f": "?;", "g": "to copy[0];", "h": "to copy[0];", "in": "to copy[0];"})
	// An array is no slice.
	checkStores(t, "M", md.TypeInPackage("p", "S").Methods[0].SliceStores, map[string]string{"c": ";", "d": "?;"})
	for name, want := range map[string]bool{"g": false, "h": true} {
		if got := fn.AssignmentMap[name][0].Value.Capped; got != want {
			t.Errorf("%s: Capped = %v, want %v", name, got, want)
		}
	}
	for name, want := range map[string]bool{"g": false, "l": true, "m": true} {
		if got := fn.AssignmentMap[name][0].Value.OfArray; got != want {
			t.Errorf("%s: OfArray = %v, want %v", name, got, want)
		}
	}
}

// checkStores compares recorded slice stores, each value followed by ";", with
// "?" for one that is not known, "to " before the function the slice is passed
// to, with the number of the argument, "of " before a slice it is an element of and
// "shadow " where the variable is not the parameter of its name.
func checkStores(t *testing.T, scope string, stores map[string][]Assignment, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	for name, writes := range stores {
		for _, w := range writes {
			value := CallArgToString(&w.Value)
			if w.Value.GetKind() == "" {
				value = "?"
			}
			if h := w.Handed; h != nil {
				value = fmt.Sprintf("to %s[%d]", w.Value.Meta.StringPool.GetString(h.Name), h.Arg)
				if h.Spread {
					value += "..."
				}
			}
			if w.Range {
				value = "of " + value
			}
			if w.Shadow {
				value = "shadow " + value
			}
			got[name] += value + ";"
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf("%s: stores = %q, want %q", scope, got, want)
	}
}

// TestSliceStores covers what is recorded as put in a slice's elements: through
// any expression that names the variable, by each statement that can, and
// through another variable that shares its array.
func TestSliceStores(t *testing.T) {
	cases := map[string]struct {
		body string
		want map[string]string
	}{
		"Element":      {`a[0] = x`, map[string]string{"a": "x;"}},
		"View":         {`a[:][0] = x; (a[1:])[0] = y`, map[string]string{"a": "x;y;"}},
		"Converted":    {`list(a)[0] = x`, map[string]string{"a": "x;"}},
		"Tuple":        {`a[0], b[0] = x, y`, map[string]string{"a": "x;", "b": "y;"}},
		"Copy":         {`copy(a, b); copy(b[1:], in)`, map[string]string{"a": "of b;", "b": "of in;"}},
		"Address":      {`p, q, r := &a, &b[0], &c[:][0]; _, _, _ = p, q, r`, map[string]string{"a": "?;", "b": "?;", "c": "?;"}},
		"Range":        {`for _, a[0] = range in { }`, map[string]string{"a": "of in;"}},
		"RangeDeclare": {`for _, v := range a { _ = v }`, map[string]string{}},
		"Read":         {`x = a[0]; y = len(a[1:]); _ = append(a, x)`, map[string]string{}},

		// The array is another variable's as well.
		"Alias":        {`d := a; d[0] = x`, map[string]string{"a": "x;", "d": "x;"}},
		"AliasBase":    {`d := a[1:]; a[0] = x; _ = d`, map[string]string{"a": "x;", "d": "x;"}},
		"AliasVar":     {`var d = list(a); d[0] = x`, map[string]string{"a": "x;", "d": "x;"}},
		"AliasOfAlias": {`d := a; e := d; e[0] = x`, map[string]string{"a": "x;", "d": "x;", "e": "x;"}},
		"AliasTwice":   {`d, e := a, a; e[0] = x; _ = d`, map[string]string{"a": "x;", "d": "x;", "e": "x;"}},
		"Grown":        {`d := append(a, x); d[0] = y`, map[string]string{"a": "y;", "d": "y;"}},
		"GrownBase":    {`d := append(a, x); a[0] = y; _ = d`, map[string]string{"a": "y;"}},
		"Spread":       {`d := append([]int{}, a...); d[0] = x`, map[string]string{"d": "x;"}},
		// An append writes over what the base does not show and others do.
		"Over":        {`_ = append(a[:0], x, y)`, map[string]string{"a": "x;y;"}},
		"OverAll":     {`_ = append(a[:1], b...)`, map[string]string{"a": "of b;"}},
		"OverTwice":   {`_ = append(append(a[:0], x), y)`, map[string]string{"a": "y;x;"}},
		"OverVar":     {`d := a[:0]; e := list(d); e = append(e, x)`, map[string]string{"a": "x;", "d": "x;"}},
		"OverReset":   {`a = append(a[:0], x)`, map[string]string{}},
		"OverResult":  {`d := append(a[:0], x); _ = d`, map[string]string{"a": "x;"}},
		"OverBase":    {`d := append(a[:0], x); a[0] = y; _ = d`, map[string]string{"a": "x;y;", "d": "y;"}},
		"OverNothing": {`_ = append(a[:0]); _ = append(a[1:], x); _ = append(b[:1:1], y)`, map[string]string{}},
		"OverRoom":    {`d := make([]int, 0, 4); e := append(d, x); d = append(d, y); _ = e`, map[string]string{"d": "x;", "e": "y;"}},
		"OverExact":   {`d := make([]int, 2); e := append(d, x); d = append(d, y); _ = e`, map[string]string{}},
		"OverClipped": {`d := a[:1:1]; d = append(d, x); e := a[:1:2]; e = append(e, y)`, map[string]string{"a": "y;", "d": "y;"}},
		// Cut at an upper bound, it may go on to where an append put its elements.
		"Past":        {`d := append(a, x); a[:cap(a)][0] = y; _ = d`, map[string]string{"a": "y;", "d": "y;"}},
		"PastCopy":    {`d := append(a, x); copy(a[:cap(a)], b); _ = d`, map[string]string{"a": "of b;", "d": "of b;"}},
		"PastVar":     {`d := append(a, x); e := a[:9:9]; f := e; f[8] = y; _ = d`, map[string]string{"a": "y;", "d": "y;", "e": "y;", "f": "y;"}},
		"PastClipped": {`d := append(a[:1:1], x); a[:2][1] = y; _ = d`, map[string]string{"a": "y;"}},
		"PastExact":   {`e := a[:1:1]; d := append(e, x); e[0] = y; _ = d`, map[string]string{"a": "y;", "e": "y;"}},
		"PastRoomy":   {`e := a[:1:1]; e = append(e, y); d := append(e, x); e[0] = y; _ = d`, map[string]string{"a": "y;", "d": "y;", "e": "y;"}},
		"PastLiteral": {`_ = func(e []int) { e2 := e[:1:1]; d := append(e, x); e[:2][0] = y; _, _ = d, e2 }`, map[string]string{"d": "y;", "e": "y;", "e2": "y;"}},
		"PastPair":    {`e := a[:1:1]; e, x = two(); d := append(e, x); e[0] = y; _ = d`, map[string]string{"a": "y;", "d": "y;", "e": "y;"}},
		"PastPointer": {`e := a[:1:1]; p := &e; _ = p; d := append(e, x); e[0] = y; _ = d`, map[string]string{"a": "?;y;", "d": "?;y;", "e": "?;y;"}},
		"PastParam":   {`a = a[:1:1]; d := append(a, x); a[0] = y; _ = d`, map[string]string{"a": "y;", "d": "y;"}},
		"PastFrom":    {`d := append(a, x); a[1:][0] = y; _ = d`, map[string]string{"a": "y;"}},
		// clear leaves nil in every element.
		"Clear":     {`clear(a)`, map[string]string{"a": "nil;"}},
		"ClearView": {`d := a[1:]; clear(d)`, map[string]string{"a": "nil;", "d": "nil;"}},
		"ClearMap":  {`clear(map[int]int{}); clear := func([]int) {}; clear(a)`, map[string]string{"a": "to [0];"}},
		// What a function stores in a slice it is passed is for its own record
		// to say, and for nobody's where the call does not name it.
		"Handed":       {`mix(a, b...); take(x, a[1:])`, map[string]string{"a": "to mix[0];to take[1];", "b": "to mix[1]...;"}},
		"HandedAlias":  {`d := list(a); take(x, d)`, map[string]string{"a": "to take[1];", "d": "to take[1];"}},
		"HandedMethod": {`d := list(a); list{}.Put(b); d.Len()`, map[string]string{"a": "to Len[-1];", "b": "to Put[0];", "d": "to Len[-1];"}},
		"HandedType":   {`each(a); each[int](b)`, map[string]string{"a": "to each[0];", "b": "to each[0];"}},
		"HandedFunc":   {`v := take; v(x, a); var s setter; s.Set(b); list.Put(nil, c)`, map[string]string{"a": "to [1];", "b": "to [0];", "c": "to [1];"}},
		"HandedIn":     {`all(a, b); _ = list(a); _ = [][]int{a}`, map[string]string{}},
		// Taken as an interface, it can be asserted back and stored in.
		"HandedAny":   {`show(a); show(x)`, map[string]string{"a": "to show[0];"}},
		"Asserted":    {`var v any = a; v.([]int)[0] = x; w := v.([]int); w[1] = y`, map[string]string{"v": "x;y;", "w": "x;y;"}},
		"AssertedNot": {`var v any = a; v.(map[int]int)[0] = x; _ = v.([]int)[0]`, map[string]string{}},
		// A pointer method is called on the slice's address.
		"Method":     {`d := list(a); d.Set(b)`, map[string]string{"a": "?;", "b": "to Set[0];", "d": "?;"}},
		"MethodElem": {`d := []list{a}; d[0].Set(nil)`, map[string]string{"d": "?;"}},
		"PastMethod": {`e := list(a[:1:1]); d := append(e, x); e.Set(nil); e[:2][1] = y; _ = d`, map[string]string{"a": "?;y;", "d": "?;y;", "e": "?;y;"}},
		"OverCalled": {`_ = append(a[:f():f()], x); _ = append(b[:len(b):len(b)], x); _ = append(c[:int(x):int(x)], x)`, map[string]string{"a": "x;"}},
		"Parameter":  {`{ in := a; in[0] = x }; in[0] = y`, map[string]string{"a": "x;", "in": "shadow x;y;"}},
	}
	var src strings.Builder
	src.WriteString("package p\ntype list []int\nfunc f() int { return 0 }\nfunc two() (hs []int, n int) { return }\n")
	src.WriteString(`
func take(n int, hs []int)       {}
func mix(a []int, b ...int)      {}
func all(hs ...[]int)            {}
func show(v any)                 {}
func each[T any](hs []T)         {}
func (l *list) Set(hs []int)     {}
func (l list) Put(hs []int)      {}
func (l list) Len() int          { return len(l) }
type setter interface{ Set(hs []int) }
`)
	for name, tc := range cases {
		fmt.Fprintf(&src, "func F%s(a, b, c []int, x, y int, in ...int) { %s }\n", name, tc.body)
		fmt.Fprintf(&src, "func (list) M%s(a, b, c []int, x, y int, in ...int) { %s }\n", name, tc.body)
	}
	fset, file, info := typeCheckWithImplicits(t, src.String())
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)
	for name, tc := range cases {
		checkStores(t, "F"+name, md.FunctionInPackage("p", "F"+name).SliceStores, tc.want)
	}
	for _, m := range md.TypeInPackage("p", "list").Methods {
		name := md.StringPool.GetString(m.Name)
		checkStores(t, name, m.SliceStores, cases[strings.TrimPrefix(name, "M")].want)
	}
}

// TestStoreIndex covers which element a store or a range value is recorded for:
// none for one that goes through another variable, or a part of this one.
func TestStoreIndex(t *testing.T) {
	src := `package p
func Fn(i int, v string, in ...string) {
	a, b, c, d := []string{}, []string{}, []string{}, []string{}
	a[i] = v
	(a)[0] = v
	a[1:][i] = v
	copy(b, in)
	copy(b[2:], in)
	copy(b[1:][1:], in)
	copy(b[:], in)
	for _, c[0] = range in { }
	e := d
	e[i] = v
	_ = append(d[:0], v)
	for k, w := range in { _, _ = k, w }
}
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)
	fn := md.FunctionInPackage("p", "Fn")
	indexes := func(writes []Assignment) string {
		var out []string
		for _, w := range writes {
			if w.Index == nil {
				out = append(out, "?")
				continue
			}
			out = append(out, CallArgToString(w.Index))
		}
		return strings.Join(out, " ")
	}
	for name, want := range map[string]string{"a": "i 0 ?", "b": "0 2 ? 0", "c": "?", "d": "? ?", "e": "i ?"} {
		if got := indexes(fn.SliceStores[name]); got != want {
			t.Errorf("stores in %s go to %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]string{"k": "?", "w": "k"} {
		if got := indexes(fn.ShadowDecls[name]); got != want {
			t.Errorf("%s ranges with the key %q, want %q", name, got, want)
		}
	}
}

// TestAddressedLocals covers the local variables whose address a body takes,
// of those a write through it can make stand for another handler, and the
// lengths it changes by no assignment.
func TestAddressedLocals(t *testing.T) {
	src := `package p
type F func()
func (f *F) Set() {}
type S struct{ f F }
func (s *S) Set() {}
func Fn(param F, ok bool) {
	var a, b, c, d F
	var e any
	s, p := S{}, &S{}
	n := 0
	q, r := &a, &(e)
	b.Set()
	func() { _ = &c; _ = &c }()
	s.Set(); p.Set()
	_, _, _, _, _, _, _ = q, r, &param, &n, &s, &p.f, d
	z := &p
	_ = z
	// Numbers, of those a slice gets its length from.
	i, j, k, l, m := 0, 0, 0, 0, 0
	i++
	for j = range 2 { }
	_, l = &k, l + 1
	m--
	_, _, _, _ = make([]F, i), make([]F, (j)), make([]F, k, m), make([]F, l)
}
func (s S) M() { f := s.f; _ = &f }
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)
	if got, want := md.FunctionInPackage("p", "Fn").AddressedLocals, []string{"a", "e", "b", "c", "p", "i", "j", "k"}; !slices.Equal(got, want) {
		t.Errorf("Fn takes the address of %v, want %v", got, want)
	}
	for _, m := range md.TypeInPackage("p", "S").Methods {
		if name := md.StringPool.GetString(m.Name); name == "M" && !slices.Equal(m.AddressedLocals, []string{"f"}) {
			t.Errorf("M takes the address of %v, want f", m.AddressedLocals)
		}
	}
}

// TestLiteralVars covers which variables a method's function literals are
// recorded to read, and for which literals.
func TestLiteralVars(t *testing.T) {
	src := `package p
var g int
type S struct{ n int }
func (s S) Variadic(a int, in ...int) {
	b := a
	_ = func(c int) { d := c; _, _, _, _, _ = a, b, d, g, s.n; func() { _ = in[a] }() }
	_ = func() { _, _ = len(in), cap(in) }
}
func (s S) Plain(a int, h func()) {
	_ = func() { _ = a }
	h = func() { h(); _ = a }
}
func (s S) None() { _ = func() { _ = s } }
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)
	want := map[string]string{
		"Variadic": "6 a b s []int[int];6 []int[int] a;",
		"Plain":    "11 h a;",
		"None":     "",
	}
	for _, m := range md.TypeInPackage("p", "S").Methods {
		name, got := md.StringPool.GetString(m.Name), ""
		for _, at := range slices.Sorted(maps.Keys(m.LiteralVars)) {
			got += strings.Split(at, ":")[1]
			for _, v := range m.LiteralVars[at] {
				got += " " + CallArgToString(&v)
			}
			got += ";"
		}
		if got != want[name] {
			t.Errorf("%s: literals read %q, want %q", name, got, want[name])
		}
	}
}

// TestAssignmentShadow covers which recorded writes to a parameter's name
// write another variable: an inner block's `:=` and the writes after it, a
// branch's `var` and a closure's own parameter are shadows. A plain write, a
// top-level `:=` that redeclares the parameter beside a new variable, and a
// write inside a closure to the parameter it captures all write the parameter
// itself, in a function and in a method alike.
func TestAssignmentShadow(t *testing.T) {
	src := `package p
func f() (string, error) { return "", nil }
func Fn(res string, ok bool) {
	{
		res := "a"
		res = "b"
		_ = res
	}
	if ok {
		var res = "c"
		_ = res
	}
	g := func(res string) { res = "d"; _ = res }
	g("")
	res, err := f()
	_ = err
	res = "e"
	func() { res = "f" }()
}
func Guard(res any) {
	switch res := res.(type) {
	case string:
		_ = res
	}
}
type S struct{}
func (S) M(res string) {
	{
		res := "g"
		_ = res
	}
	res = "h"
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)

	// value → whether its write to res is a shadow. A call is keyed `f()`.
	shadows := func(am map[string][]Assignment) map[string]bool {
		got := map[string]bool{}
		for _, a := range am["res"] {
			key := a.Value.GetValue()
			if a.Value.GetKind() == KindCall && a.Value.Fun != nil {
				key = a.Value.Fun.GetName() + "()"
			}
			got[key] = a.Shadow
		}
		return got
	}
	check := func(scope string, got, want map[string]bool) {
		t.Helper()
		for v, w := range want {
			if g, ok := got[v]; !ok {
				t.Errorf("%s: no write of %s to res recorded; have %v", scope, v, got)
			} else if g != w {
				t.Errorf("%s: write of %s to res Shadow = %v, want %v", scope, v, g, w)
			}
		}
	}
	check("Fn", shadows(md.FunctionInPackage("p", "Fn").AssignmentMap), map[string]bool{
		`"a"`: true, `"b"`: true, `"c"`: true, `"d"`: true, "f()": false, `"e"`: false, `"f"`: false,
	})
	// The guard of a type switch declares its variable without an object.
	guard := md.FunctionInPackage("p", "Guard").AssignmentMap["res"]
	if len(guard) != 1 || !guard[0].Shadow {
		t.Errorf("Guard: %d writes to res recorded, want one, a shadow", len(guard))
	}
	check("S.M", shadows(md.TypeInPackage("p", "S").Methods[0].AssignmentMap), map[string]bool{
		`"g"`: true, `"h"`: false,
	})
}

// TestAssignmentDecl covers which recorded writes declare the variable they
// write: a `:=` that introduces the name and a `var` with a value do; a plain
// write and a `:=` that reuses a name already declared in its scope beside a
// new one do not.
func TestAssignmentDecl(t *testing.T) {
	src := `package p
func f() (int, error) { return 0, nil }
func Fn() {
	out := 1
	out = 2
	out, err := f()
	_ = err
	{
		out := 3
		_ = out
	}
	if true {
		var out = 4
		_ = out
	}
	_ = out
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)

	got := map[string]bool{}
	for _, a := range md.FunctionInPackage("p", "Fn").AssignmentMap["out"] {
		key := a.Value.GetValue()
		if a.Value.GetKind() == KindCall && a.Value.Fun != nil {
			key = a.Value.Fun.GetName() + "()"
		}
		got[key] = a.Decl
	}
	want := map[string]bool{"1": true, "2": false, "f()": false, "3": true, "4": true}
	for v, w := range want {
		if g, ok := got[v]; !ok {
			t.Errorf("no write of %s to out recorded; have %v", v, got)
		} else if g != w {
			t.Errorf("write of %s to out Decl = %v, want %v", v, g, w)
		}
	}
}

// TestCallArgumentLocal pins which identifiers name a local: one a function
// body or a named result declares. A parameter — the declaration's, a
// closure's or the receiver — and a package variable do not, so a binding by
// parameter name is read only for an identifier that is not Local. Param is the
// other half: set for exactly the parameters and the receiver.
func TestCallArgumentLocal(t *testing.T) {
	src := `package p
var pkgVar int
func use(tag string, x any) {}
func Fn(v any) (out int) {
	use("param", v)
	{
		v := 0
		use("shadow", v)
	}
	for _, v := range []int{1} {
		use("range", v)
	}
	use("result", out)
	use("package", pkgVar)
	func(v any) { use("closure param", v) }(nil)
	use("function", Fn)
	return
}
type S struct{}
func (s S) M() { use("receiver", s) }
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	info := &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{},
		Defs:  map[*ast.Ident]types.Object{},
		Uses:  map[*ast.Ident]types.Object{},
	}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("typecheck: %v", err)
	}
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)

	type fact struct{ local, param bool }
	got := map[string]fact{}
	for i := range md.CallGraph {
		e := &md.CallGraph[i]
		if md.StringPool.GetString(e.Callee.Name) != "use" || len(e.Args) != 2 {
			continue
		}
		got[strings.Trim(e.Args[0].GetValue(), `"`)] = fact{e.Args[1].Local, e.Args[1].Param}
	}
	local, param := fact{local: true}, fact{param: true}
	want := map[string]fact{
		"param": param, "shadow": local, "range": local, "result": local,
		"package": {}, "closure param": param, "receiver": param, "function": {},
	}
	for tag, w := range want {
		if g, ok := got[tag]; !ok {
			t.Errorf("no call use(%q, …) recorded; have %v", tag, got)
		} else if g != w {
			t.Errorf("use(%q, …): argument (Local, Param) = %v, want %v", tag, g, w)
		}
	}
}

// TestIsCodePointConversion covers the one conversion to a string that does
// not keep its operand's text: an integer's, typed, untyped or behind a type
// parameter. Strings, named strings, byte and rune slices keep it, and a
// conversion to anything but a string is not one.
func TestIsCodePointConversion(t *testing.T) {
	src := `package p
type Name string
type Code int
func f[T ~int | ~string](n int, c Code, s string, b []byte, r []rune, nm Name, g T) {
	_ = string(rune(n))
	_ = string(c)
	_ = Name(rune(47))
	_ = string(g)
	_ = string(s)
	_ = string(nm)
	_ = Name(s)
	_ = string(b)
	_ = string(r)
	_ = []byte(s)
	_ = int64(n)
}
`
	file, info := typeCheckWithSelections(t, src)
	var got []bool
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !isTypeConversion(call, info) {
			return true
		}
		got = append(got, isCodePointConversion(call, info))
		return false // the outer conversion is the one written to the path
	})
	want := []bool{true, true, true, true, false, false, false, false, false, false, false}
	if !slices.Equal(got, want) {
		t.Errorf("isCodePointConversion = %v, want %v", got, want)
	}
}

// TestSharedElements covers which map and array variables are used in a way
// that can change their elements without saying so: only the plain uses leave a
// variable out.
func TestSharedElements(t *testing.T) {
	src := `package p
func set(m map[string]int) {}
func copyInto(dst, src map[string]int) {}
func Fn(arg map[string]int) {
	plain := map[string]int{}
	plain["a"] = 1
	_, _ = plain["a"], len(plain)
	for range plain { }
	delete(plain, "a")
	clear(plain)
	plain = map[string]int{}
	var arr [2]int
	arr[0] = 1
	_ = arr[1]
	handed := map[string]int{}
	set(handed)
	copied := map[string]int{}
	copyInto(copied, nil)
	sliced := [2]int{}
	_ = sliced[:]
	addr := [2]int{}
	_ = &addr
	elem := [2]int{}
	_ = &elem[0]
	alias := map[string]int{}
	other := alias
	_ = other
	func() { set(arg) }()
	var field struct{ m map[string]int }
	field.m["a"] = 1
}
`
	fset, file, info := typeCheckWithImplicits(t, src)
	md := GenerateMetadata(map[string]map[string]*ast.File{"p": {"p.go": file}},
		map[*ast.File]*types.Info{file: info}, map[string]string{"p": "p"}, fset)
	want := []string{"addr", "alias", "arg", "copied", "elem", "handed", "other", "sliced"}
	var got []string
	for name, shared := range md.FunctionInPackage("p", "Fn").SharedElements {
		if shared {
			got = append(got, name)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("Fn shares the elements of %v, want %v", got, want)
	}
}
