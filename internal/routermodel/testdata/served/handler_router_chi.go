// A whole chi router as the handler of one route: the route lets only its own
// verb and path through, and below r.Route the inner router sees what is left.
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func ok(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) }

func scoped() http.HandlerFunc {
	m := chi.NewRouter()
	m.Route("/scoped", func(r chi.Router) { r.Post("/", ok); r.Get("/", ok); r.Get("/deep", ok) })
	return m.ServeHTTP
}

func plain() http.Handler {
	m := chi.NewRouter()
	m.Get("/plain", ok)
	m.Post("/plain", ok)
	m.Get("/other", ok)
	return m
}

func slash() http.Handler {
	m := chi.NewRouter()
	m.Get("/slash/", ok)
	return m
}

func star() http.Handler {
	m := chi.NewRouter()
	m.Route("/star", func(r chi.Router) { r.Get("/", ok); r.Get("/deep", ok); r.Post("/deep", ok) })
	return m
}

func param() http.Handler {
	m := chi.NewRouter()
	m.Route("/param/{id}", func(r chi.Router) { r.Get("/", ok); r.Get("/deep", ok) })
	return m
}

func main() {
	r := chi.NewRouter()
	r.Post("/scoped", scoped())
	r.Method("GET", "/plain", plain())
	r.Handle("/slash", slash())
	r.Get("/star/*", star().ServeHTTP)
	r.Handle("/param/{id}", param())
	r.Route("/sub", func(s chi.Router) { s.Get("/scoped", scoped()) })
	http.ListenAndServe(":3000", r)
}
