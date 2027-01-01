// Package main registers routes on a router from outside a chi Route or Group
// callback. The callback is given a router of its own, so a registration on
// that router takes the callback's prefix and a registration on an outer
// router keeps the prefix that router already has (#1124, #1133).
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func named(n chi.Router) {
	n.Route("/sub", func(s chi.Router) {
		s.Get("/in", h)
		n.Get("/outer", h) // on named's own router (#1133)
	})
}

func helper(p chi.Router) {
	p.Group(func(g chi.Router) {
		g.Use(guard)
		g.Get("/guarded", h)
		p.Get("/open", h) // not behind guard (#1133)
	})
}

// both is called with a router of the caller's and handed to Route as a value:
// its literal registers under each (#999).
func both(n chi.Router) {
	func() { n.Get("/both", h) }()
}

func main() {
	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		api.Get("/own", h)
		api.Route("/sub", func(s chi.Router) {
			s.Get("/four", h)
			api.Get("/five", h) // on the outer Route's router
			r.Get("/six", h)    // on the root
		})
		api.Group(func(g chi.Router) {
			g.Get("/ginner", h)
			api.Get("/gapi", h)
			r.Get("/groot", h)
		})
	})
	r.Route("/local", func(q chi.Router) {
		q2 := q
		q2.Route("/sub", func(s chi.Router) {
			s.Get("/in", h)
			q2.Get("/outer", h) // on the callback's own router, by another name
		})
		q2.Group(func(g chi.Router) {
			g.Use(guard)
			g.Get("/guarded", h)
			q2.Get("/open", h) // not behind guard
		})
	})
	r.Route("/named", named)
	direct := chi.NewRouter()
	both(direct)
	r.Mount("/direct", direct)
	r.Route("/value", both)
	r.Route("/h", func(q chi.Router) { helper(q) })
	_ = http.ListenAndServe(":8080", r)
}
