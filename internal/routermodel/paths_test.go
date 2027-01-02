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

package routermodel

import (
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestCoversPath(t *testing.T) {
	for _, tc := range []struct {
		prefix, path string
		want         int
	}{
		{"/", "/a", 1},
		{"*", "/a", 1},
		{"/a/*", "/a/b/c", 1},
		{"/a", "/a/b", 1},
		{"/a", "/ab", -1},
		{"/a/b", "/a", -1},
		{"/:id", "/a", 1},
		{"/a/:id", "/b/1", -1},
		{"/a", "/" + hole("Getenv") + "/b", 0},
		{"/" + hole("Getenv"), "/a", 0},
		{"/" + hole("Getenv") + "/x", "/" + hole("Getenv") + "/x/y", 1},
	} {
		if got := coversPath(tc.prefix, tc.path); got != tc.want {
			t.Errorf("coversPath(%q, %q) = %d, want %d", tc.prefix, tc.path, got, tc.want)
		}
	}
}

func TestSprintf(t *testing.T) {
	for _, tc := range []struct {
		parts []string
		want  string
	}{
		{[]string{"/a"}, "/a"},
		{[]string{"/%s/%d", "a", "1"}, "/a/1"},
		{[]string{"/100%%/%v", "x"}, "/100%/x"},
		{[]string{"/a%", "x"}, "/a%"},
		{[]string{"/%s/%s", "a"}, hole("Sprintf")},
		{[]string{"/%05d", "3"}, hole("Sprintf")},
	} {
		if got := sprintf(tc.parts); got != tc.want {
			t.Errorf("sprintf(%q) = %q, want %q", tc.parts, got, tc.want)
		}
	}
}

// TestAnalyzeLibrary reads a package that has no main and some type errors: each
// function that nothing calls is a start, and only what is broken is left out.
func TestAnalyzeLibrary(t *testing.T) {
	res := analyze(t, "", `package lib

import "net/http"

func h(w http.ResponseWriter, r *http.Request) {}

var broken = missing.New()

func fill(m *http.ServeMux, p string) { m.HandleFunc(p, h) }

func Public(m *http.ServeMux) { fill(m, "/public") }

type API struct{ mux *http.ServeMux }

func (a *API) Routes() { a.mux.HandleFunc("GET /api", h) }

func Statement(m *http.ServeMux) {
	missing.Call()
	m.HandleFunc("/statement", h)
}

func Declares(m *http.ServeMux) {
	x := missing.Name()
	m.HandleFunc(x, h)
}

func Branches(m *http.ServeMux) {
	if missing.Yes() {
		m.HandleFunc("/branch", h)
	}
}
`)
	want(t, res, "ANY /{m}/public |? ?", "ANY /{m}/statement |? ?", "GET /{mux}/api |? ?")
	skipped := 0
	for _, n := range res.Notes {
		if n.Text == "a declaration with a type error was not read" {
			skipped++
		}
	}
	if skipped != 4 {
		t.Errorf("%d declarations noted as not read, want 4: %v", skipped, res.Notes)
	}
}

// TestAnalyzeWithoutTypes gives the model packages it can't read. It runs beside
// the engine, so it may not fail.
func TestAnalyzeWithoutTypes(t *testing.T) {
	if res := Analyze([]*packages.Package{{Name: "main"}}); len(res.Routes) != 0 {
		t.Errorf("routes from nothing: %v", res.Routes)
	}
	res := Analyze([]*packages.Package{nil})
	if !strings.HasPrefix(res.Cut, "an internal error") {
		t.Errorf("a failure is not told: %q", res.Cut)
	}
}

// TestPlacesLimit mounts one router at more places than the model lists.
func TestPlacesLimit(t *testing.T) {
	res := analyze(t, "", `package main

import (
	"net/http"
	"strconv"
)

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	m, sub := http.NewServeMux(), http.NewServeMux()
	sub.HandleFunc("/x", h)
	for i := 0; i < 290; i++ {
		p := "/a" + strconv.Itoa(i)
		m.Handle(p+"/", http.StripPrefix(p, sub))
		m.Handle("/b"+p+"/", http.StripPrefix("/b"+p, sub))
	}
	http.ListenAndServe(":0", m)
}
`)
	if len(res.Routes) != maxPlaces || len(res.Notes) != 1 {
		t.Errorf("%d routes, want %d and one note: %v", len(res.Routes), maxPlaces, res.Notes)
	}
}

func TestBelow(t *testing.T) {
	for _, tc := range []struct {
		pattern, path string
		want          bool
	}{
		{"/v1/", "/v1/users", true},
		{"/v1/", "/users", false},
		{"/v1/*any", "/v1/users", true},
		{hole("Getenv") + "/", "/users", true},
		{"/v1/", hole("Getenv"), true},
	} {
		if got := below(tc.pattern, tc.path); got != tc.want {
			t.Errorf("below(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}

// TestEqual holds comparing to "not known" unless both sides are.
func TestEqual(t *testing.T) {
	in := newInterp(newSlicer(nil, newTable(), nil), nil)
	box := func(typ types.Type, v value) atom { return aBox{typ, in.tup(v)} }
	text, number, fault := types.Typ[types.String], types.Typ[types.Int], types.Universe.Lookup("error").Type()
	for _, tc := range []struct {
		name string
		a, b atom
		want int
	}{
		{"texts", aStr{"a"}, aStr{"a"}, 1},
		{"other texts", aStr{"a"}, aStr{"b"}, -1},
		{"a text with a hole", aStr{"a" + hole("x")}, aStr{"b"}, 0},
		{"numbers", aNum{1}, aNum{2}, -1},
		{"truth values", aBool{true}, aBool{true}, 1},
		{"nil and nil", aNull{}, aNull{}, 1},
		{"nil and a function", aNull{}, aFn{}, -1},
		{"a function and nil", aFn{}, aNull{}, -1},
		{"a function and a function", aFn{}, aFn{}, 0},
		{"a filled interface and nil", box(text, in.str("a")), aNull{}, -1},
		{"nil and a filled interface", aNull{}, box(text, in.str("a")), -1},
		{"interfaces with one type", box(text, in.str("a")), box(text, in.str("a")), 1},
		{"interfaces with two types", box(text, in.str("1")), box(number, in.one(aNum{1})), -1},
		{"an error that is not known", box(fault, in.unk("New")), box(fault, in.unk("New")), 0},
		{"unknown", aUnk{"x"}, aStr{"a"}, 0},
	} {
		if got := in.equal(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}

	both := in.join(in.str("a"), in.str("b"))
	if v := in.fold(token.EQL, both, in.str("a")); v != nil {
		t.Errorf("one of two texts is equal: %v", v)
	}
	if v := in.fold(token.NEQ, both, in.str("c")); len(v) != 1 || in.atoms[v[0]] != (aBool{true}) {
		t.Errorf("neither text is c: %v", v)
	}
	many := in.join(in.one(aNum{1}), in.one(aNum{2}), in.one(aNum{3}))
	if v := in.widen(many); len(v) != 1 || in.atoms[v[0]] != (aUnk{"number"}) {
		t.Errorf("a number that keeps changing stays known: %v", v)
	}
	if v := in.zero(types.Typ[types.UntypedNil]); in.atoms[v[0]] != (aNull{}) {
		t.Errorf("the zero value of nil: %v", v)
	}
	if v := in.zero(types.Typ[types.Float64]); in.atoms[v[0]] != (aUnk{"number"}) {
		t.Errorf("the zero value of a float: %v", v)
	}
}

// TestEveryChoiceStops: what follows a call is not read when each function it can
// be ends the program, and is read when one returns.
func TestEveryChoiceStops(t *testing.T) {
	src := `package main

import (
	"log"
	"net/http"
	"os"
)

func h(w http.ResponseWriter, r *http.Request) {}

type step interface{ run(*http.ServeMux) }
type a struct{}
type b struct{}

func (a) run(m *http.ServeMux) { m.HandleFunc("/a", h); log.Fatal("a") }
func (b) run(m *http.ServeMux) { m.HandleFunc("/b", h); LAST }

func main() {
	m := http.NewServeMux()
	http.Handle("/", m)
	var s step = a{}
	if len(os.Args) > 1 {
		s = b{}
	}
	go http.ListenAndServe(":0", nil)
	s.run(m)
	m.HandleFunc("/after", h)
}
`
	want(t, analyze(t, "", strings.Replace(src, "LAST", `log.Fatal("b")`, 1)), "ANY /a", "ANY /b")
	want(t, analyze(t, "", strings.Replace(src, "LAST", "", 1)), "ANY /a", "ANY /after", "ANY /b")
}

// TestDepthLimits: a program that goes past a limit says so, what was read before
// it stays, and no route is documented at a path that nothing serves.
func TestDepthLimits(t *testing.T) {
	src := `package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}

func wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

func main() {
	r := chi.NewRouter()
	r.Get("/first", h)
	BODY
	http.ListenAndServe(":0", r)
}
`
	for _, tc := range []struct{ name, body, routes, note string }{
		{"routers", `var in chi.Router = r
	for i := 0; i < 130; i++ {
		in = in.With(wrap)
	}
	in.Get("/deep", h)`, "/first /{With}/deep", "routers nested too deeply"},
		{"handlers", `var in http.Handler = http.HandlerFunc(h)
	for i := 0; i < 40; i++ {
		in = wrap(in)
	}
	r.Method("GET", "/deep", in)`, "/deep /first", "too many calls inside each other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := analyze(t, "chi", strings.Replace(src, "BODY", tc.body, 1))
			var paths []string
			for _, r := range res.Routes {
				paths = append(paths, r.Path)
			}
			if got := strings.Join(paths, " "); got != tc.routes {
				t.Errorf("routes %s, want %s", got, tc.routes)
			}
			if len(res.Notes) == 0 || !strings.Contains(res.Notes[0].Text, tc.note) {
				t.Errorf("notes %v, want %q", res.Notes, tc.note)
			}
		})
	}
}

const httpHead = `package main

import (
	"net/http"
	"os"
	"strconv"
)

var _, _ = strconv.Itoa, os.Args

func h(w http.ResponseWriter, r *http.Request) {}
`

// TestStructReplaced: what a new value of a struct leaves out is empty again.
func TestStructReplaced(t *testing.T) {
	want(t, analyze(t, "", httpHead+`
type inner struct{ P string }
type conf struct {
	Prefix, Tail string
	In           inner
	List         [2]string
}

func reset(c *conf) { *c = conf{} }

func swap(a, b *conf) { *a, *b = *b, *a }

func main() {
	m := http.NewServeMux()
	c := conf{Prefix: "/old", In: inner{"/deep"}}
	reset(&c)
	m.HandleFunc(c.Prefix+c.In.P+"/reset", h)
	c = conf{Prefix: "/old", In: inner{"/deep"}, List: [2]string{"/p", "/q"}}
	c.In = inner{}
	c.List = [2]string{1: "/r"}
	m.HandleFunc(c.Prefix+c.In.P+c.List[0]+c.List[1]+"/part", h)
	a, b := conf{Prefix: "/a"}, conf{Tail: "/b"}
	swap(&a, &b)
	m.HandleFunc(a.Prefix+a.Tail+"/first", h)
	m.HandleFunc(b.Prefix+b.Tail+"/second", h)
	x, y, z := conf{Prefix: "/x"}, conf{Tail: "/y"}, conf{Prefix: "/z"}
	p := &x
	if len(os.Args) > 1 {
		p = &y
	}
	*p, z = z, *p
	m.HandleFunc(z.Prefix+z.Tail+"/either", h)
	one, two := conf{Prefix: "/one"}, conf{Prefix: "/two", Tail: "/tail"}
	q := &one
	if len(os.Args) > 1 {
		q = &two
	}
	*q = conf{}
	m.HandleFunc(one.Prefix+"/emptied", h)
	http.ListenAndServe(":0", m)
}
`), "ANY /one/emptied", "ANY /emptied", "ANY /x/either", "ANY /x/y/either", "ANY /y/either", "ANY /either", "ANY /a/second", "ANY /b/first", "ANY /old/r/part", "ANY /reset")
}

// TestHandlersOfOneRoute: a route that two calls register has the handlers of both,
// though their names are the same.
func TestHandlersOfOneRoute(t *testing.T) {
	res := analyze(t, "", httpHead+`
type a struct{}
type b struct{}

func (a) serve(w http.ResponseWriter, r *http.Request) {}
func (b) serve(w http.ResponseWriter, r *http.Request) {}

func add(h http.HandlerFunc) { http.HandleFunc("/x", h) }

func main() {
	if len(os.Args) > 1 {
		add(a{}.serve)
	} else {
		add(b{}.serve)
	}
	http.ListenAndServe(":0", nil)
}
`)
	want(t, res, "ANY /x")
	if len(res.Routes) == 1 && len(res.Routes[0].Handlers) != 2 {
		t.Errorf("handlers %v, want both methods", res.Routes[0].Handlers)
	}
}

// TestSettingOfUnusedFunction: a text is the default of a setting only when the
// program can come to where it is written.
func TestSettingOfUnusedFunction(t *testing.T) {
	src := strings.Replace(httpHead, "import (", "import (\n\t\"encoding/json\"", 1) + `
type conf struct{ Base string }

func defaults() conf { return conf{Base: "/v1"} }
func main() {
	var c conf
	USE
	json.Unmarshal(nil, &c)
	m := http.NewServeMux()
	m.HandleFunc(c.Base+"/x", h)
	http.ListenAndServe(":0", m)
}
`
	want(t, analyze(t, "", strings.Replace(src, "USE", "", 1)), "ANY /{Base}/x ?")
	want(t, analyze(t, "", strings.Replace(src, "USE", "c = defaults()", 1)), "ANY /v1/x")
}

// TestRecursionThatRegisters: a function that calls itself is left after three
// calls, which is told when each of them adds a route and not otherwise.
func TestRecursionThatRegisters(t *testing.T) {
	src := httpHead + `
func add(m *http.ServeMux, n int) {
	if n > 0 {
		add(m, n-1)
	}
	m.HandleFunc(PATH, h)
}

func main() {
	m := http.NewServeMux()
	add(m, 5)
	http.ListenAndServe(":0", m)
}
`
	res := analyze(t, "", strings.Replace(src, "PATH", `"/r"+strconv.Itoa(n)`, 1))
	want(t, res, "ANY /r3", "ANY /r4", "ANY /r5")
	if !strings.HasPrefix(res.Lost, "add registers routes") || res.Cut != "" {
		t.Errorf("lost %q, cut %q", res.Lost, res.Cut)
	}
	res = analyze(t, "", strings.Replace(src, "PATH", `"/same"`, 1))
	want(t, res, "ANY /same")
	if res.Lost != "" {
		t.Errorf("nothing is lost, and it says %q", res.Lost)
	}
}

// TestRecursionThatWrites: what the call that is not followed would write is not
// known.
func TestRecursionThatWrites(t *testing.T) {
	want(t, analyze(t, "", httpHead+`
type conf struct{ Prefix, Other string }

func set(c *conf, n int) {
	if n == 0 {
		c.Prefix = "/deep"
		return
	}
	set(c, n-1)
}

func main() {
	m := http.NewServeMux()
	c, d := conf{Prefix: "/old", Other: "/other"}, conf{Prefix: "/old"}
	set(&c, 5)
	set(&d, 5)
	m.HandleFunc(c.Prefix+"/x", h)
	m.HandleFunc(c.Other+"/y", h)
	d.Prefix = "/new"
	m.HandleFunc(d.Prefix+"/z", h)
	http.ListenAndServe(":0", m)
}
`), "ANY /new/z", "ANY /old/x", "ANY /other/y", "ANY /{Prefix}/x ?")
}

// TestNumbersOfASize: a number has the size of its type.
func TestNumbersOfASize(t *testing.T) {
	want(t, analyze(t, "", httpHead+`
func main() {
	m := http.NewServeMux()
	at := func(name string, n int) { m.HandleFunc("/"+name+strconv.Itoa(n), h) }
	u8, i8, u16, i16, u32, i32 := uint8(255), int8(127), uint16(65535), int16(32767), uint32(1<<32-1), int32(1<<31-1)
	u8, i8, u16, i16, u32, i32 = u8+1, i8+1, u16+1, i16+1, u32+1, i32+1
	at("a", int(u8))
	at("b", int(i8))
	at("c", int(u16))
	at("d", int(i16))
	at("e", int(u32))
	at("f", int(i32))
	wide, low := int16(256), int8(-128)
	at("g", int(uint8(wide)))
	at("h", int(-low))
	zero, half := uint(0), 1
	at("i", int(zero-1))
	at("j", int(float64(half)/2))
	http.ListenAndServe(":0", m)
}
`), "ANY /a0", "ANY /b-128", "ANY /c0", "ANY /d-32768", "ANY /e0", "ANY /f-2147483648", "ANY /g0", "ANY /h-128", "ANY /i{n} ?", "ANY /j{n} ?")
}

// TestMountRestricted: Methods after Handle restricts what the mounted router
// gets.
func TestMountRestricted(t *testing.T) {
	want(t, analyze(t, "mux_methods_subrouter", `package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	child := mux.NewRouter()
	child.HandleFunc("/x", h)
	r := mux.NewRouter()
	r.Handle("/x", child).Methods("GET")
	http.ListenAndServe(":0", r)
}
`), "GET /x")
}

// TestGuardInOneBranch: the wrappers of each branch are kept, whichever comes
// first.
func TestGuardInOneBranch(t *testing.T) {
	src := httpHead + `
func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

func gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/open" {
			FIRST.ServeHTTP(w, r)
			return
		}
		SECOND.ServeHTTP(w, r)
	})
}

func main() {
	m := http.NewServeMux()
	m.HandleFunc("/x", h)
	http.ListenAndServe(":0", gate(m))
}
`
	for _, order := range [][2]string{{"next", "auth(next)"}, {"auth(next)", "next"}} {
		res := analyze(t, "", strings.NewReplacer("FIRST", order[0], "SECOND", order[1]).Replace(src))
		var all []string
		for _, r := range res.Routes {
			for _, l := range r.Middleware {
				all = append(all, strings.Join(l, ","))
			}
		}
		slices.Sort(all)
		if got := strings.Join(slices.Compact(all), "|"); got != "gate|gate,auth" {
			t.Errorf("middleware %s, want gate|gate,auth", got)
		}
	}
}
