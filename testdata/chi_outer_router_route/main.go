// Package main registers routes on a router from outside a chi Route or Group
// callback. The callback is given a router of its own, so a registration on
// that router takes the callback's prefix and a registration on an outer
// router keeps the prefix that router already has (#1124).
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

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
	_ = http.ListenAndServe(":8080", r)
}
