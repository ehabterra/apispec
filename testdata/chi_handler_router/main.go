// A chi handler returned by a function that builds its own router
// (review of #1126).
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func create(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
}

func items() http.HandlerFunc {
	m := chi.NewRouter()
	m.Route("/items", func(r chi.Router) { r.Post("/", create) })
	return m.ServeHTTP
}

func main() {
	r := chi.NewRouter()
	r.Post("/items", items())
	http.ListenAndServe(":3000", r)
}
