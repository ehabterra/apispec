// Package main registers routes inside function literals on a group the literal
// captures from outside (#1061). The write that reaches the literal's call
// decides the group, not the one that reaches its declaration.
package main

import (
	echojwt "github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
	"os"
)

func h(c echo.Context) error { return c.String(200, "ok") }

var pkgGroup *echo.Group

func with(f func()) { f() }

// local: a literal called on the spot in a function that owns the group.
func local(r *echo.Echo) {
	g := r.Group("/loc")
	func() { g.GET("/x", h) }()
	g.GET("/direct", h)
}

// param: the group is a parameter of the function around the literal.
func param(g *echo.Group) {
	func() { g.GET("/x", h) }()
}

func main() {
	r := echo.New()
	on := os.Getenv("A") != ""

	// On the spot, in main.
	g := r.Group("/main")
	func() { g.GET("/x", h) }()
	g.GET("/direct", h)

	local(r)
	pg := r.Group("/par")
	param(pg)

	pkgGroup = r.Group("/pkg")
	func() { pkgGroup.GET("/x", h) }()

	// Stored first, called later.
	st := r.Group("/stored")
	add := func() { st.GET("/x", h) }
	add()

	// Reassigned under an if: either may reach the call.
	c := r.Group("/cond")
	if on {
		c = r.Group("/cond2")
	}
	func() { c.GET("/x", h) }()

	// Handed to a function that runs it.
	w := r.Group("/with")
	with(func() { w.GET("/x", h) })

	// Nested literals.
	n := r.Group("/nest")
	func() {
		func() { n.GET("/x", h) }()
	}()

	// Reassigned after a stored literal is written and before it runs: the write
	// that reaches the call is not known, so nothing is documented for it.
	re := r.Group("/re1")
	later := func() { re.GET("/stale", h) }
	re = r.Group("/re2")
	later()

	// The same for a literal that is deferred: it runs at the end.
	df := r.Group("/df1")
	defer func() { df.GET("/stale", h) }()
	df = r.Group("/df2")

	// A literal nothing runs registers nothing.
	dead := r.Group("/dead")
	_ = func() { dead.GET("/never", h) }

	// The captured group's guard comes along, and stays inside it.
	sec := r.Group("/sec")
	sec.Use(echojwt.JWT([]byte("secret")))
	func() { sec.GET("/guarded", h) }()
	sec.GET("/direct", h)
	open := r.Group("/open")
	func() { open.GET("/free", h) }()
}
