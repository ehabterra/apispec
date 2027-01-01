// Package main registers routes through an application router whose methods
// wrap the handler, from a function taken out of a list, so that only the router
// model finds them.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Item struct {
	Name string `json:"name"`
}

type Problem struct {
	Detail string `json:"detail"`
}

type Router struct{ mux chi.Router }

func deny(w http.ResponseWriter) {
	w.WriteHeader(http.StatusForbidden)
	json.NewEncoder(w).Encode(Problem{})
}

func guarded(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			deny(w)
			return
		}
		h(w, r)
	}
}

// Get has the name of a registration itself, and registers below.
func (r *Router) Get(pattern string, h http.HandlerFunc) {
	wrapped := guarded(h)
	r.mux.Method("GET", pattern, wrapped)
}

// Post registers one route only, so the path of the call below is known too.
func (r *Router) Post(pattern string, h http.HandlerFunc) {
	r.mux.Method("POST", pattern, guarded(h))
}

func create(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(Item{})
}

func notFound(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNotFound)
	json.NewEncoder(w).Encode(Problem{})
}

func getFirst(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("id") == "" {
		notFound(w)
		return
	}
	json.NewEncoder(w).Encode(Item{})
}

func getSecond(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("id") == "" {
		notFound(w)
		return
	}
	json.NewEncoder(w).Encode(Item{})
}

func getThird(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("id") == "" {
		notFound(w)
		return
	}
	json.NewEncoder(w).Encode(Item{})
}

func register(m *Router) {
	m.Get("/first", getFirst)
	m.Get("/second", getSecond)
	m.Get("/third", getThird)
	m.Post("/items", create)
}

func none(m *Router) {}

func main() {
	mux := chi.NewRouter()
	for _, reg := range []func(*Router){register, none} {
		reg(&Router{mux})
	}
	http.ListenAndServe(":8080", mux)
}
