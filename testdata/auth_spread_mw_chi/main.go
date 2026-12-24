// Package main spreads lists of ordinary middleware into Use and With. None of
// it guards anything, so nothing is to be reported (#996). The last function
// spreads a list that does hold a guard.
package main

import (
	"net/http"
	"os"

	"auth-spread-mw-chi/auth"

	"github.com/go-chi/chi/v5"
)

type mw = func(http.Handler) http.Handler

func h(w http.ResponseWriter, r *http.Request) {}

func plainList(r chi.Router) {
	std := []mw{auth.Log(), auth.Log2()}
	r.Group(func(g chi.Router) {
		g.Use(std...)
		g.Get("/std", h)
	})
	r.With(std...).Get("/with", h)
	r.Get("/std-sibling", h)
}

func appended(r chi.Router) {
	std := []mw{auth.Log()}
	if os.Getenv("X") != "" {
		std = append(std, auth.Log2())
	}
	r.Group(func(g chi.Router) {
		g.Use(std...)
		g.Get("/app", h)
	})
	r.Get("/app-sibling", h)
}

func guarded(r chi.Router) {
	std := []mw{auth.Log(), auth.Bearer()}
	r.With(std...).Get("/jwt", h)
	r.Get("/jwt-sibling", h)
}

func main() {
	r := chi.NewRouter()
	plainList(r)
	appended(r)
	guarded(r)
	_ = http.ListenAndServe(":8080", r)
}
