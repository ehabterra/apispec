// Package main copies a parameter to a local before it is used, for a function, a
// method value and a router that a caller passes (#1060).
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func created(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusCreated) }

type server struct{}

func (server) accept(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusAccepted) }

func ok(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func function(r chi.Router, h http.HandlerFunc) {
	fn := h
	r.Get("/function", fn)
}

func method(r chi.Router, h http.HandlerFunc) {
	fn := h
	r.Get("/method", fn)
}

// attach is called for two routers: each keeps the prefix its call gives it.
func attach(parent chi.Router, at string, child chi.Router) {
	c := child
	parent.Mount(at, c)
}

func mounted(root chi.Router) {
	users := chi.NewRouter()
	users.Get("/u", ok)
	items := chi.NewRouter()
	items.Get("/i", ok)
	attach(root, "/users", users)
	attach(root, "/items", items)
}

func main() {
	r := chi.NewRouter()
	function(r, created)
	method(r, server{}.accept)
	mounted(r)
	_ = http.ListenAndServe(":8080", r)
}
