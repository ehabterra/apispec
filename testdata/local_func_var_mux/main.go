// Routes registered by a function held in a local variable (issue #999).
//
//	reg := func(g *mux.Router) { g.HandleFunc("/local", h).Methods("GET") }
//	reg(r.PathPrefix("/g").Subrouter())
//
// The same function declared at package level was documented; this one was
// dropped without a word. Each registration below is one shape of the call.
package main

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

type Item struct {
	Name string `json:"name"`
}

func h(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(Item{}) }

func named(g *mux.Router) { g.HandleFunc("/named", h).Methods("GET") }

// The issue's own shape, beside the package-level control.
func literal(r *mux.Router) {
	reg := func(g *mux.Router) { g.HandleFunc("/local", h).Methods("GET") }
	reg(r.PathPrefix("/g").Subrouter())
	named(r.PathPrefix("/g").Subrouter())
}

// One literal called for two groups, each held in a variable: every call binds
// its own prefix.
func calledTwice(r *mux.Router) {
	reg := func(g *mux.Router) { g.HandleFunc("/twice", h).Methods("GET") }
	a := r.PathPrefix("/a").Subrouter()
	b := r.PathPrefix("/b").Subrouter()
	reg(a)
	reg(b)
}

// No argument: the literal captures the router, so only the link from the call
// to the literal's body is needed.
func captured(r *mux.Router) {
	reg := func() { r.HandleFunc("/captured", h).Methods("GET") }
	reg()
}

// Reassigned on a straight line: the last one written is the one called.
func reassigned(r *mux.Router) {
	reg := func(g *mux.Router) { g.HandleFunc("/first", h).Methods("GET") }
	reg = func(g *mux.Router) { g.HandleFunc("/second", h).Methods("GET") }
	reg(r.PathPrefix("/re").Subrouter())
}

// Called before and after the reassignment: each call has its own literal.
func calledBetween(r *mux.Router) {
	reg := func(g *mux.Router) { g.HandleFunc("/before", h).Methods("GET") }
	reg(r.PathPrefix("/one").Subrouter())
	reg = func(g *mux.Router) { g.HandleFunc("/after", h).Methods("GET") }
	reg(r.PathPrefix("/two").Subrouter())
}

// Reassigned on a branch: which literal runs is runtime state, so neither is
// documented (golden rule #7).
func ambiguous(r *mux.Router) {
	reg := func(g *mux.Router) { g.HandleFunc("/plain", h).Methods("GET") }
	if os.Getenv("ALT") != "" {
		reg = func(g *mux.Router) { g.HandleFunc("/alt", h).Methods("GET") }
	}
	reg(r.PathPrefix("/amb").Subrouter())
}

// Declared first and assigned later, and parenthesised.
func declared(r *mux.Router) {
	var reg func(*mux.Router)
	reg = func(g *mux.Router) { g.HandleFunc("/declared", h).Methods("GET") }
	(reg)(r.PathPrefix("/d").Subrouter())
}

// The variable holds a declared function, not a literal.
func holdsNamed(r *mux.Router) {
	reg := named
	reg(r.PathPrefix("/held").Subrouter())
}

// A group opened inside the literal nests under the one passed in.
func nested(r *mux.Router) {
	reg := func(g *mux.Router) {
		v1 := g.PathPrefix("/v1").Subrouter()
		v1.HandleFunc("/deep", h).Methods("GET")
	}
	reg(r.PathPrefix("/nest").Subrouter())
}

// The literal hands its parameter on to a declared function.
func forwards(r *mux.Router) {
	reg := func(g *mux.Router) { named(g) }
	reg(r.PathPrefix("/fwd").Subrouter())
}

// A copy of the variable holds the same literal.
func copied(r *mux.Router) {
	reg := func(g *mux.Router) { g.HandleFunc("/copied", h).Methods("GET") }
	again := reg
	again(r.PathPrefix("/copy").Subrouter())
}

// Called from inside another literal.
func fromClosure(r *mux.Router) {
	reg := func(g *mux.Router) { g.HandleFunc("/inner", h).Methods("GET") }
	all := func(g *mux.Router) { reg(g) }
	all(r.PathPrefix("/outer").Subrouter())
}

// The literal called where it is written.
func immediate(r *mux.Router) {
	func(g *mux.Router) { g.HandleFunc("/immediate", h).Methods("GET") }(r.PathPrefix("/iife").Subrouter())
}

// The name shadows a package-level function: the local is the one called.
func shadows(r *mux.Router) {
	named := func(g *mux.Router) { g.HandleFunc("/shadow", h).Methods("GET") }
	named(r.PathPrefix("/s").Subrouter())
}

// The local names a middleware-style factory: its call is an argument of the
// registration, and what it returns is the handler.
func factory(r *mux.Router) {
	mk := func() http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(201)
			_ = json.NewEncoder(w).Encode(Item{})
		}
	}
	r.HandleFunc("/factory", mk()).Methods("GET")
}

func main() {
	r := mux.NewRouter()
	literal(r)
	calledTwice(r)
	captured(r)
	reassigned(r)
	calledBetween(r)
	ambiguous(r)
	declared(r)
	holdsNamed(r)
	nested(r)
	forwards(r)
	copied(r)
	fromClosure(r)
	immediate(r)
	shadows(r)
	factory(r)

	inMain := func(g *mux.Router) { g.HandleFunc("/direct", h).Methods("GET") }
	inMain(r.PathPrefix("/main").Subrouter())
	_ = http.ListenAndServe(":8080", r)
}
