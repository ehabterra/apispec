// Package main hands a router held in a struct field to a function that
// registers on it, and mounts some of those routers under a prefix.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Server struct{ router chi.Router }

type Item struct {
	ID int `json:"id"`
}

func item(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Item{}) }

func lost(m chi.Router)   { m.Get("/lost", item) }
func rooted(m chi.Router) { m.Get("/rooted", item) }
func nested(m chi.Router) { m.Get("/nested", item) }

func extra(m chi.Router) { m.Get("/extra", item) }

// named mounts the field of another variable, of the same name.
func named(r chi.Router) {
	s := &Server{router: r}
	shadowed(s.router)
	{
		s := &Server{router: chi.NewRouter()}
		r.Mount("/other", s.router)
	}
}

func shadowed(m chi.Router) { m.Get("/shadowed", item) }

func build() *Server {
	b := &Server{router: chi.NewRouter()}
	b.router.Get("/own", item)
	return b
}

func main() {
	r := chi.NewRouter()

	// Served at /api/lost: the mount reads the router from the field again, and
	// the route is documented without /api. That has to be reported.
	s := &Server{router: chi.NewRouter()}
	lost(s.router)
	r.Mount("/api", s.router)

	// The field holds the root router: these two are right, and not reported.
	root := &Server{router: r}
	rooted(root.router)
	sub := chi.NewRouter()
	nested(sub)
	root.router.Mount("/v1", sub)

	// Built elsewhere: the mount finds these routes, and adds its prefix.
	b := build()
	extra(b.router)
	r.Mount("/built", b.router)

	named(r)

	_ = http.ListenAndServe(":8080", r)
}
