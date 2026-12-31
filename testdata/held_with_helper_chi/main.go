// Package main registers routes in helpers that keep the router chi's With
// returns in a variable (#1247). Every call of a helper is a route of its own,
// as it is when the With is written directly in front of the registration.
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func logged(next http.Handler) http.Handler { return next }

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

func reg(r chi.Router, path string) {
	q := r.With(logged)
	q.Get(path, h)
}

// inline is reg without the variable.
func inline(r chi.Router, path string) {
	r.With(logged).Get(path, h)
}

// twice holds a router made from a held one.
func twice(r chi.Router, path string) {
	q := r.With(logged)
	s := q.With(logged)
	s.Get(path, h)
}

// forward reaches reg's one registration through one call of reg.
func forward(r chi.Router, path string) { reg(r, path) }

// forwardTwice does the same for twice.
func forwardTwice(r chi.Router, path string) { twice(r, path) }

// handler passes only parameters to the registration.
func handler(r chi.Router, path string, fn http.HandlerFunc) {
	q := r.With(logged)
	q.Get(path, fn)
}

func forwardHandler(r chi.Router, path string, fn http.HandlerFunc) { handler(r, path, fn) }

// joined registers a path built from the parameter in a variable.
func joined(r chi.Router, path string) {
	full := "/joined" + path
	q := r.With(logged)
	q.Get(full, h)
}

// registrar holds the router a constructor returns. The constructor passes
// only the router, and the method reads the path from the caller.
type registrar struct{ r chi.Router }

func newRegistrar(r chi.Router) *registrar { return &registrar{r: r} }

func (q *registrar) register(path string) { innerGet(q.r, path) }

func innerGet(r chi.Router, path string) { r.Get(path, h) }

func setup(r chi.Router, a, b string) {
	q := newRegistrar(r)
	q.register(a)
	q.register(b)
}

// mounted mounts a sub-router on the held router, at one prefix every time.
func mounted(r chi.Router, path string) {
	s := chi.NewRouter()
	s.Get(path, h)
	q := r.With(logged)
	q.Mount("/mounted", s)
}

func main() {
	r := chi.NewRouter()
	reg(r, "/a")
	reg(r, "/b")
	inline(r, "/c")
	inline(r, "/d")
	twice(r, "/twice/a")
	twice(r, "/twice/b")
	forward(r, "/forward/a")
	forward(r, "/forward/b")
	forwardTwice(r, "/forward/twice/a")
	forwardTwice(r, "/forward/twice/b")
	handler(r, "/handler/a", h)
	handler(r, "/handler/b", h)
	forwardHandler(r, "/forward/handler/a", h)
	forwardHandler(r, "/forward/handler/b", h)
	joined(r, "/a")
	joined(r, "/b")
	mounted(r, "/a")
	mounted(r, "/b")
	setup(r, "/ctor/a", "/ctor/b")

	// The helper is a function in a local variable.
	local := func(r chi.Router, path string) {
		q := r.With(logged)
		q.Get(path, h)
	}
	local(r, "/local/a")
	local(r, "/local/b")

	// The router handed to the helper is itself held, below a prefix.
	r.Route("/sub", func(s chi.Router) {
		g := s.With(logged)
		reg(g, "/e")
		reg(g, "/f")
		forward(g, "/g")
		forward(g, "/h")
	})
	_ = http.ListenAndServe(":8080", r)
}
