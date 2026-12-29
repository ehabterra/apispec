// Fixture for #1184: several routes on one router made by chained With calls
// and kept in a variable, with different verbs.
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}

func a(n http.Handler) http.Handler { return n }
func b(n http.Handler) http.Handler { return n }

func inFunc(r chi.Router) {
	g := r.With(a).With(b)
	g.Get("/x", h)
	g.Post("/y", h)
	g.Put("/z", h)
}

func leaf(g chi.Router) {
	g.Get("/c1", h)
	g.Delete("/c2", h)
}

func passed(r chi.Router) {
	g := r.With(a).With(b)
	leaf(g)
}

func main() {
	r := chi.NewRouter()
	inFunc(r)
	passed(r)
	r.Post("/sib", h)

	g := r.With(a).With(b)
	g.Get("/m1", h)
	g.Post("/m2", h)
	_ = http.ListenAndServe(":1", r)
}
