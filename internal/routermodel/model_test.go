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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

// analyze runs the model on one program. Its module file comes from a fixture
// that uses the same framework, so the tests need nothing new.
func analyze(t *testing.T, fixture, src string) *Result {
	t.Helper()
	dir := t.TempDir()
	if fixture == "" {
		write(t, filepath.Join(dir, "go.mod"), "module example.com/p\n\ngo 1.24\n")
	} else {
		for _, name := range []string{"go.mod", "go.sum"} {
			b, err := os.ReadFile(filepath.Join("..", "..", "testdata", fixture, name))
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(dir, name), string(b))
		}
	}
	write(t, filepath.Join(dir, "main.go"), src)
	pkgs, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	return Analyze(pkgs)
}

func write(t *testing.T, name, text string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lines writes each route as "VERB path mw,mw"; a "?" at the end marks one with
// a part that is not known.
func lines(res *Result) (out []string) {
	for _, r := range res.Routes {
		verbs := strings.Join(r.Verbs, ",")
		if verbs == "" {
			verbs = "ANY"
		}
		var lists []string
		for _, l := range r.Middleware {
			lists = append(lists, strings.Join(l, ","))
		}
		s := strings.TrimSpace(verbs + " " + r.Path + " " + strings.Join(lists, "|"))
		if r.Unknown != "" {
			s += " ?"
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func want(t *testing.T, res *Result, routes ...string) {
	t.Helper()
	slices.Sort(routes)
	if got := lines(res); !slices.Equal(got, routes) {
		t.Errorf("got\n  %s\nwant\n  %s\nnotes %v", strings.Join(got, "\n  "), strings.Join(routes, "\n  "), res.Notes)
	}
}

const ginHead = `package main

import "github.com/gin-gonic/gin"

func h(c *gin.Context)    {}
func auth(c *gin.Context) {}
func logs(c *gin.Context) {}
`

func TestGin(t *testing.T) {
	res := analyze(t, "append_chain_handler_gin", ginHead+`
type server struct{ api *gin.RouterGroup }

func (s *server) routes() { s.api.PUT("/field", h) }

func add(r gin.IRoutes, p string) { r.GET(p, h) }

func main() {
	r := gin.New()
	r.GET("/early", h)
	r.Use(logs)
	api := r.Group("/api", auth)
	add(api, "/one")
	api = api.Group("/v2")
	add(api, "/two")
	for _, p := range []string{"/a", "/b"} {
		g := r.Group(p)
		if p == "/b" {
			g.Use(auth)
		}
		add(g, "/x")
	}
	(&server{api: api}).routes()
	r.Any("/any", h)
	r.Run()
}
`)
	want(t, res, "GET /early", "GET /api/one logs,auth", "GET /api/v2/two logs,auth", "GET /a/x logs", "GET /b/x logs,auth",
		"PUT /api/v2/field logs,auth", "ANY /any logs")
}

const chiHead = `package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}
func auth(n http.Handler) http.Handler          { return n }
func logs(n http.Handler) http.Handler          { return n }
`

func TestChi(t *testing.T) {
	res := analyze(t, "append_spread_handler", chiHead+`
func leaf(p string) chi.Router { s := chi.NewRouter(); s.Get(p, h); return s }

func deeper(p *chi.Router) { o := chi.NewRouter(); o.Mount("/deep", *p); *p = o }

func addressed(r chi.Router, prefix string, sub chi.Router) {
	deeper(&sub)
	r.Group(func(r chi.Router) { r.Mount(prefix, sub) })
}

type router struct {
	mux    chi.Router
	prefix string
}

func (r *router) group(p string, fn func()) {
	old := r.prefix
	r.prefix += p
	fn()
	r.prefix = old
}

func (r *router) get(p string) { r.mux.Get(r.prefix+p, h) }

func main() {
	r := chi.NewRouter()
	r.Use(logs)
	r.Mount("/m", leaf("/x"))
	addressed(r, "/ad", leaf("/c"))
	r.Route("/in", func(r chi.Router) {
		r.With(auth).Post("/with", h)
		r.Method("DELETE", "/method", http.HandlerFunc(h))
		r.Group(func(r chi.Router) { r.Use(auth); r.Get("/group", h) })
		r.Get("/after", h)
	})
	w := &router{mux: r}
	w.group("/1", func() {
		w.group("/2", func() {
			w.group("/3", func() {
				w.group("/4", func() { w.group("/5", func() { w.get("/end") }) })
				w.get("/end")
			})
		})
	})
	http.ListenAndServe(":80", r)
}
`)
	want(t, res, "GET /m/x logs", "GET /ad/deep/c logs", "POST /in/with logs,auth", "DELETE /in/method logs", "GET /in/group logs,auth",
		"GET /in/after logs", "GET /1/2/3/end logs", "GET /1/2/3/4/5/end logs")
}

func TestMux(t *testing.T) {
	res := analyze(t, "captured_group_mux", `package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) {}
func auth(n http.Handler) http.Handler          { return n }

type handler struct{ *mux.Router }

func newHandler() *handler {
	x := &handler{mux.NewRouter()}
	x.HandleFunc("/item", h).Methods("GET", "PUT")
	return x
}

func main() {
	r := mux.NewRouter()
	api := r.PathPrefix("/api").Subrouter()
	api.HandleFunc("/a", h).Methods(http.MethodPost)
	api.Use(auth)
	r.HandleFunc("/free", h)
	r.PathPrefix("/files").Handler(http.StripPrefix("/files", newHandler()))
	http.ListenAndServe(":80", r)
}
`)
	want(t, res, "POST /api/a auth", "ANY /free", "GET,PUT /files/item")
}

func TestEcho(t *testing.T) {
	res := analyze(t, "echo", `package main

import "github.com/labstack/echo/v4"

func h(c echo.Context) error                   { return nil }
func auth(n echo.HandlerFunc) echo.HandlerFunc { return n }
func logs(n echo.HandlerFunc) echo.HandlerFunc { return n }

func main() {
	e := echo.New()
	e.GET("/before", h)
	e.Use(logs)
	g := e.Group("/g", auth)
	g.POST("/x", h)
	g.Group("/deep").DELETE("/y", h)
	e.Start(":80")
}
`)
	want(t, res, "GET /before logs", "POST /g/x logs,auth", "DELETE /g/deep/y logs,auth")
}

func TestFiber(t *testing.T) {
	res := analyze(t, "append_chain_handler_fiber", `package main

import "github.com/gofiber/fiber/v2"

func h(c *fiber.Ctx) error    { return nil }
func auth(c *fiber.Ctx) error { return c.Next() }

func main() {
	app := fiber.New()
	app.Get("/early", h)
	app.Use("/admin", auth)
	app.Get("/admin/x", h)
	app.Get("/other", h)
	sub := fiber.New()
	sub.Post("/s", h)
	app.Mount("/m", sub)
	app.Listen(":80")
}
`)
	want(t, res, "GET /early", "GET /admin/x auth", "GET /other", "POST /m/s")
}

const netHead = `package main

import "net/http"

func h(w http.ResponseWriter, r *http.Request) {}
`

func TestNetHTTP(t *testing.T) {
	res := analyze(t, "", netHead+`
type api struct{ mux *http.ServeMux }

func (a api) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.mux.ServeHTTP(w, r) }

func main() {
	in := http.NewServeMux()
	in.HandleFunc("GET /x", h)
	http.Handle("/api/", http.StripPrefix("/api", api{in}))
	http.HandleFunc("/plain", h)
	http.ListenAndServe(":80", nil)
}
`)
	want(t, res, "GET /api/x ServeHTTP", "ANY /plain")
}

// What the program does not say is named, not guessed and not left out.
func TestNotKnownIsNamed(t *testing.T) {
	res := analyze(t, "append_chain_handler_gin", strings.Replace(ginHead, `import "github.com/gin-gonic/gin"`, `import (
	"os"

	"github.com/gin-gonic/gin"
)`, 1)+`
func main() {
	r := gin.New()
	r.GET(os.Getenv("BASE")+"/x", h)
	r.GET("/sure", h)
	if os.Getenv("ON") == "1" {
		r.GET("/maybe", h)
	}
	r.Run()
}
`)
	want(t, res, "GET /{Getenv}/x ?", "GET /sure", "GET /maybe")
}

// A switch that starts as false but that unread code can set must not decide.
func TestSettingWrittenThroughItsAddress(t *testing.T) {
	res := analyze(t, "", strings.Replace(netHead, `import "net/http"`, `import (
	"encoding/json"
	"net/http"
	"os"
)`, 1)+`
var conf = struct{ Metrics, Never bool }{}

var fixed = struct{ On bool }{}

func load() { json.NewDecoder(os.Stdin).Decode(&conf) }

func main() {
	load()
	if conf.Metrics {
		http.HandleFunc("/metrics", h)
	}
	if fixed.On {
		http.HandleFunc("/off", h)
	}
	http.ListenAndServe(":80", nil)
}
`)
	want(t, res, "ANY /metrics")
}

// The flag package gets the address of one field; the struct is copied later.
func TestFlagWritesFieldOfCopiedStruct(t *testing.T) {
	res := analyze(t, "", strings.Replace(netHead, `import "net/http"`, `import (
	"encoding/json"
	"flag"
	"net/http"
	"os"
)`, 1)+`
type options struct {
	Port, Name string
	File       struct{ Metrics bool }
}

var opts options

func init() { flag.StringVar(&opts.Port, "port", "", "") }

func serve(o options) {
	if o.Port != "" {
		http.HandleFunc("/ext", h)
	}
	if o.Name != "" {
		http.HandleFunc("/no", h)
	}
	if o.File.Metrics {
		http.HandleFunc("/metrics", h)
	}
	http.ListenAndServe(":80", nil)
}

func main() {
	flag.Parse()
	json.NewDecoder(os.Stdin).Decode(&opts.File)
	serve(opts)
}
`)
	want(t, res, "ANY /ext", "ANY /metrics")
}

func TestControlFlow(t *testing.T) {
	res := analyze(t, "", strings.Replace(netHead, `import "net/http"`, `import (
	"log"
	"net/http"
	"strings"
)`, 1)+`
func main() {
	defer http.HandleFunc("/deferred", h)
	for m := range strings.SplitSeq("GET, PUT", ",") {
		http.HandleFunc(strings.TrimSpace(m)+" /seq", h)
	}
	for i := 0; ; i++ {
		http.HandleFunc("/loop", h)
		if err := http.ListenAndServe(":80", nil); err != nil {
			break
		}
	}
	if len(strings.Fields("a b")) == 0 {
		http.HandleFunc("/no", h)
	}
	if h == nil {
		log.Fatal("no")
		http.HandleFunc("/never", h)
	}
}
`)
	want(t, res, "ANY /deferred", "GET /seq", "PUT /seq", "ANY /loop")
}

// A program with a type error is read as far as it can be, and says so.
func TestTypeError(t *testing.T) {
	res := analyze(t, "", netHead+`
func main() {
	http.HandleFunc("/ok", h)
	missing.Call()
	http.HandleFunc("/also", h)
	http.ListenAndServe(":80", nil)
}
`)
	want(t, res, "ANY /ok", "ANY /also")
	if len(res.Notes) == 0 {
		t.Error("nothing says that a part was not read")
	}
}

// Two calls of one helper with the same arguments give two things, also when
// the second call is answered from memory.
func TestRememberedCallsShareNothing(t *testing.T) {
	res := analyze(t, "", netHead+`
type conf struct{ prefix string }

var calls = map[string]string{}

func newConf(p string) *conf { calls[p] = p; return &conf{prefix: p} }

func main() {
	a, b, c := newConf("/p"), newConf("/p"), newConf("/p")
	b.prefix = "/changed"
	for _, x := range []*conf{a, b, c} {
		http.HandleFunc(x.prefix+"/x", h)
	}
	http.ListenAndServe(":80", nil)
}
`)
	want(t, res, "ANY /p/x", "ANY /changed/x")
}

func TestTextFunctions(t *testing.T) {
	res := analyze(t, "", strings.Replace(netHead, `import "net/http"`, `import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
)`, 1)+`
func main() {
	add := func(p string) { http.HandleFunc(p, h) }
	add(path.Join("/join", "a/", "b"))
	add(fmt.Sprintf("/%s/%d/%v", "fmt", 2, "x"))
	u, _ := url.JoinPath("/url", "x")
	add(u)
	add("/" + strings.Join([]string{"j", "k"}, "/"))
	add("/" + strconv.Itoa(7))
	add(strings.ReplaceAll("/r:x", ":", "/"))
	add(strings.TrimSuffix("/trim/", "/") + strings.ToLower("/LOW"))
	add("/" + strings.Trim("--mid--", "-"))
	for _, p := range strings.Fields("/f1 /f2") {
		add(p)
	}
	for _, p := range strings.SplitN("/s1,/s2,x", ",", 3)[:2] {
		add(p)
	}
	for i, p := range slices.All([]string{"/i", "/i"}) {
		add(p + strconv.Itoa(i))
	}
	for p := range slices.Values([]string{"/v1", "/v2", "/v3"}) {
		if p == "/v3" {
			break
		}
		add(p)
	}
	switch {
	case strings.HasPrefix("/api/x", "/api") && strings.Contains("abc", "b") && !strings.HasSuffix("abc", "b"):
		add("/yes")
	default:
		add("/no")
	}
	http.ListenAndServe(":80", nil)
}
`)
	want(t, res, "ANY /join/a/b", "ANY /fmt/2/x", "ANY /url/x", "ANY /j/k", "ANY /7", "ANY /r/x", "ANY /trim/low", "ANY /mid",
		"ANY /f1", "ANY /f2", "ANY /s1", "ANY /s2", "ANY /i0", "ANY /i1", "ANY /v1", "ANY /v2", "ANY /yes")
}

// The server gets its handler through a struct, and an interface hides the type
// that starts it.
func TestServerInAField(t *testing.T) {
	res := analyze(t, "append_spread_handler", chiHead+`
type runner interface{ Start() error }

type app struct {
	routes map[string]http.HandlerFunc
	srv    *http.Server
}

func (a *app) Start() error {
	r := chi.NewRouter()
	for p, fn := range a.routes {
		r.Get(p, fn)
	}
	x := chi.NewRouter()
	x.Get("/lost", h)
	a.srv = &http.Server{Addr: ":80", Handler: logs(r)}
	return a.srv.ListenAndServe()
}

func build() runner { return &app{routes: map[string]http.HandlerFunc{"/a": h, "/b": h}} }

func main() { _ = build().Start() }
`)
	want(t, res, "GET /a", "GET /b", "GET /lost")
	for _, r := range res.Routes {
		if r.Unserved != (r.Path == "/lost") {
			t.Errorf("%s: unserved %v", r.Path, r.Unserved)
		}
	}
}

// Nobody knows which object this is, but only one type can register here.
func TestObjectNotKnown(t *testing.T) {
	res := analyze(t, "append_spread_handler", strings.Replace(chiHead, `import (`, `import (
	"plugin"
`, 1)+`
type module interface{ Routes(r chi.Router) }

type users struct{ base string }

func (u *users) Routes(r chi.Router) { r.Get("/users"+u.base, h) }

func main() {
	p, _ := plugin.Open("x")
	s, _ := p.Lookup("M")
	r := chi.NewRouter()
	s.(module).Routes(r)
	http.ListenAndServe(":80", r)
}
`)
	want(t, res, "GET /users{base} ?")
	if len(res.Notes) == 0 {
		t.Error("nothing says that the object is not known")
	}
}

func TestSameAnswerEachTime(t *testing.T) {
	load := func() *Result {
		pkgs, err := packages.Load(&packages.Config{Dir: filepath.Join("..", "..", "testdata", "mount_param_field"), Mode: packages.LoadSyntax}, "./...")
		if err != nil {
			t.Fatal(err)
		}
		return Analyze(pkgs)
	}
	first := lines(load())
	if len(first) < 40 {
		t.Fatalf("only %d routes", len(first))
	}
	for range 3 {
		if again := lines(load()); !slices.Equal(first, again) {
			t.Fatal("two runs differ")
		}
	}
}
