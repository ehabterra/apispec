// Package main mounts a chi sub-router through a handler-to-handler
// middleware (issue #734): chi's Mount strips the pattern itself, so
// `r.Mount("/api", logMW(sub))` serves sub's routes under /api exactly as
// `r.Mount("/api", sub)` does.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Item struct {
	ID string `json:"id"`
}

func logMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func usersHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "users"})
}

func itemsHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "items"})
}

func main() {
	r := chi.NewRouter()

	sub := chi.NewRouter()
	sub.Get("/users", usersHandler)
	r.Mount("/api", logMW(sub))

	// The same with the wrapped router held in a local first.
	ls := chi.NewRouter()
	ls.Get("/items", itemsHandler)
	h := logMW(ls)
	r.Mount("/ls", h)

	_ = http.ListenAndServe(":8080", r)
}
