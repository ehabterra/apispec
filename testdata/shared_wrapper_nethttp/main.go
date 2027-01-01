// Package main registers routes of one wrapper, some from a function that is
// called by its name and some from a function taken out of a list, which only
// the router model finds (issue #1319).
package main

import (
	"encoding/json"
	"net/http"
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

type Router struct{ mux *http.ServeMux }

func wrapped(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h(w, r) }
}

// Get registers a handler for reads.
func (r *Router) Get(pattern string, h http.HandlerFunc) {
	next := wrapped(h)
	r.mux.HandleFunc("GET "+pattern, next)
}

// getFirst returns the first item.
func getFirst(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("first_key")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(Item{})
}

// getSecond takes the second order.
func getSecond(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("second_key")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(Order{})
}

// getThird refuses the third.
func getThird(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("third_key")
	w.WriteHeader(http.StatusConflict)
	json.NewEncoder(w).Encode(Problem{})
}

// getDeepFirst is registered through a helper.
func getDeepFirst(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("deep_first")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(Item{})
}

// getDeepSecond is too.
func getDeepSecond(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("deep_second")
	w.WriteHeader(http.StatusNotFound)
	json.NewEncoder(w).Encode(Problem{})
}

// deeper registers through a second function, so the call that names the
// handler is two calls above the registration.
func deeper(m *Router, pattern string, h http.HandlerFunc) {
	m.Get(pattern, h)
}

func walked(m *Router) {
	m.Get("/walked", getFirst)
	deeper(m, "/walked-deep", getDeepFirst)
}

func register(m *Router) {
	m.Get("/second", getSecond)
	m.Get("/third", getThird)
	deeper(m, "/deep", getDeepSecond)
}

func none(m *Router) {}

func main() {
	mux := http.NewServeMux()
	walked(&Router{mux})
	for _, reg := range []func(*Router){register, none} {
		reg(&Router{mux})
	}
	http.ListenAndServe(":8080", mux)
}
