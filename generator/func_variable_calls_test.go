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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/spec"
)

func generateSource(t *testing.T, mod, src string, cfg *spec.APISpecConfig) *spec.OpenAPISpec {
	t.Helper()
	return generateSourceWith(t, NewGenerator(cfg), mod, src)
}

func generateSourceWith(t *testing.T, gen *Generator, mod, src string) *spec.OpenAPISpec {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		data := []byte("module example.com/app\n\ngo 1.22\n")
		if mod != "" {
			var err error
			if data, err = os.ReadFile(filepath.Join("../testdata", mod, name)); err != nil {
				t.Fatal(err)
			}
		} else if name == "go.sum" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := gen.GenerateFromDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestClosureCallsKeepLaterAnswers: a handler that calls a closure several
// times, each call reaching one shared writer along ten ways, documents every
// answer it gives. The closure's copies used up the limit on copies of one call,
// and the text/plain answer after them was left out (#999).
func TestClosureCallsKeepLaterAnswers(t *testing.T) {
	var b strings.Builder
	b.WriteString(`package main

import "net/http"

func plain(w http.ResponseWriter, status int, b []byte) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
func fail(w http.ResponseWriter) { plain(w, 500, []byte("x")) }
func page(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html")
	w.WriteHeader(200)
	_, _ = w.Write([]byte("<p>"))
}
`)
	for i := range 10 {
		fmt.Fprintf(&b, "func s%d(w http.ResponseWriter) { fail(w) }\n", i)
	}
	b.WriteString("func assign(w http.ResponseWriter, r *http.Request) {\n\tswitch len(r.URL.Path) {\n")
	for i := range 10 {
		fmt.Fprintf(&b, "\tcase %d:\n\t\ts%d(w)\n", i, i)
	}
	b.WriteString("\t}\n}\nfunc h(w http.ResponseWriter, r *http.Request) {\n\treload := func(s string) bool { assign(w, r); return s != \"\" }\n\tswitch r.URL.Path {\n")
	for i := range 4 {
		fmt.Fprintf(&b, "\tcase \"/%d\":\n\t\tif reload(\"%d\") {\n\t\t\tpage(w)\n\t\t}\n", i, i)
	}
	b.WriteString("\tcase \"/keys\":\n\t\tif reload(\"keys\") {\n\t\t\tplain(w, 200, []byte(\"key\"))\n\t\t}\n\tdefault:\n\t\tassign(w, r)\n\t\tpage(w)\n\t}\n}\n\nfunc main() {\n\thttp.HandleFunc(\"GET /u\", h)\n\t_ = http.ListenAndServe(\":8080\", nil)\n}\n")
	out := generateSource(t, "", b.String(), spec.DefaultHTTPConfig())
	op := opFor(pathItem(t, out, "/u"), "GET")
	if op == nil {
		t.Fatal("GET /u is not documented")
	}
	for _, ct := range []string{"text/html", "text/plain"} {
		if _, ok := op.Responses["200"].Content[ct]; !ok {
			t.Errorf("200 has no %s: %+v", ct, op.Responses["200"].Content)
		}
	}
}

// TestFuncVariableRouterKnown: through a function variable, a registration is
// documented under its router, and reported where that is not known (#999).
func TestFuncVariableRouterKnown(t *testing.T) {
	const src = `package main

import "github.com/gin-gonic/gin"

type S struct{ g *gin.RouterGroup }

func h(c *gin.Context) { c.Status(204) }

func a3(g *gin.RouterGroup) {
	v := g.Group("/v")
	v.GET("/a", h)
	g.Group("/w").GET("/b", h)
}
func a2(g *gin.RouterGroup)            { a3(g) }
func reg(g *gin.RouterGroup, p string) { g.GET(p, h) }
func (s *S) routes()                   { s.g.GET("/method", h) }
func (s *S) setup()                    { f := deep; f(s.g) }
func deep(g *gin.RouterGroup) {
	v := g.Group("/dv")
	v.GET("/a", h)
	g.Group("/dw").GET("/b", h)
}

func main() {
	r := gin.New()
	f := a2
	f(r.Group("/p"))

	// two calls: each path once, and no copy that shows /{p}
	two := reg
	two(r.Group("/q"), "/a")
	two(r.Group("/s"), "/b")

	// the router is read from a field: not known, reported
	s := &S{g: r.Group("/field")}
	m := s.routes
	m()
	s.setup()
	_ = r.Run()
}
`
	gen := NewGenerator(spec.DefaultGinConfig())
	out := generateSourceWith(t, gen, "func_variable_router_gin", src)
	got := mapPathKeys(out.Paths)
	slices.Sort(got)
	if want := []string{"/dv/a", "/dw/b", "/method", "/p/v/a", "/p/w/b", "/q/a", "/s/b"}; !slices.Equal(got, want) {
		t.Errorf("paths\n got  %v\n want %v", got, want)
	}
	var unknown []string
	for _, r := range gen.UnknownPrefixes() {
		unknown = append(unknown, r.Path)
	}
	slices.Sort(unknown)
	if want := []string{"/dv/a", "/dw/b", "/method"}; !slices.Equal(unknown, want) {
		t.Errorf("reported as without prefix: %v, want %v", unknown, want)
	}
}

// TestFuncVariableOwnRouter: a router of the program itself that scopes by
// nesting (`m.Group("/one", func() { add(m) })`) has its prefix, so no report;
// one read from a field may be any router and is reported (#999).
func TestFuncVariableOwnRouter(t *testing.T) {
	const src = `package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Router struct {
	mux    chi.Router
	prefix string
}

func (r *Router) Group(p string, fn func()) {
	old := r.prefix
	r.prefix += p
	fn()
	r.prefix = old
}
func (r *Router) Sub(p string) *Router { return &Router{r.mux, r.prefix + p} }
func (r *Router) Get(p string, h http.HandlerFunc) { r.mux.Method("GET", r.prefix+p, h) }
func (r *Router) Combo(p string) *Combo { return &Combo{r, p} }

type Combo struct {
	r *Router
	p string
}

func (c *Combo) Get(h http.HandlerFunc) *Combo { c.r.Get(c.p, h); return c }

type S struct{ r *Router }

func (s *S) reg() { s.r.Get("/method", a) }

func a(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }

func main() {
	m := &Router{mux: chi.NewRouter()}
	add := func(m *Router) {
		m.Group("/v", func() { m.Get("/x", a); m.Combo("/combo").Get(a) })
	}
	addCaptured := func() {
		m.Group("/c", func() { m.Get("/x", a); m.Combo("/combo").Get(a) })
	}
	viaField := func(m *Router) { m.Get("/arg", a) }
	m.Group("/one", func() { add(m) })
	m.Group("/two", func() { addCaptured() })
	s := &S{r: m.Sub("/field")}
	f := s.reg
	f()
	viaField(s.r)
	_ = http.ListenAndServe(":8080", m.mux)
}
`
	gen := NewGenerator(spec.DefaultChiConfig())
	out := generateSourceWith(t, gen, "func_variable_router_chi", src)
	got := mapPathKeys(out.Paths)
	slices.Sort(got)
	if want := []string{"/arg", "/method", "/one/v/combo", "/one/v/x", "/two/c/combo", "/two/c/x"}; !slices.Equal(got, want) {
		t.Errorf("paths\n got  %v\n want %v", got, want)
	}
	var unknown []string
	for _, r := range gen.UnknownPrefixes() {
		unknown = append(unknown, r.Path)
	}
	slices.Sort(unknown)
	if want := []string{"/arg", "/method"}; !slices.Equal(unknown, want) {
		t.Errorf("reported as without prefix: %v, want %v", unknown, want)
	}
}

// TestFuncVariableCallbackRouter: a router handed to a function variable from
// the callback of a Route or Group call is the callback's own, so its prefix is
// known and nothing is reported (#999). A router read from a field still is.
// (A router returned by an interface method is not reported either: not covered.)
func TestFuncVariableCallbackRouter(t *testing.T) {
	const src = `package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

type P interface{ Grp() chi.Router }

type S struct{ r chi.Router }

func a(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }

func declared(g chi.Router) { g.Get("/declared", a) }

func routes(r chi.Router, p P, s *S) {
	reg := func(g chi.Router) { g.Get("/a", a) }
	again := reg
	r.Route("/p", func(q chi.Router) { reg(q) })
	r.Route("/q", reg)
	grouped := func(g chi.Router) { g.Get("/g", a) }
	r.Group(func(q chi.Router) { grouped(q) })
	r.Route("/t", func(q chi.Router) { again(q) })
	r.Route("/d", func(q chi.Router) { declared(q) })

	other := func(g chi.Router) { g.Get("/field", a) }
	other(s.r)
}

func main() {
	r := chi.NewRouter()
	routes(r, nil, &S{r: r})
	_ = http.ListenAndServe(":8080", r)
}
`
	gen := NewGenerator(spec.DefaultChiConfig())
	out := generateSourceWith(t, gen, "func_variable_router_chi", src)
	got := mapPathKeys(out.Paths)
	slices.Sort(got)
	want := []string{"/d/declared", "/field", "/g", "/p/a", "/q/a", "/t/a"}
	if !slices.Equal(got, want) {
		t.Errorf("paths\n got  %v\n want %v", got, want)
	}
	var unknown []string
	for _, r := range gen.UnknownPrefixes() {
		unknown = append(unknown, r.Path)
	}
	slices.Sort(unknown)
	if want := []string{"/field"}; !slices.Equal(unknown, want) {
		t.Errorf("reported as without prefix: %v, want %v", unknown, want)
	}
}
