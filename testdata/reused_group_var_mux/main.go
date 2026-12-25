// Package main reuses one variable for more than one route group (#1053): a
// route registered on the variable is documented under the group the variable
// held at the registration, not the one it holds last. Cases, each with its own
// prefix: a plain reuse (/plain1, /plain2), a reuse carried round a loop (the
// registration in the body sees each group in turn: documented under both), a
// reuse in one branch only (both), a nested group made from a reused variable,
// the group kept in a field, a := that shadows it in an inner block, a group
// made from the variable's own (/ext/admin), a condition that changes no path,
// and a helper handed the variable twice.
package main

import (
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

func cond() bool { return os.Getenv("X") != "" }

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

type app struct{ g *mux.Router }

func plain(r *mux.Router) {
	g := r.PathPrefix("/plain1").Subrouter()
	g.HandleFunc("/x", h)
	g = r.PathPrefix("/plain2").Subrouter()
	g.HandleFunc("/y", h)
}

func loop(r *mux.Router) {
	g := r.PathPrefix("/loop1").Subrouter()
	for i := 0; i < 2; i++ {
		g.HandleFunc("/in", h)
		g = r.PathPrefix("/loop2").Subrouter()
	}
	g.HandleFunc("/out", h)
}

func branch(r *mux.Router) {
	g := r.PathPrefix("/branch1").Subrouter()
	if cond() {
		g = r.PathPrefix("/branch2").Subrouter()
	}
	g.HandleFunc("/x", h)
}

func nested(r *mux.Router) {
	g := r.PathPrefix("/nested1").Subrouter()
	s := g.PathPrefix("/s").Subrouter()
	s.HandleFunc("/x", h)
	g = r.PathPrefix("/nested2").Subrouter()
	t := g.PathPrefix("/t").Subrouter()
	t.HandleFunc("/y", h)
}

func field(r *mux.Router) {
	a := &app{}
	a.g = r.PathPrefix("/field1").Subrouter()
	a.g.HandleFunc("/x", h)
	a.g = r.PathPrefix("/field2").Subrouter()
	a.g.HandleFunc("/y", h)
}

func shadow(r *mux.Router) {
	g := r.PathPrefix("/shadow1").Subrouter()
	g.HandleFunc("/x", h)
	{
		g := r.PathPrefix("/shadow2").Subrouter()
		g.HandleFunc("/y", h)
	}
	g.HandleFunc("/z", h)
}

// The new group is made from the one the variable holds.
func extend(r *mux.Router) {
	g := r.PathPrefix("/ext").Subrouter()
	g.HandleFunc("/x", h)
	g = g.PathPrefix("/admin").Subrouter()
	g.HandleFunc("/y", h)
}

// Both groups answer at one prefix, so what the condition picks changes no path.
func same(r *mux.Router) {
	g := r.PathPrefix("/same").Subrouter()
	if cond() {
		g = r.PathPrefix("/same").Subrouter()
	}
	g.HandleFunc("/x", h)
	s := g.PathPrefix("/s").Subrouter()
	s.HandleFunc("/y", h)
}

// The router itself is one of two.
func either() {
	var r *mux.Router
	if cond() {
		r = mux.NewRouter()
	} else {
		r = mux.NewRouter()
	}
	r.HandleFunc("/either/x", h)
}

func register(rg *mux.Router) { rg.HandleFunc("/r", h) }

// A helper is handed the group the variable holds at each call.
func passed(r *mux.Router) {
	g := r.PathPrefix("/passed1").Subrouter()
	register(g)
	g = r.PathPrefix("/passed2").Subrouter()
	register(g)
	g = r.PathPrefix("/passed3").Subrouter()
	g.HandleFunc("/x", h)
}

// The group is chosen under an if: made from the old one, twice over, and with
// no prefix of its own (#1071).
func chosen(r *mux.Router) {
	g := r.PathPrefix("/chosen").Subrouter()
	if cond() {
		g = g.PathPrefix("/admin").Subrouter()
	}
	g.HandleFunc("/x", h)
	if cond() {
		g = g.PathPrefix("/deep").Subrouter()
	}
	s := g.PathPrefix("/s").Subrouter()
	s.HandleFunc("/y", h)
}

func forward(rg *mux.Router) { register(rg) }

// A helper is handed a group chosen under an if, directly and through another
// helper. A route only one of the groups has stays with it, and a group the
// variable holds later is not one of them (#1071).
func passedChosen(r *mux.Router) {
	g := r.PathPrefix("/pick1").Subrouter()
	if cond() {
		g = r.PathPrefix("/pick2").Subrouter()
		g.HandleFunc("/only", h)
	}
	register(g)
	g = r.PathPrefix("/pick3").Subrouter()
	g.HandleFunc("/x", h)

	n := r.PathPrefix("/in").Subrouter()
	if cond() {
		n = n.PathPrefix("/sub").Subrouter()
	}
	register(n)

	f := r.PathPrefix("/fwd1").Subrouter()
	if cond() {
		f = r.PathPrefix("/fwd2").Subrouter()
	}
	forward(f)
}

func main() {
	r := mux.NewRouter()
	plain(r)
	loop(r)
	branch(r)
	nested(r)
	field(r)
	shadow(r)
	extend(r)
	same(r)
	either()
	passed(r)
	chosen(r)
	passedChosen(r)
	// The variable is reassigned in main itself, the entry function.
	g := r.PathPrefix("/m4a").Subrouter()
	g.HandleFunc("/x", h)
	g = r.PathPrefix("/m4b").Subrouter()
	g.HandleFunc("/y", h)
	_ = http.ListenAndServe(":8080", r)
}
