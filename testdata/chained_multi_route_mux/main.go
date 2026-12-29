// Fixture for #1184: several routes on one chained sub-router kept in a
// variable, with different verbs. One registration per sub-router hides
// defects the second one shows.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
)

type Item struct {
	Name string `json:"name"`
}

func h(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(Item{}) }

// POST /a/x and POST /a/y
func inFunc(r *mux.Router) {
	g := r.PathPrefix("/a").Methods("POST").Subrouter()
	g.HandleFunc("/x", h)
	g.HandleFunc("/y", h)
}

// POST /b/x. The other two name a verb the sub-router does not take: gorilla
// never serves them, and they are documented with their own verb
func ownVerb(r *mux.Router) {
	g := r.PathPrefix("/b").Methods("POST").Subrouter()
	g.HandleFunc("/x", h)
	g.HandleFunc("/y", h).Methods("PUT")
	g.HandleFunc("/z", h).Methods("GET")
}

func leaf(g *mux.Router) {
	g.HandleFunc("/x", h)
	g.HandleFunc("/y", h)
}

// passed to a helper: GET /c/x and GET /c/y
func passed(r *mux.Router) {
	g := r.PathPrefix("/c").Methods("GET").Subrouter()
	leaf(g)
}

// reassigned: POST /e/x, then PUT /e2/y
func reassigned(r *mux.Router) {
	g := r.PathPrefix("/e").Methods("POST").Subrouter()
	g.HandleFunc("/x", h)
	g = r.PathPrefix("/e2").Methods("PUT").Subrouter()
	g.HandleFunc("/y", h)
}

// an alias: GET /f/x, GET /f/y, GET /f/w
func alias(r *mux.Router) {
	y := r.PathPrefix("/f").Methods("GET").Subrouter()
	z := y
	y.HandleFunc("/x", h)
	z.HandleFunc("/y", h)
	y.HandleFunc("/w", h)
}

// narrowed straight on the router, no prefix: GET /n1 and GET /n2
func noPrefix(r *mux.Router) {
	g := r.Methods("GET").Subrouter()
	g.HandleFunc("/n1", h)
	g.HandleFunc("/n2", h)
}

// two matchers in a row: GET /m/x and GET /m/y
func matchers(r *mux.Router) {
	g := r.PathPrefix("/m").Methods("GET").Schemes("http").Subrouter()
	g.HandleFunc("/x", h)
	g.HandleFunc("/y", h)
}

func main() {
	r := mux.NewRouter()
	inFunc(r)
	ownVerb(r)
	passed(r)
	reassigned(r)
	alias(r)
	noPrefix(r)
	matchers(r)
	r.HandleFunc("/sib", h).Methods("POST") // POST /sib

	// the same in main: POST /g/x and POST /g/y
	g := r.PathPrefix("/g").Methods("POST").Subrouter()
	g.HandleFunc("/x", h)
	g.HandleFunc("/y", h)
	_ = http.ListenAndServe(":8080", r)
}
