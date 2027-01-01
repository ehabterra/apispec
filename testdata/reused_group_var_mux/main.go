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
	"log"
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

// Every way to the call moves the group, so no run serves a route on the first
// one: an else, an else-if chain that ends in one, a switch with a default, and
// an arm that returns. A switch without a default may leave it as it was.
func everyArm(r *mux.Router) {
	g := r.PathPrefix("/every").Subrouter()
	if cond() {
		g = g.PathPrefix("/v2").Subrouter()
	} else {
		g = g.PathPrefix("/v1").Subrouter()
	}
	g.HandleFunc("/x", h)

	c := r.PathPrefix("/chain").Subrouter()
	if cond() {
		c = c.PathPrefix("/a").Subrouter()
	} else if cond() {
		c = c.PathPrefix("/b").Subrouter()
	} else {
		c = c.PathPrefix("/c").Subrouter()
	}
	register(c)

	s := r.PathPrefix("/switch").Subrouter()
	switch os.Getenv("Y") {
	case "a":
		s = s.PathPrefix("/a").Subrouter()
	default:
		s = s.PathPrefix("/b").Subrouter()
	}
	s.HandleFunc("/x", h)

	p := r.PathPrefix("/part").Subrouter()
	switch os.Getenv("Y") {
	case "a":
		p = p.PathPrefix("/a").Subrouter()
	case "b":
		p = p.PathPrefix("/b").Subrouter()
	}
	p.HandleFunc("/x", h)

	q := r.PathPrefix("/quit").Subrouter()
	if cond() {
		q = q.PathPrefix("/on").Subrouter()
	} else {
		return
	}
	q.HandleFunc("/x", h)
}

// A `break` ahead of an arm's last statement gets to the call before the arm can
// return or fall through, so the first group is served too. An arm that ends the
// program never gets there (#1071).
func leavesEarly(r *mux.Router) {
	g := r.PathPrefix("/brk").Subrouter()
	switch {
	case cond():
		if cond() {
			break
		}
		return
	default:
		g = r.PathPrefix("/brknew").Subrouter()
	}
	g.HandleFunc("/x", h)

	f := r.PathPrefix("/fall").Subrouter()
	switch {
	case cond():
		if cond() {
			break
		}
		fallthrough
	default:
		f = r.PathPrefix("/fallnew").Subrouter()
	}
	f.HandleFunc("/x", h)

	e := r.PathPrefix("/fatal").Subrouter()
	if cond() {
		e = e.PathPrefix("/on").Subrouter()
	} else {
		log.Fatal("no")
	}
	e.HandleFunc("/x", h)
}

// A `goto` over the conditional leaves the variable on its first group (#1071).
func jumpsOver(r *mux.Router) {
	g := r.PathPrefix("/jump").Subrouter()
	if cond() {
		goto routes
	}
	if cond() {
		g = r.PathPrefix("/jumpa").Subrouter()
	} else {
		g = r.PathPrefix("/jumpb").Subrouter()
	}
routes:
	g.HandleFunc("/x", h)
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
	everyArm(r)
	leavesEarly(r)
	jumpsOver(r)
	// The variable is reassigned in main itself, the entry function.
	g := r.PathPrefix("/m4a").Subrouter()
	g.HandleFunc("/x", h)
	g = r.PathPrefix("/m4b").Subrouter()
	g.HandleFunc("/y", h)
	_ = http.ListenAndServe(":8080", r)
}
