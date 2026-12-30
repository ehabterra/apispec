// Fixture for #1184: a subrouter narrowed by Methods (and other matchers) and
// kept in a variable. Each route is served by one verb only; an operation the
// router would not serve is a defect as much as a missing one.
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

// a helper that takes the router: GET /semp/a, and a real POST beside it
func helper(router *mux.Router) {
	sr := router.PathPrefix("/semp").Subrouter()
	g := sr.Methods("GET").Subrouter()
	g.HandleFunc("/a", h)
	sr.HandleFunc("/post", h).Methods("POST")
}

// the narrowed subrouter straight on the router: GET /d/a
func direct(router *mux.Router) {
	g := router.Methods("GET").Subrouter()
	g.HandleFunc("/d/a", h)
	p := router.Methods("POST").Subrouter()
	p.HandleFunc("/d/p", h)
}

// two matchers in a row: GET /two/a
func two(router *mux.Router) {
	sr := router.PathPrefix("/two").Subrouter()
	g := sr.Methods("GET").Schemes("http").Subrouter()
	g.HandleFunc("/a", h)
}

// three links from the prefix: GET /pp/a
func fromPrefix(router *mux.Router) {
	g := router.PathPrefix("/pp").Methods("GET").Subrouter()
	g.HandleFunc("/a", h)
}

// the router comes from the caller: GET /par/q/a
func param(s *mux.Router) {
	t := s.PathPrefix("/q").Methods("GET").Subrouter()
	t.HandleFunc("/a", h)
}

func main() {
	r := mux.NewRouter()
	helper(r)
	direct(r)
	two(r)
	fromPrefix(r)
	param(r.PathPrefix("/par").Subrouter())

	// the same shape in main: GET /m/a, and a real POST beside it
	sr := r.PathPrefix("/m").Subrouter()
	g := sr.Methods("GET").Subrouter()
	g.HandleFunc("/a", h)
	sr.HandleFunc("/post", h).Methods("POST")
	_ = http.ListenAndServe(":8080", r)
}
