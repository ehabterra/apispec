// Package main registers routes inside function literals on a group the literal
// captures from outside (#1061). The write that reaches the literal's call
// decides the group, not the one that reaches its declaration.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

var pkgGroup chi.Router

func with(f func()) { f() }

// local: a literal called on the spot in a function that owns the group.
func local(r chi.Router) {
	g := chi.NewRouter()
	r.Mount("/loc", g)
	func() { g.Get("/x", h) }()
	g.Get("/direct", h)
}

// param: the group is a parameter of the function around the literal.
func param(g chi.Router) {
	func() { g.Get("/x", h) }()
}

func main() {
	r := chi.NewRouter()
	on := os.Getenv("A") != ""

	// On the spot, in main.
	g := chi.NewRouter()
	r.Mount("/main", g)
	func() { g.Get("/x", h) }()
	g.Get("/direct", h)

	local(r)
	pg := chi.NewRouter()
	r.Mount("/par", pg)
	param(pg)

	pkgGroup = chi.NewRouter()
	r.Mount("/pkg", pkgGroup)
	func() { pkgGroup.Get("/x", h) }()

	// Stored first, called later.
	st := chi.NewRouter()
	r.Mount("/stored", st)
	add := func() { st.Get("/x", h) }
	add()

	// Reassigned under an if: either may reach the call.
	c := chi.NewRouter()
	r.Mount("/cond", c)
	if on {
		c = chi.NewRouter()
		r.Mount("/cond2", c)
	}
	func() { c.Get("/x", h) }()

	// Handed to a function that runs it.
	w := chi.NewRouter()
	r.Mount("/with", w)
	with(func() { w.Get("/x", h) })

	// Nested literals.
	n := chi.NewRouter()
	r.Mount("/nest", n)
	func() {
		func() { n.Get("/x", h) }()
	}()

	// Reassigned after a stored literal is written and before it runs: the write
	// that reaches the call is not known, so nothing is documented for it.
	re := chi.NewRouter()
	r.Mount("/re1", re)
	later := func() { re.Get("/stale", h) }
	re = chi.NewRouter()
	r.Mount("/re2", re)
	later()

	// The same for a literal that is deferred: it runs at the end.
	df := chi.NewRouter()
	r.Mount("/df1", df)
	defer func() { df.Get("/stale", h) }()
	df = chi.NewRouter()
	r.Mount("/df2", df)

	// A literal nothing runs registers nothing.
	dead := chi.NewRouter()
	r.Mount("/dead", dead)
	_ = func() { dead.Get("/never", h) }
}
