// Package main registers routes inside function literals on a group the literal
// captures from outside (#1061). The write that reaches the literal's call
// decides the group, not the one that reaches its declaration.
package main

import (
	"github.com/gofiber/fiber/v2"
	"os"
)

func h(c *fiber.Ctx) error { return c.SendString("ok") }

var pkgGroup fiber.Router

func with(f func()) { f() }

// local: a literal called on the spot in a function that owns the group.
func local(r *fiber.App) {
	g := r.Group("/loc")
	func() { g.Get("/x", h) }()
	g.Get("/direct", h)
}

// param: the group is a parameter of the function around the literal.
func param(g fiber.Router) {
	func() { g.Get("/x", h) }()
}

func main() {
	r := fiber.New()
	on := os.Getenv("A") != ""

	// On the spot, in main.
	g := r.Group("/main")
	func() { g.Get("/x", h) }()
	g.Get("/direct", h)

	local(r)
	pg := r.Group("/par")
	param(pg)

	pkgGroup = r.Group("/pkg")
	func() { pkgGroup.Get("/x", h) }()

	// Stored first, called later.
	st := r.Group("/stored")
	add := func() { st.Get("/x", h) }
	add()

	// Reassigned under an if: either may reach the call.
	c := r.Group("/cond")
	if on {
		c = r.Group("/cond2")
	}
	func() { c.Get("/x", h) }()

	// Handed to a function that runs it.
	w := r.Group("/with")
	with(func() { w.Get("/x", h) })

	// Nested literals.
	n := r.Group("/nest")
	func() {
		func() { n.Get("/x", h) }()
	}()

	// Reassigned after a stored literal is written and before it runs: the write
	// that reaches the call is not known, so nothing is documented for it.
	re := r.Group("/re1")
	later := func() { re.Get("/stale", h) }
	re = r.Group("/re2")
	later()

	// The same for a literal that is deferred: it runs at the end.
	df := r.Group("/df1")
	defer func() { df.Get("/stale", h) }()
	df = r.Group("/df2")

	// The route is chained on the group's Use.
	ch := r.Group("/ch1")
	defer func() { ch.Use(func(c *fiber.Ctx) error { return c.Next() }).Get("/chained", h) }()
	ch = r.Group("/ch2")

	// A literal nothing runs registers nothing.
	dead := r.Group("/dead")
	_ = func() { dead.Get("/never", h) }
}
