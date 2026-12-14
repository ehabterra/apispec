// Package main sets response headers from gorilla/mux handlers (issue #363); see
// testdata/response_headers for the shapes.
package main

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Error struct {
	Message string `json:"message"`
}

func list(w http.ResponseWriter, r *http.Request) {
	items := []Item{{ID: 1, Name: "a"}}
	w.Header().Set("X-Total-Count", strconv.Itoa(len(items)))
	w.Header().Set("Link", "</items?page=2>; rel=\"next\"")
	_ = json.NewEncoder(w).Encode(items)
}

func create(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Request-Id", "req-1")
	var in Item
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(Error{Message: err.Error()})
		return
	}
	if in.Name == "" {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	w.Header().Set(r.Method+"-Echo", "1")
	w.Header().Set("Location", "/items/1")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(in)
}

func main() {
	r := mux.NewRouter()
	r.HandleFunc("/items", list).Methods(http.MethodGet)
	r.HandleFunc("/items", create).Methods(http.MethodPost)
	_ = http.ListenAndServe(":8080", r)
}
