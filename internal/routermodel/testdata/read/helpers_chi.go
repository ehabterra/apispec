package main

import (
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}
func auth(n http.Handler) http.Handler         { return n }
func audit(n http.Handler) http.Handler        { return n }

type settings struct {
	base  string
	debug bool
	port  int
	tags  []string
}

func read(name string) (settings, error) {
	if name == "" {
		return settings{}, fmt.Errorf("no name")
	}
	return settings{base: "/" + name, tags: []string{"x", "y"}}, nil
}

func pair(p string) (string, func(chi.Router), http.Handler) {
	return p, func(r chi.Router) { r.Get("/in", h) }, http.HandlerFunc(h)
}

var (
	once   sync.Once
	shared chi.Router
	table  = map[string]string{"a": "/ta", "b": "/tb"}
	hooks  []func(chi.Router)
)

func onRoutes(f func(chi.Router)) { hooks = append(hooks, f) }

func instance() chi.Router {
	once.Do(func() { shared = chi.NewRouter(); shared.Get("/shared", h) })
	return shared
}

type lister interface{ List() []string }
type fixed struct{ n int }

func (f fixed) List() []string { return []string{"/l1", "/l2"}[:f.n] }

type group struct {
	chi.Router
	name string
}

func (g *group) Get(p string, x http.HandlerFunc) { g.Router.Get("/"+g.name+p, x) }

func main() {
	r := chi.NewRouter()
	r.Use(audit)

	// a loop that runs an unknown number of times
	n := 0
	for len(os.Args) > n {
		n++
	}
	r.Get(fmt.Sprintf("/count/%d", n), h)
	i := 0
	for os.Getenv(fmt.Sprint(i)) != "" {
		r.Get(fmt.Sprintf("/env/%d", i), h)
		i += 2
	}

	for _, name := range []string{"one", "two", "one"} {
		s, err := read(name)
		if err != nil {
			panic(err)
		}
		r.Get(s.base+"/s", h)
		for _, t := range s.tags {
			r.Get(s.base+"/"+t, h)
		}
		if s.debug || s.port > 0 {
			r.Get("/debug", h)
		}
	}
	for _, p := range []string{"/p1", "/p2", "/p1x"} {
		at, fill, x := pair(p)
		r.Route(at, fill)
		r.Handle(at+"/h", x)
	}
	r.Mount("/sh", instance())
	instance().Get("/later", h)

	delete(table, "a")
	r.Get("/t"+table["b"], h)
	keys := make([]string, 0, len(table))
	for k := range table {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r.Get("/k/"+k, h)
	}

	var l lister = fixed{1}
	if len(os.Args) > 2 {
		l = &fixed{2}
	}
	for _, p := range l.List() {
		r.Get(p, h)
	}

	g := &group{r, "g"}
	g.Get("/own", h)
	g.Post("/embedded", h)
	g.With(auth).Get("/with", h)

	onRoutes(func(r chi.Router) { r.Get("/hook1", h) })
	onRoutes(func(r chi.Router) { r.With(auth).Get("/hook2", h) })
	for _, f := range hooks {
		f(r)
	}

	var mu sync.Mutex
	add := func(p string) { mu.Lock(); defer mu.Unlock(); r.Get(p, h) }
	add("/locked")
	time.AfterFunc(time.Hour, func() { r.Get("/timer", h) })
	go func() { r.Get("/goroutine", h) }()
	sort.Slice(keys, func(i, j int) bool { return strings.Compare(keys[i], keys[j]) < 0 })

	var mws chi.Middlewares
	if os.Getenv("AUTH") == "on" {
		mws = append(mws, auth)
	}
	r.With(mws...).Get("/maybe-auth", h)
	r.With(chi.Chain(auth).Handler).Get("/chained", h)
	r.Method("PATCH", "/m", http.TimeoutHandler(auth(http.HandlerFunc(h)), time.Second, ""))
	http.ListenAndServe(":0", r)
}
