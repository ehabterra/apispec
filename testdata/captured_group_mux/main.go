// Package main registers routes inside function literals on a group the literal
// captures from outside (#1061). The write that reaches the literal's call
// decides the group, not the one that reaches its declaration.
package main

import (
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

var pkgGroup *mux.Router

func with(f func()) { f() }

// local: a literal called on the spot in a function that owns the group.
func local(r *mux.Router) {
	g := r.PathPrefix("/loc").Subrouter()
	func() { g.HandleFunc("/x", h) }()
	g.HandleFunc("/direct", h)
}

// param: the group is a parameter of the function around the literal.
func param(g *mux.Router) {
	func() { g.HandleFunc("/x", h) }()
}

func main() {
	r := mux.NewRouter()
	on := os.Getenv("A") != ""

	// On the spot, in main.
	g := r.PathPrefix("/main").Subrouter()
	func() { g.HandleFunc("/x", h) }()
	g.HandleFunc("/direct", h)

	local(r)
	pg := r.PathPrefix("/par").Subrouter()
	param(pg)

	pkgGroup = r.PathPrefix("/pkg").Subrouter()
	func() { pkgGroup.HandleFunc("/x", h) }()

	// Stored first, called later.
	st := r.PathPrefix("/stored").Subrouter()
	add := func() { st.HandleFunc("/x", h) }
	add()

	// Reassigned under an if: either may reach the call.
	c := r.PathPrefix("/cond").Subrouter()
	if on {
		c = r.PathPrefix("/cond2").Subrouter()
	}
	func() { c.HandleFunc("/x", h) }()

	// Handed to a function that runs it.
	w := r.PathPrefix("/with").Subrouter()
	with(func() { w.HandleFunc("/x", h) })

	// Nested literals.
	n := r.PathPrefix("/nest").Subrouter()
	func() {
		func() { n.HandleFunc("/x", h) }()
	}()

	// Reassigned after a stored literal is written and before it runs: the write
	// that reaches the call is not known, so nothing is documented for it.
	re := r.PathPrefix("/re1").Subrouter()
	later := func() { re.HandleFunc("/stale", h) }
	re = r.PathPrefix("/re2").Subrouter()
	later()

	// The same for a literal that is deferred: it runs at the end.
	df := r.PathPrefix("/df1").Subrouter()
	defer func() { df.HandleFunc("/stale", h) }()
	df = r.PathPrefix("/df2").Subrouter()

	// A literal nothing runs registers nothing.
	dead := r.PathPrefix("/dead").Subrouter()
	_ = func() { dead.HandleFunc("/never", h) }
}
