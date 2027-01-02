// Package main queues routes on a type of its own and registers them on chi
// later: the call that names a handler is not the call that registers it
// (issue #1343).
package main

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type User struct{ Name string }

func list(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode([]User{}) }

func one(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(User{}) }

func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireKey guards one handler, where it is queued.
func requireKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") == "" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// API queues what it is given and builds the chi router at the end.
type API struct {
	queue map[string]map[string]http.HandlerFunc
}

// Fetch queues a GET route; the configuration says so.
func (a *API) Fetch(path string, h http.HandlerFunc) {
	if a.queue[path] == nil {
		a.queue[path] = map[string]http.HandlerFunc{}
	}
	a.queue[path]["GET"] = h
}

// Build registers what was queued, behind auth.
func (a *API) Build(r chi.Router) {
	for p, verbs := range a.queue {
		for v, h := range verbs {
			r.With(auth).MethodFunc(v, p, h)
		}
	}
}

// logging wraps a handler and sends nothing itself.
func logging(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Print(r.URL.Path, r.URL.Query().Get("trace"))
		next(w, r)
	}
}

func traced(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Print(r.Method)
		next.ServeHTTP(w, r)
	})
}

// limited sends a status of its own.
func limited(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Busy") != "" {
			http.Error(w, "busy", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

// Logged, Traced and Limited wrap what they queued when they register it.
type Logged struct{ queue map[string]http.HandlerFunc }

func (a *Logged) Fetch(path string, h http.HandlerFunc) { a.queue[path] = h }

func (a *Logged) Build(r chi.Router) {
	for p, h := range a.queue {
		r.With(auth).MethodFunc("GET", p, logging(h))
	}
}

type Traced struct{ queue map[string]http.HandlerFunc }

func (a *Traced) Fetch(path string, h http.HandlerFunc) { a.queue[path] = h }

func (a *Traced) Build(r chi.Router) {
	for p, h := range a.queue {
		r.With(auth).Method("GET", p, traced(h))
	}
}

type Limited struct{ queue map[string]http.HandlerFunc }

func (a *Limited) Fetch(path string, h http.HandlerFunc) { a.queue[path] = h }

func (a *Limited) Build(r chi.Router) {
	for p, h := range a.queue {
		r.With(auth).MethodFunc("GET", p, limited(h))
	}
}

func main() {
	r := chi.NewRouter()
	api := &API{queue: map[string]map[string]http.HandlerFunc{}}
	api.Fetch("/users", list)
	api.Fetch("/users/{id}", requireKey(one))
	api.Build(r)

	logged := &Logged{queue: map[string]http.HandlerFunc{}}
	logged.Fetch("/logged", list)
	logged.Build(r)
	handled := &Traced{queue: map[string]http.HandlerFunc{}}
	handled.Fetch("/traced", list)
	handled.Build(r)
	busy := &Limited{queue: map[string]http.HandlerFunc{}}
	busy.Fetch("/limited", list)
	busy.Build(r)
	_ = http.ListenAndServe(":8080", r)
}
