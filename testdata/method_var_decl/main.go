// Fixture: a var declaration inside a METHOD handler answers exactly as it
// does inside the identical FUNCTION handler (issue #1341).
//
// A local var declaration is recorded in a function's AssignmentMap, but
// method bodies left it out. Anything that resolves a variable's value — a
// status written from one, or a query key held in one — therefore missed it in
// a method and worked in the function. Each shape below is written twice:
// /fn/... is served by a function, /m/... by a method on H.
package main

import (
	"encoding/json"
	"net/http"
)

type Item struct {
	ID string `json:"id"`
}

type H struct{}

func main() {
	mux := http.NewServeMux()
	h := &H{}

	mux.HandleFunc("GET /fn/status", status)
	mux.HandleFunc("GET /m/status", h.Status)

	mux.HandleFunc("GET /fn/query", query)
	mux.HandleFunc("GET /m/query", h.Query)

	http.ListenAndServe(":8080", mux)
}

func status(w http.ResponseWriter, r *http.Request) {
	var code = http.StatusCreated
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(Item{ID: "1"})
}

func (h *H) Status(w http.ResponseWriter, r *http.Request) {
	var code = http.StatusCreated
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(Item{ID: "1"})
}

func query(w http.ResponseWriter, r *http.Request) {
	var key = "page"
	_ = r.URL.Query().Get(key)
	w.WriteHeader(http.StatusNoContent)
}

func (h *H) Query(w http.ResponseWriter, r *http.Request) {
	var key = "page"
	_ = r.URL.Query().Get(key)
	w.WriteHeader(http.StatusNoContent)
}
