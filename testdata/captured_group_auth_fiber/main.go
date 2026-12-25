// Package main puts a guard on a group inside a function literal that captures
// it (#1061). The literal's `Use` guards the routes of its group wherever they
// are written, in the literal, in another, or beside it, and no route of another
// group.
package main

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/basicauth"
	"os"
)

func h(c *fiber.Ctx) error { return c.SendString("ok") }

func main() {
	r := fiber.New()
	mw := basicauth.New(basicauth.Config{})
	_ = os.Args

	// The guard and the route in one literal, and a route beside the literal.
	a := r.Group("/a")
	func() { a.Use(mw); a.Get("/lit", h) }()
	a.Get("/outside", h)

	// The guard in one literal, the route in another.
	b := r.Group("/b")
	func() { b.Use(mw) }()
	func() { b.Get("/other", h) }()

	// The guard in a literal inside the literal that holds the route.
	c := r.Group("/c")
	func() {
		func() { c.Use(mw) }()
		c.Get("/x", h)
	}()

	// A call chained on the guard.
	d := r.Group("/d")
	func() { d.Use(mw).Get("/x", h) }()

	// A group given another value: the guard is the first group's.
	e := r.Group("/e1")
	func() { e.Use(mw); e.Get("/x", h) }()
	e = r.Group("/e2")
	func() { e.Get("/y", h) }()

	// Another captured group in the same literal is not guarded by it.
	fa := r.Group("/fa")
	fb := r.Group("/fb")
	func() { fa.Use(mw); fa.Get("/ya", h); fb.Get("/x", h) }()

	// A group with no guard.
	// The literal makes only the Use: the routes are outside it.
	u := r.Group("/u")
	func() { u.Use(mw) }()
	u.Get("/x", h)

	o := r.Group("/o")
	func() { o.Get("/x", h) }()
}
