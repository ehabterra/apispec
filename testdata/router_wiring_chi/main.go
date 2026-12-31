// Ways to hand a chi router on that the text of the registration does not show:
// the route is served at a prefix, or behind a guard, that another function, a
// variable or a field gave its router.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

type server struct{ r chi.Router }

var (
	on = os.Getenv("ON") != ""

	root = chi.NewRouter()
	api  = root.With(auth)
)

func h(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := r.BasicAuth(); !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func logged(next http.Handler) http.Handler { return next }

// The outer router, used inside the callback of a nested one (#1133).
func outerInside(r chi.Router) {
	r.Route("/nested", func(s chi.Router) {
		r.Get("/outer", h)
		s.Get("/inner", h)
	})
}

// The same through a helper, with a guard on the nested one (#1185).
func helperInside(r chi.Router) {
	r.Route("/guarded", func(s chi.Router) {
		s.Use(auth)
		register(r, "/helper")
		register(s, "/helped")
	})
}

func register(r chi.Router, path string) { r.Get(path, h) }

// A router kept in a variable and mounted inside a callback (#1205), also in one
// with a declared type (#1188).
func mountedInside(r chi.Router) {
	r.Route("/callback", func(r chi.Router) {
		sub := chi.NewRouter()
		sub.Get("/x", h)
		r.Mount("/short", sub)

		var typed chi.Router = chi.NewRouter()
		typed.Get("/x", h)
		r.Mount("/typed", typed)
	})
}

// A helper that keeps the router another function returns (#1257).
func returned(r chi.Router) chi.Router { return r.With(logged) }

func throughReturned(r chi.Router, path string) {
	q := returned(r)
	q.Get(path, h)
}

// A prefix handed on by a callback.
func mount(r chi.Router, prefix string, sub chi.Router) { r.Mount(prefix, sub) }

func handedOn(r chi.Router, prefix string, sub chi.Router) {
	r.Group(func(g chi.Router) { mount(g, prefix, sub) })
}

// The router With makes, in a slice, a field, a package variable, a copy and
// behind a helper (#1169 to #1172).
func guards(r chi.Router) {
	list := []chi.Router{r.With(auth)}
	list[0].Get("/with/slice", h)
	s := server{r.With(auth)}
	s.r.Get("/with/field", h)
	api.Get("/package", h)
	r.Mount("/with", root)

	sub := chi.NewRouter()
	sub.Get("/x", h)
	guardedMount(r, "/with-mounted", sub)

	r.Route("/with-callback", func(r chi.Router) {
		a := guarded(r)
		b := a.With(logged)
		c := b
		c.Get("/copy", h)
		k := chi.NewRouter()
		k.Get("/x", h)
		a.Mount("/mounted", k)
		r.Get("/open", h)
	})
}

func guarded(r chi.Router) chi.Router { return r.With(auth) }

func guardedMount(r chi.Router, prefix string, sub chi.Router) { r.With(auth).Mount(prefix, sub) }

// A variable that holds one of two functions, each with a router of its own.
func first() chi.Router {
	r := chi.NewRouter()
	r.Get("/first", h)
	return r
}

func second() chi.Router {
	r := chi.NewRouter()
	r.Get("/second", h)
	return r
}

func madeByVariable(r chi.Router) {
	branch := first
	if on {
		branch = second
	}
	r.Mount("/branch", branch())

	picked := first
	switch os.Getenv("PICK") {
	case "2":
		picked = second
	}
	r.Mount("/switch", picked())
}

// A router that a function returns as an http.Handler, behind a ServeMux.
func asHandler() http.Handler {
	r := chi.NewRouter()
	r.Get("/x", h)
	return r
}

func muxAsHandler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /x", h)
	m.HandleFunc("GET /{$}", h)
	return m
}

func main() {
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		outerInside(r)
		helperInside(r)
		mountedInside(r)
		throughReturned(r, "/returned-a")
		throughReturned(r, "/returned-b")
		sub := chi.NewRouter()
		sub.Get("/x", h)
		handedOn(r, "/handed", sub)
		guards(r)
		madeByVariable(r)
	})

	m := http.NewServeMux()
	m.Handle("/as-handler/", http.StripPrefix("/as-handler", asHandler()))
	m.Handle("/as-mux/", http.StripPrefix("/as-mux", muxAsHandler()))
	r.Mount("/std", http.StripPrefix("/std", m))

	// The method itself in a variable: not read, and reported.
	get := r.With(auth).Get
	get("/method-value", h)

	_ = http.ListenAndServe(":8080", r)
}
