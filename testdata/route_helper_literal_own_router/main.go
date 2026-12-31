// Package main has a route helper that also serves a router of its own, which
// is not mounted on the captured one.
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func page(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }

func main() {
	r := chi.NewRouter()
	api := chi.NewRouter()
	reg := func(path string, h http.HandlerFunc) {
		api.Get(path, h)
		debug := chi.NewRouter()
		debug.Get("/isolated", h)
		go http.ListenAndServe(":8081", debug)
	}
	reg("/a", page)
	r.Mount("/api", api)

	_ = http.ListenAndServe(":8080", r)
}
