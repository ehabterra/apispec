// Package main is router plumbing: a project's own Router type over chi, whose
// Methods and Any take variadic handlers, split them into middleware and a
// handler, and register them with With(middlewares...). The middlewares list is
// built from the caller's arguments with append, so what it holds is not known
// here, and it is plumbing, not authentication: nothing is to be reported (#996).
package main

import (
	"net/http"

	"auth-plumbing-mw-chi/auth"

	"github.com/go-chi/chi/v5"
)

type mw = func(http.Handler) http.Handler

type Router struct {
	r    chi.Router
	curr []mw
}

func (r *Router) wrap(h []any) ([]mw, http.HandlerFunc) {
	middlewares := make([]mw, 0, len(r.curr)+len(h))
	middlewares = append(middlewares, r.curr...)
	for _, m := range h[:len(h)-1] {
		middlewares = append(middlewares, m.(mw))
	}
	return middlewares, h[len(h)-1].(http.HandlerFunc)
}

func (r *Router) Methods(method, pattern string, h ...any) {
	middlewares, handler := r.wrap(h)
	r.r.With(middlewares...).Method(method, pattern, handler)
}

func (r *Router) Any(pattern string, h ...any) {
	middlewares, handler := r.wrap(h)
	r.r.With(middlewares...).HandleFunc(pattern, handler)
}

func (r *Router) Use(m ...mw) {
	r.curr = append(r.curr, m...)
}

// Spread, built in the method with a loop append from the caller's arguments.
func (r *Router) Spreading(pattern string, h ...any) {
	all := make([]mw, 0, len(r.curr)+len(h))
	for _, m := range r.curr {
		all = append(all, m)
	}
	for _, m := range h[:len(h)-1] {
		all = append(all, m.(mw))
	}
	handler := h[len(h)-1].(http.HandlerFunc)
	r.r.With(all...).HandleFunc(pattern, handler)
}

// Ranged, built the same way.
func (r *Router) Ranging(pattern string, h ...any) {
	all := []mw{}
	handler := h[len(h)-1].(http.HandlerFunc)
	for _, m := range h[:len(h)-1] {
		if m != nil {
			all = append(all, m.(mw))
		}
	}
	r.r.Group(func(g chi.Router) {
		for _, ex := range all {
			g.Use(ex) // @ranging
		}
		g.HandleFunc(pattern, handler)
	})
}

func list(w http.ResponseWriter, req *http.Request) {}

func main() {
	root := &Router{r: chi.NewRouter()}
	root.Methods("GET", "/plain", list)
	root.Any("/any", auth.Log(), list)
	root.Spreading("/spreading", auth.Log(), list)
	root.Ranging("/ranging", auth.Log(), list)
	root.Methods("GET", "/guarded", auth.Bearer(), list)
	_ = http.ListenAndServe(":8080", root.r)
}
