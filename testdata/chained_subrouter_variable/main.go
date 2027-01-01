// Fixture for #1184: a subrouter chained in one statement and kept in a
// variable. Every route is served at the path in its comment.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
)

type Item struct {
	Name string `json:"name"`
}

func h(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{})
}

func pfx() string { return "/dyn" }

// two links, variable, in a function
func two(r *mux.Router) {
	s := r.PathPrefix("/p1").Subrouter().PathPrefix("/q1").Subrouter()
	s.HandleFunc("/a", h).Methods("GET") // /p1/q1/a
}

// three links
func three(r *mux.Router) {
	s := r.PathPrefix("/p2").Subrouter().PathPrefix("/q2").Subrouter().PathPrefix("/s2").Subrouter()
	s.HandleFunc("/a", h).Methods("GET") // /p2/q2/s2/a
}

// StrictSlash between the links
func strict(r *mux.Router) {
	s := r.PathPrefix("/p3").Subrouter().StrictSlash(true).PathPrefix("/q3").Subrouter()
	s.HandleFunc("/a", h).Methods("GET") // /p3/q3/a
}

// the variable is passed on
func leaf(x *mux.Router) {
	x.HandleFunc("/a", h).Methods("GET") // /p4/q4/a
}

func passed(r *mux.Router) {
	s := r.PathPrefix("/p4").Subrouter().PathPrefix("/q4").Subrouter()
	leaf(s)
}

// a method on a struct holding the router
type srv struct{ r *mux.Router }

func (s *srv) routes() {
	x := s.r.PathPrefix("/p5").Subrouter().PathPrefix("/q5").Subrouter()
	x.HandleFunc("/a", h).Methods("GET") // /p5/q5/a
}

// a builder that returns the router
func build() *mux.Router {
	r := mux.NewRouter()
	x := r.PathPrefix("/p6").Subrouter().PathPrefix("/q6").Subrouter()
	x.HandleFunc("/a", h).Methods("GET") // /p6/q6/a
	return r
}

// the variable is written twice, each time with a chain
func twice(r *mux.Router) {
	x := r.PathPrefix("/p7").Subrouter().PathPrefix("/q7").Subrouter()
	x.HandleFunc("/a", h).Methods("GET") // /p7/q7/a
	x = r.PathPrefix("/p8").Subrouter().PathPrefix("/q8").Subrouter()
	x.HandleFunc("/b", h).Methods("GET") // /p8/q8/b
}

// two variables, each with a chain
func pair(r *mux.Router) {
	x := r.PathPrefix("/p9").Subrouter().PathPrefix("/q9").Subrouter()
	y := r.PathPrefix("/p10").Subrouter().PathPrefix("/q10").Subrouter()
	x.HandleFunc("/a", h).Methods("GET") // /p9/q9/a
	y.HandleFunc("/b", h).Methods("GET") // /p10/q10/b
}

// a call as the argument of a link
func dynamic(r *mux.Router) {
	x := r.PathPrefix(pfx()).Subrouter().PathPrefix("/q11").Subrouter()
	x.HandleFunc("/a", h).Methods("GET") // /dyn/q11/a
}

// no variable: right before and after the fix
func inline(r *mux.Router) {
	r.PathPrefix("/p12").Subrouter().PathPrefix("/q12").Subrouter().HandleFunc("/a", h).Methods("GET") // /p12/q12/a
}

// one variable per subrouter: right before and after the fix
func split(r *mux.Router) {
	b := r.PathPrefix("/p13").Subrouter()
	s := b.PathPrefix("/q13").Subrouter()
	s.HandleFunc("/a", h).Methods("GET") // /p13/q13/a
}

// the chained variable is returned
func retTwo(r *mux.Router) *mux.Router {
	s := r.PathPrefix("/p16").Subrouter().PathPrefix("/q16").Subrouter()
	return s
}

// the first call of the chain is a helper that returns a subrouter
func base(r *mux.Router) *mux.Router { return r.PathPrefix("/p18").Subrouter() }

func retHelperFirst(r *mux.Router) *mux.Router {
	s := base(r).PathPrefix("/q18").Subrouter()
	return s
}

// a tangle: the chained variable is handed around a cycle
func ping(x *mux.Router, n int) {
	if n > 0 {
		pong(x, n-1)
	}
	x.HandleFunc("/a", h).Methods("GET") // /p14/q14/a
}

func pong(x *mux.Router, n int) {
	ping(x, n)
}

func cyclic(r *mux.Router) {
	s := r.PathPrefix("/p14").Subrouter().PathPrefix("/q14").Subrouter()
	ping(s, 3)
}

func main() {
	r := mux.NewRouter()
	// the same chain in main
	m := r.PathPrefix("/pm").Subrouter().PathPrefix("/qm").Subrouter()
	m.HandleFunc("/a", h).Methods("GET") // /pm/qm/a
	two(r)
	three(r)
	strict(r)
	passed(r)
	(&srv{r}).routes()
	_ = http.ListenAndServe(":8081", build())
	twice(r)
	pair(r)
	dynamic(r)
	inline(r)
	split(r)
	cyclic(r)
	hf := retHelperFirst(r)
	hf.HandleFunc("/a", h).Methods("GET") // /p18/q18/a
	rt := retTwo(r)
	rt.HandleFunc("/a", h).Methods("GET") // /p16/q16/a
	_ = http.ListenAndServe(":8080", r)
}
