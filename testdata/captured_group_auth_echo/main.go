// Package main puts a guard on a group inside a function literal that captures
// it (#1061). The literal's `Use` guards the routes of its group wherever they
// are written, in the literal, in another, or beside it, and no route of another
// group.
package main

import (
	echojwt "github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
	"os"
)

func h(c echo.Context) error { return c.String(200, "ok") }

func main() {
	r := echo.New()
	mw := echojwt.JWT([]byte("secret"))
	_ = os.Args

	// The guard and the route in one literal, and a route beside the literal.
	a := r.Group("/a")
	func() { a.Use(mw); a.GET("/lit", h) }()
	a.GET("/outside", h)

	// The guard in one literal, the route in another.
	b := r.Group("/b")
	func() { b.Use(mw) }()
	func() { b.GET("/other", h) }()

	// The guard in a literal inside the literal that holds the route.
	c := r.Group("/c")
	func() {
		func() { c.Use(mw) }()
		c.GET("/x", h)
	}()

	// A group given another value: the guard is the first group's.
	e := r.Group("/e1")
	func() { e.Use(mw); e.GET("/x", h) }()
	e = r.Group("/e2")
	func() { e.GET("/y", h) }()

	// Another captured group in the same literal is not guarded by it.
	fa := r.Group("/fa")
	fb := r.Group("/fb")
	func() { fa.Use(mw); fa.GET("/ya", h); fb.GET("/x", h) }()

	// A group with no guard.
	// The literal makes only the Use: the routes are outside it.
	u := r.Group("/u")
	func() { u.Use(mw) }()
	u.GET("/x", h)

	o := r.Group("/o")
	func() { o.GET("/x", h) }()
}
