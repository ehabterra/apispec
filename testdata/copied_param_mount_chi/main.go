// A router that is a copy of the function's own parameter (issue #1060). Only
// the routes of the router that was passed are mounted, not those of the router
// it is mounted on.
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func mountCopy(parent chi.Router, child http.Handler) {
	c := child
	parent.Mount("/copy", c)
}

func mountDirect(parent chi.Router, child http.Handler) {
	parent.Mount("/direct", child)
}

func main() {
	r := chi.NewRouter()

	a := chi.NewRouter()
	a.Get("/a", h)
	mountCopy(r, a)

	b := chi.NewRouter()
	b.Get("/b", h)
	mountDirect(r, b)

	r.Get("/top", h)
	_ = http.ListenAndServe(":8080", r)
}
