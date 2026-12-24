// Package main spreads lists into Use and With, and pins what is documented
// today: a spread list is not read, so it is neither applied nor reported
// (reading spread lists is #797), and nothing here fails --strict. The one
// result that is read is a list a call returns, which keeps the result of the
// call.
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
		g.Use(std...) // @std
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
		g.Use(std...) // @app
		g.Get("/app", h)
	})
	r.Get("/app-sibling", h)
}

// A guard in a written list that is spread is not applied: open and quiet until
// #797 reads it.
func guarded(r chi.Router) {
	std := []mw{auth.Log(), auth.Bearer()}
	r.With(std...).Get("/jwt", h)
	r.Get("/jwt-sibling", h)
}

func protected() []mw { return []mw{auth.Bearer()} }
func plumbing(in ...mw) []mw {
	out := []mw{}
	out = append(out, in...)
	return out
}
func pair() ([]mw, mw) { return []mw{auth.Log()}, auth.Log2() }

func fromGuard(r chi.Router) {
	l := protected()
	r.With(l...).Get("/from-guard", h)
	r.Get("/from-guard-sibling", h)
}

func fromPlumbing(r chi.Router) {
	l := plumbing(auth.Log())
	r.With(l...).Get("/from-plumbing", h)
	r.Get("/from-plumbing-sibling", h)
}

func fromTuple(r chi.Router) {
	l, _ := pair()
	r.With(l...).Get("/from-tuple", h)
	r.Get("/from-tuple-sibling", h)
}

func main() {
	r := chi.NewRouter()
	plainList(r)
	appended(r)
	guarded(r)
	fromGuard(r)
	fromPlumbing(r)
	fromTuple(r)
	_ = http.ListenAndServe(":8080", r)
}
