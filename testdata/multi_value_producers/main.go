// Fixture for issue #711: a parallel assignment whose right-hand sides are
// two calls of one constructor bound both variables to one producer, so every
// route registered on either was documented under every mount of either:
//
//	c1, c2 := New(), New()
//	c1.Get("/c1", ...); c2.Get("/c2", ...)
//	root.Mount("/m1", c1); root.Mount("/m2", c2)
//
// came out as /m1/c1 /m1/c2 /m2/c1 /m2/c2 instead of /m1/c1 /m2/c2.
//
//	/m1/c1, /m2/c2    the issue's shape
//	/s1/a, /s2/b      the same constructor in two statements (control)
//	/x1/x, /y1/y      mixed right-hand sides: New() and Other()
//	/p1/p, /q         a same-constructor pair with only one mounted: the
//	                  other's route stays at the root
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Router wraps chi so the constructor call is the producer under test.
type Router struct {
	mux chi.Router
}

func New() *Router { return &Router{mux: chi.NewRouter()} }

func Other() *Router { return &Router{mux: chi.NewRouter()} }

func (r *Router) Get(p string, h http.HandlerFunc) { r.mux.Get(p, h) }

func (r *Router) Mount(p string, sub *Router) { r.mux.Mount(p, sub.mux) }

type Item struct {
	ID string `json:"id"`
}

func handle(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "1"})
}

func main() {
	root := New()

	// The issue's shape.
	c1, c2 := New(), New()
	c1.Get("/c1", handle)
	c2.Get("/c2", handle)
	root.Mount("/m1", c1)
	root.Mount("/m2", c2)

	// Two statements (control).
	s1 := New()
	s2 := New()
	s1.Get("/a", handle)
	s2.Get("/b", handle)
	root.Mount("/s1", s1)
	root.Mount("/s2", s2)

	// Mixed right-hand sides.
	x, y := New(), Other()
	x.Get("/x", handle)
	y.Get("/y", handle)
	root.Mount("/x1", x)
	root.Mount("/y1", y)

	// Only one of a same-constructor pair is mounted.
	p, q := New(), New()
	p.Get("/p", handle)
	q.Get("/q", handle)
	root.Mount("/p1", p)

	_ = http.ListenAndServe(":8080", root.mux)
}
