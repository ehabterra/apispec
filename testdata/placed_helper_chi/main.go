// A router type with one method that registers, and two calls in it: one in a loop
// over the verbs of a text, and one for a single verb.
package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

type Router struct {
	chi    chi.Router
	prefix string
	mws    []any
}

type mw = func(http.Handler) http.Handler

func wrap(cur, h []any) ([]mw, http.HandlerFunc) {
	last := h[len(h)-1]
	var out []mw
	for _, m := range append(cur, h[:len(h)-1]...) {
		out = append(out, m.(mw))
	}
	return out, last.(func(http.ResponseWriter, *http.Request))
}

func (r *Router) Methods(methods, pattern string, h ...any) {
	mws, handler := wrap(r.mws, h)
	full := r.prefix + pattern
	if strings.Contains(methods, ",") {
		for method := range strings.SplitSeq(methods, ",") {
			r.chi.With(mws...).Method(strings.TrimSpace(method), full, handler)
		}
	} else {
		r.chi.With(mws...).Method(methods, full, handler)
	}
}

// Listed gives every verb of a list another handler than a single one: the two
// variables have the same name.
func (r *Router) Listed(methods, pattern string, h http.HandlerFunc) {
	handler := h
	if strings.Contains(methods, ",") {
		handler := http.HandlerFunc(list)
		for _, method := range strings.Split(methods, ",") {
			r.chi.Method(method, r.prefix+pattern, handler)
		}
	} else {
		r.chi.Method(methods, r.prefix+pattern, handler)
	}
}

func (r *Router) Get(p string, h ...any) { r.Methods("GET", p, h...) }
func (r *Router) Group(p string, fn func(), h ...any) {
	old, oldm := r.prefix, r.mws
	r.prefix += p
	r.mws = append(r.mws, h...)
	fn()
	r.prefix, r.mws = old, oldm
}

type Item struct {
	B string `json:"b"`
}

func auth(n http.Handler) http.Handler { return n }

// create makes.
func create(w http.ResponseWriter, r *http.Request) {
	var in Item
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		w.WriteHeader(400)
		return
	}
	json.NewEncoder(w).Encode(in)
}

// list lists.
func list(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode([]Item{}) }

func main() {
	r := &Router{chi: chi.NewRouter()}
	r.Methods("GET, HEAD", "/favicon", list)
	r.Group("/a", func() {
		r.Get("/list", list)
		r.Methods("POST, OPTIONS", "/token", auth, create)
		r.Methods("POST", "/one", create)
	})
	r.Listed("PUT,PATCH", "/listed", create)
	r.Listed("PUT", "/single", create)
	http.ListenAndServe(":8080", r.chi)
}
