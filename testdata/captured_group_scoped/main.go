// Package main registers through a house router that scopes by nesting, as
// gitea's does: `m.Group("/api", func() { m.Get("/x", h) })` puts `/api` on what
// the literal registers, and the literal reads the router it was written
// beside, which has no group of its own (#1061). A literal that reads such a
// router, handed to a call or stored and called inside one, keeps the prefix the
// nesting gives it; naming the router's own group would drop it.
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

func register(m *Router) {
	// Stored, and called inside two nested groups.
	addUsers := func() { m.Get("/users", h) }
	m.Group("/api", func() {
		m.Group("/v1", func() {
			addUsers()
		})
	})

	// Handed to the group call itself.
	m.Group("/direct", func() { m.Get("/d", h) })

	// Stored and called where nothing scopes it: the router's own place.
	plain := func() { m.Get("/plain", h) }
	plain()
}

func main() {
	r := NewRouter()
	register(r)
	_ = http.ListenAndServe(":8080", r.chiRouter)
}

var _ chi.Router
