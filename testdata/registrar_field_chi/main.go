// The functions that register the routes are only called through a struct
// field, so the walk from main does not come to them and the router model
// alone knows the routes. Their handlers are read all the same (issue #1300).
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type User struct {
	Name string `json:"name"`
}

type Order struct {
	Total int `json:"total"`
}

type Problem struct {
	Detail string `json:"detail"`
}

type Store struct{}

func (s *Store) Get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		reply(w, http.StatusNotFound, Problem{})
		return
	}
	reply(w, http.StatusOK, Order{})
}

func (s *Store) Create(w http.ResponseWriter, r *http.Request) {
	var in Order
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	reply(w, http.StatusCreated, in)
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func getUser(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("fields")
	reply(w, http.StatusOK, User{})
}

func checked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func users(r chi.Router) {
	r.Get("/{id}", getUser)
	r.With(checked).Get("/guarded", getUser)
	r.Method("GET", "/wrapped", checked(http.HandlerFunc(getUser)))
	r.Get("/closure", func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusAccepted, User{})
	})
}

var store = &Store{}

// unused is a registrar that is not in the list: it serves nothing.
func unused(r chi.Router) { r.Get("/unused", getUser) }

func orders(r chi.Router) {
	r.Get("/{id}", store.Get)
	r.Post("/", store.Create)
}

type module struct {
	prefix string
	routes func(chi.Router)
}

func main() {
	_ = unused
	r := chi.NewRouter()
	modules := []module{{"/users", users}, {"/members", users}, {"/orders", orders}}
	r.Route("/api", func(r chi.Router) {
		for _, m := range modules {
			r.Route(m.prefix, m.routes)
		}
	})
	http.ListenAndServe(":8080", r)
}
