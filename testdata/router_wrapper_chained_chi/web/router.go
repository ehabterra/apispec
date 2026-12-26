// Package web is a project's own router type over chi.
package web

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

type Router struct {
	mux    chi.Router
	prefix string
}

func New() *Router { return &Router{mux: chi.NewRouter()} }

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) { r.mux.ServeHTTP(w, req) }

func (r *Router) Group(pattern string, fn func()) {
	previous := r.prefix
	r.prefix += pattern
	fn()
	r.prefix = previous
}

// Methods registers with a chained call in each branch. Neither is made on the
// result of the call that registers the route in main.
func (r *Router) Methods(methods, pattern string, h http.HandlerFunc) {
	fullPattern := r.prefix + pattern
	if strings.Contains(methods, ",") {
		for _, method := range strings.Split(methods, ",") {
			r.mux.With().Method(method, fullPattern, h)
		}
	} else {
		r.mux.With().Method(methods, fullPattern, h)
	}
}

func (r *Router) Get(pattern string, h http.HandlerFunc) { r.Methods("GET", pattern, h) }
