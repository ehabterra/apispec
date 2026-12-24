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

// guardedIf adds the guard on a condition, twice over. The route hangs under the
// guarded group once, not under each combination, and is documented with the
// guard, as it is for a conditional Use.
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

func main() {
	e := echo.New()
	guardedFirst(e)
	guardedLast(e)
	guardedIf(e, true)
	_ = e.Start(":8080")
}
