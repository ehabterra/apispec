// Package main reuses one group variable for a guarded group and an open one;
// see the gin fixture of the same name.
package main

import (
	echojwt "github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
)

func h(c echo.Context) error { return c.String(200, "ok") }

// guardedFirst guards the group the variable holds first.
func guardedFirst(e *echo.Echo) {
	g := e.Group("/guarded", echojwt.JWT([]byte("secret")))
	g.GET("/a", h)
	g = e.Group("/open")
	g.GET("/b", h)
}

// guardedLast guards the group the variable holds last.
func guardedLast(e *echo.Echo) {
	g := e.Group("/open2")
	g.GET("/c", h)
	g = e.Group("/guarded2", echojwt.JWT([]byte("secret")))
	g.GET("/d", h)
}

// guardedIf adds the guard on a condition, twice over. The first adds no prefix, so
// the route hangs under the guarded group once, not beside it; the second does,
// so the route is documented at both paths. Each has the guard, as it has for a
// conditional Use.
func guardedIf(e *echo.Echo, on bool) {
	g := e.Group("/cond")
	if on {
		g = g.Group("", echojwt.JWT([]byte("secret")))
	}
	if on {
		g = g.Group("/in", echojwt.JWT([]byte("secret")))
	}
	g.GET("/e", h)
}

// guardedNested may move the route to a guarded group inside the open one: it is
// documented under both, and only the guarded one takes the guard (#1071).
func guardedNested(e *echo.Echo, on bool) {
	g := e.Group("/member")
	if on {
		g = g.Group("/admin", echojwt.JWT([]byte("secret")))
	}
	g.GET("/f", h)
}

func routes(g *echo.Group) { g.GET("/users", h) }

func files(g *echo.Group) *echo.Group { return g.Group("/files") }

// guardedHelper hands the variable to a helper that registers on it and to one
// that returns a group made from it. The open group's route takes no guard from
// the group inside it.
func guardedHelper(e *echo.Echo, on bool) {
	g := e.Group("/team")
	if on {
		g = g.Group("/private", echojwt.JWT([]byte("secret")))
	}
	routes(g)
	f := files(g)
	f.GET("/list", h)
}

func main() {
	e := echo.New()
	guardedFirst(e)
	guardedLast(e)
	guardedIf(e, true)
	guardedNested(e, true)
	guardedHelper(e, true)
	_ = e.Start(":8080")
}
