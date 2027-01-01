// Package main registers routes through an application router whose methods
// wrap the handler. Some registrations are made in a function called by its
// name, which the walk follows; the others in a function taken out of a list,
// so that only the router model finds them. Each route is to have its own
// handler's data and no other's (issues #1292, #1314 and #1319).
package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

type Item struct {
	Name string `json:"name"`
}

type Order struct {
	ID int `json:"id"`
}

type Problem struct {
	Detail string `json:"detail"`
}

type Router struct {
	mux    chi.Router
	prefix string
}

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
	r.mux.Method("GET", r.prefix+pattern, wrapped)
}

// Post registers what the wrapper returns, without a variable.
func (r *Router) Post(pattern string, h http.HandlerFunc) {
	r.mux.Method("POST", r.prefix+pattern, guarded(h))
}

// Both registers two verbs in one call.
func (r *Router) Both(pattern string, h http.HandlerFunc) {
	wrapped := guarded(h)
	r.mux.Method("PUT", r.prefix+pattern, wrapped)
	r.mux.Method("PATCH", r.prefix+pattern, wrapped)
}

// Methods registers the verbs of a list, in a loop.
func (r *Router) Methods(methods, pattern string, h http.HandlerFunc) {
	wrapped := guarded(h)
	for _, method := range strings.Split(methods, ",") {
		r.mux.With().Method(strings.TrimSpace(method), r.prefix+pattern, wrapped)
	}
}

// Group registers what fn does below a prefix.
func (r *Router) Group(pattern string, fn func()) {
	previous := r.prefix
	r.prefix += pattern
	fn()
	r.prefix = previous
}

func notFound(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNotFound)
	json.NewEncoder(w).Encode(Problem{})
}

// getFirst returns the first item.
func getFirst(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("first") == "" {
		notFound(w)
		return
	}
	json.NewEncoder(w).Encode(Item{})
}

// getSecond takes the second order.
func getSecond(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("second")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(Order{})
}

// create makes an item.
func create(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(Item{})
}

// replace writes an order over.
func replace(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("version")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(Order{})
}

// getDeep is registered through a helper.
func getDeep(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("deep")
	w.WriteHeader(http.StatusConflict)
	json.NewEncoder(w).Encode(Problem{})
}

// getObject serves an object of a repository.
func getObject(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("size") == "" {
		notFound(w)
		return
	}
	json.NewEncoder(w).Encode(Item{})
}

// getWalked is registered where the walk comes to.
func getWalked(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("walked")
	json.NewEncoder(w).Encode(Item{})
}

// getWalkedDeep is too, through the helper.
func getWalkedDeep(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("walked_deep")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(Order{})
}

// deeper registers through a second function, so the call that names the handler
// is two calls above the registration.
func deeper(m *Router, pattern string, h http.HandlerFunc) {
	m.Get(pattern, h)
}

func walked(m *Router) {
	m.Get("/walked", getWalked)
	deeper(m, "/walked-deep", getWalkedDeep)
}

func register(m *Router) {
	m.Get("/first", getFirst)
	m.Get("/second", getSecond)
	m.Post("/items", create)
	m.Both("/orders", replace)
	deeper(m, "/deep", getDeep)
	m.Group("/objects", func() {
		m.Methods("GET,OPTIONS", "/{hash}", getObject)
	})
}

func none(m *Router) {}

func main() {
	mux := chi.NewRouter()
	walked(&Router{mux: mux})
	for _, reg := range []func(*Router){register, none} {
		reg(&Router{mux: mux})
	}
	http.ListenAndServe(":8080", mux)
}
